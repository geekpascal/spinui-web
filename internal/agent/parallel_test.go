package agent

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

func tc(name, args string) llm.ToolCall {
	return llm.ToolCall{Function: llm.FunctionCall{Name: name, Arguments: args}}
}

// newToolsRegistryForTest creates a real tools.Registry scoped to a temp data
// dir and seeds three files used by the parallel-execution test.
func newToolsRegistryForTest(t *testing.T) (*tools.Registry, error) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := tools.NewRegistry("partest")
	if err != nil {
		return nil, err
	}
	for path, body := range map[string]string{
		"proj/a.txt": "AAA",
		"proj/b.txt": "BBB",
		"proj/c.txt": "CCC",
	} {
		if res := reg.WriteFileAuto(path, body); res.Error != "" {
			t.Fatalf("seed %s: %s", path, res.Error)
		}
	}
	return reg, nil
}

func TestCanParallelize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		calls []llm.ToolCall
		want  bool
	}{
		{
			name:  "single call not parallelized",
			calls: []llm.ToolCall{tc("read_file", `{"path":"a/x"}`)},
			want:  false,
		},
		{
			name: "two read-only calls",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("grep_files", `{"pattern":"foo"}`),
			},
			want: true,
		},
		{
			name: "mixed read + write same path blocks parallel",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("write_file", `{"path":"a/x","content":"z"}`),
			},
			want: false,
		},
		{
			name: "run_command never parallel",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("run_command", `{"command":"go build"}`),
			},
			want: false,
		},
		{
			name: "invalid json blocks parallel",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("read_file", `{"path":`),
			},
			want: false,
		},
	}

	for _, c := range cases {
		if got := canParallelize(nil, c.calls); got != c.want {
			t.Errorf("%s: canParallelize = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRunToolsParallelPreservesOrder(t *testing.T) {
	reg, err := newToolsRegistryForTest(t)
	if err != nil {
		t.Fatal(err)
	}

	calls := []llm.ToolCall{
		tc("read_file", `{"path":"proj/a.txt"}`),
		tc("read_file", `{"path":"proj/b.txt"}`),
		tc("read_file", `{"path":"proj/c.txt"}`),
	}
	results := runToolsParallel(context.Background(), reg, calls, nil)
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	wants := []string{"AAA", "BBB", "CCC"}
	for i, w := range wants {
		if results[i].Output != w {
			t.Errorf("result[%d] = %q, want %q", i, results[i].Output, w)
		}
	}
}

func TestPathsConflict(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a, b string
		want bool
	}{
		{"proj/a.txt", "proj/a.txt", true},
		{"proj/a.txt", "proj/b.txt", false},
		{"proj", "proj/a.txt", true},
		{"proj/a.txt", "proj", true},
		{"proj/a", "proj/ab", false}, // no separator after prefix
		{"proj/", "proj/a.txt", true},
		{"", "proj/a.txt", false},
	}
	for _, c := range cases {
		if got := pathsConflict(c.a, c.b); got != c.want {
			t.Errorf("pathsConflict(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCanParallelizeMutations(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		calls []llm.ToolCall
		want  bool
	}{
		{
			name: "distinct write + write",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("write_file", `{"path":"a/y.txt","content":"y"}`),
			},
			want: true,
		},
		{
			name: "same path write + write blocked",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("append_file", `{"path":"a/x.txt","content":"y"}`),
			},
			want: false,
		},
		{
			name: "distinct write + edit + append",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("edit_file", `{"path":"a/y.txt","old_str":"a","new_str":"b"}`),
				tc("append_file", `{"path":"a/z.txt","content":"z"}`),
			},
			want: true,
		},
		{
			name: "read + write distinct paths",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/existing.txt"}`),
				tc("write_file", `{"path":"a/new.txt","content":"x"}`),
			},
			want: true,
		},
		{
			name: "read + write same path blocked",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x.txt"}`),
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
			},
			want: false,
		},
		{
			name: "write + global read allowed",
			calls: []llm.ToolCall{
				tc("web_search", `{"query":"q"}`),
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
			},
			want: true,
		},
		{
			name: "list_dir prefix conflict with write",
			calls: []llm.ToolCall{
				tc("list_dir", `{"path":"proj"}`),
				tc("write_file", `{"path":"proj/a.txt","content":"x"}`),
			},
			want: false,
		},
		{
			name: "delete_file stays serial",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("delete_file", `{"path":"a/y.txt"}`),
			},
			want: false,
		},
		{
			name: "rename_project stays serial",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("rename_project", `{"from":"a","to":"b"}`),
			},
			want: false,
		},
		{
			name: "run_command stays serial",
			calls: []llm.ToolCall{
				tc("write_file", `{"path":"a/x.txt","content":"x"}`),
				tc("run_command", `{"command":"go build"}`),
			},
			want: false,
		},
		{
			name: "pure read-only still parallel",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("grep_files", `{"pattern":"foo"}`),
				tc("list_dir", `{}`),
			},
			want: true,
		},
	}
	for _, c := range cases {
		if got := canParallelize(nil, c.calls); got != c.want {
			t.Errorf("%s: canParallelize = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReadsThatAreSafeTogether(t *testing.T) {
	reg, err := newToolsRegistryForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	look := tc("look_at_site", `{"url":"https://example.com"}`)
	check := tc("check_page", `{"path":"proj/index.html"}`)
	for _, c := range []struct {
		name  string
		calls []llm.ToolCall
		want  bool
	}{
		{"two sites", []llm.ToolCall{look, look}, true},
		{"page check and a read", []llm.ToolCall{check, tc("read_file", `{"path":"proj/a.txt"}`)}, true},
		{"two project pictures", []llm.ToolCall{tc("view_image", `{"path":"proj/a.png"}`), tc("view_image", `{"path":"proj/b.png"}`)}, true},
		{"memory and two brain docs", []llm.ToolCall{tc("recall", `{"query":"ports"}`), tc("project_brain", `{"action":"read","doc":"design"}`), tc("project_brain", `{"action":"status"}`)}, true},

		// The page has to have the write before it is opened.
		{"write then check", []llm.ToolCall{tc("write_file", `{"path":"proj/index.html","content":"x"}`), check}, false},
		{"brain write", []llm.ToolCall{tc("project_brain", `{"action":"write","doc":"design","content":"x"}`), tc("project_brain", `{"action":"read","doc":"design"}`)}, false},
		{"copying a site writes files", []llm.ToolCall{look, tc("clone_site", `{"url":"https://example.com"}`)}, false},
		// The user is asked about a picture outside the project.
		{"picture outside the project", []llm.ToolCall{tc("view_image", `{"path":"~/Desktop/a.png"}`), tc("view_image", `{"path":"proj/b.png"}`)}, false},
	} {
		if got := canParallelize(reg, c.calls); got != c.want {
			t.Errorf("%s: canParallelize = %v, want %v", c.name, got, c.want)
		}
	}
}

// Browsers run two at a time, and the ones waiting don't hold up quick reads.
func TestBrowserToolsShareTwoPlaces(t *testing.T) {
	reg, err := newToolsRegistryForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	var now, most atomic.Int32
	release := make(chan struct{})
	reg.Add(
		tools.Tool{Name: "look_at_site", Execute: func(map[string]any) tools.Result {
			n := now.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			<-release
			now.Add(-1)
			return tools.Result{Output: "looked"}
		}},
		// The quick read lets the browsers finish: if they held every worker,
		// it would never run.
		tools.Tool{Name: "recall", Execute: func(map[string]any) tools.Result {
			close(release)
			return tools.Result{Output: "recalled"}
		}},
	)
	calls := make([]llm.ToolCall, 0, parallelToolWorkers+2)
	for range parallelToolWorkers + 1 {
		calls = append(calls, tc("look_at_site", `{"url":"https://example.com"}`))
	}
	calls = append(calls, tc("recall", `{"query":"x"}`))

	done := make(chan []tools.Result, 1)
	go func() { done <- runToolsParallel(context.Background(), reg, calls, nil) }()
	select {
	case results := <-done:
		if got := results[len(results)-1].Output; got != "recalled" {
			t.Errorf("last result = %q, want the results in call order", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("waiting browsers kept the quick read from running")
	}
	if got := most.Load(); got > parallelBrowsers {
		t.Errorf("%d browsers ran at once, want at most %d", got, parallelBrowsers)
	}
}

// A step that ran its calls at once passes on the same things as one that ran
// them in turn: pictures, skill badges, and the pages it changed.
func TestParallelStepKeepsPicturesAndSkills(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, proj := newTestRegistry(t, "site")
	reg.SetActiveProject("site")
	for name, dot := range map[string]string{"a.png": "AQ", "b.png": "Ag"} {
		raw, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
		if err := os.WriteFile(filepath.Join(proj, name), append(raw, dot...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skill := filepath.Join(proj, ".spinui", "skills", "motion-craft")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: motion-craft\ndescription: Animations.\n---\n\nKeep them short.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	model := &standInModel{
		turn: func(int, string) (string, string, string) { return "Both look fine.", "", "" },
		batch: func(n int) []llm.ToolCall {
			if n > 1 {
				return nil
			}
			return []llm.ToolCall{
				tc("view_image", `{"path":"site/a.png"}`),
				tc("view_image", `{"path":"site/b.png"}`),
				tc("use_skill", `{"name":"motion-craft"}`),
			}
		},
	}
	srv := model.serve(t)
	cfg := llm.Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "test", Model: "gpt-4o"}
	_, events := runStandIn(t, cfg, reg, "Compare the two pictures")
	if len(model.body) < 2 {
		t.Fatalf("%d requests, want the results sent back", len(model.body))
	}
	if n := strings.Count(model.last[1], "data:image/png;base64,"); n != 2 {
		t.Errorf("the next request ends with %d pictures, want 2: %.300s", n, model.last[1])
	}
	badge := ""
	for _, e := range events {
		if e.Type == "skills" {
			badge = e.Content
		}
	}
	if badge != "motion-craft" {
		t.Errorf("skill badge = %q, want motion-craft", badge)
	}

	// A model without sight is told so instead of getting a picture it can't read.
	model.last, model.body = nil, nil
	cfg.Provider, cfg.Model = "deepseek", "deepseek-v4-pro"
	runStandIn(t, cfg, reg, "Compare the two pictures")
	if len(model.body) < 2 || !strings.Contains(model.body[1], "can't see images") || strings.Contains(model.body[1], "data:image") {
		t.Errorf("a model without sight wasn't told: %.400s", strings.Join(model.body, "\n"))
	}
}

// Files written in one batch are checked in a browser and linted like files
// written one by one.
func TestParallelWritesAreChecked(t *testing.T) {
	reg, _ := newTestRegistry(t, "site")
	a := New(llm.NewClientFromConfig(llm.Config{Provider: "openai", Model: "gpt-4o"}), reg)
	var notes runNotes
	calls := []llm.ToolCall{
		tc("write_file", `{"path":"site/index.html","content":"<h1>Hi</h1>"}`),
		tc("write_file", `{"path":"site/data.json","content":"{\"a\": [1"}`),
	}
	if !canParallelize(reg, calls) {
		t.Fatal("two new files should be written together")
	}
	emit := func(Event) bool { return true }
	mutated := map[string]bool{}
	msgs, err := a.runParallelTools(context.Background(), 1, calls, &loopGuard{}, emit, nil, &notes, mutated, newScriptCleanupTracker())
	if err != nil {
		t.Fatal(err)
	}
	if len(notes.pages.pages["site"]) == 0 {
		t.Error("the page written in a batch is not on the list to check")
	}
	msgs = a.endStep(context.Background(), 1, emit, msgs, &notes, mutated, make(testApprovals))
	if last := llm.MessageString(msgs[len(msgs)-1]); len(msgs) < 3 || !strings.Contains(last, "data.json") {
		t.Errorf("no lint feedback on the broken JSON: %q", last)
	}
}
