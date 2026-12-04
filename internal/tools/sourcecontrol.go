package tools

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The Source Control panel's git: what changed in a project, staging,
// discarding, committing with the user's own message, and branches.
//
// The user asks for each of these in the panel, so unlike the agent's turns
// (turns.go) they work in any repository, the user's own included. They stay
// careful all the same:
//   - a discard saves what's on disk under refs/spinui/safety/ first, as
//     File history's restore does, so it can be undone;
//   - staging everything leaves dependencies and secrets out, as SpinUI's own
//     commits do (staging one file stages exactly that file);
//   - a project that's a folder inside a larger repository stages and
//     discards only under that folder, and won't commit what's staged in the
//     rest of the repository;
//   - a branch switch is refused while tracked files have changes, so it can't
//     carry them to another branch or fail halfway.

// FileChange is one changed file, as the panel lists it.
type FileChange struct {
	// Path is relative to the project.
	Path string `json:"path"`
	// Status is M (modified), A (added), D (deleted), R (renamed), U
	// (untracked) or C (in conflict).
	Status string `json:"status"`
	// From is where a renamed file was.
	From string `json:"from,omitempty"`
}

// ProjectChanges is what the panel shows for a project.
type ProjectChanges struct {
	// Repo is false for a folder git doesn't track.
	Repo bool `json:"repo"`
	// Branch is the current branch, or HEAD's short hash when Detached.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached,omitempty"`
	// InsideRepo is the top of the larger repository a project folder is
	// part of; "" when the project is a repository of its own.
	InsideRepo string `json:"insideRepo,omitempty"`
	// Busy is a merge, rebase, cherry-pick or revert in progress.
	Busy string `json:"busy,omitempty"`
	// GitHub is whether origin is a repository on github.com: the panel
	// asks GitHub about the branch only then.
	GitHub    bool         `json:"github,omitempty"`
	Staged    []FileChange `json:"staged"`
	Changes   []FileChange `json:"changes"`
	Conflicts []FileChange `json:"conflicts"`
}

// Count is how many files have changes, each counted once.
func (c ProjectChanges) Count() int {
	seen := map[string]bool{}
	for _, list := range [][]FileChange{c.Staged, c.Changes, c.Conflicts} {
		for _, f := range list {
			seen[f.Path] = true
		}
	}
	return len(seen)
}

