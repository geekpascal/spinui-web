package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
