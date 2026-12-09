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

// A Scan batch with one call to a tool that can change things still runs the
// reads, and only that call comes back as not run.
func TestFanOutRunsTheRestWhenOneCallIsNotReadOnly(t *testing.T) {
	r, dir := newFanOutTestRegistry(t)
	seedFile(t, dir, "app/a.txt", "AAA")
	brainRan := false
	r.register(Tool{Name: "project_brain", Execute: func(map[string]any) Result {
		brainRan = true
		return Result{Output: "brain"}
	}})

	payload, err := json.Marshal(map[string]any{"calls": []any{
		map[string]any{"name": "read_file", "args": map[string]any{"path": "app/a.txt"}},
		map[string]any{"name": "list_dir", "args": map[string]any{"path": "app"}},
		map[string]any{"name": "project_brain", "args": map[string]any{"action": "read"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run("fan_out", string(payload))
	if res.Error != "" {
		t.Fatalf("one call that isn't read-only failed the whole batch: %s", res.Error)
	}
	if brainRan {
		t.Fatal("project_brain ran inside fan_out")
	}
	for _, want := range []string{
		"ran 2 of 3 sub-calls",
		"AAA",
		"[file] a.txt",
		"[3] project_brain",
		`"project_brain" is not a read-only tool`,
		"call it on its own",
		"grep_files",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("output lacks %q:\n%s", want, res.Output)
		}
	}
}

func TestExploreRunsTheRestWhenOneCallIsNotReadOnly(t *testing.T) {
	r, dir := newFanOutTestRegistry(t)
	seedFile(t, dir, "app/x.txt", "hello")

	payload, err := json.Marshal(map[string]any{"query": "audit x", "investigations": []any{
		map[string]any{"name": "read_file", "args": map[string]any{"path": "app/x.txt"}},
		map[string]any{"name": "write_file", "args": map[string]any{"path": "app/y.txt", "content": "y"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run("explore", string(payload))
	if res.Error != "" {
		t.Fatalf("one call that isn't read-only failed the whole investigation: %s", res.Error)
	}
	if !strings.Contains(res.Output, "hello") || !strings.Contains(res.Output, `"write_file" is not a read-only tool`) {
		t.Fatalf("expected the read and the refused write in the evidence:\n%s", res.Output)
	}
	if _, err := os.Stat(filepath.Join(dir, "app", "y.txt")); err == nil {
		t.Fatal("write_file ran inside explore")
	}
}

// The model is told exactly which tools fan_out and explore run, so it
// doesn't have to guess from a few examples and an "etc.".
func TestFanOutNamesEveryToolItCanRun(t *testing.T) {
	r, _ := newFanOutTestRegistry(t)
	for name, field := range map[string]string{"fan_out": "calls", "explore": "investigations"} {
		tool := r.tools[name]
		if strings.Contains(tool.Description, "etc.") {
			t.Errorf("%s still lists its tools with \"etc.\"", name)
		}
		for ro := range fanOutReadOnly {
			if !strings.Contains(tool.Description, ro) {
				t.Errorf("%s's description doesn't name %s", name, ro)
			}
		}
		props := tool.Parameters["properties"].(map[string]any)
		items := props[field].(map[string]any)["items"].(map[string]any)
		enum, _ := items["properties"].(map[string]any)["name"].(map[string]any)["enum"].([]string)
		if len(enum) != len(fanOutReadOnly) {
			t.Errorf("%s's name enum has %d tools, want %d: %v", name, len(enum), len(fanOutReadOnly), enum)
		}
	}
}
