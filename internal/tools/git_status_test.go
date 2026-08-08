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
