package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"spinui/internal/llm"
)

// The step limit the loop stops at and the budget the model is told about
// are one setting. The loop once stopped at 60 while the model was told 150,
// so its warnings to wrap up never came before it was cut off. By default
// there is no limit at all.
func TestStepLimitIsOneSetting(t *testing.T) {
	for _, tc := range []struct {
		env  string
		want int
	}{{"", 0}, {"7", 7}, {"zero", 0}, {"0", 0}} {
		t.Setenv("MAX_ITERATIONS", tc.env)
		if got := New(nil, nil).max; got != tc.want {
			t.Errorf("MAX_ITERATIONS=%q: the loop stops at %d, want %d", tc.env, got, tc.want)
		}
		if got := newProgressTracker().maxSteps; got != tc.want {
			t.Errorf("MAX_ITERATIONS=%q: the model is told %d steps, want %d", tc.env, got, tc.want)
		}
	}
}

// With no MAX_ITERATIONS a run goes on until the work is done, as in Claude
// Code, however many steps that takes: no pause, no countdown sent to the
// model. And the answer is the model's own words, not wrapped in a "Task
// Complete" template.
func TestRunHasNoStepLimitByDefault(t *testing.T) {
	t.Setenv("MAX_ITERATIONS", "")
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, _ := newTestRegistry(t, "notes")
	const files = 160
	const reply = "Wrote all 160 notes."
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		if n <= files {
			b, _ := json.Marshal(map[string]string{
				"path":    fmt.Sprintf("notes/note-%03d.txt", n),
				"content": fmt.Sprintf("note %d\n", n),
			})
			return "", "write_file", string(b)
		}
		return reply, "", ""
	}}
	srv := model.serve(t)
	answer, events := runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "test"}, reg, "Write 160 notes")

	for _, e := range events {
		if e.Type == "done" && e.Partial {
			t.Fatalf("the run paused at step %d with no MAX_ITERATIONS set", e.Step)
		}
	}
	if got := len(model.requests()); got <= files {
		t.Fatalf("the model was asked %d times, want more than %d", got, files)
	}
	for i, last := range model.requests() {
		if strings.Contains(last, "Step budget") || strings.Contains(last, "steps left") || strings.Contains(last, "step(s) remaining") {
			t.Fatalf("request %d told the model about a step budget: %q", i+1, last)
		}
	}
	if answer != reply {
		t.Errorf("answer = %q, want the model's words %q", answer, reply)
	}
}
