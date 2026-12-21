package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"spinui/internal/agent"
	"spinui/internal/localrun"
)

// suggestStandIn is an OpenAI-compatible stand-in model: a turn streams a
// short answer, and the suggestion request, known by its system prompt, gets
// the next of suggestions back as JSON. It keeps each turn's last user
// message.
type suggestStandIn struct {
	srv         *httptest.Server
	suggestions []string

	mu    sync.Mutex
	asked int
	turns []string
}

func newSuggestStandIn(t *testing.T, suggestions ...string) *suggestStandIn {
	t.Helper()
	s := &suggestStandIn{suggestions: suggestions}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"object":"list","data":[{"id":"stand-in","object":"model"}]}`)
	})
	mux.HandleFunc("/v1/chat/completions", s.chat)
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func (s *suggestStandIn) chat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	first, _, _ := strings.Cut(agent.SuggestSystemPrompt, "\n")
	if len(req.Tools) == 0 {
		reply := "ok"
		if len(req.Messages) == 2 && strings.HasPrefix(req.Messages[0].Content, first) {
			s.mu.Lock()
			reply = s.suggestions[min(s.asked, len(s.suggestions)-1)]
			s.asked++
			s.mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": reply}}},
		})
		return
	}
	last := ""
	for _, m := range req.Messages {
		if m.Role == "user" {
			last = m.Content
		}
	}
	s.mu.Lock()
	s.turns = append(s.turns, last)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	for _, chunk := range []map[string]any{
		{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": "Added the contact form. The tests haven't run yet."}}}},
		{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}},
	} {
		b, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", b)
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (s *suggestStandIn) counts() (int, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked, append([]string(nil), s.turns...)
}

// newStandInModel is the terminal app on a folder of its own, with the
// stand-in as its local model.
func newStandInModel(t *testing.T, standIn *suggestStandIn) *model {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_PROVIDER", "local")
	t.Setenv("SPINUI_MODEL", "stand-in")
	t.Setenv("LOCAL_BASE_URL", standIn.srv.URL+"/v1")
	t.Setenv("SPINUI_LOCAL_FULL", "1")
	sess, err := localrun.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(sess, Options{Version: "test"}, true)
	m.out = &fakeSender{msgs: make(chan tea.Msg, 256)}
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	return m
}

// finishTurn feeds the running turn's messages to the model until it ends,
// and returns what finishing it asked to run next.
func finishTurn(t *testing.T, m *model) tea.Cmd {
	t.Helper()
	ch := m.out.(*fakeSender).msgs
	deadline := time.After(30 * time.Second)
	for {
		select {
		case msg := <-ch:
			if done, ok := msg.(runDoneMsg); ok {
				if done.err != nil {
					t.Fatalf("the turn failed: %v", done.err)
				}
				return m.finishRun(done)
			}
			m.Update(msg)
		case <-deadline:
			t.Fatal("the turn didn't end in 30s")
		}
	}
}

// boxText is the text in the box as drawn, without its border and prompt.
func boxText(m *model) string {
	text := strings.NewReplacer("│", " ", "❯", " ").Replace(strings.Join(inputLines(m), " "))
	return strings.Join(strings.Fields(text), " ")
}

// After a finished turn the empty box shows the suggested next message,
// dimmed where the placeholder is. Tab fills it in, and Enter sends it as
// the next message, nothing before that; typing hides it, and so does Esc.
func TestSuggestionAfterATurnTabFillsAndEnterSends(t *testing.T) {
	const suggestion = "Run the tests and fix the form if they fail"
	const next = "Send the form to my email address"
	standIn := newSuggestStandIn(t, suggestion, next)
	m := newStandInModel(t, standIn)

	typeKeys(m, "Add a contact form")
	m.Update(key("enter"))
	ask := finishTurn(t, m)
	if ask == nil {
		t.Fatal("the finished turn asked for no suggestion")
	}
	m.Update(ask())
	if n, _ := standIn.counts(); n != 1 {
		t.Fatalf("%d suggestion requests, want 1", n)
	}
	if !strings.Contains(boxText(m), suggestion) || m.input.Value() != "" {
		t.Fatalf("the empty box should show the suggestion: box %q, value %q", boxText(m), m.input.Value())
	}
	if !strings.Contains(view(m), "tab fill in · esc dismiss") {
		t.Errorf("the status line doesn't say what Tab does:\n%s", view(m))
	}

	// Enter on the empty box sends nothing: the suggestion isn't a message.
	m.Update(key("enter"))
	if m.running {
		t.Fatal("Enter sent the suggestion without Tab")
	}

	// Tab fills it in; Enter sends it.
	press(m, tea.KeyTab)
	if m.input.Value() != suggestion || m.suggestion != "" {
		t.Fatalf("Tab should put the suggestion in the box: value %q", m.input.Value())
	}
	m.Update(key("enter"))
	if !m.running {
		t.Fatal("Enter didn't send the filled-in suggestion")
	}
	if ask := finishTurn(t, m); ask != nil {
		m.Update(ask())
	}
	if _, turns := standIn.counts(); len(turns) < 2 || !strings.Contains(turns[len(turns)-1], suggestion) {
		t.Fatalf("the second turn's message isn't the suggestion: %q", turns)
	}

	// Typing hides it, and it stays gone once the box is empty again.
	if !strings.Contains(boxText(m), next) {
		t.Fatalf("the second turn's suggestion isn't shown: %q", boxText(m))
	}
	typeKeys(m, "a")
	if m.suggestion != "" || strings.Contains(boxText(m), next) {
		t.Fatalf("typing should hide the suggestion: box %q", boxText(m))
	}
	press(m, tea.KeyBackspace)
	if strings.Contains(boxText(m), next) || !strings.Contains(boxText(m), promptPlaceholder) {
		t.Fatalf("the empty box should say its placeholder again: %q", boxText(m))
	}

	// Esc dismisses it.
	m.showSuggestion(suggestionMsg{run: m.runID, text: suggestion})
	m.Update(key("esc"))
	if m.suggestion != "" || strings.Contains(boxText(m), suggestion) {
		t.Fatalf("Esc should dismiss the suggestion: box %q", boxText(m))
	}
	// Tab on the empty box with nothing suggested does nothing.
	press(m, tea.KeyTab)
	if m.input.Value() != "" {
		t.Fatalf("Tab with no suggestion put %q in the box", m.input.Value())
	}
}

// A long suggestion shows whole: the box grows to its rows.
func TestLongSuggestionShowsWhole(t *testing.T) {
	m := newTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 34})
	text := "Check the contact form on a phone too and make the send button reachable"
	m.showSuggestion(suggestionMsg{run: m.runID, text: text})
	if got := boxText(m); !strings.Contains(got, text) || len(inputLines(m)) < 2 {
		t.Fatalf("the box shows %q, want all of %q", got, text)
	}
}

// A stopped or failed turn asks for nothing, nor does a turn with
// suggestions switched off; a new turn takes a shown suggestion away.
func TestNoSuggestionAfterAStopOrFailureOrWhenOff(t *testing.T) {
	m := newTestModel(t)
	asked := 0
	m.suggest = func(context.Context, *agent.TurnRecap) (string, error) {
		asked++
		return "Fix it", nil
	}
	turn := func(err error) tea.Cmd {
		m.runID++
		m.running = true
		m.recap = agent.NewTurnRecap("Add a contact form")
		if err == nil {
			event(m, agent.Event{Type: "done", Answer: "Added it."})
		}
		return m.finishRun(runDoneMsg{run: m.runID, answer: "Added it.", err: err})
	}
	if cmd := turn(context.Canceled); cmd != nil {
		t.Error("a stopped turn asks for a suggestion")
	}
	if cmd := turn(errors.New("deepseek API error 400")); cmd != nil {
		t.Error("a failed turn asks for a suggestion")
	}

	// /suggestions switches it off, for the IDE too, and on again.
	typeKeys(m, "/suggestions")
	m.Update(key("enter"))
	if agent.SuggestionsEnabled() || !strings.Contains(view(m), "Suggestions off") {
		t.Fatalf("/suggestions should switch them off:\n%s", view(m))
	}
	if cmd := turn(nil); cmd != nil {
		t.Error("a turn asks for a suggestion with suggestions off")
	}
	typeKeys(m, "/suggestions")
	m.Update(key("enter"))
	if !agent.SuggestionsEnabled() || !strings.Contains(view(m), "one small extra request") {
		t.Fatalf("/suggestions should switch them back on, saying what it costs:\n%s", view(m))
	}
	cmd := turn(nil)
	if cmd == nil {
		t.Fatal("a finished turn asks for no suggestion")
	}
	m.Update(cmd())
	if asked != 1 || m.suggestion != "Fix it" {
		t.Fatalf("asked %d times, showing %q", asked, m.suggestion)
	}

	// A suggestion that arrives after the next turn began isn't shown.
	m.clearSuggestion()
	m.runID++
	m.Update(suggestionMsg{run: m.runID - 1, text: "Fix it"})
	if m.suggestion != "" {
		t.Error("a stale suggestion was shown")
	}
}

// Tab still fills in a command from the menu.
func TestTabStillFillsTheCommandMenu(t *testing.T) {
	m := newTestModel(t)
	m.showSuggestion(suggestionMsg{run: m.runID, text: "Run the tests"})
	typeKeys(m, "/mo")
	if m.suggestion != "" {
		t.Fatal("typing a command should hide the suggestion")
	}
	press(m, tea.KeyTab)
	if got := m.input.Value(); got != "/model " {
		t.Fatalf("Tab in the menu filled in %q, want /model", got)
	}
}
