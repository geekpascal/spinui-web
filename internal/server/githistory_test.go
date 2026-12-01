package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
	"spinui/internal/tools"
)

// A project opened from a folder inside a larger repository must diff against
// its own files at HEAD, not the repository root's, and must not reach files
// outside the folder.
func TestHandleGitDiffInSubfolderOfRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())

	repo := t.TempDir()
	runGitIn(t, repo, "init", "-q")
	runGitIn(t, repo, "config", "user.email", "test@example.com")
	runGitIn(t, repo, "config", "user.name", "Test")
	writeIn(t, repo, "README.md", "root readme\n")
	writeIn(t, repo, "secret.txt", "outside the project\n")
	writeIn(t, repo, "sub/README.md", "sub readme\n")
	runGitIn(t, repo, "add", ".")
	runGitIn(t, repo, "commit", "-qm", "initial")
	writeIn(t, repo, "sub/README.md", "sub readme, edited\n")

	sessionID := "sess-diff-sub"
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.MountProject("sub", filepath.Join(repo, "sub")); err != nil {
		t.Fatal(err)
	}
	s := New("0")

	get := func(path string) (int, map[string]any) {
		t.Helper()
		q := url.Values{"session": {sessionID}, "project": {"sub"}, "path": {path}}
		rec := httptest.NewRecorder()
		s.handleGitDiff(rec, httptest.NewRequest(http.MethodGet, "/api/git/diff?"+q.Encode(), nil))
		var payload map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		return rec.Code, payload
	}

	code, payload := get("README.md")
	if code != http.StatusOK {
		t.Fatalf("status = %d, body = %v", code, payload)
	}
	if payload["headContent"] != "sub readme\n" || payload["hasHead"] != true {
		t.Fatalf("README.md diffed against %q (hasHead %v), want the subfolder's own HEAD copy", payload["headContent"], payload["hasHead"])
	}
	if payload["status"] != "M" {
		t.Fatalf("status of the edited README.md = %q, want M", payload["status"])
	}

	code, payload = get("secret.txt")
	if code != http.StatusOK {
		t.Fatalf("status = %d, body = %v", code, payload)
	}
	if payload["hasHead"] != false || payload["headContent"] != "" {
		t.Fatalf("secret.txt outside the project was readable: %v", payload)
	}
}

func TestHandleGitDiffRejectsInvalidPathsAndHandlesNonGitProject(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-diff"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(sessionDir, "demo")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "index.html"), []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New("0")

	// Missing params -> 400
	rec := httptest.NewRecorder()
	s.handleGitDiff(rec, httptest.NewRequest(http.MethodGet, "/api/git/diff?session="+sessionID+"&project=demo", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing path status = %d, want 400", rec.Code)
	}

	// Path traversal -> 400
	rec = httptest.NewRecorder()
	s.handleGitDiff(rec, httptest.NewRequest(http.MethodGet, "/api/git/diff?session="+sessionID+"&project=demo&path=../../etc/passwd", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal path status = %d, want 400", rec.Code)
	}

	// Valid path in non-git project -> 200 with hasHead: false
	rec = httptest.NewRecorder()
	s.handleGitDiff(rec, httptest.NewRequest(http.MethodGet, "/api/git/diff?session="+sessionID+"&project=demo&path=index.html", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid path status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Project     string `json:"project"`
		Path        string `json:"path"`
		HasHead     bool   `json:"hasHead"`
		HeadContent string `json:"headContent"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Project != "demo" || payload.Path != "index.html" || payload.HasHead || payload.HeadContent != "" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}
