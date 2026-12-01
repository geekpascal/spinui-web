package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
)

func TestFileOpsSecurityGuards(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-fileops"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(sessionDir, "app")
	subDir := filepath.Join(projDir, "src")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "main.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New("0")

	// 1. Rename traversal via newName must be rejected.
	for _, bad := range []string{"../escape.js", "../../pwned", "a/b.js", "..", "."} {
		body := `{"sessionId":"` + sessionID + `","project":"app","path":"src/main.js","newName":"` + bad + `"}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/project/file/rename", bytes.NewBufferString(body))
		s.handleFileRename(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("rename newName=%q status = %d, want 400 (body=%s)", bad, rec.Code, rec.Body.String())
		}
	}

	// 2. Deleting the project root via empty or "." path must be rejected.
	for _, bad := range []string{"", ".", "/"} {
		body := `{"sessionId":"` + sessionID + `","project":"app","path":"` + bad + `"}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/api/project/file/delete", bytes.NewBufferString(body))
		s.handleFileDelete(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("delete path=%q status = %d, want 400", bad, rec.Code)
		}
	}
	if _, err := os.Stat(projDir); err != nil {
		t.Fatalf("project directory should still exist after rejected delete: %v", err)
	}

	// 3. Moving a folder into a subdirectory of itself must be rejected.
	moveBody := `{"sessionId":"` + sessionID + `","project":"app","path":"src","newPath":"src/nested/src"}`
	rec := httptest.NewRecorder()
	s.handleFileMove(rec, httptest.NewRequest(http.MethodPost, "/api/project/file/move", bytes.NewBufferString(moveBody)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("move-into-self status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// 4. Legitimate rename inside same dir still succeeds.
	okBody := `{"sessionId":"` + sessionID + `","project":"app","path":"src/main.js","newName":"index.js"}`
	rec = httptest.NewRecorder()
	s.handleFileRename(rec, httptest.NewRequest(http.MethodPatch, "/api/project/file/rename", bytes.NewBufferString(okBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid rename status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(subDir, "index.js")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
}
