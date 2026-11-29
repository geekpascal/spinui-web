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
