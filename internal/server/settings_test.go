package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/tools"
)

func TestProviderKeyIsSavedPrivatelyAndNeverReturned(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	s := New("0")

	rec := httptest.NewRecorder()
	s.handleProviderKey(rec, httptest.NewRequest(http.MethodPost, "/api/settings/provider-key",
		strings.NewReader(`{"provider":"anthropic","apiKey":"sk-ant-secret-999"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "sk-ant-secret-999") {
		t.Fatal("the provider key was echoed back to the browser")
	}
	if got := os.Getenv("ANTHROPIC_API_KEY"); got != "sk-ant-secret-999" {
		t.Fatalf("ANTHROPIC_API_KEY = %q, want saved key", got)
	}
	info, err := os.Stat(filepath.Join(dir, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings file missing or not private: %v %v", err, info)
	}

	rec = httptest.NewRecorder()
	s.handleProviderKey(rec, httptest.NewRequest(http.MethodDelete, "/api/settings/provider-key?provider=anthropic", nil))
	if rec.Code != http.StatusOK || os.Getenv("ANTHROPIC_API_KEY") != "" {
		t.Fatalf("remove: %d env=%q", rec.Code, os.Getenv("ANTHROPIC_API_KEY"))
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".env"))
	if strings.Contains(string(data), "ANTHROPIC_API_KEY") {
		t.Fatal("removed provider key is still in the settings file")
	}

	// Rejects unknown or keyless providers and whitespace keys.
	for _, body := range []string{
		`{"provider":"local","apiKey":"abc"}`,
		`{"provider":"unknown","apiKey":"abc"}`,
		`{"provider":"anthropic","apiKey":"has space"}`,
	} {
		rec = httptest.NewRecorder()
		s.handleProviderKey(rec, httptest.NewRequest(http.MethodPost, "/api/settings/provider-key", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, want 400", body, rec.Code)
		}
	}
}

func TestWebSearchKeyIsSavedPrivatelyAndNeverReturned(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("TAVILY_API_KEY", "")
	s := New("0")

	rec := httptest.NewRecorder()
	s.handleWebSearchKey(rec, httptest.NewRequest(http.MethodPost, "/api/settings/websearch", strings.NewReader(`{"apiKey":"tvly-secret-123"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "tvly-secret-123") {
		t.Fatal("the key was echoed back to the browser")
	}
	if !tools.WebSearchConfigured() {
		t.Fatal("web search should be on right after saving")
	}
	info, err := os.Stat(filepath.Join(dir, ".env"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings file missing or not private: %v %v", err, info)
	}

	rec = httptest.NewRecorder()
	s.handleWebSearchKey(rec, httptest.NewRequest(http.MethodDelete, "/api/settings/websearch", nil))
	if rec.Code != http.StatusOK || tools.WebSearchConfigured() {
		t.Fatalf("remove: %d webSearch=%v", rec.Code, tools.WebSearchConfigured())
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".env"))
	if strings.Contains(string(data), "TAVILY_API_KEY") {
		t.Fatal("removed key is still in the settings file")
	}
}

func TestWebSearchToolFollowsTheKey(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := tools.NewRegistry("websearch-test")
	if err != nil {
		t.Fatal(err)
	}
	has := func() bool {
		for _, d := range reg.Definitions() {
			if fn, _ := d["function"].(map[string]any); fn["name"] == "web_search" {
				return true
			}
		}
		return false
	}
	t.Setenv("TAVILY_API_KEY", "")
	if has() {
		t.Fatal("web_search offered without a key")
	}
	t.Setenv("TAVILY_API_KEY", "tvly-x")
	if !has() {
		t.Fatal("web_search not offered once a key exists")
	}
}
