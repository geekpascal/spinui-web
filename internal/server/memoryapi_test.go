package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/memory"
	"spinui/internal/paths"
)

// The Memory panel adds the user's own notes, edits and pins them, and
// forgets one by id.
func TestMemoryAPIAddEditPinForget(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-memory"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sessionDir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := New("0")
	url := "/api/memory?session=" + sessionID + "&project=app"
	call := func(method, body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handleMemory(rec, httptest.NewRequest(method, url, bytes.NewBufferString(body)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	code, out := call(http.MethodPost, `{"text":"Use pnpm, not npm."}`)
	if code != http.StatusOK {
		t.Fatalf("add: %d %v", code, out)
	}
	added := out["lesson"].(map[string]any)
	id := added["id"].(string)
	if id == "" || added["source"] != memory.SourceYou || added["kind"] != "preference" {
		t.Fatalf("added note: %v", added)
	}
	if code, _ := call(http.MethodPost, `{"text":"token ghp_abcdefghijklmnopqrstuvwxyz0123"}`); code != http.StatusBadRequest {
		t.Fatalf("a credential was saved: %d", code)
	}

	code, out = call(http.MethodPatch, `{"id":"`+id+`","text":"Use pnpm, never npm or yarn.","pinned":true}`)
	if code != http.StatusOK {
		t.Fatalf("edit: %d %v", code, out)
	}
	if l := out["lesson"].(map[string]any); l["text"] != "Use pnpm, never npm or yarn." || l["pinned"] != true || l["id"] != id {
		t.Fatalf("edited note: %v", l)
	}

	code, out = call(http.MethodGet, "")
	if code != http.StatusOK || out["count"].(float64) != 1 {
		t.Fatalf("list: %d %v", code, out)
	}

	if code, _ := call(http.MethodDelete, `{"id":"`+id+`"}`); code != http.StatusOK {
		t.Fatalf("forget: %d", code)
	}
	if code, _ := call(http.MethodDelete, `{"id":"`+id+`"}`); code != http.StatusNotFound {
		t.Fatalf("forgetting twice: %d", code)
	}
	data, _ := os.ReadFile(filepath.Join(sessionDir, "app", ".spinui", "memory.json"))
	if strings.Contains(string(data), "pnpm") {
		t.Fatalf("the note is still on disk: %s", data)
	}
}
