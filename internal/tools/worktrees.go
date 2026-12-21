package tools

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/paths"
)

// Task worktrees: a task gets a folder of its own, checked out on a branch of
// its own, so it can be worked on without touching the main checkout. They
// are git worktrees: one repository, several folders, each on its own branch.
//
// SpinUI makes them in its data folder (WorktreesRoot), never among the
// user's own folders, and removes only those it made: a worktree made
// elsewhere is listed and can be opened, but removing it is left to the user.
// A removal saves uncommitted work under refs/spinui/safety/ first, and keeps
// the branch.

// Worktree is one folder of a repository.
type Worktree struct {
	Path string `json:"path"`
	// Branch is the branch checked out there; empty when Detached.
	Branch   string `json:"branch,omitempty"`
	Head     string `json:"head,omitempty"`
	Detached bool   `json:"detached,omitempty"`
	// Main is the repository's own folder, the one that holds .git.
	Main bool `json:"main,omitempty"`
	// SpinUI marks one SpinUI made, under WorktreesRoot: the only kind it removes.
	SpinUI bool `json:"spinui,omitempty"`
	// Missing is a worktree whose folder is gone; git forgets it on a prune.
	Missing bool `json:"missing,omitempty"`
	Locked  bool `json:"locked,omitempty"`
}

// WorktreeChangesError refuses to remove a worktree with files not committed,
// unless the removal is forced (which saves them first).
type WorktreeChangesError struct{ Files int }

func (e *WorktreeChangesError) Error() string {
	files := "files"
	if e.Files == 1 {
		files = "file"
	}
	return fmt.Sprintf("the worktree has %d changed %s not committed", e.Files, files)
}

// BranchInWorktreeError refuses to switch to a branch another folder has
// checked out: git allows a branch in one worktree at a time.
type BranchInWorktreeError struct {
	Branch string
	Path   string
}

func (e *BranchInWorktreeError) Error() string {
	return fmt.Sprintf("%s is checked out in another folder (%s): open that worktree to work on it", e.Branch, e.Path)
}

// WorktreesRoot is the folder SpinUI makes task worktrees in.
func WorktreesRoot() (string, error) {
	root, err := paths.DataRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "worktrees"), nil
}

