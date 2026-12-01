package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Whose repository a project is decides what an agent turn does with git.
//
// A repository SpinUI created (a project it made, or a folder that had no git
// until SpinUI initialized one) is SpinUI's: each task is committed there once,
// when it ends, and "undo this turn" moves back past that commit.
//
// A repository the user brought (one they opened or cloned, a worktree or
// submodule of theirs, or a folder inside one of their repositories) is
// theirs: SpinUI never commits to it. Its changes stay in `git status` for the
// user to review and commit. Each turn records where it began and where it
// ended as hidden snapshots, and undo puts the files back from those, without
// moving the branch, touching the index, or cleaning the folder.

const (
	// ownerKey is set in the repository's own config when SpinUI creates it.
	ownerKey = "spinui.created"
	// turnEndRefPrefix holds the state each turn left a project in, so undo
	// can tell the turn's files from changes made after it.
	turnEndRefPrefix = "refs/spinui/turn-end/"
	// anchorSubject is the empty root commit SpinUI gives a repository it
	// initializes (anchorRepoRoot).
	anchorSubject = "SpinUI: initial state"
)

// markOwned records that SpinUI created the repository at projectPath.
func markOwned(projectPath string) {
	gitQuiet(projectPath, "config", "--local", ownerKey, "true")
}

// OwnsRepo reports whether SpinUI created the project's repository, as opposed
// to one the user brought. SpinUI commits on its own only in its own
// repositories, so when in doubt the answer is no.
func (g *GitService) OwnsRepo(projectPath string) bool {
	// Only a folder that is the root of a repository of its own can be
	// SpinUI's. A .git file is a worktree or submodule of some other
	// repository, and a folder with no .git is either not in git at all or
	// part of the user's repository further up.
	if info, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil || !info.IsDir() {
		return false
	}
	switch gitQuiet(projectPath, "config", "--local", "--get", ownerKey) {
	case "true":
		return true
	case "false":
		return false
	}
	// Repositories SpinUI made before it recorded that start with its own
	// commit: the empty anchor, or (older still) its first auto-commit. One
	// with a remote has been published or cloned, and whoever has it now, it
	// is theirs: a clone of a SpinUI project carries the anchor but not the
	// marker.
	if gitQuiet(projectPath, "remote") != "" {
		return false
	}
	roots := strings.Fields(gitQuiet(projectPath, "rev-list", "--max-parents=0", "HEAD"))
	if len(roots) != 1 {
		return false
	}
	subject := gitQuiet(projectPath, "log", "-1", "--format=%s", roots[0])
	return subject == anchorSubject || strings.HasPrefix(subject, "#HS:")
}

// mayInit reports whether SpinUI may run git init in projectPath: it has no
// .git of its own (a directory, or the file a worktree or submodule has) and
// is not inside the working tree of another repository. A nested git init in
// a folder of the user's repository would hide that folder from their
// repository and commit to a repository they never asked for.
//
// The one exception is a project in SpinUI's own workspace when that whole
// workspace happens to sit inside a repository (a dotfiles repository over
// ~/.config, say): those folders are SpinUI's projects, not that
// repository's work.
func (g *GitService) mayInit(projectPath string) bool {
	if _, err := os.Lstat(filepath.Join(projectPath, ".git")); err == nil {
		return false
	}
	top := enclosingRepo(projectPath)
	if top == "" {
		return true
	}
	return g.rootDir != "" && isWithin(projectPath, g.rootDir) && isWithin(g.rootDir, top)
}

// enclosingRepo returns the root of the repository whose working tree
// projectPath is inside, or "" when it is in none.
func enclosingRepo(projectPath string) string {
	top := gitQuiet(projectPath, "rev-parse", "--show-toplevel")
	if top == "" {
		return ""
	}
	return filepath.Clean(filepath.FromSlash(top))
}

// isRepoRoot reports whether projectPath is the top of a working tree: it has
// a .git of its own, so whole-tree operations (reset --hard, clean) stay
// inside it.
func isRepoRoot(projectPath string) bool {
	_, err := os.Lstat(filepath.Join(projectPath, ".git"))
	return err == nil
}

