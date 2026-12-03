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

func TestBrainSkillsAPILifecycle(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	srv := New("0")
	session := "brain-skills-api-" + t.Name()
	reg, err := srv.getRegistry(session)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())

	projDir, err := reg.ProjectAbsPath("studio")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// PUT rejects credentials.
	req := httptest.NewRequest(http.MethodPut, "/api/brain/skills?session="+session+"&project=studio",
		bytes.NewBufferString(`{"name":"bad","description":"Bad","body":"ghp_abcdefghijklmnopqrstuvwxyz0123"}`))
	rec := httptest.NewRecorder()
	srv.handleBrainSkills(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on secret PUT, got %d: %s", rec.Code, rec.Body.String())
	}

	// PUT creates a project skill.
	req = httptest.NewRequest(http.MethodPut, "/api/brain/skills?session="+session+"&project=studio",
		bytes.NewBufferString(`{"name":"page-craft","description":"Build clean landing pages.","triggers":["landing","hero"],"body":"# Page Craft\nFollow design.md"}`))
	rec = httptest.NewRecorder()
	srv.handleBrainSkills(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d: %s", rec.Code, rec.Body.String())
	}

	// GET with name returns instructions body.
	req = httptest.NewRequest(http.MethodGet, "/api/brain/skills?session="+session+"&project=studio&name=page-craft", nil)
	rec = httptest.NewRecorder()
	srv.handleBrainSkills(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET detail status = %d: %s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Body != "# Page Craft\nFollow design.md" {
		t.Fatalf("unexpected body: %q", detail.Body)
	}

	// POST installs from a local skill directory into .spinui/skills/.
	src := filepath.Join(t.TempDir(), "icon-pack")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("---\nname: icon-pack\ndescription: Pick crisp icons\n---\n\nUse Lucide.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := json.Marshal(map[string]string{"source": src})
	req = httptest.NewRequest(http.MethodPost, "/api/brain/skills?session="+session+"&project=studio", bytes.NewReader(bodyBytes))
	rec = httptest.NewRecorder()
	srv.handleBrainSkills(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST install status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".spinui", "skills", "icon-pack", "SKILL.md")); err != nil {
		t.Fatalf("expected installed project skill on disk: %v", err)
	}

	// DELETE removes a project skill via /api/brain/skills.
	req = httptest.NewRequest(http.MethodDelete, "/api/brain/skills?session="+session+"&project=studio",
		bytes.NewBufferString(`{"name":"page-craft"}`))
	rec = httptest.NewRecorder()
	srv.handleBrainSkills(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".spinui", "skills", "page-craft")); !os.IsNotExist(err) {
		t.Fatalf("expected page-craft deleted, err=%v", err)
	}

	// DELETE via /api/skills?scope=project removes icon-pack too.
	req = httptest.NewRequest(http.MethodDelete, "/api/skills?session="+session+"&project=studio&name=icon-pack&scope=project", nil)
	rec = httptest.NewRecorder()
	srv.handleSkills(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/skills scope=project status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, ".spinui", "skills", "icon-pack")); !os.IsNotExist(err) {
		t.Fatalf("expected icon-pack deleted, err=%v", err)
	}
}
