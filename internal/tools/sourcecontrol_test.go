package tools

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newPanelRepo is a repository on main with a.txt, b.txt, gone.txt and
// old.txt committed.
func newPanelRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	git(t, dir, "init", "-q", "--initial-branch=main")
	gitIdentity(t, dir)
	for _, name := range []string{"a.txt", "b.txt", "gone.txt", "old.txt"} {
		writeFile(t, dir, name, name+" v1\n")
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "first")
	return dir
}

func listed(changes []FileChange) []string {
	var out []string
	for _, c := range changes {
		s := c.Status + " " + c.Path
		if c.From != "" {
			s += " <- " + c.From
		}
		out = append(out, s)
	}
	return out
}

func TestSourceControlListsStagedAndUnstagedChanges(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	writeFile(t, dir, "a.txt", "a staged\n")
	git(t, dir, "add", "a.txt")
	writeFile(t, dir, "a.txt", "a staged, then changed again\n")
	writeFile(t, dir, "b.txt", "b changed\n")
	os.Remove(filepath.Join(dir, "gone.txt"))
	writeFile(t, dir, "new.txt", "new\n")
	os.MkdirAll(filepath.Join(dir, "café"), 0o755)
	writeFile(t, dir, "café/menu.txt", "menu\n")
	git(t, dir, "mv", "old.txt", "renamed.txt")

	c, err := g.Changes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Repo || c.Branch != "main" || c.Detached || c.InsideRepo != "" || c.Busy != "" {
		t.Errorf("repo %v, branch %q, detached %v, inside %q, busy %q; want a repository on main", c.Repo, c.Branch, c.Detached, c.InsideRepo, c.Busy)
	}
	if got, want := listed(c.Staged), []string{"M a.txt", "R renamed.txt <- old.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("staged %q, want %q", got, want)
	}
	if got, want := listed(c.Changes), []string{"M a.txt", "M b.txt", "U café/menu.txt", "D gone.txt", "U new.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
	if c.Count() != 6 {
		t.Errorf("count %d, want 6 (a.txt once)", c.Count())
	}
}

func TestSourceControlOutsideGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	c, err := NewGitService(t.TempDir()).Changes(t.TempDir())
	if err != nil || c.Repo || c.Staged == nil || c.Changes == nil {
		t.Errorf("a folder outside git gives %+v, %v; want Repo false and empty lists", c, err)
	}
}

func TestSourceControlStagesAndUnstages(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	writeFile(t, dir, "a.txt", "changed\n")
	writeFile(t, dir, "app.js", "app\n")
	writeFile(t, dir, ".env", "KEY=secret\n")
	os.MkdirAll(filepath.Join(dir, "node_modules", "x"), 0o755)
	writeFile(t, dir, "node_modules/x/index.js", "dep\n")
	os.Remove(filepath.Join(dir, "gone.txt"))

	// One file is staged as it is.
	if err := g.Stage(dir, []string{"gone.txt"}); err != nil {
		t.Fatal(err)
	}
	c, _ := g.Changes(dir)
	if got := listed(c.Staged); !reflect.DeepEqual(got, []string{"D gone.txt"}) {
		t.Errorf("staging gone.txt staged %q", got)
	}

	// Everything leaves secrets and dependencies out.
	if err := g.Stage(dir, nil); err != nil {
		t.Fatal(err)
	}
	c, _ = g.Changes(dir)
	if got, want := listed(c.Staged), []string{"M a.txt", "A app.js", "D gone.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("staging everything staged %q, want %q", got, want)
	}
	if got := listed(c.Changes); !reflect.DeepEqual(got, []string{"U .env", "U node_modules/x/index.js"}) {
		t.Errorf("left unstaged %q, want .env and the dependency", got)
	}
	// ...but a secret named on its own is staged.
	if err := g.Stage(dir, []string{".env"}); err != nil {
		t.Fatal(err)
	}
	c, _ = g.Changes(dir)
	if got := listed(c.Staged); len(got) != 4 || got[0] != "A .env" {
		t.Errorf("staging .env by name staged %q", got)
	}

	if err := g.Unstage(dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	c, _ = g.Changes(dir)
	if got := listed(c.Staged); !reflect.DeepEqual(got, []string{"A .env", "A app.js", "D gone.txt"}) {
		t.Errorf("after unstaging a.txt, staged %q", got)
	}
	if err := g.Unstage(dir, nil); err != nil {
		t.Fatal(err)
	}
	c, _ = g.Changes(dir)
	if len(c.Staged) != 0 || readFile(t, dir, "a.txt") != "changed\n" {
		t.Errorf("unstaging everything left %q staged, or changed a.txt", listed(c.Staged))
	}

	for _, bad := range []string{"../x", ".git/config", "/etc/passwd", "", "."} {
		if err := g.Stage(dir, []string{bad}); err == nil {
			t.Errorf("staging %q was allowed", bad)
		}
	}
	// A name with glob characters is the one file, not a pattern.
	writeFile(t, dir, "[ab].txt", "literal\n")
	if err := g.Stage(dir, []string{"[ab].txt"}); err != nil {
		t.Fatal(err)
	}
	c, _ = g.Changes(dir)
	if got := listed(c.Staged); !reflect.DeepEqual(got, []string{"A [ab].txt"}) {
		t.Errorf("staging [ab].txt staged %q", got)
	}
}

func TestSourceControlUnstagesWithNoCommitYet(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "--initial-branch=main")
	writeFile(t, dir, "a.txt", "a\n")
	g := NewGitService(t.TempDir())
	if err := g.Stage(dir, nil); err != nil {
		t.Fatal(err)
	}
	if err := g.Unstage(dir, nil); err != nil {
		t.Fatal(err)
	}
	c, _ := g.Changes(dir)
	if c.Branch != "main" || len(c.Staged) != 0 || !reflect.DeepEqual(listed(c.Changes), []string{"U a.txt"}) {
		t.Errorf("unborn repo: branch %q, staged %q, changes %q", c.Branch, listed(c.Staged), listed(c.Changes))
	}
}