// Branch is a local branch.
type Branch struct {
	Name     string `json:"name"`
	Current  bool   `json:"current,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Ahead    int    `json:"ahead,omitempty"`
	Behind   int    `json:"behind,omitempty"`
	// Gone is an upstream that has been deleted on the remote.
	Gone bool `json:"gone,omitempty"`
	// Worktree is the folder another worktree has it checked out in.
	Worktree string `json:"worktree,omitempty"`
}

// UncommittedError refuses a branch switch while tracked files have changes.
type UncommittedError struct{ Files int }

func (e *UncommittedError) Error() string {
	files := "files"
	if e.Files == 1 {
		files = "file"
	}
	return fmt.Sprintf("commit or discard your changes to %d %s before switching branches", e.Files, files)
}

// ErrNothingStaged refuses a commit with nothing staged.
var ErrNothingStaged = errors.New("nothing is staged: stage the files to commit first")

func needGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is not installed")
	}
	return nil
}

// Changes lists a project's staged, unstaged and conflicted files, and its
// branch.
func (g *GitService) Changes(projectPath string) (ProjectChanges, error) {
	out := ProjectChanges{Staged: []FileChange{}, Changes: []FileChange{}, Conflicts: []FileChange{}}
	if err := needGit(); err != nil {
		return out, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if gitQuiet(projectPath, "rev-parse", "--is-inside-work-tree") != "true" {
		return out, nil
	}
	out.Repo = true
	out.Branch, out.Detached = currentBranch(projectPath)
	out.Busy = busyState(projectPath)
	_, notOnGitHub := g.GitHubRepoOf(projectPath)
	out.GitHub = notOnGitHub == nil
	prefix := ""
	if !isRepoRoot(projectPath) {
		out.InsideRepo = filepath.FromSlash(gitQuiet(projectPath, "rev-parse", "--show-toplevel"))
		prefix = gitQuiet(projectPath, "rev-parse", "--show-prefix")
	}

	// Paths come relative to the repository's top; "-- ." keeps the rest of a
	// larger repository out, and the folder's prefix comes off each one.
	raw, err := gitRaw(projectPath, "status", "--porcelain", "-z", "-uall", "--", ".")
	if err != nil {
		return out, err
	}
	local := func(p string) string { return strings.TrimPrefix(p, prefix) }
	records := strings.Split(raw, "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		x, y, file := record[0], record[1], local(record[3:])
		from := ""
		// A rename or copy is followed by the path it came from.
		if (x == 'R' || x == 'C' || y == 'R' || y == 'C') && i+1 < len(records) {
			i++
			from = local(records[i])
		}
		switch {
		case isConflict(x, y):
			out.Conflicts = append(out.Conflicts, FileChange{Path: file, Status: "C"})
			continue
		case x == '?' && y == '?':
			out.Changes = append(out.Changes, FileChange{Path: file, Status: "U"})
			continue
		case x == '!':
			continue
		}
		if x != ' ' {
			change := FileChange{Path: file, Status: stagedStatus(x)}
			if x == 'R' {
				change.From = from
			}
			out.Staged = append(out.Staged, change)
		}
		if y != ' ' {
			out.Changes = append(out.Changes, FileChange{Path: file, Status: worktreeStatus(y)})
		}
	}
	// Git lists tracked files before untracked ones; the panel lists by path.
	for _, list := range [][]FileChange{out.Staged, out.Changes, out.Conflicts} {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	}
	return out, nil
}

// gitRaw runs git in dir and returns its output as it is: porcelain status
// starts with a space for a file changed only in the working tree, which
// gitExec's trimming would take off.
func gitRaw(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v — %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// isConflict reports the status pairs git gives a path left unmerged.
func isConflict(x, y byte) bool {
	switch string([]byte{x, y}) {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

func stagedStatus(x byte) string {
	switch x {
	case 'A', 'C':
		return "A"
	case 'D':
		return "D"
	case 'R':
		return "R"
	}
	return "M"
}

func worktreeStatus(y byte) string {
	if y == 'D' {
		return "D"
	}
	return "M"
}

// currentBranch is the branch HEAD is on (one with no commit yet included),
// or HEAD's short hash and true when it's detached.
func currentBranch(projectPath string) (string, bool) {
	if name := gitQuiet(projectPath, "symbolic-ref", "--short", "-q", "HEAD"); name != "" {
		return name, false
	}
	return gitQuiet(projectPath, "rev-parse", "--short", "HEAD"), true
}

// busyState names an operation the repository is in the middle of, or "".
func busyState(projectPath string) string {
	gitDir := gitQuiet(projectPath, "rev-parse", "--absolute-git-dir")
	if gitDir == "" {
		return ""
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(gitDir, name))
		return err == nil
	}
	switch {
	case exists("rebase-merge"), exists("rebase-apply"):
		return "rebase"
	case exists("MERGE_HEAD"):
		return "merge"
	case exists("CHERRY_PICK_HEAD"):
		return "cherry-pick"
	case exists("REVERT_HEAD"):
		return "revert"
	}
	return ""
}

// projectPathspecs checks paths the panel sent, relative to the project, and
// turns them into literal pathspecs (no globs) for git run in the project.
func projectPathspecs(paths []string) ([]string, []string, error) {
	var specs, clean []string
	for _, p := range paths {
		raw := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
		c := path.Clean(raw)
		if raw == "" || c == "." || c == ".." || strings.HasPrefix(c, "../") || path.IsAbs(c) ||
			filepath.VolumeName(c) != "" || c == ".git" || strings.HasPrefix(c, ".git/") {
			return nil, nil, fmt.Errorf("%q isn't a file in the project", p)
		}
		specs = append(specs, ":(literal)"+c)
		clean = append(clean, c)
	}
	return specs, clean, nil
}

// Stage stages paths, or every change in the project when paths is empty.
// Staging everything leaves dependencies and secrets (.env) out, as SpinUI's
// own commits do; a file named on its own is staged as it is.
func (g *GitService) Stage(projectPath string, paths []string) error {
	if err := needGit(); err != nil {
		return err
	}
	specs, _, err := projectPathspecs(paths)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(specs) == 0 {
		return addAll(projectPath, nil)
	}
	_, err = gitExec(projectPath, nil, append([]string{"add", "-A", "--"}, specs...)...)
	return err
}

// Unstage takes paths out of the index, or everything in the project when
// paths is empty, leaving the files on disk as they are.
func (g *GitService) Unstage(projectPath string, paths []string) error {
	if err := needGit(); err != nil {
		return err
	}
	specs, _, err := projectPathspecs(paths)
	if err != nil {
		return err
	}
	if len(specs) == 0 {
		specs = []string{"."}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") == "" {
		_, err = gitExec(projectPath, nil, append([]string{"rm", "-r", "-q", "--cached", "--ignore-unmatch", "--"}, specs...)...)
		return err
	}
	_, err = gitExec(projectPath, nil, append([]string{"reset", "-q", "--"}, specs...)...)
	return err
}

// Discard puts paths back as they are in HEAD, staged and unstaged changes
// alike; a file HEAD doesn't have is deleted. What's on disk is saved under
// refs/spinui/safety/ first, and its hash returned, so the discard can be
// undone (`git checkout <saved> -- <file>`).
func (g *GitService) Discard(projectPath string, paths []string) (string, error) {
	if err := needGit(); err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("name the files to discard")
	}
	specs, clean, err := projectPathspecs(paths)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	saved, err := g.saveStateLocked(projectPath, "before discard")
	if err != nil {
		return "", fmt.Errorf("could not save the files before discarding them: %w", err)
	}
	hasHead := gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") != ""
	for i, file := range clean {
		if hasHead && gitQuiet(projectPath, "cat-file", "-t", "HEAD:./"+file) != "" {
			if _, err := gitExec(projectPath, nil, "checkout", "-q", "HEAD", "--", specs[i]); err != nil {
				return saved, err
			}
			continue
		}
		// New since HEAD: out of the index, and off the disk.
		if _, err := gitExec(projectPath, nil, "rm", "-q", "--cached", "--ignore-unmatch", "--", specs[i]); err != nil {
			return saved, err
		}
		abs := filepath.Join(projectPath, filepath.FromSlash(file))
		// A folder linked from elsewhere isn't the project's to delete from.
		if !isWithin(filepath.Dir(abs), projectPath) {
			return saved, fmt.Errorf("%s is outside the project", file)
		}
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			return saved, err
		}
	}
	return saved, nil
}

// CommitStagedWith commits what's staged with the user's own message and
// returns the commit's short hash. In a project that's a folder inside a
// larger repository, it refuses while anything outside that folder is
// staged: those files aren't the project's to commit.
func (g *GitService) CommitStagedWith(projectPath, message string) (string, error) {
	if err := needGit(); err != nil {
		return "", err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return "", fmt.Errorf("write a commit message first")
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	raw, err := gitExec(projectPath, nil, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		return "", err
	}
	staged := strings.FieldsFunc(raw, func(r rune) bool { return r == 0 })
	if len(staged) == 0 {
		return "", ErrNothingStaged
	}
	if !isRepoRoot(projectPath) {
		prefix := gitQuiet(projectPath, "rev-parse", "--show-prefix")
		var outside []string
		for _, p := range staged {
			if !strings.HasPrefix(p, prefix) {
				outside = append(outside, p)
			}
		}
		if len(outside) > 0 {
			return "", fmt.Errorf("files outside this folder are staged in the repository at %s (%s): unstage them there before committing from this folder",
				gitQuiet(projectPath, "rev-parse", "--show-toplevel"), listSome(outside, 3))
		}
	}

	cmd := exec.Command("git", "commit", "-q", "--cleanup=strip", "-F", "-")
	cmd.Dir = projectPath
	cmd.Stdin = strings.NewReader(message + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		text := strings.TrimSpace(string(out))
		if strings.Contains(text, "Please tell me who you are") || strings.Contains(text, "empty ident") {
			return "", fmt.Errorf("git doesn't know who you are yet: set your name and email with git config --global user.name and user.email, then commit again")
		}
		return "", fmt.Errorf("git commit failed: %s", firstNonBlank(text, err.Error()))
	}
	return gitQuiet(projectPath, "rev-parse", "--short", "HEAD"), nil
}

// StagedSummary describes what's staged (files, stats and a short patch) for
// writing a commit message from.
func (g *GitService) StagedSummary(projectPath string) string {
	if needGit() != nil {
		return ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stagedSummaryLocked(projectPath)
}

// Branches lists the local branches, the current one first, then the most
// recently committed to.
func (g *GitService) Branches(projectPath string) ([]Branch, error) {
	if err := needGit(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, err := gitExec(projectPath, nil, "for-each-ref", "--sort=-committerdate",
		"--format=%(HEAD)%00%(refname:short)%00%(upstream:short)%00%(upstream:track,nobracket)%00%(worktreepath)", "refs/heads")
	if err != nil {
		return nil, err
	}
	top := filepath.FromSlash(gitQuiet(projectPath, "rev-parse", "--show-toplevel"))
	branches := []Branch{}
	current := -1
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) < 5 || fields[1] == "" {
			continue
		}
		b := Branch{Name: fields[1], Current: fields[0] == "*", Upstream: fields[2]}
		if at := filepath.FromSlash(fields[4]); at != "" && !b.Current && !sameFolder(at, top) {
			b.Worktree = at
		}
		for _, part := range strings.Split(fields[3], ",") {
			kind, n, _ := strings.Cut(strings.TrimSpace(part), " ")
			count, _ := strconv.Atoi(n)
			switch kind {
			case "ahead":
				b.Ahead = count
			case "behind":
				b.Behind = count
			case "gone":
				b.Gone = true
			}
		}
		if b.Current {
			current = len(branches)
		}
		branches = append(branches, b)
	}
	if current > 0 {
		b := branches[current]
		copy(branches[1:current+1], branches[:current])
		branches[0] = b
	}
	return branches, nil
}

// SwitchBranch checks out a local branch. It refuses while tracked files
// have changes, or while a merge or rebase is under way, so nothing is
// carried across or left half switched; files git doesn't track yet stay
// where they are, unless the branch has files of the same name, when git
// refuses and says which.
func (g *GitService) SwitchBranch(projectPath, name string) error {
	if err := needGit(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	g.mu.Lock()
	defer g.mu.Unlock()
	if name == "" || gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+name) == "" {
		return fmt.Errorf("there's no branch called %q", name)
	}
	if at := branchWorktreeLocked(projectPath, name); at != "" {
		return &BranchInWorktreeError{Branch: name, Path: at}
	}
	if err := switchAllowedLocked(projectPath); err != nil {
		return err
	}
	_, err := gitExec(projectPath, nil, "checkout", "-q", name, "--")
	return err
}

// switchAllowedLocked refuses a branch switch while a merge or rebase is
// under way, or while tracked files have changes not committed. It looks at
// the whole repository, not just this folder: a switch changes all of it.
func switchAllowedLocked(projectPath string) error {
	if busy := busyState(projectPath); busy != "" {
		return fmt.Errorf("a %s is in progress: finish or abort it before switching branches", busy)
	}
	raw, err := gitRaw(projectPath, "status", "--porcelain", "-z", "--untracked-files=no")
	if err != nil {
		return err
	}
	if n := countStatusRecords(raw); n > 0 {
		return &UncommittedError{Files: n}
	}
	return nil
}

// countStatusRecords counts the files in `git status --porcelain -z` output.
func countStatusRecords(raw string) int {
	records := strings.Split(raw, "\x00")
	n := 0
	for i := 0; i < len(records); i++ {
		if len(records[i]) < 4 {
			continue
		}
		n++
		if x, y := records[i][0], records[i][1]; x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++
		}
	}
	return n
}

// CreateBranch makes a branch at HEAD and switches to it. Changes go along
// with it, as they would with git switch -c: nothing can conflict.
func (g *GitService) CreateBranch(projectPath, name string) error {
	if err := needGit(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("name the branch")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	// --branch also expands shorthands such as @{-1}: only a name that comes
	// back as it went in is one.
	if out, err := gitExec(projectPath, nil, "check-ref-format", "--branch", name); err != nil || out != name {
		return fmt.Errorf("%q isn't a name git allows for a branch", name)
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+name) != "" {
		return fmt.Errorf("there's already a branch called %q", name)
	}
	if busy := busyState(projectPath); busy != "" {
		return fmt.Errorf("a %s is in progress: finish or abort it before making a branch", busy)
	}
	// A branch with no commit yet is renamed: there's nothing to branch from.
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") == "" {
		_, err := gitExec(projectPath, nil, "symbolic-ref", "HEAD", "refs/heads/"+name)
		return err
	}
	_, err := gitExec(projectPath, nil, "checkout", "-q", "-b", name)
	return err
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
