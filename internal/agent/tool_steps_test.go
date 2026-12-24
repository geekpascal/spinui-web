package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"spinui/internal/llm"
	"spinui/internal/steps"
	"spinui/internal/tools"
)

// steppingTool answers compare_design in the tool's place, reporting steps.
type steppingTool struct{}

func (steppingTool) Definitions() []map[string]any         { return nil }
func (steppingTool) Handles(name string) bool              { return name == "compare_design" }
func (steppingTool) NeedsApproval(string) bool             { return false }
func (steppingTool) ReadOnly(string) bool                  { return true }
func (steppingTool) Describe(name string) (string, string) { return "", name }
func (steppingTool) Call(string, string) tools.Result      { return tools.Result{Error: "no context"} }
func (steppingTool) CallContext(ctx context.Context, _, args string) tools.Result {
	for i := range 20 {
		steps.Start(ctx, "Comparing "+args).Done("Compared "+args, fmt.Sprint(i))
	}
	steps.Start(ctx, "Finishing "+args) // left open: it ends with the call
	return tools.Result{Output: "They match."}
}

// Calls in one step run at the same time. Each one's steps go out as events
// that say whose they are, between its call and its result.
func TestStepsOfCallsAtOnceSayWhoseTheyAre(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, _ := newTestRegistry(t, "site")
	reg.SetActiveProject("site")
	tools.SetExternalTools(steppingTool{})
	t.Cleanup(func() { tools.SetExternalTools(nil) })

	batches := [][]llm.ToolCall{
		{tc("compare_design", `{"path":"a.html"}`), tc("compare_design", `{"path":"b.html"}`)},
		{tc("compare_design", `{"path":"c.html"}`)}, // one alone takes another way
	}
	model := &standInModel{
		turn: func(int, string) (string, string, string) { return "They match.", "", "" },
		batch: func(n int) []llm.ToolCall {
			if n > len(batches) {
				return nil
			}
			return batches[n-1]
		},
	}
	srv := model.serve(t)
	cfg := llm.Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "test", Model: "gpt-4o"}
	var events []Event // with no lock: the agent hands out one event at a time
	_, err := New(llm.NewClientFromConfig(cfg), reg).RunWithEvents(context.Background(), "Compare them", func(e Event) bool {
		events = append(events, e)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}

	state := map[string]string{} // per call: called, then done
	over := map[string]int{}
	for _, e := range events {
		if e.Name != "compare_design" {
			continue
		}
		switch e.Type {
		case "tool_call":
			state[e.Args] = "called"
		case "tool_result":
			state[e.Args] = "done"
		case "tool_step":
			if state[e.Args] != "called" || !strings.HasSuffix(e.Content, e.Args) {
				t.Errorf("the step %q came for the call %s, which was %q", e.Content, e.Args, state[e.Args])
			}
			if !e.Going {
				over[e.Args]++
			}
		}
	}
	for _, name := range []string{"a", "b", "c"} {
		args := fmt.Sprintf(`{"path":"%s.html"}`, name)
		if state[args] != "done" || over[args] != 21 {
			t.Errorf("%s: %q with %d steps over, want done with 21", args, state[args], over[args])
		}
	}
	for i, body := range model.body {
		if strings.Contains(body, "Finishing") {
			t.Errorf("request %d told the model about the steps", i+1)
		}
	}
}
