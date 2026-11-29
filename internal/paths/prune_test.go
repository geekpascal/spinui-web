package paths

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// setupDataRoot points DataRoot at a temp dir for the duration of a test.
func setupDataRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", root)
	return root
}

// makeSession builds root/<id>/<project>/index.html and back-dates every entry
// in the tree, so the only thing distinguishing a stale session from a live one
// is the timestamp the test sets.
func makeSession(t *testing.T, root, id string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(root, id)
	project := filepath.Join(dir, "app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file := filepath.Join(project, "index.html")
	if err := os.WriteFile(file, []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	when := time.Now().Add(-age)
	for _, p := range []string{file, project, dir} {
		if err := os.Chtimes(p, when, when); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}
	return dir
}

// The regression this whole change exists for: a session whose own directory
// mtime is old but which contains a file edited today must survive. On most
// filesystems a directory's mtime does not move when a file inside a
// subdirectory is written, so this is the everyday case of working on one
// project for longer than the retention window.
func TestPruneKeepsSessionWithRecentlyEditedFile(t *testing.T) {
	root := setupDataRoot(t)
	dir := makeSession(t, root, "live-session", 30*24*time.Hour)

	// The workspace dir still looks 30 days old; the file inside is current.
	now := time.Now()
	if err := os.Chtimes(filepath.Join(dir, "app", "index.html"), now, now); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	pruned, err := PruneOldSessions(7)
	if err != nil {
		t.Fatalf("PruneOldSessions() error: %v", err)
	}
	if len(pruned) != 0 {
		t.Errorf("deleted an actively-used session: %v", pruned)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("session directory was removed: %v", err)
	}
}

func TestPruneRemovesGenuinelyStaleSession(t *testing.T) {
	root := setupDataRoot(t)
	dir := makeSession(t, root, "stale-session", 30*24*time.Hour)

	pruned, err := PruneOldSessions(7)
	if err != nil {
		t.Fatalf("PruneOldSessions() error: %v", err)
	}
	if len(pruned) != 1 || pruned[0] != "stale-session" {
		t.Errorf("pruned = %v, want [stale-session]", pruned)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("stale session still on disk")
	}
}

// Opened folders live on the user's own disk. Deleting the session drops the
// only record of the link, so a session holding mounts is never pruned.
func TestPruneSkipsSessionWithMounts(t *testing.T) {
	root := setupDataRoot(t)
	dir := makeSession(t, root, "mounted-session", 30*24*time.Hour)

	mounts := filepath.Join(dir, ".mounts.json")
	if err := os.WriteFile(mounts, []byte(`{"mounts":[]}`), 0o644); err != nil {
		t.Fatalf("write mounts: %v", err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	_ = os.Chtimes(mounts, old, old)
	_ = os.Chtimes(dir, old, old)

	pruned, err := PruneOldSessions(7)
	if err != nil {
		t.Fatalf("PruneOldSessions() error: %v", err)
	}
	if len(pruned) != 0 {
		t.Errorf("pruned a session with opened folders: %v", pruned)
	}
}

func TestPruneDisabledByNonPositiveRetention(t *testing.T) {
	root := setupDataRoot(t)
	dir := makeSession(t, root, "ancient", 365*24*time.Hour)

	pruned, err := PruneOldSessions(0)
	if err != nil {
		t.Fatalf("PruneOldSessions() error: %v", err)
	}
	if len(pruned) != 0 {
		t.Errorf("pruned with retention disabled: %v", pruned)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("session deleted with pruning disabled: %v", err)
	}
}

func TestRetentionDays(t *testing.T) {
	tests := map[string]int{
		"":        0,
		"14":      14,
		"0":       0,
		"-1":      -1,
		"garbage": 0,
	}
	for raw, want := range tests {
		t.Run("env="+raw, func(t *testing.T) {
			t.Setenv("SPINUI_RETENTION_DAYS", raw)
			if got := RetentionDays(); got != want {
				t.Errorf("RetentionDays() = %d, want %d", got, want)
			}
		})
	}
}
