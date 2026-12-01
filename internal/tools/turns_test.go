package tools

import (
	"os"
	"os/exec"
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

	if _, err := g.UndoTurns(dir, []TurnSpan{{Start: start, End: end}}); err != nil {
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

	if _, err := g.UndoTurns(dir, []TurnSpan{second}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "src/a.js"); got != "a1\n" || exists(dir, "src/b.js") {
		t.Fatalf("after undoing the second turn: a.js=%q, b.js there=%v", got, exists(dir, "src/b.js"))
	}

	// Redo the second turn's changes, then undo both.
	writeAt(t, dir, "src/a.js", "a2\n")
	writeAt(t, dir, "src/b.js", "b\n")
	if _, err := g.UndoTurns(dir, []TurnSpan{first, second}); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "src") {
		t.Fatal("undoing both turns should remove everything they created")
	}
	if got := read(t, dir, "notes.md"); got != "keep me\nhalf-written thought\n" {
		t.Fatalf("the user's pending work changed: %q", got)
	}
}

// undo runs UndoTurns and returns what it could not put back.
func undo(t *testing.T, g *GitService, dir string, spans ...TurnSpan) ([]UndoProblem, error) {
	t.Helper()
	return g.UndoTurns(dir, spans)
}

// cleanUserRepo is a repository the user brought, with one commit and nothing
// pending.
func cleanUserRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "--initial-branch=main")
	gitIdentity(t, dir)
	writeAt(t, dir, "app.go", "v1\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "user work")
	return dir
}

// recordTurn runs body as one agent turn and returns its checkpoints.
func recordTurn(t *testing.T, g *GitService, dir string, body func()) TurnSpan {
	t.Helper()
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	span := TurnSpan{Start: g.TurnStart(dir)}
	body()
	end, err := g.FinishTurn(dir)
	if err != nil {
		t.Fatal(err)
	}
	span.End = end
	return span
}

func problemPaths(problems []UndoProblem) string {
	var paths []string
	for _, p := range problems {
		paths = append(paths, p.Path)
	}
	return strings.Join(paths, ",")
}

// Undoing several turns puts each file back to how it was when the first turn
// that changed it began, so what the user did between turns survives: an edit
// they made to a file only the later turn touched, and a file they created
// that the later turn then edited.
func TestUndoTurnsKeepsWhatTheUserDidBetweenTurns(t *testing.T) {
	dir := cleanUserRepo(t)
	g := NewGitService(t.TempDir())

	first := recordTurn(t, g, dir, func() { writeAt(t, dir, "a.js", "agent 1\n") })
	writeAt(t, dir, "app.go", "v1 + user fix\n")
	writeAt(t, dir, "mine.md", "user notes\n")
	second := recordTurn(t, g, dir, func() {
		writeAt(t, dir, "app.go", "v1 + user fix + agent 2\n")
		writeAt(t, dir, "mine.md", "user notes\nagent 2\n")
	})

	if _, err := undo(t, g, dir, first, second); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "app.go"); got != "v1 + user fix\n" {
		t.Errorf("app.go = %q, want the user's edit between the turns", got)
	}
	if got := read(t, dir, "mine.md"); got != "user notes\n" {
		t.Errorf("mine.md = %q, want the file the user wrote between the turns", got)
	}
	if exists(dir, "a.js") {
		t.Error("the first turn's file should be gone")
	}
}

