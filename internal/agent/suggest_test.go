package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// The recap carries the end of the turn: the user's words without the
// workspace context, the answer, the calls, and only what was still failing
// when the turn ended.
func TestTurnRecapKeepsWhatIsStillFailing(t *testing.T) {
	r := NewTurnRecap("[Workspace context: app]\n\nAdd a contact form")
	for _, e := range []Event{
		{Type: "tool_call", Name: "edit_file", Args: `{"path":"app/index.html","old":"x"}`},
		{Type: "tool_result", Name: "edit_file", Args: `{"path":"app/index.html","old":"x"}`},
		{Type: "tool_call", Name: "run_command", Args: `{"command":"npm test"}`},
		{Type: "tool_result", Name: "run_command", Args: `{"command":"npm test"}`, Error: "exit status 1", ExitCode: 1, Output: "FAIL form.test.js\n  expected 200, got 500"},
		{Type: "tool_call", Name: "run_command", Args: `{"command":"npm run lint"}`},
		{Type: "tool_result", Name: "run_command", Args: `{"command":"npm run lint"}`, Error: "exit status 2", ExitCode: 2},
		{Type: "tool_result", Name: "run_command", Args: `{"command":"npm run lint"}`},
		{Type: "test_failure", Name: "app", Content: "npm test", Output: "1 failing"},
		{Type: "tool_result", Name: "check_page", Args: `{"path":"app/index.html"}`, Problems: []tools.PageProblem{{Title: "The send button is off screen on a phone"}}},
	} {
		r.Note(e)
	}
	if r.Finished() {
		t.Fatal("a turn with no done event counts as finished")
	}
	r.Note(Event{Type: "done", Answer: "Added the form. The tests still fail."})
	if !r.Finished() || r.Task != "Add a contact form" {
		t.Fatalf("finished %v, task %q", r.Finished(), r.Task)
	}
	p := r.prompt()
	for _, want := range []string{
		"Add a contact form", "Added the form. The tests still fail.",
		"- edit_file(app/index.html)", "- run_command(npm test)",
		"run_command(npm test) failed (exit 1):", "expected 200, got 500",
		"auto-test `npm test` failed in app", "The send button is off screen",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "npm run lint) failed") {
		t.Errorf("a command that passed when run again is still listed as failing:\n%s", p)
	}
	if strings.Contains(p, "[Workspace context") {
		t.Errorf("the prompt carries the workspace context:\n%s", p)
	}
}

func TestCleanSuggestion(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"Run the tests and fix what fails", "Run the tests and fix what fails"},
		{`"Run the tests"`, "Run the tests"},
		{"“Make the button bigger”", "Make the button bigger"},
		{"Next message: Deploy it", "Deploy it"},
		{"- Check it on a phone", "Check it on a phone"},
		{"<think>they will test</think>\nRun npm test", "Run npm test"},
		{"NONE", ""},
		{"None.", ""},
		{"none — the question was answered", ""},
		{"", ""},
		{"Add a contact form.", ""}, // the message just sent
		{strings.Repeat("word ", 40), ""},
		{"Fix the failing test\nI think that's next because…", "Fix the failing test"},
	} {
		if got := cleanSuggestion(c.raw, "Add a contact form"); got != c.want {
			t.Errorf("cleanSuggestion(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

// One quick request for a finished turn; none for a turn that didn't
// finish, or for small talk.
func TestSuggestNextAsksOnlyAfterAFinishedTurn(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"\"Run the tests\""}}]}`)
	}))
	defer srv.Close()
	client := llm.NewClientFromConfig(llm.Config{Provider: "local", BaseURL: srv.URL + "/v1", Model: "stand-in", APIKey: "local"})
	asked := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(bodies)
	}

	unfinished := NewTurnRecap("Add a contact form")
	if s, err := SuggestNext(context.Background(), client, unfinished); s != "" || err != nil || asked() != 0 {
		t.Fatalf("an unfinished turn: %q, %v, %d requests", s, err, asked())
	}
	hi := NewTurnRecap("hi")
	hi.Note(Event{Type: "done", Answer: "Hello! What shall we build?"})
	if s, err := SuggestNext(context.Background(), client, hi); s != "" || err != nil || asked() != 0 {
		t.Fatalf("small talk: %q, %v, %d requests", s, err, asked())
	}
	done := NewTurnRecap("Add a contact form")
	done.Note(Event{Type: "done", Answer: "Added it; the tests haven't run."})
	s, err := SuggestNext(context.Background(), client, done)
	if s != "Run the tests" || err != nil || asked() != 1 {
		t.Fatalf("a finished turn: %q, %v, %d requests", s, err, asked())
	}
	if body := bodies[0]; strings.Contains(body, `"tools"`) || !strings.Contains(body, "Add a contact form") {
		t.Errorf("the request: %s", body)
	}
}

func TestSuggestionsSwitch(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv(SuggestionsOffEnv, "")
	if !SuggestionsEnabled() {
		t.Fatal("suggestions are off by default")
	}
	if err := SetSuggestionsEnabled(false); err != nil || SuggestionsEnabled() {
		t.Fatalf("switching off: %v, on %v", err, SuggestionsEnabled())
	}
	if err := SetSuggestionsEnabled(true); err != nil || !SuggestionsEnabled() {
		t.Fatalf("switching on: %v, on %v", err, SuggestionsEnabled())
	}
}
