package tools

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Reviewing and landing a task (a worktree with a branch of its own, see
// worktrees.go): everything the task changed since it left its base branch,
// committed or not, with undo for a file or a hunk; a commit of what's left;
// and the whole task squashed into one commit on the base.

const (
	taskBaseKey  = "spinuiBase"
	taskNameKey  = "spinuiTask"
	taskStartKey = "spinuiStart" // the commit the task's branch started at

	// A review shows at most this many diff lines; bigger files are listed
	// with their counts and can still be undone whole.
	taskDiffMaxLines     = 20000
	taskDiffMaxFileLines = 3000
)

// ErrNotATask is a folder that isn't a task: the main checkout, or a
// worktree with no branch checked out.
var ErrNotATask = errors.New("this folder isn't a task: a task is a worktree with a branch of its own")

// Task is a task's branch as the review sees it.
type Task struct {
	Branch string `json:"branch"`
	// Base is the branch the task started from; BaseGuessed when SpinUI
	// didn't record it (the user's own worktree).
	Base        string `json:"base"`
	BaseGuessed bool   `json:"baseGuessed,omitempty"`
	// Name is the task as it was typed, for commit messages.
	Name string `json:"name"`
	// Ahead counts the task's commits that the base doesn't have; Behind the
	// base's since the task started.
	Ahead  int `json:"ahead"`
	Behind int `json:"behind"`
	// Uncommitted is true when a commit would take something (the files
	// Stage all would: not .env or dependencies).
	Uncommitted bool `json:"uncommitted"`
	// Landed is true when the base has everything the task has.
	Landed bool `json:"landed"`
	// Squash says whether the task can be squashed into the base now, and
	// why not.
	Squash SquashCheck `json:"squash"`
	// Message is a commit message to start from, free: the task's name, and
	// its commits when there are several.
	Message string `json:"message"`
	// BaseFolder is the folder that has the base checked out, if any.
	BaseFolder string `json:"baseFolder,omitempty"`

	// committed is true when the task has commits: some the base doesn't
	// have, or its branch has moved on from where it started (the base
	// took its commits as they are, by a fast-forward).
	committed bool
}

// SquashCheck is whether a task can land as one commit on its base.
type SquashCheck struct {
	OK  bool   `json:"ok"`
	Why string `json:"why,omitempty"`
	// Conflicts lists the files the base changed too, when that's why.
	Conflicts []string `json:"conflicts,omitempty"`
}

// TaskDiff is everything a task changed since it left its base.
type TaskDiff struct {
	// From is the commit the task started from (the merge base), short.
	From      string     `json:"from"`
	Files     []DiffFile `json:"files"`
	Added     int        `json:"added"`
	Deleted   int        `json:"deleted"`
	Truncated bool       `json:"truncated,omitempty"`
}

// DiffFile is one file's change.
type DiffFile struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	// Status is added, modified, deleted or renamed.
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"`
	// TooBig is a text file whose lines aren't shown.
	TooBig bool       `json:"tooBig,omitempty"`
	Hunks  []DiffHunk `json:"hunks"`
	// ID changes whenever the file's change does.
	ID     string `json:"id"`
	header string
}

// DiffHunk is one hunk of a file's change.
type DiffHunk struct {
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	NewStart int        `json:"newStart"`
	Lines    []DiffLine `json:"lines"`
	// ID names the hunk for undo; it changes with its text.
	ID  string `json:"id"`
	raw string
}

// DiffLine is a line of a hunk: " " context, "+" added, "-" removed.
type DiffLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
}

// LandResult is a task squashed into its base.
type LandResult struct {
	Commit string `json:"commit"`
	Base   string `json:"base"`
	// Folder is the folder that has the base checked out ("" when none
	// does: the branch moved on its own).
	Folder string `json:"folder,omitempty"`
}