func TestSourceControlDiscardCanBeUndone(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	writeFile(t, dir, "a.txt", "a changed\n")
	git(t, dir, "add", "a.txt")
	writeFile(t, dir, "b.txt", "b changed\n")
	writeFile(t, dir, "new.txt", "new\n")
	writeFile(t, dir, "added.txt", "added\n")
	git(t, dir, "add", "added.txt")

	saved, err := g.Discard(dir, []string{"a.txt", "new.txt", "added.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, "a.txt"); got != "a.txt v1\n" {
		t.Errorf("a.txt is %q after discarding, want it as committed", got)
	}
	for _, name := range []string{"new.txt", "added.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there after discarding", name)
		}
	}
	c, _ := g.Changes(dir)
	if len(c.Staged) != 0 || !reflect.DeepEqual(listed(c.Changes), []string{"M b.txt"}) {
		t.Errorf("after the discard, staged %q and changes %q; want b.txt alone, untouched", listed(c.Staged), listed(c.Changes))
	}
	// What was discarded is kept.
	if saved == "" || !strings.HasPrefix(git(t, dir, "for-each-ref", "--format=%(refname)", "refs/spinui/safety/"), "refs/spinui/safety/") {
		t.Fatalf("nothing was saved before the discard (saved %q)", saved)
	}
	for name, want := range map[string]string{"a.txt": "a changed", "new.txt": "new", "added.txt": "added"} {
		if got := git(t, dir, "show", saved+":"+name); got != want {
			t.Errorf("the saved %s is %q, want %q", name, got, want)
		}
	}
	if _, err := g.Discard(dir, nil); err == nil {
		t.Error("discarding no files was allowed")
	}
	if _, err := g.Discard(dir, []string{"../outside.txt"}); err == nil {
		t.Error("discarding a file outside the project was allowed")
	}
}

