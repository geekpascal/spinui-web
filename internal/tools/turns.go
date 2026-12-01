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
// A repository the user brought (one they opened or cloned) is theirs: SpinUI
// never commits to it. Its changes stay in `git status` for the user to review
// and commit. Each turn records where it began and where it ended as hidden
// snapshots, and undo puts the files back from those, without moving the
// branch, touching the index, or cleaning the folder.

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
// repositories.
func (g *GitService) OwnsRepo(projectPath string) bool {
	if _, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil {
		return false
	}
	switch gitQuiet(projectPath, "config", "--local", "--get", ownerKey) {
	case "true":
		return true
	case "false":
		return false
	}
	// Repositories SpinUI made before it recorded that start with its own
	// commit: the empty anchor, or (older still) its first auto-commit.
	roots := strings.Fields(gitQuiet(projectPath, "rev-list", "--max-parents=0", "HEAD"))
	if len(roots) != 1 {
		return false
	}
	subject := gitQuiet(projectPath, "log", "-1", "--format=%s", roots[0])
	return subject == anchorSubject || strings.HasPrefix(subject, "#HS:")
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

// UndoTurns undoes agent turns in a repository the user brought, without
// moving their branch, rewriting history or cleaning the folder: every file
// the turns changed goes back to how it was when the first of them began
// (edits reverted, deleted files back, files they created removed), and
// nothing else is touched, so a file the user changed or added since keeps its
// state. A turn with no End counts everything changed since it began. What is
// on disk is saved first under refs/spinui/safety/, so an undo can itself be
// undone.
func (g *GitService) UndoTurns(projectPath string, spans []TurnSpan) error {
	if len(spans) == 0 || strings.TrimSpace(spans[0].Start) == "" {
		return fmt.Errorf("no turn to undo")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is not installed")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	start := gitQuiet(projectPath, "rev-parse", "--verify", "-q", spans[0].Start+"^{commit}")
	if start == "" {
		return fmt.Errorf("unknown commit %q", spans[0].Start)
	}
	now, err := g.saveStateLocked(projectPath, "before undo")
	if err != nil {
		return fmt.Errorf("could not save the current state before undoing: %w", err)
	}
	if now == "" {
		return nil // an empty repository: nothing on disk to put back
	}
	delete(g.turnBase, filepath.Clean(projectPath))

	changed := map[string]bool{}
	for _, s := range spans {
		from, to := strings.TrimSpace(s.Start), strings.TrimSpace(s.End)
		if to == "" {
			to = now
		}
		if from == "" {
			continue
		}
		if gitQuiet(projectPath, "rev-parse", "--verify", "-q", from+"^{commit}") == "" ||
			gitQuiet(projectPath, "rev-parse", "--verify", "-q", to+"^{commit}") == "" {
			to = now // a checkpoint that has gone: count everything since the turn began
		}
		out, err := gitExec(projectPath, nil, "diff", "--no-renames", "--name-only", "-z", from, to)
		if err != nil {
			return fmt.Errorf("undo failed: %w", err)
		}
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				changed[p] = true
			}
		}
	}
	if len(changed) == 0 {
		return nil
	}

	listed, err := gitExec(projectPath, nil, "ls-tree", "-r", "-z", "--name-only", start)
	if err != nil {
		return fmt.Errorf("undo failed: %w", err)
	}
	atStart := map[string]bool{}
	for _, p := range strings.Split(listed, "\x00") {
		if p != "" {
			atStart[p] = true
		}
	}

	var restore, remove []string
	for p := range changed {
		if atStart[p] {
			restore = append(restore, p)
		} else {
			remove = append(remove, p)
		}
	}
	sort.Strings(restore)
	sort.Strings(remove)

	for i := 0; i < len(restore); i += 100 {
		end := min(i+100, len(restore))
		args := []string{"restore", "--source=" + start, "--worktree", "--"}
		for _, p := range restore[i:end] {
			args = append(args, ":(literal)"+p)
		}
		if _, err := gitExec(projectPath, nil, args...); err != nil {
			return fmt.Errorf("undo failed: %w", err)
		}
	}

	root := filepath.Clean(projectPath)
	for _, p := range remove {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("undo failed: %w", err)
		}
		// A folder the turn created goes once it is empty. os.Remove leaves
		// a folder that still has anything in it.
		for dir := filepath.Dir(full); dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)); dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}
	// A removed file that was staged as new comes out of the index too.
	if len(remove) > 0 && gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") != "" {
		args := []string{"ls-files", "-z", "--cached", "--"}
		for _, p := range remove {
			args = append(args, ":(literal)"+p)
		}
		staged, _ := gitExec(projectPath, nil, args...)
		var unstage []string
		for _, p := range strings.Split(staged, "\x00") {
			if p != "" && gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD:"+p) == "" {
				unstage = append(unstage, ":(literal)"+p)
			}
		}
		if len(unstage) > 0 {
			gitExec(projectPath, nil, append([]string{"rm", "-q", "--cached", "--ignore-unmatch", "--"}, unstage...)...)
		}
	}
	return nil
}