// Task describes the task checked out at projectPath.
func (g *GitService) Task(projectPath string) (Task, error) {
	if err := needGit(); err != nil {
		return Task{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	t, _, err := taskLocked(projectPath)
	return t, err
}

// TaskDiff describes the task at projectPath and everything it changed.
func (g *GitService) TaskDiff(projectPath string) (Task, TaskDiff, error) {
	if err := needGit(); err != nil {
		return Task{}, TaskDiff{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	t, top, err := taskLocked(projectPath)
	if err != nil {
		return t, TaskDiff{}, err
	}
	d, err := taskDiffLocked(top, t)
	return t, d, err
}

// taskLocked works out the task at projectPath and returns its top folder.
func taskLocked(projectPath string) (Task, string, error) {
	var t Task
	top := gitQuiet(projectPath, "rev-parse", "--show-toplevel")
	if top == "" {
		return t, "", fmt.Errorf("this folder isn't in git")
	}
	top = filepath.FromSlash(top)
	list, err := listWorktreesLocked(projectPath)
	if err != nil {
		return t, "", err
	}
	var here *Worktree
	for i := range list {
		if sameFolder(list[i].Path, top) {
			here = &list[i]
		}
	}
	if here == nil || here.Main || here.Detached || here.Branch == "" {
		return t, "", ErrNotATask
	}
	t.Branch = here.Branch
	t.Base = gitQuiet(top, "config", "branch."+t.Branch+"."+taskBaseKey)
	if t.Base == "" || gitQuiet(top, "rev-parse", "--verify", "-q", "refs/heads/"+t.Base) == "" {
		if t.Base != "" {
			return t, "", fmt.Errorf("%s started from %s, and there's no branch called that any more", t.Branch, t.Base)
		}
		t.BaseGuessed = true
		t.Base = guessTaskBase(top, t.Branch, list)
		if t.Base == "" {
			return t, "", fmt.Errorf("couldn't tell which branch %s started from", t.Branch)
		}
	}
	t.Name = gitQuiet(top, "config", "branch."+t.Branch+"."+taskNameKey)
	if t.Name == "" {
		t.Name = taskTitle(t.Branch)
	}
	t.Ahead, _ = strconv.Atoi(gitQuiet(top, "rev-list", "--count", "refs/heads/"+t.Base+"..HEAD"))
	t.Behind, _ = strconv.Atoi(gitQuiet(top, "rev-list", "--count", "HEAD..refs/heads/"+t.Base))
	start := gitQuiet(top, "config", "branch."+t.Branch+"."+taskStartKey)
	t.committed = t.Ahead > 0 || (start != "" && gitQuiet(top, "rev-parse", "HEAD") != start)
	tree, err := committableTreeLocked(top)
	if err != nil {
		return t, "", err
	}
	t.Uncommitted = tree != gitQuiet(top, "rev-parse", "HEAD^{tree}")
	t.BaseFolder = branchWorktreeLocked(top, t.Base)
	t.Message = taskMessage(top, t)
	t.Landed, t.Squash = squashCheckLocked(top, t)
	return t, top, nil
}

// guessTaskBase picks the branch a worktree the user made most likely
// started from: the main checkout's branch, else main or master.
func guessTaskBase(top, branch string, list []Worktree) string {
	if len(list) > 0 && list[0].Branch != "" && list[0].Branch != branch {
		return list[0].Branch
	}
	for _, name := range []string{"main", "master"} {
		if name != branch && gitQuiet(top, "rev-parse", "--verify", "-q", "refs/heads/"+name) != "" {
			return name
		}
	}
	return ""
}

// taskTitle turns a branch name back into words: "fix/teal-heading" is
// "Teal heading".
func taskTitle(branch string) string {
	words := strings.FieldsFunc(branch[strings.LastIndex(branch, "/")+1:], func(r rune) bool { return r == '-' || r == '_' })
	s := strings.Join(words, " ")
	if s == "" {
		return branch
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// taskMessage is the free message the review starts from: the task's name,
// then its commits when there's more than one.
func taskMessage(top string, t Task) string {
	msg := t.Name
	if t.Ahead > 1 {
		subjects := strings.Split(gitQuiet(top, "log", "--reverse", "--format=%s", "refs/heads/"+t.Base+"..HEAD"), "\n")
		var lines []string
		for _, s := range subjects {
			if s = strings.TrimSpace(s); s != "" && s != t.Name {
				lines = append(lines, "- "+s)
			}
		}
		if len(lines) > 0 {
			msg += "\n\n" + strings.Join(lines, "\n")
		}
	}
	return msg
}

// committableTreeLocked writes what Stage all and a commit would record
// (the working tree, less .env and dependency folders) as a tree, without
// touching the index.
func committableTreeLocked(top string) (string, error) {
	index := filepath.Join(os.TempDir(), fmt.Sprintf("spinui-review-%d-%d", os.Getpid(), time.Now().UnixNano()))
	defer os.Remove(index)
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := gitExec(top, env, "read-tree", "HEAD"); err != nil {
		return "", err
	}
	if err := addAll(top, env); err != nil {
		return "", err
	}
	return gitExec(top, env, "write-tree")
}

// squashCheckLocked says whether the base already has the task, and whether
// the task can be squashed into it now.
func squashCheckLocked(top string, t Task) (bool, SquashCheck) {
	tree, conflicts, err := mergeTreeLocked(top, "refs/heads/"+t.Base, "HEAD")
	// Landed: the task has commits, the base has all they change, and
	// there's nothing new beside them. A task with no commits yet isn't.
	landed := err == nil && len(conflicts) == 0 && t.committed && !t.Uncommitted &&
		tree == gitQuiet(top, "rev-parse", "refs/heads/"+t.Base+"^{tree}")
	switch {
	case err != nil:
		return false, SquashCheck{Why: err.Error()}
	case t.Uncommitted:
		return false, SquashCheck{Why: "commit the task's changes first: only commits land"}
	case !t.committed:
		return false, SquashCheck{Why: "there's nothing to land yet: the task has no commits"}
	case landed:
		return true, SquashCheck{Why: fmt.Sprintf("%s already has everything %s has", t.Base, t.Branch)}
	case len(conflicts) > 0:
		return false, SquashCheck{
			Why: fmt.Sprintf("%s changed %s too since the task started: open a pull request, or bring %s into the task first",
				t.Base, listSome(conflicts, 3), t.Base),
			Conflicts: conflicts,
		}
	}
	if t.BaseFolder != "" {
		if status := gitQuiet(t.BaseFolder, "status", "--porcelain"); status != "" {
			return false, SquashCheck{Why: fmt.Sprintf("the %s folder, on %s, has changes not committed: commit or undo them there first, or open a pull request",
				filepath.Base(t.BaseFolder), t.Base)}
		}
	}
	return false, SquashCheck{OK: true}
}

// mergeTreeLocked merges two commits without touching any folder: the
// merged tree, or the files both changed.
func mergeTreeLocked(top, ours, theirs string) (string, []string, error) {
	cmd := exec.Command("git", "merge-tree", "--write-tree", "--name-only", "--no-messages", ours, theirs)
	cmd.Dir = top
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	var exit *exec.ExitError
	switch {
	case err == nil:
		return strings.TrimSpace(lines[0]), nil, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1 && len(lines) > 1:
		var files []string
		for _, f := range lines[1:] {
			if f = strings.TrimSpace(f); f != "" {
				files = append(files, f)
			}
		}
		return "", files, nil
	case strings.Contains(stderr.String(), "usage") || strings.Contains(stderr.String(), "unknown option"):
		return "", nil, fmt.Errorf("landing a task needs git 2.38 or newer: open a pull request instead, or update git")
	}
	return "", nil, fmt.Errorf("git merge-tree: %v — %s", err, strings.TrimSpace(stderr.String()))
}

// taskDiffLocked is everything the task changed since it left its base:
// its commits and what isn't committed yet.
func taskDiffLocked(top string, t Task) (TaskDiff, error) {
	var d TaskDiff
	from := gitQuiet(top, "merge-base", "refs/heads/"+t.Base, "HEAD")
	if from == "" {
		return d, fmt.Errorf("%s and %s have no commit in common", t.Branch, t.Base)
	}
	d.From = shortHash(from)
	tree, err := committableTreeLocked(top)
	if err != nil {
		return d, err
	}
	out, err := gitRaw(top, "-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "-M",
		"--src-prefix=a/", "--dst-prefix=b/", from, tree)
	if err != nil {
		return d, err
	}
	d.Files = parseGitDiff(out)
	budget := taskDiffMaxLines
	for i := range d.Files {
		f := &d.Files[i]
		d.Added += f.Added
		d.Deleted += f.Deleted
		n := 0
		for _, h := range f.Hunks {
			n += len(h.Lines)
		}
		if n > taskDiffMaxFileLines || n > budget {
			f.TooBig, f.Hunks = true, []DiffHunk{}
			d.Truncated = d.Truncated || n <= taskDiffMaxFileLines
			continue
		}
		budget -= n
	}
	return d, nil
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

// parseGitDiff reads `git diff` output into files and hunks.
func parseGitDiff(out string) []DiffFile {
	files := []DiffFile{}
	var f *DiffFile
	var h *DiffHunk
	var header, fileText strings.Builder
	var oldLine, newLine int
	finish := func() {
		if f == nil {
			return
		}
		if h != nil {
			f.Hunks = append(f.Hunks, *h)
			h = nil
		}
		f.header = header.String()
		f.ID = shortID(fileText.String())
		files = append(files, *f)
		f = nil
	}
	for _, line := range strings.SplitAfter(out, "\n") {
		if line == "" {
			continue
		}
		text := strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(text, "diff --git ") {
			finish()
			f = &DiffFile{Status: "modified", Hunks: []DiffHunk{}}
			header.Reset()
			fileText.Reset()
			header.WriteString(line)
			fileText.WriteString(line)
			continue
		}
		if f == nil {
			continue
		}
		fileText.WriteString(line)
		if h == nil && !strings.HasPrefix(text, "@@") {
			header.WriteString(line)
			switch {
			case strings.HasPrefix(text, "new file mode"):
				f.Status = "added"
			case strings.HasPrefix(text, "deleted file mode"):
				f.Status = "deleted"
			case strings.HasPrefix(text, "rename from "):
				f.Status, f.OldPath = "renamed", diffPath(strings.TrimPrefix(text, "rename from "))
			case strings.HasPrefix(text, "rename to "):
				f.Path = diffPath(strings.TrimPrefix(text, "rename to "))
			case strings.HasPrefix(text, "--- "):
				if p := strings.TrimPrefix(text, "--- "); p != "/dev/null" && f.Path == "" {
					f.Path = strings.TrimPrefix(diffPath(p), "a/")
				}
			case strings.HasPrefix(text, "+++ "):
				if p := strings.TrimPrefix(text, "+++ "); p != "/dev/null" {
					f.Path = strings.TrimPrefix(diffPath(p), "b/")
				}
			case strings.HasPrefix(text, "Binary files "):
				f.Binary = true
				if f.Path == "" {
					f.Path = binaryDiffPath(text)
				}
			}
			continue
		}
		if strings.HasPrefix(text, "@@") {
			if h != nil {
				f.Hunks = append(f.Hunks, *h)
			}
			h = &DiffHunk{Header: text, Lines: []DiffLine{}}
			h.OldStart, h.NewStart = hunkStarts(text)
			oldLine, newLine = h.OldStart, h.NewStart
			h.raw = line
			h.ID = shortID(line)
			continue
		}
		if h == nil {
			continue
		}
		h.raw += line
		h.ID = shortID(h.raw)
		switch {
		case strings.HasPrefix(text, "+"):
			h.Lines = append(h.Lines, DiffLine{Kind: "+", Text: text[1:], New: newLine})
			newLine++
			f.Added++
		case strings.HasPrefix(text, "-"):
			h.Lines = append(h.Lines, DiffLine{Kind: "-", Text: text[1:], Old: oldLine})
			oldLine++
			f.Deleted++
		case strings.HasPrefix(text, "\\"):
			// "\ No newline at end of file" belongs to the patch, not the view.
		default:
			h.Lines = append(h.Lines, DiffLine{Kind: " ", Text: strings.TrimPrefix(text, " "), Old: oldLine, New: newLine})
			oldLine++
			newLine++
		}
	}
	finish()
	for i := range files {
		// "diff --git a/x b/x" with no ---/+++ (a mode change, an empty file).
		if files[i].Path == "" {
			files[i].Path = gitHeaderPath(files[i].header)
		}
	}
	return files
}

// diffPath reads a path as git writes it in a diff, quoted when it has
// unusual characters.
func diffPath(p string) string {
	p = strings.TrimSuffix(p, "\t")
	if strings.HasPrefix(p, `"`) {
		if s, err := strconv.Unquote(p); err == nil {
			return s
		}
	}
	return p
}

func binaryDiffPath(line string) string {
	// "Binary files a/x and b/x differ" or "/dev/null and b/x".
	line = strings.TrimSuffix(strings.TrimPrefix(line, "Binary files "), " differ")
	if i := strings.LastIndex(line, " and "); i >= 0 {
		p := line[i+5:]
		if p == "/dev/null" {
			p = line[:i]
		}
		return strings.TrimPrefix(strings.TrimPrefix(diffPath(p), "b/"), "a/")
	}
	return ""
}

func gitHeaderPath(header string) string {
	first := strings.TrimSuffix(strings.SplitN(header, "\n", 2)[0], "\n")
	rest := strings.TrimPrefix(first, "diff --git ")
	if i := strings.Index(rest, " b/"); i >= 0 {
		return rest[i+3:]
	}
	return rest
}

// hunkStarts reads "@@ -12,3 +12,4 @@" as 12 and 12.
func hunkStarts(header string) (int, int) {
	fields := strings.Fields(header)
	start := func(s string) int {
		s = strings.TrimLeft(s, "-+")
		if i := strings.IndexByte(s, ','); i >= 0 {
			s = s[:i]
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	if len(fields) < 3 {
		return 0, 0
	}
	return start(fields[1]), start(fields[2])
}

func shortID(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

// UndoTaskChange puts a file, or one hunk of it (hunk is its ID), back as it
// was when the task started. fileID is the file's ID as the review showed
// it: when the file has changed since, nothing is undone. What's on disk is
// saved under refs/spinui/safety/ first.
func (g *GitService) UndoTaskChange(projectPath, path, fileID, hunk string) (string, error) {
	if err := needGit(); err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	t, top, err := taskLocked(projectPath)
	if err != nil {
		return "", err
	}
	d, err := taskDiffLocked(top, t)
	if err != nil {
		return "", err
	}
	var file *DiffFile
	for i := range d.Files {
		if d.Files[i].Path == path {
			file = &d.Files[i]
		}
	}
	if file == nil {
		return "", fmt.Errorf("%s has no change to undo", path)
	}
	if fileID != "" && file.ID != fileID {
		return "", fmt.Errorf("%s changed since the review showed it: look again before undoing", path)
	}
	var patch string
	if hunk != "" && file.Status == "renamed" {
		// Its patch renames the file too: taking one hunk back would undo that.
		return "", fmt.Errorf("%s was renamed: undo the whole file instead", path)
	}
	if hunk != "" {
		for _, h := range file.Hunks {
			if h.ID == hunk {
				patch = file.header + h.raw
			}
		}
		if patch == "" {
			return "", fmt.Errorf("that part of %s changed since the review showed it: look again before undoing", path)
		}
	}
	saved, err := g.saveStateLocked(top, "before undoing "+path+" in a review")
	if err != nil {
		return "", fmt.Errorf("couldn't save the files first, so nothing was undone: %w", err)
	}
	if patch != "" {
		return saved, applyReverse(top, patch)
	}
	from := gitQuiet(top, "merge-base", "refs/heads/"+t.Base, "HEAD")
	for _, p := range []string{file.OldPath, file.Path} {
		if p == "" {
			continue
		}
		if gitQuiet(top, "cat-file", "-t", from+":"+p) != "" {
			if _, err := gitExec(top, []string{"GIT_LITERAL_PATHSPECS=1"}, "restore", "--source="+from, "--worktree", "--", p); err != nil {
				return saved, err
			}
		} else if err := os.Remove(filepath.Join(top, filepath.FromSlash(p))); err != nil && !os.IsNotExist(err) {
			return saved, err
		}
	}
	return saved, nil
}

// applyReverse takes one hunk back out of the working tree.
func applyReverse(top, patch string) error {
	f, err := os.CreateTemp("", "spinui-undo-*.patch")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(patch); err != nil {
		f.Close()
		return err
	}
	f.Close()
	if _, err := gitExec(top, nil, "apply", "-R", "--whitespace=nowarn", f.Name()); err != nil {
		return fmt.Errorf("couldn't undo that part: %w", err)
	}
	return nil
}

// CommitTask commits everything Stage all would take in the task's folder.
func (g *GitService) CommitTask(projectPath, message string) (string, error) {
	if err := g.Stage(projectPath, nil); err != nil {
		return "", err
	}
	return g.CommitStagedWith(projectPath, message)
}

// LandTask squashes the task at projectPath into one commit on its base.
// The base's folder, when one has it checked out, must be clean, and it
// moves on with the branch; the task's folder and branch are left as they
// are.
func (g *GitService) LandTask(projectPath, message string) (LandResult, error) {
	if err := needGit(); err != nil {
		return LandResult{}, err
	}
	message = strings.TrimSpace(message)
	g.mu.Lock()
	defer g.mu.Unlock()
	t, top, err := taskLocked(projectPath)
	if err != nil {
		return LandResult{}, err
	}
	if !t.Squash.OK {
		return LandResult{}, errors.New(t.Squash.Why)
	}
	if message == "" {
		message = t.Message
	}
	baseRef := "refs/heads/" + t.Base
	before := gitQuiet(top, "rev-parse", baseRef)
	tree, conflicts, err := mergeTreeLocked(top, baseRef, "HEAD")
	if err != nil {
		return LandResult{}, err
	}
	if len(conflicts) > 0 {
		return LandResult{}, fmt.Errorf("%s changed %s too: open a pull request instead", t.Base, listSome(conflicts, 3))
	}
	commit, err := gitExec(top, nil, "commit-tree", tree, "-p", before, "-m", message)
	if err != nil {
		return LandResult{}, fmt.Errorf("couldn't make the commit: %w", err)
	}
	res := LandResult{Commit: shortHash(commit), Base: t.Base, Folder: t.BaseFolder}
	if t.BaseFolder != "" {
		// The folder was clean a moment ago; a fast-forward brings in the
		// task's files and moves the branch with them.
		if _, err := gitExec(t.BaseFolder, nil, "merge", "--ff-only", "-q", commit); err != nil {
			return LandResult{}, fmt.Errorf("couldn't move %s in %s: %w", t.Base, t.BaseFolder, err)
		}
		return res, nil
	}
	if _, err := gitExec(top, nil, "update-ref", "-m", "spinui: land "+t.Branch, baseRef, commit, before); err != nil {
		return LandResult{}, fmt.Errorf("couldn't move %s: %w", t.Base, err)
	}
	return res, nil
}

// DeleteLandedBranch deletes a task's branch once its base has everything
// it has; otherwise it refuses.
func (g *GitService) DeleteLandedBranch(projectPath, branch, base string) error {
	if err := needGit(); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if branch == "" || base == "" || branch == base {
		return fmt.Errorf("say which branch to delete")
	}
	if at := branchWorktreeLocked(projectPath, branch); at != "" {
		return fmt.Errorf("%s is still checked out in %s", branch, at)
	}
	tree, conflicts, err := mergeTreeLocked(projectPath, "refs/heads/"+base, "refs/heads/"+branch)
	if err != nil {
		return err
	}
	if len(conflicts) > 0 || tree != gitQuiet(projectPath, "rev-parse", "refs/heads/"+base+"^{tree}") {
		return fmt.Errorf("%s has work %s doesn't, so it was kept", branch, base)
	}
	_, err = gitExec(projectPath, nil, "branch", "-D", "-q", branch)
	return err
}

// TaskBase is the base SpinUI recorded for a task's branch, or "".
func (g *GitService) TaskBase(projectPath, branch string) string {
	return gitQuiet(projectPath, "config", "branch."+branch+"."+taskBaseKey)
}