// A file the project ignored when the turn began was never in its snapshot, so
// its absence there says nothing. When the turn rewrites the .gitignore and so
// exposes it, undo must not take it for the turn's own and delete it.
func TestUndoTurnsKeepsFilesTheStartIgnored(t *testing.T) {
	dir := cleanUserRepo(t)
	writeAt(t, dir, ".gitignore", "secrets.json\ndist/\n")
	git(t, dir, "add", ".gitignore")
	git(t, dir, "commit", "-m", "ignore")
	writeAt(t, dir, "secrets.json", "{\"key\":\"live\"}\n")
	writeAt(t, dir, "dist/bundle.js", "built\n")
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, dir, func() {
		writeAt(t, dir, ".gitignore", "node_modules\n")
		writeAt(t, dir, "new.js", "the agent's\n")
	})
	if _, err := undo(t, g, dir, span); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "secrets.json"); got != "{\"key\":\"live\"}\n" {
		t.Errorf("secrets.json = %q", got)
	}
	if got := read(t, dir, "dist/bundle.js"); got != "built\n" {
		t.Errorf("dist/bundle.js = %q", got)
	}
	if got := read(t, dir, ".gitignore"); got != "secrets.json\ndist/\n" {
		t.Errorf(".gitignore = %q", got)
	}
	if exists(dir, "new.js") {
		t.Error("the file the turn created should be gone")
	}
}

// A file the turn renamed only by case comes back with the user's content.
// On a case-insensitive disk (macOS, Windows) both names are one file, so
// restoring the old name before deleting the new one deleted the file.
func TestUndoTurnsCaseOnlyRename(t *testing.T) {
	dir := cleanUserRepo(t)
	writeAt(t, dir, "Notes.txt", "the user's pending notes\n")
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, dir, func() {
		if err := os.Rename(filepath.Join(dir, "Notes.txt"), filepath.Join(dir, "notes.txt")); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := undo(t, g, dir, span); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "Notes.txt"); got != "the user's pending notes\n" {
		t.Fatalf("Notes.txt = %q", got)
	}
}

// A file the turn turned into a folder, and a folder it turned into a file,
// both come back.
func TestUndoTurnsFileFolderSwitches(t *testing.T) {
	dir := cleanUserRepo(t)
	writeAt(t, dir, "config", "cfg\n")
	writeAt(t, dir, "lib/a.js", "a\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "more")
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, dir, func() {
		os.Remove(filepath.Join(dir, "config"))
		writeAt(t, dir, "config/index.js", "x\n")
		os.RemoveAll(filepath.Join(dir, "lib"))
		writeAt(t, dir, "lib", "now a file\n")
	})
	problems, err := undo(t, g, dir, span)
	if err != nil || len(problems) > 0 {
		t.Fatalf("undo: %v, problems %+v", err, problems)
	}
	if got := read(t, dir, "config"); got != "cfg\n" {
		t.Errorf("config = %q", got)
	}
	if got := read(t, dir, "lib/a.js"); got != "a\n" {
		t.Errorf("lib/a.js = %q", got)
	}
}

// A git repository the turn cloned into the project is left in place and
// reported; the rest of the turn is still undone.
func TestUndoTurnsLeavesANestedRepository(t *testing.T) {
	dir := cleanUserRepo(t)
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, dir, func() {
		sub := filepath.Join(dir, "vendor-lib")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, sub, "init")
		gitIdentity(t, sub)
		writeAt(t, sub, "x.go", "x\n")
		git(t, sub, "add", "-A")
		git(t, sub, "commit", "-m", "x")
		writeAt(t, dir, "app.go", "v2\n")
	})
	problems, err := undo(t, g, dir, span)
	if err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "vendor-lib/x.go") {
		t.Error("the nested repository should be left alone")
	}
	if problemPaths(problems) != "vendor-lib" {
		t.Errorf("problems = %+v, want vendor-lib reported", problems)
	}
	if got := read(t, dir, "app.go"); got != "v1\n" {
		t.Errorf("app.go = %q", got)
	}
}

// A folder of the user's standing where undo would put a file back is not
// swept away (git restore would delete it, files and all).
func TestUndoTurnsDoesNotDestroyAFolderInTheWay(t *testing.T) {
	dir := cleanUserRepo(t)
	writeAt(t, dir, "docs", "a file\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "docs")
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, dir, func() { os.Remove(filepath.Join(dir, "docs")) })
	writeAt(t, dir, "docs/mine.md", "written by the user after the turn\n")

	problems, err := undo(t, g, dir, span)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "docs/mine.md"); got != "written by the user after the turn\n" {
		t.Fatalf("docs/mine.md = %q", got)
	}
	if problemPaths(problems) != "docs" {
		t.Errorf("problems = %+v, want docs reported", problems)
	}
}

