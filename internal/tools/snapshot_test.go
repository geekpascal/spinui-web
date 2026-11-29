package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// userRepo is someone's project mid-work: one commit on a feature branch,
// plus an edited file, a new untracked file and a deleted file — none of it
// committed.
func userRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "--initial-branch=feature")
	gitIdentity(t, dir)
	for name, body := range map[string]string{"app.go": "v1\n", "notes.md": "keep me\n", "old.txt": "bye\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "user work")

	write(t, dir, "notes.md", "keep me\nhalf-written thought\n")     // modified
	write(t, dir, "draft.txt", "untracked idea\n")                   // untracked
	if err := os.Remove(filepath.Join(dir, "old.txt")); err != nil { // deleted
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "<missing>"
	}
	return string(data)
}

// Starting a turn must leave the user's branch, history, index and files
// exactly as they were: the snapshot lives under a hidden ref.
func TestBeginTurnLeavesTheRepoAlone(t *testing.T) {
	dir := userRepo(t)
	headBefore := git(t, dir, "rev-parse", "HEAD")
	statusBefore := git(t, dir, "status", "--porcelain")
	logBefore := git(t, dir, "log", "--oneline")

	g := NewGitService(dir)
	snap, err := g.BeginTurn(dir)
	if err != nil || snap == "" {
		t.Fatalf("BeginTurn = %q, %v", snap, err)
	}

	if got := git(t, dir, "rev-parse", "HEAD"); got != headBefore {
		t.Error("HEAD moved")
	}
	if got := git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "feature" {
		t.Errorf("branch changed to %s", got)
	}
	if got := git(t, dir, "status", "--porcelain"); got != statusBefore {
		t.Errorf("status changed:\nbefore:\n%s\nafter:\n%s", statusBefore, got)
	}
	if got := git(t, dir, "log", "--oneline"); got != logBefore {
		t.Errorf("history changed:\n%s", got)
	}
	if refs := git(t, dir, "for-each-ref", "--format=%(refname)", "refs/spinui/baseline/"); refs == "" {
		t.Error("no hidden snapshot ref was written")
	}
	// The snapshot holds the untracked file and the edit.
	if got := git(t, dir, "show", snap+":draft.txt"); got != "untracked idea" {
		t.Errorf("snapshot lost the untracked file: %q", got)
	}
}

func TestBeginTurnOnCleanRepoTakesNoSnapshot(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init")
	gitIdentity(t, dir)
	commitFile(t, dir, "a.txt", "a")
	snap, err := NewGitService(dir).BeginTurn(dir)
	if err != nil || snap != "" {
		t.Fatalf("clean repo: BeginTurn = %q, %v; want no snapshot", snap, err)
	}
}

// The agent's commit carries only the agent's change; the user's untouched
// pending work stays uncommitted. Undoing the turn removes the agent's work
// and brings the user's edit, untracked file and deletion back as they were.
func TestAgentTurnCommitAndUndo(t *testing.T) {
	dir := userRepo(t)
	headBefore := git(t, dir, "rev-parse", "HEAD")
	g := NewGitService(dir)
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}

	// The agent edits app.go and adds a file, then commits the step.
	write(t, dir, "app.go", "v2 by agent\n")
	write(t, dir, "feature.go", "new feature\n")
	if _, has, err := g.PrepareCommit(dir); err != nil || !has {
		t.Fatalf("PrepareCommit: has=%v err=%v", has, err)
	}
	hash, err := g.CommitStaged(dir, "agent: add feature")
	if err != nil || hash == "" {
		t.Fatalf("CommitStaged = %q, %v", hash, err)
	}

	committed := git(t, dir, "show", "--name-only", "--format=", hash)
	for _, want := range []string{"app.go", "feature.go"} {
		if !strings.Contains(committed, want) {
			t.Errorf("agent commit is missing %s:\n%s", want, committed)
		}
	}
	for _, mine := range []string{"notes.md", "draft.txt", "old.txt"} {
		if strings.Contains(committed, mine) {
			t.Errorf("agent commit swallowed the user's pending %s:\n%s", mine, committed)
		}
	}
	if status := git(t, dir, "status", "--porcelain"); !strings.Contains(status, "notes.md") || !strings.Contains(status, "draft.txt") {
		t.Errorf("user's pending work should still be uncommitted:\n%s", status)
	}

	// The user keeps typing after the turn; undo saves that too.
	write(t, dir, "notes.md", "keep me\nhalf-written thought\nmore since\n")

	if _, err := g.RollbackBefore(dir, hash); err != nil {
		t.Fatalf("RollbackBefore: %v", err)
	}

	if got := git(t, dir, "rev-parse", "HEAD"); got != headBefore {
		t.Error("undo did not return HEAD to where the user was")
	}
	if got := read(t, dir, "app.go"); got != "v1\n" {
		t.Errorf("agent's edit survived the undo: %q", got)
	}
	if got := read(t, dir, "feature.go"); got != "<missing>" {
		t.Errorf("agent's new file survived the undo: %q", got)
	}
	if got := read(t, dir, "notes.md"); got != "keep me\nhalf-written thought\n" {
		t.Errorf("user's pending edit was not restored: %q", got)
	}
	if got := read(t, dir, "draft.txt"); got != "untracked idea\n" {
		t.Errorf("user's untracked file was not restored: %q", got)
	}
	if got := read(t, dir, "old.txt"); got != "<missing>" {
		t.Errorf("user's deletion was not kept: %q", got)
	}
	if staged := git(t, dir, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("restored work should be unstaged, as before; staged:\n%s", staged)
	}
	status := git(t, dir, "status", "--porcelain")
	for _, want := range []string{"?? draft.txt", "M notes.md", "D old.txt"} {
		if !strings.Contains(status, want) {
			t.Errorf("status lacks %q:\n%s", want, status)
		}
	}

	// Nothing is lost: the state just before the undo is kept too.
	safety := git(t, dir, "for-each-ref", "--sort=-refname", "--count=1", "--format=%(objectname)", "refs/spinui/safety/")
	if safety == "" {
		t.Fatal("no safety snapshot before the undo")
	}
	if got := git(t, dir, "show", safety+":notes.md"); !strings.Contains(got, "more since") {
		t.Errorf("safety snapshot missed the edit made after the turn: %q", got)
	}
}

// When the agent edits a file the user had also changed, that file goes in
// the commit as it stands — there is no way to split one file's edits.
func TestAgentCommitKeepsFilesBothTouched(t *testing.T) {
	dir := userRepo(t)
	g := NewGitService(dir)
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "notes.md", "keep me\nhalf-written thought\nagent addition\n")
	if _, _, err := g.PrepareCommit(dir); err != nil {
		t.Fatal(err)
	}
	hash, err := g.CommitStaged(dir, "agent: extend notes")
	if err != nil || hash == "" {
		t.Fatalf("CommitStaged = %q, %v", hash, err)
	}
	if committed := git(t, dir, "show", "--name-only", "--format=", hash); !strings.Contains(committed, "notes.md") {
		t.Fatalf("a file the agent changed must be committed:\n%s", committed)
	}
}