func TestSourceControlCommitsWhatsStaged(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	if _, err := g.CommitStagedWith(dir, "Nothing yet"); !errors.Is(err, ErrNothingStaged) {
		t.Errorf("committing with nothing staged gave %v, want ErrNothingStaged", err)
	}
	writeFile(t, dir, "a.txt", "a changed\n")
	writeFile(t, dir, "b.txt", "b changed\n")
	if err := g.Stage(dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CommitStagedWith(dir, "  \n "); err == nil {
		t.Error("a blank message was allowed")
	}
	hash, err := g.CommitStagedWith(dir, "  Change a\n\nWhy it changed.\n")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" || hash != git(t, dir, "rev-parse", "--short", "HEAD") {
		t.Errorf("commit gave %q, HEAD is %s", hash, git(t, dir, "rev-parse", "--short", "HEAD"))
	}
	if got := git(t, dir, "log", "-1", "--format=%B"); got != "Change a\n\nWhy it changed." {
		t.Errorf("the message is %q", got)
	}
	if got := git(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "a.txt" {
		t.Errorf("the commit has %q, want a.txt alone", got)
	}
	c, _ := g.Changes(dir)
	if !reflect.DeepEqual(listed(c.Changes), []string{"M b.txt"}) {
		t.Errorf("after the commit, changes %q; want b.txt still to commit", listed(c.Changes))
	}
	if summary := g.StagedSummary(dir); summary != "" {
		t.Errorf("nothing is staged, but the summary is %q", summary)
	}
	g.Stage(dir, []string{"b.txt"})
	if summary := g.StagedSummary(dir); !strings.Contains(summary, "b.txt") || !strings.Contains(summary, "+b changed") {
		t.Errorf("the summary of staged b.txt is %q", summary)
	}
}

func TestSourceControlInAFolderOfALargerRepository(t *testing.T) {
	top := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	sub := filepath.Join(top, "site")
	os.MkdirAll(sub, 0o755)
	writeFile(t, sub, "index.html", "<h1>Hi</h1>\n")
	git(t, top, "add", "-A")
	git(t, top, "commit", "-q", "-m", "site")
	writeFile(t, sub, "index.html", "<h1>Hello</h1>\n")
	writeFile(t, sub, "new.css", "h1{}\n")
	writeFile(t, top, "a.txt", "outside\n")

	c, err := g.Changes(sub)
	if err != nil {
		t.Fatal(err)
	}
	if c.InsideRepo != top || !reflect.DeepEqual(listed(c.Changes), []string{"M index.html", "U new.css"}) {
		t.Errorf("inside %q with changes %q; want the folder's own files, inside %s", c.InsideRepo, listed(c.Changes), top)
	}
	if err := g.Stage(sub, nil); err != nil {
		t.Fatal(err)
	}
	if got := git(t, top, "diff", "--cached", "--name-only"); got != "site/index.html\nsite/new.css" {
		t.Errorf("staging everything in the folder staged %q", got)
	}

	git(t, top, "add", "a.txt")
	if _, err := g.CommitStagedWith(sub, "Site"); err == nil || !strings.Contains(err.Error(), "a.txt") {
		t.Errorf("committing with a.txt staged outside the folder gave %v; want a refusal naming it", err)
	}
	git(t, top, "reset", "-q", "a.txt")
	if _, err := g.CommitStagedWith(sub, "Site"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, top, "show", "--name-only", "--format=", "HEAD"); got != "site/index.html\nsite/new.css" {
		t.Errorf("the commit has %q", got)
	}
}

func TestSourceControlBranches(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	origin := newBareOrigin(t)
	git(t, dir, "remote", "add", "origin", origin)
	git(t, dir, "push", "-q", "-u", "origin", "main")
	commitFile(t, dir, "c.txt", "c\n")

	if err := g.CreateBranch(dir, "feature/panel"); err != nil {
		t.Fatal(err)
	}
	commitFile(t, dir, "d.txt", "d\n")
	branches, err := g.Branches(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []Branch{{Name: "feature/panel", Current: true}, {Name: "main", Upstream: "origin/main", Ahead: 1}}
	if !reflect.DeepEqual(branches, want) {
		t.Errorf("branches %+v, want %+v", branches, want)
	}

	for _, bad := range []string{"", "bad name", "@{-1}", "-x", "a..b", "main", "feature/panel", "end/"} {
		if err := g.CreateBranch(dir, bad); err == nil {
			t.Errorf("making a branch called %q was allowed", bad)
		}
	}

	// A tracked change stops a switch; an untracked file doesn't.
	writeFile(t, dir, "a.txt", "changed\n")
	var uncommitted *UncommittedError
	if err := g.SwitchBranch(dir, "main"); !errors.As(err, &uncommitted) || uncommitted.Files != 1 {
		t.Errorf("switching with a.txt changed gave %v; want an UncommittedError for 1 file", err)
	}
	if c, _ := g.Changes(dir); c.Branch != "feature/panel" || readFile(t, dir, "a.txt") != "changed\n" {
		t.Errorf("a refused switch moved to %q or touched a.txt", c.Branch)
	}
	git(t, dir, "checkout", "-q", "--", "a.txt")
	writeFile(t, dir, "notes.txt", "mine\n")
	if err := g.SwitchBranch(dir, "main"); err != nil {
		t.Fatal(err)
	}
	if c, _ := g.Changes(dir); c.Branch != "main" || readFile(t, dir, "notes.txt") != "mine\n" {
		t.Errorf("after switching, on %q; want main, with notes.txt kept", c.Branch)
	}
	if _, err := os.Stat(filepath.Join(dir, "d.txt")); !os.IsNotExist(err) {
		t.Error("d.txt, only on feature/panel, is still there on main")
	}
	if err := g.SwitchBranch(dir, "nope"); err == nil {
		t.Error("switching to a branch that doesn't exist was allowed")
	}
}

func TestSourceControlNamesABranchWithNoCommitYet(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "--initial-branch=main")
	g := NewGitService(t.TempDir())
	if err := g.CreateBranch(dir, "start"); err != nil {
		t.Fatal(err)
	}
	if c, _ := g.Changes(dir); c.Branch != "start" {
		t.Errorf("the unborn branch is %q, want start", c.Branch)
	}
}

func TestSourceControlDuringAMergeConflict(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	git(t, dir, "checkout", "-q", "-b", "other")
	commitFile(t, dir, "a.txt", "other\n")
	git(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "a.txt", "main\n")
	cmd := exec.Command("git", "merge", "-q", "other")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("the merge didn't conflict")
	}

	c, err := g.Changes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Busy != "merge" || !reflect.DeepEqual(listed(c.Conflicts), []string{"C a.txt"}) {
		t.Errorf("busy %q, conflicts %q; want a merge with a.txt in conflict", c.Busy, listed(c.Conflicts))
	}
	if err := g.SwitchBranch(dir, "other"); err == nil || !strings.Contains(err.Error(), "merge is in progress") {
		t.Errorf("switching mid-merge gave %v", err)
	}
	if err := g.CreateBranch(dir, "rescue"); err == nil {
		t.Error("making a branch mid-merge was allowed")
	}
}
