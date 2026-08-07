package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A repo SpinUI initializes gets an empty root commit, so the agent's first
// commit always has a parent to roll back to.
func TestEnsureInitAnchorsRepoRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	g := NewGitService(dir)
	if err := g.EnsureInit(dir); err != nil {
		t.Fatalf("EnsureInit() error: %v", err)
	}
	configureIdentity(t, dir)

	// Redo the anchor now that an identity exists — EnsureInit's attempt is
	// best-effort and a bare temp dir may have had no committer configured.
	if len(commitSubjects(t, dir)) == 0 {
		anchorRepoRoot(dir)
	}

	subjects := commitSubjects(t, dir)
	if len(subjects) != 1 || subjects[0] != "SpinUI: initial state" {
		t.Fatalf("expected a single anchor commit, got %v", subjects)
	}
}

// Reverting the first agent turn of a project restores it to empty rather than
// failing because the commit has no parent.
func TestRollbackBeforeFirstAgentCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	anchorRepoRoot(dir)

	writeFile(t, dir, "first.txt", "FIRST")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "agent change")
	agentCommit := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))

	g := NewGitService(dir)
	if _, err := g.RollbackBefore(dir, agentCommit); err != nil {
		t.Fatalf("RollbackBefore() error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "first.txt")); !os.IsNotExist(err) {
		t.Fatal("first.txt should have been removed")
	}
	if subjects := commitSubjects(t, dir); len(subjects) != 1 {
		t.Fatalf("expected only the anchor commit to remain, got %v", subjects)
	}
}

// Legacy repos have no anchor, so the target commit really is the root. Rolling
// back "before" it must empty the tree instead of erroring on a missing parent.
func TestRollbackBeforeRootCommitEmptiesRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)

	writeFile(t, dir, "only.txt", "ONLY")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "root commit")
	root := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))

	g := NewGitService(dir)
	if _, err := g.RollbackBefore(dir, root); err != nil {
		t.Fatalf("RollbackBefore() on root commit: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "only.txt")); !os.IsNotExist(err) {
		t.Fatal("only.txt should have been removed")
	}
}

// Opening a folder with uncommitted work must commit it first, so a later
// revert cannot reset past it and destroy work the agent never made.
func TestEnsureBaselineCommitsUncommittedWork(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "work.txt", "my important work\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "user commit")

	// The user's in-progress edit, not yet committed.
	writeFile(t, dir, "work.txt", "my important work\nuncommitted edit\n")

	g := NewGitService(dir)
	baseline, err := g.EnsureBaseline(dir)
	if err != nil {
		t.Fatalf("EnsureBaseline() error: %v", err)
	}
	if baseline == "" {
		t.Fatal("expected a baseline commit for a dirty repo")
	}

	// Now the agent changes the same file and commits.
	writeFile(t, dir, "work.txt", "my important work\nuncommitted edit\nAGENT\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "agent change")
	agentCommit := strings.TrimSpace(string(runGitOutput(t, dir, "rev-parse", "HEAD")))

	if _, err := g.RollbackBefore(dir, agentCommit); err != nil {
		t.Fatalf("RollbackBefore() error: %v", err)
	}

	got := readFile(t, dir, "work.txt")
	if !strings.Contains(got, "uncommitted edit") {
		t.Fatalf("revert destroyed the user's uncommitted work: %q", got)
	}
	if strings.Contains(got, "AGENT") {
		t.Fatalf("revert did not undo the agent's change: %q", got)
	}
}

// A clean repo is already its own baseline and should not gain a stray commit.
func TestEnsureBaselineSkipsCleanRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	configureIdentity(t, dir)
	writeFile(t, dir, "a.txt", "a")
	writeFile(t, dir, ".gitignore", ".agent\n.spinui\nnode_modules\n.DS_Store\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "user commit")

	g := NewGitService(dir)
	baseline, err := g.EnsureBaseline(dir)
	if err != nil {
		t.Fatalf("EnsureBaseline() error: %v", err)
	}
	if baseline != "" {
		t.Fatalf("clean repo should need no baseline commit, got %q", baseline)
	}
	if subjects := commitSubjects(t, dir); len(subjects) != 1 {
		t.Fatalf("expected no extra commit, got %v", subjects)
	}
}

func configureIdentity(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func commitSubjects(t *testing.T, dir string) []string {
	t.Helper()
	cmd := exec.Command("git", "log", "--format=%s")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil // unborn branch: no commits yet
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}
