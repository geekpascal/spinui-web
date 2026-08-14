package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A session's tool Registry carries per-run state (activeProject, activeAgent),
// so only one agent run may own it at a time. A second concurrent run on the
// same session must be refused rather than silently repointing the first run at
// a different project.
func TestChatRejectsSecondConcurrentRunInSession(t *testing.T) {
	// Config resolution runs before the session is claimed — an unusable
	// request is rejected without taking the slot — so the request has to get
	// past it to exercise the guard.
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-key-not-used")

	s := New("0")

	sess := s.getSession("session-a")
	if !sess.running.CompareAndSwap(false, true) {
		t.Fatal("fresh session already marked as running")
	}
	defer sess.running.Store(false)

	body := `{"task":"do something","sessionId":"session-a","agentId":"agent-2"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	s.handleChat(rec, req)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "already running") {
		t.Errorf("response does not explain the conflict: %s", rec.Body.String())
	}
	// The rejection must arrive as plain JSON, not a half-open NDJSON stream —
	// the client branches on the status code before it starts reading events.
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", ct)
	}
}

// Different sessions are independent: one busy session must not block another.
func TestChatConcurrencyGuardIsPerSession(t *testing.T) {
	s := New("0")

	busy := s.getSession("session-busy")
	busy.running.Store(true)
	defer busy.running.Store(false)

	other := s.getSession("session-free")
	if !other.running.CompareAndSwap(false, true) {
		t.Error("an unrelated session was blocked by a busy one")
	}
	other.running.Store(false)
}

// The guard is what serialises access, so claiming it concurrently must let
// exactly one caller through.
func TestSessionRunClaimIsExclusive(t *testing.T) {
	s := New("0")
	sess := s.getSession("session-race")

	const goroutines = 50
	var wg sync.WaitGroup
	var won int32
	var mu sync.Mutex

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			if sess.running.CompareAndSwap(false, true) {
				mu.Lock()
				won++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if won != 1 {
		t.Errorf("%d goroutines claimed the session, want exactly 1", won)
	}
}
