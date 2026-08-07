package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUniqueProjectName(t *testing.T) {
	dir := t.TempDir()
	w := &Workspace{Root: dir, rootAbs: dir}

	if err := os.MkdirAll(filepath.Join(dir, "todo-app"), 0o755); err != nil {
		t.Fatal(err)
	}

	if got := w.UniqueProjectName("todo-app"); got != "todo-app-2" {
		t.Fatalf("expected todo-app-2, got %q", got)
	}
	if got := w.UniqueProjectName("todo-app"); got != "todo-app-2" {
		t.Fatalf("expected todo-app-2 again, got %q", got)
	}
	if got := w.UniqueProjectName("new-app"); got != "new-app" {
		t.Fatalf("expected new-app, got %q", got)
	}
}