// isWithin reports whether path is dir or somewhere inside it, comparing the
// real paths (git reports /private/var for macOS's /var, say).
func isWithin(path, dir string) bool {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(d, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// neverStaged are files SpinUI leaves out of every commit and snapshot it
// makes, whatever the project's .gitignore says: installed dependencies,
// Python caches and virtual environments. A project of the user's often has no
// .gitignore entry for a folder the agent has just created (an `npm install`
// in a new subfolder), and `git add -A` would sweep thousands of package files
// into the commit.
//
// They are given to SpinUI's own `git add` alone, as an extra excludes file
// for that one command (see stagingExcludes): the user's own git and their
// files are untouched, a file the repository already tracks is still staged
// when it changes, and the project's .gitignore still has the last word.
var neverStaged = []string{
	".spinui",
	"node_modules/",
	".venv/",
	"venv/",
	"__pycache__/",
	"*.pyc",
	".DS_Store",
}

// neverCommitted are secrets, left out of every commit SpinUI makes (and so of
// anything it pushes) the same way. A turn's hidden snapshot does keep them:
// it is a local ref that is never pushed, and it lets undo bring back a .env
// the agent changed.
var neverCommitted = []string{
	".env",
	".env.*",
	"!.env.example",
	"!.env.sample",
	"*.pem",
}

// stagingExcludes writes the excludes file for one SpinUI `git add` in dir:
// the user's own global excludes (core.excludesFile replaces them for the
// command, so they are carried over) followed by patterns. It returns the
// file's path, or "" if it could not be written, and a cleanup func.
func stagingExcludes(dir string, patterns []string) (string, func()) {
	var b strings.Builder
	global := gitQuiet(dir, "config", "--path", "--get", "core.excludesFile")
	if global == "" {
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			global = filepath.Join(xdg, "git", "ignore")
		} else if home, err := os.UserHomeDir(); err == nil {
			global = filepath.Join(home, ".config", "git", "ignore")
		}
	}
	if global != "" {
		if data, err := os.ReadFile(global); err == nil {
			b.Write(data)
			b.WriteString("\n")
		}
	}
	b.WriteString("# SpinUI: never staged by SpinUI\n")
	b.WriteString(strings.Join(patterns, "\n"))
	b.WriteString("\n")

	f, err := os.CreateTemp("", "spinui-excludes-*")
	if err != nil {
		return "", func() {}
	}
	name := f.Name()
	_, werr := f.WriteString(b.String())
	if cerr := f.Close(); werr != nil || cerr != nil {
		os.Remove(name)
		return "", func() {}
	}
	return name, func() { os.Remove(name) }
}

// ignoreSpinUIFolder adds .spinui/ to the project's own .gitignore once SpinUI
// has created that folder there, so it never shows up in the user's
// `git status` or gets committed by them. Nothing is written while the folder
// doesn't exist, or when the .gitignore already names it.
func ignoreSpinUIFolder(projectPath string) {
	if info, err := os.Stat(filepath.Join(projectPath, ".spinui")); err != nil || !info.IsDir() {
		return
	}
	path := filepath.Join(projectPath, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return
	}
	content := string(data)
	for _, pattern := range []string{".spinui", ".spinui/", "/.spinui", "/.spinui/"} {
		if gitignoreHasPattern(content, pattern) {
			return
		}
	}
	if content != "" {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "\n"
	}
	content += "# SpinUI's notes for this project (plan, memory)\n.spinui/\n"
	_ = os.WriteFile(path, []byte(content), 0o644)
}

// TurnStart is the state undo goes back to for the turn BeginTurn opened: its
// snapshot of the user's pending work, or HEAD when there was none. "" when
// the project has no commit and no snapshot.
func (g *GitService) TurnStart(projectPath string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if snap := g.turnBase[filepath.Clean(projectPath)]; snap != "" {
		return snap
	}
	return gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD")
}

// FinishTurn ends an agent turn in a project. In a repository the user brought
// it first adds .spinui/ to the project's .gitignore if the turn created that
// folder. Then it records the state the turn left: a hidden snapshot of the
// working tree, or HEAD when nothing is uncommitted.
func (g *GitService) FinishTurn(projectPath string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil
	}
	if !g.OwnsRepo(projectPath) {
		ignoreSpinUIFolder(projectPath)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	snap, err := g.snapshotLocked(projectPath, turnEndRefPrefix, "after agent turn")
	if err != nil || snap != "" {
		return snap, err
	}
	return gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD"), nil
}

// TurnSpan is one agent turn in a project: the state it began from (TurnStart)
// and the state it left (FinishTurn), End "" when the turn stopped before
// recording one.
type TurnSpan struct {
	Start, End string
}

// UndoProblem is a path an undo left as it was, and why. Path is "" for a
// whole turn that could not be read back.
type UndoProblem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// UndoTurns undoes agent turns in a repository the user brought, without
// moving their branch, rewriting history or cleaning the folder. Every file
// the turns changed goes back to how it was when the first turn that changed
// it began: edits reverted, deleted files back, files the turns created
// removed. Nothing else is touched, so whatever the user did outside those
// files, between the turns or since, keeps its state. What is on disk is
// saved first under refs/spinui/safety/, so an undo can itself be undone.
//
// When in doubt a file is left where it is, and reported:
//   - a turn whose start checkpoint has gone is skipped;
//   - a turn whose end was never recorded only puts files back and deletes
//     nothing, since it can't tell its own new files from the user's;
//   - a file the project ignored when the turn began is never deleted: the
//     turn's snapshot couldn't see it, so it may have been there all along
//     (a .env exposed when the turn rewrote the .gitignore);
//   - a folder standing where a file goes back, a git repository of its own,
//     or a file standing where a folder is needed, stays.
//
// Each path is handled on its own, so one that fails doesn't stop the rest.
// The error is for an undo that did nothing at all: no turn to read back, or
// no way to save the current state first.
func (g *GitService) UndoTurns(projectPath string, spans []TurnSpan) ([]UndoProblem, error) {
	if len(spans) == 0 {
		return nil, fmt.Errorf("no turn to undo")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil, fmt.Errorf("git is not installed")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	var problems []UndoProblem
	type turn struct {
		start, end  string
		restoreOnly bool
	}
	var turns []turn
	for _, s := range spans {
		start := verifyCommit(projectPath, s.Start)
		if start == "" {
			problems = append(problems, UndoProblem{Reason: "a turn's starting checkpoint no longer exists, so its changes were left as they are"})
			continue
		}
		end := verifyCommit(projectPath, s.End)
		turns = append(turns, turn{start: start, end: end, restoreOnly: end == ""})
	}
	if len(turns) == 0 {
		return problems, fmt.Errorf("unknown commit: the turns' checkpoints no longer exist")
	}

	now, err := g.saveStateLocked(projectPath, "before undo")
	if err != nil {
		return problems, fmt.Errorf("could not save the current state before undoing: %w", err)
	}
	if now == "" {
		return problems, nil // an empty repository: nothing on disk to put back
	}
	delete(g.turnBase, filepath.Clean(projectPath))

	// Each changed path belongs to the first turn that changed it. --relative
	// keeps a project that is a folder inside the repository to that folder.
	owner := map[string]int{}
	for i, t := range turns {
		to := t.end
		if to == "" {
			to = now
		}
		out, err := gitExec(projectPath, nil, "diff", "--no-renames", "--relative", "--name-only", "-z", t.start, to)
		if err != nil {
			problems = append(problems, UndoProblem{Reason: "could not read what a turn changed: " + err.Error()})
			continue
		}
		for _, p := range splitNUL(out) {
			if _, seen := owner[p]; !seen {
				owner[p] = i
			}
		}
	}
	if len(owner) == 0 {
		return problems, nil
	}

	startFiles := map[int]map[string]bool{} // nil: the start couldn't be read
	restore := map[int][]string{}
	candidates := map[int][]string{}
	for p, i := range owner {
		files, ok := startFiles[i]
		if !ok {
			if listed, err := gitExec(projectPath, nil, "ls-tree", "-r", "-z", "--name-only", turns[i].start); err == nil {
				files = map[string]bool{}
				for _, f := range splitNUL(listed) {
					files[f] = true
				}
			}
			startFiles[i] = files
		}
		switch {
		case files == nil:
			problems = append(problems, UndoProblem{Path: p, Reason: "left in place: could not read how it was before the turn"})
		case files[p]:
			restore[i] = append(restore[i], p)
		case turns[i].restoreOnly:
			problems = append(problems, UndoProblem{Path: p, Reason: "left in place: the turn's end was not recorded, so SpinUI can't tell whether the turn or you created it"})
		default:
			candidates[i] = append(candidates[i], p)
		}
	}

	var remove []string
	for i, paths := range candidates {
		ignored, err := ignoredAt(projectPath, turns[i].start, paths)
		for _, p := range paths {
			switch {
			case err != nil:
				problems = append(problems, UndoProblem{Path: p, Reason: "left in place: could not check whether the project ignored it before the turn"})
			case ignored[p]:
				problems = append(problems, UndoProblem{Path: p, Reason: "left in place: the project's .gitignore hid it before the turn, so it may be yours"})
			default:
				remove = append(remove, p)
			}
		}
	}

	// Remove first, then restore: a file that became a folder (or the
	// reverse) needs the turn's version out of the way, and on a
	// case-insensitive disk a file renamed only by case is one file under both
	// names, so restoring the old name and then deleting the new one would
	// delete it.
	root := filepath.Clean(projectPath)
	sort.Strings(remove)
	var removed []string
	for _, p := range remove {
		full := filepath.Join(root, filepath.FromSlash(p))
		info, err := os.Lstat(full)
		if err != nil {
			continue // gone already, or a folder above it is no longer one
		}
		if info.IsDir() {
			if os.Remove(full) != nil {
				problems = append(problems, UndoProblem{Path: p, Reason: folderReason(full)})
				continue
			}
		} else if err := os.Remove(full); err != nil {
			problems = append(problems, UndoProblem{Path: p, Reason: "could not delete it: " + err.Error()})
			continue
		}
		removed = append(removed, p)
		removeEmptyParents(root, full)
	}

	order := make([]int, 0, len(restore))
	for i := range restore {
		order = append(order, i)
	}
	sort.Ints(order)
	for _, i := range order {
		paths := restore[i]
		sort.Strings(paths)
		var clear []string
		for _, p := range paths {
			if reason := restoreBlocked(root, p); reason != "" {
				problems = append(problems, UndoProblem{Path: p, Reason: reason})
				continue
			}
			clear = append(clear, p)
		}
		for n := 0; n < len(clear); n += 100 {
			batch := clear[n:min(n+100, len(clear))]
			if restorePaths(projectPath, turns[i].start, batch) == nil {
				continue
			}
			for _, p := range batch { // find the ones that failed
				if err := restorePaths(projectPath, turns[i].start, []string{p}); err != nil {
					problems = append(problems, UndoProblem{Path: p, Reason: "could not put it back: " + err.Error()})
				}
			}
		}
	}

	// A removed file that was staged as new comes out of the index too.
	if len(removed) > 0 && gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") != "" {
		args := []string{"ls-files", "-z", "--cached", "--"}
		for _, p := range removed {
			args = append(args, ":(literal)"+p)
		}
		staged, _ := gitExec(projectPath, nil, args...)
		var unstage []string
		for _, p := range splitNUL(staged) {
			if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD:./"+p) == "" {
				unstage = append(unstage, ":(literal)"+p)
			}
		}
		if len(unstage) > 0 {
			gitExec(projectPath, nil, append([]string{"rm", "-q", "--cached", "--ignore-unmatch", "--"}, unstage...)...)
		}
	}
	sort.SliceStable(problems, func(a, b int) bool { return problems[a].Path < problems[b].Path })
	return problems, nil
}

