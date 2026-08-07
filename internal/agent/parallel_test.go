package agent

import (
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
			name: "mixed with mutation blocks parallel",
			calls: []llm.ToolCall{
				tc("read_file", `{"path":"a/x"}`),
				tc("write_file", `{"path":"a/y","content":"z"}`),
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
	results := runToolsParallel(reg, calls)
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
