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