// Worktrees lists the folders of the repository projectPath is in, the main
// one first.
func (g *GitService) Worktrees(projectPath string) ([]Worktree, error) {
	if err := needGit(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return listWorktreesLocked(projectPath)
}

func listWorktreesLocked(projectPath string) ([]Worktree, error) {
	raw, err := gitRaw(projectPath, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	root, _ := WorktreesRoot()
	var list []Worktree
	var cur *Worktree
	for _, field := range strings.Split(raw, "\x00") {
		if field == "" {
			cur = nil
			continue
		}
		key, value, _ := strings.Cut(field, " ")
		if key == "worktree" {
			list = append(list, Worktree{Path: filepath.FromSlash(value)})
			cur = &list[len(list)-1]
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.Head = value
		case "branch":
			cur.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "detached":
			cur.Detached = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Missing = true
		}
	}
	for i := range list {
		w := &list[i]
		w.Main = i == 0
		if len(w.Head) > 7 {
			w.Head = w.Head[:7]
		}
		if _, err := os.Stat(w.Path); err != nil {
			w.Missing = true
		}
		w.SpinUI = !w.Main && root != "" && within(realFolder(w.Path), realFolder(root))
	}
	return list, nil
}

// findWorktreeLocked finds the worktree at path among projectPath's.
func findWorktreeLocked(projectPath, path string) (Worktree, error) {
	list, err := listWorktreesLocked(projectPath)
	if err != nil {
		return Worktree{}, err
	}
	for _, w := range list {
		if sameFolder(w.Path, path) {
			return w, nil
		}
	}
	return Worktree{}, fmt.Errorf("%s isn't a worktree of this repository", path)
}

// FindWorktree finds the worktree at path among projectPath's.
func (g *GitService) FindWorktree(projectPath, path string) (Worktree, error) {
	if err := needGit(); err != nil {
		return Worktree{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return findWorktreeLocked(projectPath, path)
}

// SameFolder reports whether a and b are the same folder, following links.
func SameFolder(a, b string) bool { return sameFolder(a, b) }

// FolderInside is where path is in dir, slash-separated ("worktrees/x"),
// following links, when it's inside dir and not dir itself.
func FolderInside(path, dir string) (string, bool) {
	p, d := realFolder(path), realFolder(dir)
	if samePath(p, d) || !within(p, d) {
		return "", false
	}
	rel, err := filepath.Rel(d, p)
	if err != nil {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// RepoOf is the repository a project's folder is a checkout of, as where its
// .git is: a main checkout and its task worktrees share it. It's "" for a
// folder that isn't the top of a checkout (not in a repository, or a folder
// inside one), so projects that merely sit inside some repository, such as
// a home folder kept in git, aren't counted as one.
func RepoOf(projectPath string) string {
	if projectPath == "" || needGit() != nil {
		return ""
	}
	out := gitQuiet(projectPath, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	lines := strings.Split(out, "\n")
	if len(lines) != 2 {
		return ""
	}
	top, common := strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
	if top == "" || common == "" || !sameFolder(filepath.FromSlash(top), projectPath) {
		return ""
	}
	return realFolder(filepath.FromSlash(common))
}

// sameFolder compares two folders by where they really are (macOS's /var is
// /private/var, say).
func sameFolder(a, b string) bool {
	return samePath(realFolder(a), realFolder(b))
}

// realFolder is where p really is, following links. For a folder that's gone
// (a worktree deleted by hand) it's the nearest one still there, followed,
// plus the rest as written.
func realFolder(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// within reports whether path is dir or inside it, both already real.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// TaskSlug turns a task's name into a branch and folder name: "Fix the login
// page!" is fix-the-login-page.
func TaskSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r == '/' && b.Len() > 0 && !dash:
			// task/login stays a branch folder, as git allows.
			b.WriteRune('/')
			dash = true
		default:
			if b.Len() > 0 && !dash {
				b.WriteRune('-')
				dash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-/")
	for len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-/")
	}
	return slug
}

// AddWorktree makes a task's worktree: a new branch named after the task,
// from base (the current branch when empty), checked out in a folder of its
// own under WorktreesRoot. The main checkout isn't touched.
func (g *GitService) AddWorktree(projectPath, name, base string) (Worktree, error) {
	if err := needGit(); err != nil {
		return Worktree{}, err
	}
	slug := TaskSlug(name)
	if slug == "" {
		return Worktree{}, fmt.Errorf("name the task: its branch and folder are named after it")
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if gitQuiet(projectPath, "rev-parse", "--is-inside-work-tree") != "true" {
		return Worktree{}, fmt.Errorf("this folder isn't in git: start a repository first")
	}
	if !isRepoRoot(projectPath) {
		return Worktree{}, fmt.Errorf("this folder is part of the repository at %s: open that folder to start a task in a worktree",
			filepath.FromSlash(gitQuiet(projectPath, "rev-parse", "--show-toplevel")))
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") == "" {
		return Worktree{}, fmt.Errorf("make a first commit before starting a task: a worktree starts from one")
	}
	base = strings.TrimSpace(base)
	if base == "" {
		base, _ = currentBranch(projectPath)
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+base) == "" &&
		gitQuiet(projectPath, "rev-parse", "--verify", "-q", base+"^{commit}") == "" {
		return Worktree{}, fmt.Errorf("there's no branch called %q to start from", base)
	}

	branch := slug
	for i := 2; gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+branch) != ""; i++ {
		branch = fmt.Sprintf("%s-%d", slug, i)
	}
	if out, err := gitExec(projectPath, nil, "check-ref-format", "--branch", branch); err != nil || out != branch {
		return Worktree{}, fmt.Errorf("%q isn't a name git allows for a branch", branch)
	}

	parent, err := repoWorktreesFolder(projectPath)
	if err != nil {
		return Worktree{}, err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Worktree{}, err
	}
	leaf := strings.ReplaceAll(branch, "/", "-")
	dir := filepath.Join(parent, leaf)
	for i := 2; ; i++ {
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			break
		}
		dir = filepath.Join(parent, fmt.Sprintf("%s-%d", leaf, i))
	}

	if _, err := gitExec(projectPath, nil, "worktree", "add", "-q", "-b", branch, dir, base); err != nil {
		return Worktree{}, fmt.Errorf("git couldn't make the worktree: %w", err)
	}
	// The review compares the task with the branch it started from, and
	// suggests its name for the commits (landing.go). git drops a branch's
	// settings with the branch.
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+base) != "" {
		_, _ = gitExec(projectPath, nil, "config", "branch."+branch+"."+taskBaseKey, base)
	}
	_, _ = gitExec(projectPath, nil, "config", "branch."+branch+"."+taskNameKey, strings.TrimSpace(name))
	_, _ = gitExec(projectPath, nil, "config", "branch."+branch+"."+taskStartKey, gitQuiet(projectPath, "rev-parse", "refs/heads/"+branch))
	return findWorktreeLocked(projectPath, dir)
}

// repoWorktreesFolder is where a repository's task worktrees go: a folder
// named after it, plus a hash of where its .git is, so two repositories with
// the same name don't share one.
func repoWorktreesFolder(projectPath string) (string, error) {
	root, err := WorktreesRoot()
	if err != nil {
		return "", err
	}
	common := gitQuiet(projectPath, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if common == "" {
		return "", fmt.Errorf("couldn't find the repository's .git folder")
	}
	sum := sha1.Sum([]byte(filepath.Clean(filepath.FromSlash(common))))
	main := filepath.Dir(filepath.Clean(filepath.FromSlash(common)))
	name := sanitizeProjectFolderName(filepath.Base(main))
	return filepath.Join(root, name+"-"+hex.EncodeToString(sum[:])[:8]), nil
}

// RemoveWorktree removes a task worktree SpinUI made, keeping its branch. One
// with files not committed is refused with a *WorktreeChangesError unless
// force is set; then they're saved under refs/spinui/safety/ first, and the
// snapshot's hash returned.
func (g *GitService) RemoveWorktree(projectPath, path string, force bool) (string, error) {
	if err := needGit(); err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	w, err := findWorktreeLocked(projectPath, path)
	if err != nil {
		return "", err
	}
	// git runs from the main checkout: Windows won't delete the folder a
	// process is working in, and projectPath may be this very worktree.
	main := projectPath
	if list, err := listWorktreesLocked(projectPath); err == nil && len(list) > 0 && !list[0].Missing {
		main = list[0].Path
	}
	switch {
	case w.Main:
		return "", fmt.Errorf("that's the repository's own folder, not a worktree")
	case !w.SpinUI:
		return "", fmt.Errorf("SpinUI only removes the worktrees it made: remove this one with git worktree remove")
	case w.Locked:
		return "", fmt.Errorf("the worktree is locked: unlock it with git worktree unlock first")
	}
	if w.Missing {
		_, err := gitExec(main, nil, "worktree", "prune")
		return "", err
	}

	raw, err := gitRaw(w.Path, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		return "", err
	}
	saved := ""
	if n := countStatusRecords(raw); n > 0 {
		if !force {
			return "", &WorktreeChangesError{Files: n}
		}
		if saved, err = g.saveStateLocked(w.Path, "before removing the worktree for "+firstNonBlank(w.Branch, w.Head)); err != nil {
			return "", fmt.Errorf("could not save the changes before removing the worktree: %w", err)
		}
	}
	args := []string{"worktree", "remove"}
	if saved != "" || force {
		args = append(args, "--force")
	}
	if _, err := gitExec(main, nil, append(args, w.Path)...); err != nil {
		return saved, fmt.Errorf("git couldn't remove the worktree: %w", err)
	}
	// The repository's folder of worktrees goes with its last one.
	_ = os.Remove(filepath.Dir(w.Path))
	return saved, nil
}

// branchWorktreeLocked is the folder another worktree has branch checked out
// in, or "" when none does (or projectPath's own does).
func branchWorktreeLocked(projectPath, branch string) string {
	at := gitQuiet(projectPath, "for-each-ref", "--format=%(worktreepath)", "refs/heads/"+branch)
	if at == "" {
		return ""
	}
	top := gitQuiet(projectPath, "rev-parse", "--show-toplevel")
	if top != "" && sameFolder(filepath.FromSlash(at), filepath.FromSlash(top)) {
		return ""
	}
	return filepath.FromSlash(at)
}

// IsBranchInWorktree reports whether err refuses a switch because another
// worktree has the branch, and which folder.
func IsBranchInWorktree(err error) (string, bool) {
	var in *BranchInWorktreeError
	if errors.As(err, &in) {
		return in.Path, true
	}
	return "", false
}

// ProjectForFolder is the project folder is open as in the workspace: a
// mounted folder, or a project folder in the session's own. Folders are
// compared by where they really are, as git reports them.
func (w *Workspace) ProjectForFolder(folder string) (string, bool) {
	real := realFolder(folder)
	w.mountsMu.RLock()
	for name, root := range w.mounts {
		if samePath(realFolder(root), real) {
			w.mountsMu.RUnlock()
			return name, true
		}
	}
	w.mountsMu.RUnlock()
	if samePath(filepath.Dir(real), realFolder(w.rootAbs)) {
		name := filepath.Base(real)
		if sanitizeProjectFolderName(name) == name {
			return name, true
		}
	}
	return "", false
}
