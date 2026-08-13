package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newFanOutTestRegistry(t *testing.T) (*Registry, string) {
	t.Helper()
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir, mounts: make(map[string]string)}
	r := &Registry{
		workspace:       ws,
		tools:           make(map[string]Tool),
		runProjectNames: make(map[string]string),
		undo:            NewUndoService(dir),
	}
	r.register(r.readFileTool())
	r.register(r.listDirTool())
	r.register(r.grepFilesTool())
	r.register(r.fanOutTool())
	r.register(r.exploreTool())
	return r, dir
}

func seedFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseSubCallsRejectsMutation(t *testing.T) {
	raw := []any{
		map[string]any{"name": "write_file", "args": map[string]any{"path": "a"}},
	}
	if _, err := parseSubCalls(raw, "calls"); err == nil {
		t.Fatal("expected mutation tool to be rejected")
	} else if !strings.Contains(err.Error(), "not a read-only tool") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseSubCallsAllowsReadOnly(t *testing.T) {
	raw := []any{
		map[string]any{"name": "read_file", "args": map[string]any{"path": "a/x"}},
		map[string]any{"name": "list_dir", "args": map[string]any{}},
	}
	calls, err := parseSubCalls(raw, "calls")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(calls))
	}
	if calls[1].argsJSON() != "{}" {
		t.Fatalf("empty args should normalize to {}, got %s", calls[1].argsJSON())
	}
}

func TestFanOutRunsReadsConcurrentlyAndMergesInOrder(t *testing.T) {
	r, dir := newFanOutTestRegistry(t)
	seedFile(t, dir, "app/a.txt", "AAA")
	seedFile(t, dir, "app/b.txt", "BBB")

	calls := []any{
		map[string]any{"name": "read_file", "args": map[string]any{"path": "app/a.txt"}},
		map[string]any{"name": "read_file", "args": map[string]any{"path": "app/b.txt"}},
		map[string]any{"name": "list_dir", "args": map[string]any{"path": "app"}},
	}
	payload, err := json.Marshal(map[string]any{"calls": calls})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run("fan_out", string(payload))
	if res.Error != "" {
		t.Fatalf("fan_out error: %s", res.Error)
	}

	// Deterministic order: the merged output must present results in input order.
	idxA := strings.Index(res.Output, "AAA")
	idxB := strings.Index(res.Output, "BBB")
	idxList := strings.Index(res.Output, "[file] a.txt")
	if idxA == -1 || idxB == -1 || idxList == -1 {
		t.Fatalf("missing merged content:\n%s", res.Output)
	}
	if !(idxA < idxB && idxB < idxList) {
		t.Fatalf("results out of order:\n%s", res.Output)
	}
}

func TestExploreGuardNoLLMClient(t *testing.T) {
	r, dir := newFanOutTestRegistry(t)
	seedFile(t, dir, "app/x.txt", "hello")

	inv := []any{
		map[string]any{"name": "read_file", "args": map[string]any{"path": "app/x.txt"}},
	}
	payload, err := json.Marshal(map[string]any{"query": "audit x", "investigations": inv})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run("explore", string(payload))
	if res.Error != "" {
		t.Fatalf("explore should not error without LLM, got: %s", res.Error)
	}
	if !strings.Contains(res.Output, "no LLM client") {
		t.Fatalf("expected graceful fallback message, got:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "hello") {
		t.Fatalf("expected raw evidence in fallback output, got:\n%s", res.Output)
	}
}
