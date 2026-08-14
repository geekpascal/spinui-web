package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
)

func TestHandleProjectDeleteRemovesFolder(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-del"
	project := "old-app"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "index.html"), []byte("<html></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Read-only files are a common Windows delete failure (.git objects).
	readonly := filepath.Join(root, "locked.txt")
	if err := os.WriteFile(readonly, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}

	s := &Server{devServers: newDevServerBroker()}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/project?session="+sessionID+"&project="+project, nil)
	s.handleProjectDelete(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true {
		t.Fatalf("body = %#v", body)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("project folder still exists: %v", err)
	}
}

func TestRemoveAllBestEffortClearsReadOnlyTree(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "ro.txt")
	if err := os.WriteFile(file, []byte("keep"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := removeAllBestEffort(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("dir still exists: %v", err)
	}
}