// A turn whose checkpoint has gone is skipped and reported; the others are
// still undone. With none left there is nothing to undo.
func TestUndoTurnsSkipsAMissingCheckpoint(t *testing.T) {
	dir := cleanUserRepo(t)
	g := NewGitService(t.TempDir())
	first := recordTurn(t, g, dir, func() { writeAt(t, dir, "a.js", "1\n") })
	second := recordTurn(t, g, dir, func() { writeAt(t, dir, "b.js", "2\n") })
	second.Start = "0123456789abcdef0123456789abcdef01234567"

	problems, err := undo(t, g, dir, first, second)
	if err != nil {
		t.Fatal(err)
	}
	if exists(dir, "a.js") {
		t.Error("the first turn should still be undone")
	}
	if len(problems) != 1 {
		t.Errorf("problems = %+v, want the missing checkpoint reported", problems)
	}

	if _, err := undo(t, g, dir, second); err == nil || !strings.Contains(err.Error(), "unknown commit") {
		t.Fatalf("no usable checkpoint: err = %v", err)
	}
}

// A turn whose end was never recorded cannot tell its own new files from ones
// the user made since, so undo puts back what it changed and deletes nothing.
func TestUndoTurnsWithoutAnEndNeverDeletes(t *testing.T) {
	dir := cleanUserRepo(t)
	g := NewGitService(t.TempDir())
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	span := TurnSpan{Start: g.TurnStart(dir)}
	writeAt(t, dir, "app.go", "v2 by the agent\n")
	writeAt(t, dir, "agent.js", "a\n")
	writeAt(t, dir, "user-later.md", "the user's, after the turn\n")

	problems, err := undo(t, g, dir, span)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "user-later.md"); got != "the user's, after the turn\n" {
		t.Errorf("user-later.md = %q", got)
	}
	if !exists(dir, "agent.js") {
		t.Error("nothing may be deleted without the turn's end")
	}
	if got := read(t, dir, "app.go"); got != "v1\n" {
		t.Errorf("app.go = %q", got)
	}
	if !strings.Contains(problemPaths(problems), "agent.js") {
		t.Errorf("problems = %+v, want the files left in place reported", problems)
	}
}

// A git worktree (or a submodule) has a .git file pointing at another
// repository. SpinUI must not run git init over it, mark that repository as
// its own, or commit to the user's branch.
func TestEnsureInitLeavesAWorktreeAlone(t *testing.T) {
	main := cleanUserRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, main, "worktree", "add", "-q", "-b", "feature", wt)
	head := git(t, wt, "rev-parse", "HEAD")
	g := NewGitService(t.TempDir())

	if _, err := g.BeginTurn(wt); err != nil {
		t.Fatal(err)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != head {
		t.Fatalf("the worktree's branch moved: %s", git(t, wt, "log", "-1", "--format=%s"))
	}
	if out, _ := exec.Command("git", "-C", main, "config", "--get", ownerKey).Output(); len(out) > 0 {
		t.Fatalf("the user's repository was marked as SpinUI's: %s", out)
	}
	if g.OwnsRepo(wt) || g.OwnsRepo(main) {
		t.Fatal("a worktree and its repository are the user's")
	}
	if exists(wt, ".gitignore") {
		t.Fatal("the user's worktree got SpinUI's .gitignore")
	}
}

