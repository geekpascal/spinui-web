package server

// suggestapi.go — the message the IDE suggests after a finished turn.
//
// When a turn ends with its answer, and the page that sent it asked for one
// (suggestNext), the run's own model is asked on its quick path for the
// message the user is most likely to send next (agent/suggest.go). It's asked
// in the background: the run ends at once, and the page fetches the
// suggestion with GET /api/agent/suggestion, which waits for it. A stopped or
// failed turn asks nothing. A new turn in the tab, or closing it, drops it.

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"spinui/internal/agent"
	"spinui/internal/config"
	"spinui/internal/llm"
)

// suggestTimeout bounds the suggestion request, and a page's wait for it.
const suggestTimeout = 30 * time.Second

// nextSuggestion is the message suggested after a run's turn.
type nextSuggestion struct {
	cancel context.CancelFunc
	done   chan struct{} // closed once text is set, or the request gave up
	text   string
}

// suggestNext asks client for the next message after the turn recap sums
// up, in the background. The page fetches it with GET /api/agent/suggestion.
func (run *agentRun) suggestNext(client *llm.Client, recap *agent.TurnRecap) {
	ctx, cancel := context.WithTimeout(context.Background(), suggestTimeout)
	next := &nextSuggestion{cancel: cancel, done: make(chan struct{})}
	run.mu.Lock()
	if run.suggested != nil {
		run.suggested.cancel()
	}
	run.suggested = next
	run.mu.Unlock()
	go func() {
		defer cancel()
		text, err := agent.SuggestNext(ctx, client, recap)
		if err != nil && ctx.Err() == nil {
			log.Printf("suggested message for %s/%s: %v", run.sessionID, run.agentID, err)
		}
		next.text = text
		close(next.done)
	}()
}

// dropSuggestion stops the run's suggestion request, if it's still going:
// a new turn started in its tab, or the tab closed.
func (run *agentRun) dropSuggestion() {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.suggested != nil {
		run.suggested.cancel()
		run.suggested = nil
	}
}

func (run *agentRun) suggestion() *nextSuggestion {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.suggested
}

// handleAgentSuggestion answers GET ?session=&agent= with the message
// suggested after the agent tab's last turn, once it's ready, as an event:
// {"type":"suggestion","content":"…"}. It answers 204 when there's none: the
// turn was stopped or failed, suggestions are off, a newer turn began, or the
// model saw no clear next step.
func (s *Server) handleAgentSuggestion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	run := s.findRun(sessionID, agentID)
	if agentID == "" || run == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	next := run.suggestion()
	if next == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	select {
	case <-next.done:
	case <-r.Context().Done():
		return
	case <-time.After(suggestTimeout + time.Second):
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Dropped meanwhile (a newer turn began, or the tab closed), or nothing
	// to suggest.
	if run.suggestion() != next || next.text == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, agent.Event{Type: "suggestion", Content: next.text})
}

// handleSuggestionSettings reads (GET) or sets (POST {"enabled": bool})
// whether a finished turn suggests a next message. The switch lives in the
// settings file, so the terminal app follows it too.
func (s *Server) handleSuggestionSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		config.Refresh() // switched in the terminal app since
	case http.MethodPost:
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		if err := agent.SetSuggestionsEnabled(req.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	default:
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": agent.SuggestionsEnabled()})
}