// verifyCommit resolves ref to a commit, or "" when it is empty or gone.
func verifyCommit(projectPath, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	return gitQuiet(projectPath, "rev-parse", "--verify", "-q", ref+"^{commit}")
}

func splitNUL(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// restorePaths writes paths (relative to projectPath) from source into the
// working tree, leaving the index alone.
func restorePaths(projectPath, source string, paths []string) error {
	args := []string{"restore", "--source=" + source, "--worktree", "--"}
	for _, p := range paths {
		args = append(args, ":(literal)"+p)
	}
	_, err := gitExec(projectPath, nil, args...)
	return err
}

// restoreBlocked says why a file can't go back at rel without destroying
// something: git restore deletes a folder standing where the file goes, files
// and all, and a file standing where one of its folders goes. An empty folder
// in the way is simply removed. "" when the way is clear.
func restoreBlocked(root, rel string) string {
	full := filepath.Join(root, filepath.FromSlash(rel))
	for dir := filepath.Dir(full); dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)); dir = filepath.Dir(dir) {
		if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
			return "not put back: there is a file (or link) at " + filepath.ToSlash(strings.TrimPrefix(dir, root+string(filepath.Separator))) + " where its folder goes"
		}
	}
	if info, err := os.Lstat(full); err == nil && info.IsDir() {
		if os.Remove(full) != nil {
			return "not put back: " + folderReason(full)
		}
	}
	return ""
}

