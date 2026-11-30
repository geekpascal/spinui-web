package agent

import (
	"context"
	"testing"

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
		if got := canParallelize(c.calls); got != c.want {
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
	results := runToolsParallel(context.Background(), reg, calls)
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
		if got := canParallelize(c.calls); got != c.want {
			t.Errorf("%s: canParallelize = %v, want %v", c.name, got, c.want)
		}
	}
}
