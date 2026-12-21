package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/agent"
)

// suggestModel is an OpenAI-compatible stand-in model. A turn's request
// (one that offers tools) streams the answer, fails, or hangs until the run
// is stopped, as mode says. The suggestion request, known by its system
// prompt, gets a JSON answer; the stand-in counts those.
type suggestModel struct {
	srv  *httptest.Server
	mode string // "finish", "fail" or "hang"

	mu          sync.Mutex
	suggestions int
	prompt      string        // the last suggestion request's user message
	turnSeen    chan struct{} // gets a value when a turn's request arrives
}

const standInSuggestion = "Run the tests and fix the form if they fail"

func newSuggestModel(t *testing.T, mode string) *suggestModel {
	t.Helper()
	m := &suggestModel{mode: mode, turnSeen: make(chan struct{}, 8)}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"object":"list","data":[{"id":"stand-in","object":"model"}]}`)
	})
	mux.HandleFunc("/v1/chat/completions", m.chat)
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	// A local model at the stand-in's address, used whole (not lean mode).
	t.Setenv("LOCAL_BASE_URL", m.srv.URL+"/v1")
	t.Setenv("SPINUI_LOCAL_FULL", "1")
	return m
}

func (m *suggestModel) chat(w http.ResponseWriter, r *http.Request) {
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
	firstLine, _, _ := strings.Cut(agent.SuggestSystemPrompt, "\n")
	if len(req.Tools) == 0 {
		reply := "ok" // a title, a commit message
		if len(req.Messages) == 2 && strings.HasPrefix(req.Messages[0].Content, firstLine) {
			m.mu.Lock()
			m.suggestions++
			m.prompt = req.Messages[1].Content
			m.mu.Unlock()
			reply = standInSuggestion
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": reply}}},
			"usage": map[string]any{"prompt_tokens": 300, "completion_tokens": 12, "total_tokens": 312},
		})
		return
	}

	m.turnSeen <- struct{}{}
	switch m.mode {
	case "fail":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"The model stand-in does not exist","type":"invalid_request_error"}}`)
		return
	case "hang":
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher := w.(http.Flusher)
	for _, chunk := range []map[string]any{
		{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": "Added the contact form to index.html. "}}}},
		{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": "I haven't run the tests yet."}}}},
		{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
			"usage": map[string]any{"prompt_tokens": 1200, "completion_tokens": 20, "total_tokens": 1220}},
	} {
		b, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (m *suggestModel) suggestionRequests() (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.suggestions, m.prompt
}

// suggestServer is the IDE server's chat and run routes, over HTTP.
func suggestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	openTestStore(t)
	s, _ := newPanelServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/chat", s.handleChat)
	s.initRunRoutes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return s, srv
}

// sendTurn sends a chat message as the IDE does and returns the response,
// whose body streams the run's events.
func sendTurn(t *testing.T, srv *httptest.Server, model *suggestModel, agentID, task string, suggestNext bool) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"task": task, "sessionId": "sess", "agentId": agentID, "activeProject": "site",
		"config":      map[string]any{"provider": "local", "model": "stand-in", "baseUrl": model.srv.URL + "/v1"},
		"brief":       map[string]any{"text": task},
		"suggestNext": suggestNext,
	})
	resp, err := http.Post(srv.URL+"/api/chat", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("chat: %d %s", resp.StatusCode, b)
	}
	return resp
}

// runEnd reads a turn's stream to its end and returns how the run ended
// and the event types it saw.
func runEnd(t *testing.T, resp *http.Response) (string, []string) {
	t.Helper()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	end := ""
	var types []string
	for sc.Scan() {
		var e agent.Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatalf("a line that isn't an event: %q", sc.Text())
		}
		types = append(types, e.Type)
		if e.Type == "run_end" {
			end = e.Content
		}
	}
	return end, types
}

// fetchSuggestion asks for the message suggested after the agent's last
// turn, as the IDE does once the run has ended.
func fetchSuggestion(t *testing.T, srv *httptest.Server, agentID string) (int, agent.Event) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/agent/suggestion?session=sess&agent=" + agentID)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var e agent.Event
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, e
}

// A finished turn asks the model once, after the run has ended, for the
// message the user is most likely to send next, from the end of the
// conversation, and the IDE gets it as a "suggestion" event.
func TestFinishedTurnSuggestsTheNextMessage(t *testing.T) {
	model := newSuggestModel(t, "finish")
	_, srv := suggestServer(t)

	resp := sendTurn(t, srv, model, "agent-1", "Add a contact form to the page", true)
	end, types := runEnd(t, resp)
	if end != runDone {
		t.Fatalf("the turn ended %q: %v", end, types)
	}
	for _, typ := range types {
		if typ == "suggestion" {
			t.Fatal("the suggestion came in the run's stream, holding the run open")
		}
	}

	code, e := fetchSuggestion(t, srv, "agent-1")
	if code != http.StatusOK || e.Type != "suggestion" || e.Content != standInSuggestion {
		t.Fatalf("the suggestion: %d %+v", code, e)
	}
	n, prompt := model.suggestionRequests()
	if n != 1 {
		t.Fatalf("%d suggestion requests, want 1", n)
	}
	for _, want := range []string{"Add a contact form to the page", "I haven't run the tests yet.", "The agent called no tools"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the request doesn't carry %q:\n%s", want, prompt)
		}
	}
	// Asking again doesn't ask the model again.
	if code, e := fetchSuggestion(t, srv, "agent-1"); code != http.StatusOK || e.Content != standInSuggestion {
		t.Errorf("asking again: %d %+v", code, e)
	}
	if n, _ := model.suggestionRequests(); n != 1 {
		t.Errorf("%d suggestion requests after asking twice, want 1", n)
	}
}