// folderReason describes a non-empty folder that undo leaves where it is.
func folderReason(full string) string {
	if _, err := os.Lstat(filepath.Join(full, ".git")); err == nil {
		return "a git repository of its own is there, so it was left as it is"
	}
	return "a folder with files in it is there now, so it was left as it is"
}

// removeEmptyParents removes the folders above full, up to root, that the
// removal left empty. os.Remove leaves a folder that still has anything in it.
func removeEmptyParents(root, full string) {
	for dir := filepath.Dir(full); dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}

// ignoredAt reports which of paths (relative to projectPath) the ignore rules
// in the start tree would have ignored: its .gitignore files, plus the
// repository's info/exclude and the user's global excludes. It checks them in
// a scratch repository holding just those rules, so the paths needn't exist.
func ignoredAt(projectPath, start string, paths []string) (map[string]bool, error) {
	tmp, err := os.MkdirTemp("", "spinui-ignore-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if _, err := gitExec(tmp, nil, "init", "-q"); err != nil {
		return nil, err
	}

	listed, err := gitExec(projectPath, nil, "ls-tree", "-r", "-z", "--full-tree", start)
	if err != nil {
		return nil, err
	}
	for _, entry := range splitNUL(listed) {
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[1] != "blob" || !strings.HasPrefix(fields[0], "100") {
			continue
		}
		if path != ".gitignore" && !strings.HasSuffix(path, "/.gitignore") {
			continue
		}
		cmd := exec.Command("git", "cat-file", "blob", fields[2])
		cmd.Dir = projectPath
		data, err := cmd.Output()
		if err != nil {
			return nil, err
		}
		dest := filepath.Join(tmp, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return nil, err
		}
	}
	if common := gitQuiet(projectPath, "rev-parse", "--git-common-dir"); common != "" {
		if !filepath.IsAbs(common) {
			common = filepath.Join(projectPath, common)
		}
		if data, err := os.ReadFile(filepath.Join(common, "info", "exclude")); err == nil {
			_ = os.WriteFile(filepath.Join(tmp, ".git", "info", "exclude"), data, 0o644)
		}
	}

	prefix := gitQuiet(projectPath, "rev-parse", "--show-prefix")
	var in strings.Builder
	for _, p := range paths {
		in.WriteString(prefix + p + "\x00")
	}
	cmd := exec.Command("git", "check-ignore", "--no-index", "-z", "--stdin")
	cmd.Dir = tmp
	cmd.Stdin = strings.NewReader(in.String())
	out, err := cmd.Output()
	if err != nil {
		// Exit status 1 means none of them is ignored.
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
			return nil, err
		}
	}
	ignored := map[string]bool{}
	for _, p := range splitNUL(string(out)) {
		ignored[strings.TrimPrefix(p, prefix)] = true
	}
	return ignored, nil
}
