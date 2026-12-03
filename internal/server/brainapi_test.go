package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBrainAPILifecycle(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	srv := New("0")
	session := "brain-api-test-" + t.Name()
	reg, err := srv.getRegistry(session)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())

	projDir, err := reg.ProjectAbsPath("myapp")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// GET initially returns 0 filled docs.
	req := httptest.NewRequest(http.MethodGet, "/api/brain?session="+session+"&project=myapp", nil)
	rec := httptest.NewRecorder()
	srv.handleBrain(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", rec.Code, rec.Body.String())
	}
	var snap struct {
		FilledCount int `json:"filledCount"`
		TotalCount  int `json:"totalCount"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.FilledCount != 0 || snap.TotalCount != 8 {
		t.Fatalf("unexpected initial counts: %+v", snap)
	}

	// POST template seeds design.md.
	req = httptest.NewRequest(http.MethodPost, "/api/brain?session="+session+"&project=myapp",
		bytes.NewBufferString(`{"doc":"design","action":"template"}`))
	rec = httptest.NewRecorder()
	srv.handleBrain(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST template status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".spinui", "design.md")); err != nil {
		t.Fatalf("expected .spinui/design.md on disk: %v", err)
	}

	// PUT rejects secrets.
	req = httptest.NewRequest(http.MethodPut, "/api/brain?session="+session+"&project=myapp",
		bytes.NewBufferString(`{"doc":"notes","content":"token sk-1234567890abcdef123456"}`))
	rec = httptest.NewRecorder()
	srv.handleBrain(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on secret PUT, got %d", rec.Code)
	}

	// PUT saves custom content.
	req = httptest.NewRequest(http.MethodPut, "/api/brain?session="+session+"&project=myapp",
		bytes.NewBufferString(`{"doc":"arch","content":"# Arch\nPlain HTML + CSS + JS"}`))
	rec = httptest.NewRecorder()
	srv.handleBrain(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", rec.Code, rec.Body.String())
	}

	// DELETE clears arch.md.
	req = httptest.NewRequest(http.MethodDelete, "/api/brain?session="+session+"&project=myapp",
		bytes.NewBufferString(`{"doc":"arch"}`))
	rec = httptest.NewRecorder()
	srv.handleBrain(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".spinui", "arch.md")); !os.IsNotExist(err) {
		t.Fatalf("expected .spinui/arch.md deleted, err=%v", err)
	}
}
