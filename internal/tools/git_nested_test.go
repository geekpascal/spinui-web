package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A folder inside the project that is a git repository of its own with no
// commit yet (an "Untitled" folder someone ran git init in) made every
// `git add -A` fail, so the turn's snapshot and the agent's commit failed
// with it. They now leave such folders out and carry on.
func TestEmptyNestedRepositoriesDontStopSnapshotsOrCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "a.txt", "one")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "start")

	for _, nested := range []string{"Untitled", "Other Folder"} {
		if err := os.MkdirAll(filepath.Join(dir, nested), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, nested+"/inside.txt", "not ours")
		runGit(t, dir+"/"+nested, "init")
	}
	writeFile(t, dir, "a.txt", "two") // the user's uncommitted work

	g := NewGitService(dir)
	snap, err := g.BeginTurn(dir)
	if err != nil {
		t.Fatalf("snapshot failed: %v", err)
	}
	if snap == "" {
		t.Fatal("the snapshot should hold the change to a.txt")
	}
	files := string(runGitOutput(t, dir, "ls-tree", "-r", "--name-only", snap))
	if !strings.Contains(files, "a.txt") || strings.Contains(files, "Untitled") || strings.Contains(files, "Other Folder") {
		t.Fatalf("snapshot holds:\n%s", files)
	}

	writeFile(t, dir, "b.txt", "the agent's file")
	hash, err := g.Commit(dir, "agent change")
	if err != nil || hash == "" {
		t.Fatalf("commit failed: %q, %v", hash, err)
	}
	committed := string(runGitOutput(t, dir, "show", "--name-only", "--format=", hash))
	if !strings.Contains(committed, "b.txt") || strings.Contains(committed, "Untitled") {
		t.Fatalf("the commit holds:\n%s", committed)
	}
}

func TestAddAllStillReportsOtherErrors(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	if err := addAll(t.TempDir(), nil); err == nil { // not a repository
		t.Fatal("addAll outside a repository should fail")
	}
}
