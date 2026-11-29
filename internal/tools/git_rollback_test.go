package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRollbackResetHardMovesHEAD(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "first")

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "second")

	// Create an untracked file that should be removed by git clean -fd
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("untracked"), 0o644); err != nil {
		t.Fatal(err)
	}

	firstHash := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD~1")))
	g := NewGitService(dir)

	head, err := g.Rollback(dir, firstHash)
	if err != nil {
		t.Fatalf("Rollback() error: %v", err)
	}
	if head != firstHash {
		t.Fatalf("Rollback() head = %q, want %q", head, firstHash)
	}

	data, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "v1" {
		t.Fatalf("file content = %q, want v1", string(data))
	}

	if _, err := os.Stat(filepath.Join(dir, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("untracked file b.txt was not removed by rollback")
	}

	commits, err := g.Log(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 {
		t.Fatalf("Log() len = %d, want 1 commit after rollback", len(commits))
	}
	if commits[0].FullHash != firstHash {
		t.Fatalf("Log()[0] = %q, want %q", commits[0].FullHash, firstHash)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v — %s", args, err, string(out))
	}
}

func runGitOutput(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v", args, err)
	}
	return out
}

// File history's restore must not commit the user's work on their branch: it
// saves it under refs/spinui/safety/ instead, where it can be brought back.
func TestRestoreSavesWorkWithoutCommitting(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "a.txt", "v1\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "first")
	first := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))
	writeFile(t, dir, "a.txt", "v2\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "second")
	second := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))

	// The user's work in progress: an edit and a new file, neither committed.
	writeFile(t, dir, "a.txt", "v2\nmy unsaved edit\n")
	writeFile(t, dir, "notes.md", "draft notes\n")

	g := NewGitService(dir)
	head, saved, err := g.Restore(dir, first)
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}
	if head != first || readFile(t, dir, "a.txt") != "v1\n" {
		t.Fatalf("not restored: head=%s a.txt=%q", head, readFile(t, dir, "a.txt"))
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.md")); !os.IsNotExist(err) {
		t.Fatal("untracked notes.md should be gone from the working tree")
	}

	// No commit on any branch: only "first" remains, and nothing was added.
	branchLog := strings.Fields(string(runGitOutput(t, dir, "log", "--branches", "--format=%H")))
	if len(branchLog) != 1 || branchLog[0] != first {
		t.Fatalf("branch history changed: %v", branchLog)
	}

	// The work is saved under a safety ref, on top of the old branch tip.
	refs := string(runGitOutput(t, dir, "for-each-ref", "--format=%(objectname)", "refs/spinui/safety/"))
	if saved == "" || !strings.Contains(refs, saved) {
		t.Fatalf("snapshot %q not under refs/spinui/safety/: %q", saved, refs)
	}
	if parent := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", saved+"^"))); parent != second {
		t.Fatalf("snapshot parent = %s, want the old tip %s", parent, second)
	}

	// And it comes back with one checkout.
	runGit(t, dir, "checkout", saved, "--", "a.txt", "notes.md")
	if readFile(t, dir, "a.txt") != "v2\nmy unsaved edit\n" || readFile(t, dir, "notes.md") != "draft notes\n" {
		t.Fatal("uncommitted work was not recoverable from the snapshot")
	}
}

// With nothing uncommitted, the commits a restore drops still stay reachable.
func TestRestoreOfACleanTreeKeepsDroppedCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "a.txt", "v1\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "first")
	first := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))
	writeFile(t, dir, "a.txt", "v2\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "second")
	second := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))

	_, saved, err := NewGitService(dir).Restore(dir, first)
	if err != nil {
		t.Fatal(err)
	}
	if saved != second {
		t.Fatalf("saved = %s, want the dropped tip %s", saved, second)
	}
	if refs := string(runGitOutput(t, dir, "for-each-ref", "--format=%(objectname)", "refs/spinui/safety/")); !strings.Contains(refs, second) {
		t.Fatalf("dropped commit not kept under refs/spinui/safety/: %q", refs)
	}
}

// A restore that can't run changes nothing at all: no commit, no snapshot.
// (The old code committed the user's work first and then failed, leaving a
// stray "baseline" commit on their branch.)
func TestFailedRestoreChangesNothing(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "a.txt", "v1\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "first")
	before := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))
	writeFile(t, dir, "a.txt", "v1\nunsaved\n")

	if _, _, err := NewGitService(dir).Restore(dir, "0123456789abcdef0123456789abcdef01234567"); err == nil {
		t.Fatal("restoring to an unknown commit should fail")
	}
	if after := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD"))); after != before {
		t.Fatalf("HEAD moved from %s to %s", before, after)
	}
	if readFile(t, dir, "a.txt") != "v1\nunsaved\n" {
		t.Fatal("the user's uncommitted edit was touched")
	}
	if refs := strings.TrimSpace(string(runGitOutput(t, dir, "for-each-ref", "refs/spinui/"))); refs != "" {
		t.Fatalf("a failed restore left refs behind: %q", refs)
	}
}