// A repository rooted in SpinUI's anchor but with a remote has been published
// or cloned: whoever has it now, it is theirs. Only the explicit marker makes
// such a repository SpinUI's.
func TestOwnsRepoTreatsARepositoryWithARemoteAsTheUsers(t *testing.T) {
	requireGit(t)
	for _, kv := range [][2]string{
		{"GIT_AUTHOR_NAME", "Test"}, {"GIT_AUTHOR_EMAIL", "test@example.com"},
		{"GIT_COMMITTER_NAME", "Test"}, {"GIT_COMMITTER_EMAIL", "test@example.com"},
	} {
		t.Setenv(kv[0], kv[1])
	}
	g := NewGitService(t.TempDir())
	made := t.TempDir()
	writeAt(t, made, "index.html", "hi\n")
	if err := g.EnsureInit(made); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, t.TempDir(), "clone", "-q", made, clone)
	if g.OwnsRepo(clone) {
		t.Fatal("a clone of a SpinUI project is the user's")
	}
	if !g.OwnsRepo(made) {
		t.Fatal("the repository SpinUI made, with its marker, is its own")
	}
}

// A folder inside the user's repository (a package of their monorepo) gets no
// git init of its own. It is part of their repository: no commits, and a
// turn's snapshot and undo stay inside the folder.
func TestAFolderInsideTheUsersRepository(t *testing.T) {
	mono := cleanUserRepo(t)
	writeAt(t, mono, "apps/web/index.js", "web v1\n")
	git(t, mono, "add", "-A")
	git(t, mono, "commit", "-q", "-m", "web")
	web := filepath.Join(mono, "apps", "web")
	head := git(t, mono, "rev-parse", "HEAD")
	writeAt(t, mono, "app.go", "the user's pending edit outside the folder\n")
	g := NewGitService(t.TempDir())

	span := recordTurn(t, g, web, func() {
		writeAt(t, web, "index.js", "web v2\n")
		writeAt(t, web, "src/new.js", "new\n")
	})
	if exists(web, ".git") {
		t.Fatal("a folder inside the user's repository must not get a repository of its own")
	}
	if g.OwnsRepo(web) {
		t.Fatal("a folder inside the user's repository is the user's")
	}
	if got := git(t, mono, "rev-parse", "HEAD"); got != head {
		t.Fatal("the turn committed to the user's repository")
	}

	writeAt(t, mono, "README.md", "the user's, outside the folder, after the turn\n")
	problems, err := undo(t, g, web, span)
	if err != nil || len(problems) > 0 {
		t.Fatalf("undo: %v, problems %+v", err, problems)
	}
	if got := read(t, web, "index.js"); got != "web v1\n" || exists(web, "src") {
		t.Fatalf("the folder was not put back: index.js=%q src=%v", got, exists(web, "src"))
	}
	if got := read(t, mono, "app.go"); got != "the user's pending edit outside the folder\n" {
		t.Errorf("app.go = %q", got)
	}
	if !exists(mono, "README.md") {
		t.Error("a file outside the folder was touched")
	}

	// Resetting or committing the whole repository from inside one folder is
	// refused (publishing would otherwise push all of it).
	if _, _, err := g.PrepareCommit(web); err == nil {
		t.Error("PrepareCommit must not stage and commit the user's repository from a folder inside it")
	}
	if _, err := g.RollbackBefore(web, head); err == nil {
		t.Error("RollbackBefore must not reset the user's whole repository from a folder inside it")
	}
	if _, _, err := g.Restore(web, head); err == nil {
		t.Error("Restore must not reset the user's whole repository from a folder inside it")
	}
}

// SpinUI's own workspace may itself sit inside a repository (a dotfiles
// repository over ~/.config, say). Its projects are still SpinUI's: each gets
// a repository of its own.
func TestProjectsInAWorkspaceInsideARepositoryAreSpinUIs(t *testing.T) {
	outer := cleanUserRepo(t)
	workspace := filepath.Join(outer, "SpinUi", "session")
	project := filepath.Join(workspace, "app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	g := NewGitService(workspace)
	if err := g.EnsureInit(project); err != nil {
		t.Fatal(err)
	}
	if !exists(project, ".git") || !g.OwnsRepo(project) {
		t.Fatal("a project in SpinUI's workspace should get its own repository")
	}
}