// A stopped turn and a failed one ask for no suggestion.
func TestStoppedOrFailedTurnSuggestsNothing(t *testing.T) {
	t.Run("stopped", func(t *testing.T) {
		model := newSuggestModel(t, "hang")
		s, srv := suggestServer(t)
		resp := sendTurn(t, srv, model, "agent-1", "Add a contact form to the page", true)
		select {
		case <-model.turnSeen:
		case <-time.After(20 * time.Second):
			t.Fatal("the turn never reached the model")
		}
		if !s.stopRun("sess", "agent-1", 10*time.Second) {
			t.Fatal("there was no run to stop")
		}
		if end, types := runEnd(t, resp); end != runStopped {
			t.Fatalf("the turn ended %q: %v", end, types)
		}
		expectNoSuggestion(t, srv, model)
	})
	t.Run("failed", func(t *testing.T) {
		model := newSuggestModel(t, "fail")
		_, srv := suggestServer(t)
		resp := sendTurn(t, srv, model, "agent-1", "Add a contact form to the page", true)
		if end, types := runEnd(t, resp); end != runFailed {
			t.Fatalf("the turn ended %q: %v", end, types)
		}
		expectNoSuggestion(t, srv, model)
	})
}

// A page that doesn't ask, and the Settings switch, turn it off.
func TestSuggestionOnlyWhenAskedAndSwitchedOn(t *testing.T) {
	t.Run("not asked", func(t *testing.T) {
		model := newSuggestModel(t, "finish")
		_, srv := suggestServer(t)
		if end, _ := runEnd(t, sendTurn(t, srv, model, "agent-1", "Add a contact form to the page", false)); end != runDone {
			t.Fatalf("the turn ended %q", end)
		}
		expectNoSuggestion(t, srv, model)
	})
	t.Run("switched off", func(t *testing.T) {
		model := newSuggestModel(t, "finish")
		s, srv := suggestServer(t)
		set := httptest.NewRecorder()
		s.handleSuggestionSettings(set, httptest.NewRequest(http.MethodPost, "/api/suggestions", strings.NewReader(`{"enabled":false}`)))
		if set.Code != http.StatusOK || !strings.Contains(set.Body.String(), `"enabled":false`) || agent.SuggestionsEnabled() {
			t.Fatalf("switching off: %d %s", set.Code, set.Body)
		}
		if end, _ := runEnd(t, sendTurn(t, srv, model, "agent-1", "Add a contact form to the page", true)); end != runDone {
			t.Fatalf("the turn ended %q", end)
		}
		expectNoSuggestion(t, srv, model)

		on := httptest.NewRecorder()
		s.handleSuggestionSettings(on, httptest.NewRequest(http.MethodPost, "/api/suggestions", strings.NewReader(`{"enabled":true}`)))
		if !agent.SuggestionsEnabled() {
			t.Fatalf("switching back on: %d %s", on.Code, on.Body)
		}
		get := httptest.NewRecorder()
		s.handleSuggestionSettings(get, httptest.NewRequest(http.MethodGet, "/api/suggestions", nil))
		if !strings.Contains(get.Body.String(), `"enabled":true`) {
			t.Errorf("the switch reads %s", get.Body)
		}
	})
}

func expectNoSuggestion(t *testing.T, srv *httptest.Server, model *suggestModel) {
	t.Helper()
	if code, e := fetchSuggestion(t, srv, "agent-1"); code != http.StatusNoContent {
		t.Errorf("the suggestion: %d %+v, want none", code, e)
	}
	time.Sleep(300 * time.Millisecond) // a request made in the background would be in by now
	if n, _ := model.suggestionRequests(); n != 0 {
		t.Errorf("%d suggestion requests, want none", n)
	}
}

// A new turn in the tab drops the last one's suggestion.
func TestNewTurnDropsTheSuggestion(t *testing.T) {
	s := New("0")
	run, _ := s.startRun("sess", "agent-1", "app", t.TempDir(), func() {})
	next := &nextSuggestion{done: make(chan struct{})}
	canceled := false
	next.cancel = func() { canceled = true }
	run.suggested = next
	run.finish(runDone)
	if again, _ := s.startRun("sess", "agent-1", "app", t.TempDir(), func() {}); again == nil {
		t.Fatal("the next turn was refused")
	}
	if !canceled || run.suggestion() != nil {
		t.Errorf("the last turn's suggestion is still asked for (canceled %v)", canceled)
	}
}
