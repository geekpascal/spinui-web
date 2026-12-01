package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAt(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// A repository SpinUI initialized is its own; one the user brought is not, and
// neither is anything that isn't a repository.
func TestOwnsRepoTellsSpinUIsRepositoriesFromTheUsers(t *testing.T) {
	requireGit(t)
	g := NewGitService(t.TempDir())

	made := t.TempDir()
	if err := g.EnsureInit(made); err != nil {
		t.Fatal(err)
	}
	if !g.OwnsRepo(made) {
		t.Fatal("a repository SpinUI initialized should be its own")
	}

	if g.OwnsRepo(userRepo(t)) {
		t.Fatal("a repository the user brought must not count as SpinUI's")
	}
	if g.OwnsRepo(t.TempDir()) {
		t.Fatal("a folder with no repository is nobody's")
	}

	// Made by an older SpinUI that didn't record it: its root is the anchor.
	legacy := t.TempDir()
	git(t, legacy, "init")
	gitIdentity(t, legacy)
	git(t, legacy, "commit", "--allow-empty", "-m", "SpinUI: initial state")
	writeAt(t, legacy, "index.html", "<h1>hi</h1>\n")
	git(t, legacy, "add", "-A")
	git(t, legacy, "commit", "-m", "#HS: feat: add page")
	if !g.OwnsRepo(legacy) {
		t.Fatal("a repository rooted in SpinUI's anchor commit should be its own")
	}
}

// What SpinUI stages leaves out installed packages, caches and secrets even
// where the project's .gitignore doesn't mention them, keeps the user's global
// excludes, still stages a tracked file that matches, and leaves the user's own
// git as it was.
func TestStagingLeavesOutDependenciesAndSecrets(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init")
	gitIdentity(t, dir)
	writeAt(t, dir, "README.md", "project\n")
	writeAt(t, dir, ".env.defaults", "PORT=3000\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "user work")

	// The user's own global excludes, which SpinUI's staging must keep.
	globalExcludes := filepath.Join(t.TempDir(), "ignore")
	if err := os.WriteFile(globalExcludes, []byte("*.scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "core.excludesFile", globalExcludes)

	writeAt(t, dir, "pitch/build-deck.js", "build()\n")
	writeAt(t, dir, "pitch/package.json", "{}\n")
	writeAt(t, dir, "pitch/node_modules/pptxgenjs/index.js", "module.exports = 1\n")
	writeAt(t, dir, "tools/.venv/bin/python", "#!/bin/sh\n")
	writeAt(t, dir, "tools/__pycache__/x.cpython-312.pyc", "\x00")
	writeAt(t, dir, ".env", "SECRET=1\n")
	writeAt(t, dir, ".env.example", "SECRET=\n")
	writeAt(t, dir, "deploy/key.pem", "-----BEGIN-----\n")
	writeAt(t, dir, "notes.scratch", "mine\n")
	writeAt(t, dir, ".env.defaults", "PORT=8080\n") // tracked: still staged

	g := NewGitService(t.TempDir())
	if _, has, err := g.PrepareCommit(dir); err != nil || !has {
		t.Fatalf("PrepareCommit: has=%v err=%v", has, err)
	}
	staged := strings.Fields(git(t, dir, "diff", "--cached", "--name-only"))
	want := []string{".env.defaults", ".env.example", "pitch/build-deck.js", "pitch/package.json"}
	if strings.Join(staged, " ") != strings.Join(want, " ") {
		t.Fatalf("staged %v, want %v", staged, want)
	}

	// The user's git still sees the packages: nothing was written into their
	// ignore files.
	git(t, dir, "reset", "-q")
	untracked := git(t, dir, "status", "--porcelain", "--untracked-files=all")
	if !strings.Contains(untracked, "pitch/node_modules/pptxgenjs/index.js") {
		t.Fatalf("the user's own git status changed:\n%s", untracked)
	}
}

// In the user's repository, the end of a turn that created .spinui adds it to
// the project's .gitignore, once, and commits nothing. With no .spinui folder
// the .gitignore is left alone.
func TestFinishTurnIgnoresSpinUIsFolderInTheUsersRepo(t *testing.T) {
	dir := userRepo(t)
	head := git(t, dir, "rev-parse", "HEAD")
	g := NewGitService(t.TempDir())

	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := g.FinishTurn(dir); err != nil {
		t.Fatal(err)
	}
	if exists(dir, ".gitignore") {
		t.Fatal("no .spinui folder yet: the .gitignore should be left alone")
	}

	writeAt(t, dir, ".spinui/memory.json", "{}\n")
	for i := 0; i < 2; i++ {
		if _, err := g.FinishTurn(dir); err != nil {
			t.Fatal(err)
		}
	}
	ignore := read(t, dir, ".gitignore")
	if strings.Count(ignore, ".spinui/") != 1 {
		t.Fatalf(".gitignore should name .spinui/ once:\n%s", ignore)
	}
	if strings.Contains(git(t, dir, "status", "--porcelain", "--untracked-files=all"), ".spinui/") {
		t.Fatal(".spinui still shows in git status")
	}
	if now := git(t, dir, "rev-parse", "HEAD"); now != head {
		t.Fatal("finishing a turn in the user's repository must not commit")
	}

	// An existing .gitignore that already names it is left as it is.
	other := userRepo(t)
	writeAt(t, other, ".gitignore", "dist\n.spinui\n")
	writeAt(t, other, ".spinui/plan.md", "plan\n")
	if _, err := g.FinishTurn(other); err != nil {
		t.Fatal(err)
	}
	if got := read(t, other, ".gitignore"); got != "dist\n.spinui\n" {
		t.Fatalf(".gitignore rewritten: %q", got)
	}
}

// Undoing a turn in the user's repository puts back exactly what the turn
// changed (an edit to a committed file, an edit to their pending work, a file
// it deleted, the files and folders it created) and leaves everything else:
// what they changed after the turn, their branch, history and index.
func TestUndoTurnsPutsBackOnlyWhatTheTurnChanged(t *testing.T) {
	dir := userRepo(t)
	g := NewGitService(t.TempDir())
	head := git(t, dir, "rev-parse", "HEAD")
	branch := git(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

	write(t, dir, ".env", "SECRET=mine\n")
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	start := g.TurnStart(dir)

	// The turn.
	write(t, dir, ".env", "SECRET=the agent's\n")
	write(t, dir, "app.go", "v2 by the agent\n")
	write(t, dir, "notes.md", "rewritten by the agent\n")
	if err := os.Remove(filepath.Join(dir, "draft.txt")); err != nil {
		t.Fatal(err)
	}
	writeAt(t, dir, "pitch/build-deck.js", "build()\n")
	writeAt(t, dir, "pitch/slides/cover.js", "cover()\n")
	end, err := g.FinishTurn(dir)
	if err != nil {
		t.Fatal(err)
	}

	// The user, after the turn.
	write(t, dir, "later.txt", "written after the turn\n")

	if err := g.UndoTurns(dir, []TurnSpan{{Start: start, End: end}}); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"app.go":    "v1\n",
		"notes.md":  "keep me\nhalf-written thought\n",
		"draft.txt": "untracked idea\n",
		"later.txt": "written after the turn\n",
		"old.txt":   "<missing>",
		".env":      "SECRET=mine\n",
	} {
		if got := read(t, dir, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if exists(dir, "pitch") {
		t.Error("the folder the turn created should be gone")
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != head {
		t.Error("undo moved HEAD")
	}
	if got := git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != branch {
		t.Error("undo changed the branch")
	}
	if git(t, dir, "diff", "--cached", "--name-only") != "" {
		t.Error("undo left something staged")
	}
	if git(t, dir, "for-each-ref", "refs/spinui/safety/") == "" {
		t.Error("the state before the undo should be saved under refs/spinui/safety/")
	}
}

// Undoing two turns goes back to before the first; undoing the second alone
// goes back to how the first left things.
func TestUndoTurnsAcrossTwoTurns(t *testing.T) {
	dir := userRepo(t)
	g := NewGitService(t.TempDir())

	g.BeginTurn(dir)
	first := TurnSpan{Start: g.TurnStart(dir)}
	writeAt(t, dir, "src/a.js", "a1\n")
	first.End, _ = g.FinishTurn(dir)

	g.BeginTurn(dir)
	second := TurnSpan{Start: g.TurnStart(dir)}
	writeAt(t, dir, "src/a.js", "a2\n")
	writeAt(t, dir, "src/b.js", "b\n")
	second.End, _ = g.FinishTurn(dir)

	if err := g.UndoTurns(dir, []TurnSpan{second}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "src/a.js"); got != "a1\n" || exists(dir, "src/b.js") {
		t.Fatalf("after undoing the second turn: a.js=%q, b.js there=%v", got, exists(dir, "src/b.js"))
	}

	// Redo the second turn's changes, then undo both.
	writeAt(t, dir, "src/a.js", "a2\n")
	writeAt(t, dir, "src/b.js", "b\n")
	if err := g.UndoTurns(dir, []TurnSpan{first, second}); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "src") {
		t.Fatal("undoing both turns should remove everything they created")
	}
	if got := read(t, dir, "notes.md"); got != "keep me\nhalf-written thought\n" {
		t.Fatalf("the user's pending work changed: %q", got)
	}
}
