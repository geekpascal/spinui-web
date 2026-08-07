package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataRootUsesEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dir)

	root, err := DataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != dir {
		t.Fatalf("DataRoot() = %q, want %q", root, dir)
	}
}

func TestSessionDirCreatesUnderDataRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", root)

	dir, err := SessionDir("abc-123")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "abc-123")
	if dir != want {
		t.Fatalf("SessionDir() = %q, want %q", dir, want)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("session dir not created: %v", err)
	}
}

func TestSanitizeSessionID(t *testing.T) {
	if got := SanitizeSessionID("bad id!"); got != "badid" {
		t.Fatalf("got %q", got)
	}
}
