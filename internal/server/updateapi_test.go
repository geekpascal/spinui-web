package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateAPIForASourceBuildNeverCallsGitHub(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "")
	old := Version
	Version = "5ca97f4" // built from source: no automatic check, no notice
	t.Cleanup(func() { Version = old })
	s := New("0")

	rec := httptest.NewRecorder()
	s.handleUpdate(rec, httptest.NewRequest(http.MethodGet, "/api/update", nil))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}
	if got["sourceBuild"] != true || got["notify"] != false || got["latest"] != "" || got["enabled"] != true {
		t.Fatalf("status = %v", got)
	}
}

func TestUpdateAPIRefusesAnInstallWithoutAVersion(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	s := New("0")
	for _, body := range []string{``, `{}`, `{"version":""}`} {
		rec := httptest.NewRecorder()
		s.handleUpdate(rec, httptest.NewRequest(http.MethodPost, "/api/update", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST %q: %d %s", body, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	s.handleUpdate(rec, httptest.NewRequest(http.MethodDelete, "/api/update", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE: %d", rec.Code)
	}
}

func TestUpdateSettingsSwitchIsSaved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "")
	s := New("0")

	rec := httptest.NewRecorder()
	s.handleUpdateSettings(rec, httptest.NewRequest(http.MethodPost, "/api/update/settings", strings.NewReader(`{"enabled":false}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	saved, _ := os.ReadFile(filepath.Join(dir, ".env"))
	if !strings.Contains(string(saved), "SPINUI_NO_UPDATE_CHECK=1") {
		t.Fatalf("setting not saved: %q", saved)
	}

	rec = httptest.NewRecorder()
	s.handleUpdateSettings(rec, httptest.NewRequest(http.MethodPost, "/api/update/settings", strings.NewReader(`{"enabled":true}`)))
	saved, _ = os.ReadFile(filepath.Join(dir, ".env"))
	if rec.Code != http.StatusOK || strings.Contains(string(saved), "SPINUI_NO_UPDATE_CHECK") {
		t.Fatalf("on: %d %s, file %q", rec.Code, rec.Body, saved)
	}
}

func TestRestartEndpoint(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	s := New("0")
	post := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.handleRestart(rec, httptest.NewRequest(http.MethodPost, "/api/restart", nil))
		return rec
	}

	// Without the CLI's hook (e.g. embedded in tests) it refuses.
	if rec := post(); rec.Code != http.StatusNotImplemented {
		t.Fatalf("no hook: %d", rec.Code)
	}

	restarted := make(chan struct{}, 1)
	s.OnRestartRequest(func() { restarted <- struct{}{} })

	// Never while an agent is working.
	release := holdRun(t, s, "busy", "agent-1", "", "")
	if rec := post(); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "agent is still working") {
		t.Fatalf("running agent: %d %s", rec.Code, rec.Body)
	}
	select {
	case <-restarted:
		t.Fatal("restarted while an agent was running")
	case <-time.After(400 * time.Millisecond):
	}

	release()
	if rec := post(); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"restarting":true`) {
		t.Fatalf("idle: %d %s", rec.Code, rec.Body)
	}
	select {
	case <-restarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the restart hook was not called")
	}

	rec := httptest.NewRecorder()
	s.handleRestart(rec, httptest.NewRequest(http.MethodGet, "/api/restart", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", rec.Code)
	}
}

// The IDE installs releases by itself, but only as a release build with
// auto-update on; a source build never replaces itself.
func TestAutoUpdateRunsOnlyForReleases(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "")
	t.Setenv("SPINUI_NO_AUTO_UPDATE", "")
	// Today's saved answer: up to date, so nothing asks GitHub.
	saved := `{"checkedAt":"` + time.Now().UTC().Format(time.RFC3339) + `","latest":"v0.1.0","url":""}`
	if err := os.WriteFile(filepath.Join(dir, "update-check.json"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	old := Version
	t.Cleanup(func() { Version = old })

	Version = "5ca97f4"
	s := New("0")
	s.startAutoUpdate()
	if s.stopAutoUpdate != nil {
		t.Fatal("a source build started installing updates")
	}

	Version = "v0.1.0"
	t.Setenv("SPINUI_NO_AUTO_UPDATE", "1")
	s = New("0")
	s.startAutoUpdate()
	if s.stopAutoUpdate != nil {
		t.Fatal("SPINUI_NO_AUTO_UPDATE=1 should leave installing to the user")
	}

	t.Setenv("SPINUI_NO_AUTO_UPDATE", "")
	s = New("0")
	s.startAutoUpdate()
	if s.stopAutoUpdate == nil {
		t.Fatal("a release build should look for updates to install")
	}
	s.stopAutoUpdate()

	rec := httptest.NewRecorder()
	s.handleUpdate(rec, httptest.NewRequest(http.MethodGet, "/api/update", nil))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got["auto"] != true {
		t.Fatalf("GET /api/update = %s; want auto: true", rec.Body)
	}
}
