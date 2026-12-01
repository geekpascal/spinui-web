package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeNested(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A repo covering the cases the explorer has to decorate: a plain edit, an
// untracked file nested inside an untracked directory, a delete, and a rename.
func newStatusRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")

	writeNested(t, dir, "kept.txt", "one\n")
	writeNested(t, dir, "edited.txt", "one\n")
	writeNested(t, dir, "gone.txt", "one\n")
	writeNested(t, dir, "src/old-name.js", "export const a = 1;\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-qm", "initial")

	writeNested(t, dir, "edited.txt", "one\ntwo\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "mv", "src/old-name.js", "src/new-name.js")
	// Untracked files nested inside an untracked directory.
	writeNested(t, dir, "fresh/deep/added.txt", "new\n")

	return dir
}

func TestStatusMapDecoratesEachChangedFile(t *testing.T) {
	dir := newStatusRepo(t)

	status, err := NewGitService(dir).StatusMap(dir)
	if err != nil {
		t.Fatalf("StatusMap: %v", err)
	}

	want := map[string]string{
		"edited.txt":           "M",
		"gone.txt":             "D",
		"src/new-name.js":      "U",
		"fresh/deep/added.txt": "U",
	}
	for path, state := range want {
		if got := status[path]; got != state {
			t.Errorf("status[%q] = %q, want %q\nfull status: %v", path, got, state, status)
		}
	}
	if _, ok := status["kept.txt"]; ok {
		t.Errorf("unmodified file should carry no state, got %q", status["kept.txt"])
	}
	// A rename must not leak git's "old -> new" arrow syntax as a path.
	for path := range status {
		if len(path) > 0 && (path[len(path)-1] == '/' || contains(path, " -> ")) {
			t.Errorf("unusable path in status map: %q (full: %v)", path, status)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// A project can be a folder inside a larger repository. Its status keys and
// RestoreFile paths are relative to the project folder, like the explorer's,
// and nothing outside the folder shows up or can be read.
func TestStatusMapAndRestoreFileInSubfolderOfRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Test")
	writeNested(t, repo, "README.md", "root\n")
	writeNested(t, repo, "outside.txt", "one\n")
	writeNested(t, repo, "app/README.md", "app\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-qm", "initial")
	writeNested(t, repo, "app/README.md", "app, edited\n")
	writeNested(t, repo, "app/new.txt", "new\n")
	writeNested(t, repo, "outside.txt", "one, edited\n")

	project := filepath.Join(repo, "app")
	g := NewGitService(repo)

	status, err := g.StatusMap(project)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"README.md": "M", "new.txt": "U"}
	if len(status) != len(want) {
		t.Fatalf("status = %v, want %v", status, want)
	}
	for path, state := range want {
		if status[path] != state {
			t.Fatalf("status[%q] = %q, want %q (full: %v)", path, status[path], state, status)
		}
	}

	got, err := g.RestoreFile(project, "HEAD", "README.md")
	if err != nil || got != "app\n" {
		t.Fatalf("RestoreFile(README.md) = %q, %v; want the project's own copy", got, err)
	}
	if got, err := g.RestoreFile(project, "HEAD", "outside.txt"); err == nil {
		t.Fatalf("RestoreFile read a file outside the project: %q", got)
	}
}
