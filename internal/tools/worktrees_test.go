package tools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withDataDir points SpinUI's data folder, and so WorktreesRoot, at a
// temporary folder.
func withDataDir(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	if real, err := filepath.EvalSymlinks(data); err == nil {
		data = real
	}
	t.Setenv("SPINUI_DATA_DIR", data)
	return data
}

func TestTaskSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Fix the login page!":     "fix-the-login-page",
		"  Teal   heading  ":      "teal-heading",
		"task/Login":              "task/login",
		"Café menu":               "caf-menu",
		"!!!":                     "",
		strings.Repeat("ab ", 40): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab",
	} {
		if got := TaskSlug(in); got != want {
			t.Errorf("TaskSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWorktreeForATask(t *testing.T) {
	data := withDataDir(t)
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	writeFile(t, dir, "a.txt", "the main checkout's own change\n")

	w, err := g.AddWorktree(dir, "Fix the login", "")
	if err != nil {
		t.Fatal(err)
	}
	if w.Branch != "fix-the-login" || !w.SpinUI || w.Main {
		t.Fatalf("got %+v, want branch fix-the-login made by SpinUI", w)
	}
	if !isWithin(w.Path, filepath.Join(data, "worktrees")) || filepath.Base(w.Path) != "fix-the-login" {
		t.Fatalf("the worktree is at %s, want a fix-the-login folder under %s", w.Path, filepath.Join(data, "worktrees"))
	}
	if got := readFile(t, w.Path, "a.txt"); got != "a.txt v1\n" {
		t.Errorf("the worktree's a.txt is %q: it should start from the commit, not the main checkout's changes", got)
	}
	if got := readFile(t, dir, "a.txt"); got != "the main checkout's own change\n" {
		t.Errorf("the main checkout's a.txt became %q", got)
	}
	if b, _ := currentBranch(dir); b != "main" {
		t.Errorf("the main checkout moved to %s", b)
	}

	// The same name again gets a branch and a folder of its own.
	again, err := g.AddWorktree(dir, "Fix the login", "main")
	if err != nil {
		t.Fatal(err)
	}
	if again.Branch != "fix-the-login-2" || filepath.Base(again.Path) != "fix-the-login-2" {
		t.Errorf("a second task with the same name got %+v", again)
	}

	list, err := g.Worktrees(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || !list[0].Main || list[0].Branch != "main" || list[0].SpinUI {
		t.Fatalf("listed %+v, want the main checkout first and two tasks", list)
	}
	// Listed the same from inside a task's folder.
	if fromTask, _ := g.Worktrees(w.Path); len(fromTask) != 3 || !sameFolder(fromTask[0].Path, dir) {
		t.Errorf("from the task's folder, listed %+v", fromTask)
	}
}

func TestWorktreeRefusals(t *testing.T) {
	withDataDir(t)
	g := NewGitService(t.TempDir())

	if _, err := g.AddWorktree(newPanelRepo(t), "  ?? ", ""); err == nil || !strings.Contains(err.Error(), "name the task") {
		t.Errorf("a name with nothing to name a branch after: %v", err)
	}
	if _, err := g.AddWorktree(newPanelRepo(t), "x", "nope"); err == nil || !strings.Contains(err.Error(), `no branch called "nope"`) {
		t.Errorf("a base that isn't there: %v", err)
	}

	empty := t.TempDir()
	git(t, empty, "init", "-q", "--initial-branch=main")
	if _, err := g.AddWorktree(empty, "x", ""); err == nil || !strings.Contains(err.Error(), "first commit") {
		t.Errorf("a repository with no commit: %v", err)
	}

	repo := newPanelRepo(t)
	os.MkdirAll(filepath.Join(repo, "site"), 0o755)
	if _, err := g.AddWorktree(filepath.Join(repo, "site"), "x", ""); err == nil || !strings.Contains(err.Error(), "part of the repository") {
		t.Errorf("a folder inside a repository: %v", err)
	}
	if _, err := g.AddWorktree(t.TempDir(), "x", ""); err == nil || !strings.Contains(err.Error(), "isn't in git") {
		t.Errorf("a folder outside git: %v", err)
	}
}

func TestRemoveWorktree(t *testing.T) {
	withDataDir(t)
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	w, err := g.AddWorktree(dir, "Teal heading", "")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, w.Path, "a.txt", "teal\n")
	writeFile(t, w.Path, "notes.txt", "new\n")

	// Changes not committed: refused, and nothing goes.
	_, err = g.RemoveWorktree(dir, w.Path, false)
	var changes *WorktreeChangesError
	if !errors.As(err, &changes) || changes.Files != 2 {
		t.Fatalf("removing with 2 changed files gave %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.Path, "notes.txt")); err != nil {
		t.Fatalf("a refused removal took the files: %v", err)
	}

	// Forced: saved first, then gone; the branch stays.
	saved, err := g.RemoveWorktree(dir, w.Path, true)
	if err != nil {
		t.Fatal(err)
	}
	if saved == "" {
		t.Fatal("the forced removal saved nothing")
	}
	if got := git(t, dir, "show", saved+":notes.txt"); got != "new" {
		t.Errorf("the saved snapshot's notes.txt is %q", got)
	}
	if got := git(t, dir, "show", saved+":a.txt"); got != "teal" {
		t.Errorf("the saved snapshot's a.txt is %q", got)
	}
	if !strings.Contains(git(t, dir, "for-each-ref", "refs/spinui/safety/"), saved) {
		t.Error("the snapshot isn't kept under refs/spinui/safety/")
	}
	if _, err := os.Stat(w.Path); !os.IsNotExist(err) {
		t.Errorf("the worktree's folder is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(w.Path)); !os.IsNotExist(err) {
		t.Errorf("the repository's empty worktrees folder is still there: %v", err)
	}
	if git(t, dir, "rev-parse", "--verify", "-q", "refs/heads/teal-heading") == "" {
		t.Error("the branch went with the worktree")
	}
	if list, _ := g.Worktrees(dir); len(list) != 1 {
		t.Errorf("git still lists %+v", list)
	}

	// A clean one goes without force, and needs no snapshot, asked from
	// inside it too.
	clean, err := g.AddWorktree(dir, "Clean", "")
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := g.RemoveWorktree(clean.Path, clean.Path, false); err != nil || saved != "" {
		t.Errorf("removing a clean worktree from inside it: saved %q, %v", saved, err)
	}
	if _, err := os.Stat(clean.Path); !os.IsNotExist(err) {
		t.Errorf("the clean worktree's folder is still there: %v", err)
	}
}

func TestRemoveWorktreeOnlyTakesSpinUIs(t *testing.T) {
	withDataDir(t)
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())

	if _, err := g.RemoveWorktree(dir, dir, true); err == nil || !strings.Contains(err.Error(), "own folder") {
		t.Errorf("removing the main checkout: %v", err)
	}
	theirs := filepath.Join(t.TempDir(), "theirs")
	git(t, dir, "worktree", "add", "-q", "-b", "theirs", theirs)
	if _, err := g.RemoveWorktree(dir, theirs, true); err == nil || !strings.Contains(err.Error(), "only removes the worktrees it made") {
		t.Errorf("removing a worktree the user made: %v", err)
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Errorf("the user's worktree went: %v", err)
	}
	if _, err := g.RemoveWorktree(dir, t.TempDir(), true); err == nil || !strings.Contains(err.Error(), "isn't a worktree") {
		t.Errorf("removing a folder that isn't a worktree: %v", err)
	}

	// One whose folder was deleted by hand is pruned.
	gone, err := g.AddWorktree(dir, "Gone", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone.Path); err != nil {
		t.Fatal(err)
	}
	list, _ := g.Worktrees(dir)
	var listedGone Worktree
	for _, w := range list {
		if w.Branch == "gone" {
			listedGone = w
		}
	}
	if !listedGone.Missing || !listedGone.SpinUI {
		t.Fatalf("listed %+v, want the deleted one marked missing, and SpinUI's", list)
	}
	if _, err := g.RemoveWorktree(dir, gone.Path, false); err != nil {
		t.Fatal(err)
	}
	if list, _ := g.Worktrees(dir); len(list) != 2 {
		t.Errorf("after the prune, listed %+v", list)
	}
}

func TestBranchCheckedOutInAnotherWorktree(t *testing.T) {
	withDataDir(t)
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	w, err := g.AddWorktree(dir, "Teal", "")
	if err != nil {
		t.Fatal(err)
	}

	branches, err := g.Branches(dir)
	if err != nil {
		t.Fatal(err)
	}
	var teal, main Branch
	for _, b := range branches {
		switch b.Name {
		case "teal":
			teal = b
		case "main":
			main = b
		}
	}
	if !sameFolder(teal.Worktree, w.Path) || main.Worktree != "" {
		t.Errorf("teal is in %q and main in %q; want teal in %s, main in none (it's this folder's)", teal.Worktree, main.Worktree, w.Path)
	}

	err = g.SwitchBranch(dir, "teal")
	if at, ok := IsBranchInWorktree(err); !ok || !sameFolder(at, w.Path) {
		t.Fatalf("switching to a branch another folder has gave %v", err)
	}
	if b, _ := currentBranch(dir); b != "main" {
		t.Errorf("the main checkout moved to %s", b)
	}
	// From the task's folder, main is the one checked out elsewhere.
	if _, ok := IsBranchInWorktree(g.SwitchBranch(w.Path, "main")); !ok {
		t.Error("the task's folder could switch to main, which the main checkout has")
	}
}

// A main checkout and its task worktrees are one repository to RepoOf; a
// separate repository, a folder inside one, and a folder in none aren't.
func TestRepoOf(t *testing.T) {
	withDataDir(t)
	dir := newPanelRepo(t)
	w, err := NewGitService(t.TempDir()).AddWorktree(dir, "Second look", "")
	if err != nil {
		t.Fatal(err)
	}
	repo := RepoOf(dir)
	if repo == "" {
		t.Fatalf("RepoOf(%s) is empty for a main checkout", dir)
	}
	if got := RepoOf(w.Path); got != repo {
		t.Errorf("the task worktree's repository is %q, want the main checkout's %q", got, repo)
	}
	if other := RepoOf(newPanelRepo(t)); other == "" || other == repo {
		t.Errorf("another repository's RepoOf is %q; want its own, not %q", other, repo)
	}
	sub := filepath.Join(dir, "docs")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := RepoOf(sub); got != "" {
		t.Errorf("a folder inside the repository got %q, want none", got)
	}
	if got := RepoOf(t.TempDir()); got != "" {
		t.Errorf("a folder in no repository got %q, want none", got)
	}
}
