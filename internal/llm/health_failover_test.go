package llm

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHealthScoreboardCooldownAndRecovery(t *testing.T) {
	resetHealthForTest()
	h := globalHealth
	key := "test|model"

	if !h.isAvailable(key, time.Now()) {
		t.Fatal("expected fresh key to be available")
	}

	h.recordFailure(key, errors.New("429 too many requests"))
	if h.isAvailable(key, time.Now()) {
		t.Fatal("expected key to cool down after rate limit failure")
	}

	h.recordSuccess(key)
	if !h.isAvailable(key, time.Now()) {
		t.Fatal("expected key to recover after success")
	}
}

func TestCooldownAndEligibilityClassification(t *testing.T) {
	rate := errors.New("429 rate limit exceeded")
	server := errors.New("503 service unavailable")
	timeout := errors.New("context deadline exceeded")
	badReq := errors.New("400 invalid request body")

	if !isRateLimitError(rate) || isRateLimitError(server) {
		t.Fatal("isRateLimitError misclassified")
	}
	if !isServerError(server) || isServerError(rate) {
		t.Fatal("isServerError misclassified")
	}
	if !isTimeoutError(timeout) || isTimeoutError(server) {
		t.Fatal("isTimeoutError misclassified")
	}
	if providerDownError(badReq) {
		t.Fatal("400 should not be provider-down")
	}
	if !failoverEligible(rate) || !failoverEligible(server) || !failoverEligible(timeout) {
		t.Fatal("provider-down errors should be failover-eligible")
	}
	if failoverEligible(badReq) {
		t.Fatal("bad request should not be failover-eligible")
	}
	if got := cooldownFor(rate, 1); got != 20*time.Second {
		t.Fatalf("rate limit cooldown = %v, want 20s", got)
	}
	if got := cooldownFor(server, 1); got != 10*time.Second {
		t.Fatalf("server error cooldown = %v, want 10s", got)
	}
	if got := cooldownFor(timeout, 1); got != 5*time.Second {
		t.Fatalf("timeout cooldown = %v, want 5s", got)
	}
}

func TestCatalogForRoleOrdering(t *testing.T) {
	fast := catalogForRole("fast")
	if len(fast) == 0 {
		t.Fatal("expected fast models in catalog")
	}
	for i := 1; i < len(fast); i++ {
		if fast[i-1].Priority["fast"] > fast[i].Priority["fast"] {
			t.Fatalf("fast models not sorted by priority: %#v then %#v", fast[i-1], fast[i])
		}
	}

	vision := catalogForRole("vision")
	hasVision := false
	for _, s := range vision {
		if s.Vision {
			hasVision = true
		}
	}
	if !hasVision {
		t.Fatal("expected vision role to include vision-capable models")
	}
}

func TestFailoverHopsToNextCandidate(t *testing.T) {
	resetHealthForTest()

	sub1 := NewClientFromConfig(Config{Provider: "p1", Model: "m1"})
	sub2 := NewClientFromConfig(Config{Provider: "p2", Model: "m2"})

	orchestrator := NewClientFromConfig(Config{Provider: "suicode", Model: "auto"})
	orchestrator.routed = sub1
	orchestrator.failover = []*Client{sub1, sub2}

	var from, to RouteDecision
	fired := false
	orchestrator.OnFailover = func(f, tt RouteDecision) {
		fired = true
		from, to = f, tt
	}

	var calls []string
	got, err := failover(orchestrator, func(sub *Client) (Message, error) {
		calls = append(calls, sub.cfg.Provider)
		if sub.cfg.Provider == "p1" {
			return Message{}, errors.New("429 too many requests")
		}
		return Message{Role: "assistant", Content: "ok"}, nil
	})
	if err != nil {
		t.Fatalf("failover returned error: %v", err)
	}
	if len(calls) != 2 || calls[0] != "p1" || calls[1] != "p2" {
		t.Fatalf("calls = %v, want [p1 p2]", calls)
	}
	if got.Content != "ok" {
		t.Fatalf("got content %v, want ok", got.Content)
	}
	if !fired || from.Provider != "p1" || to.Provider != "p2" {
		t.Fatalf("OnFailover got from=%+v to=%+v (fired=%v), want p1 -> p2", from, to, fired)
	}
	if orchestrator.routed != sub2 {
		t.Fatalf("routed should switch to sub2")
	}
}

func TestFailoverFatalDoesNotHop(t *testing.T) {
	resetHealthForTest()

	sub1 := NewClientFromConfig(Config{Provider: "p1", Model: "m1"})
	sub2 := NewClientFromConfig(Config{Provider: "p2", Model: "m2"})

	orchestrator := NewClientFromConfig(Config{Provider: "suicode", Model: "auto"})
	orchestrator.routed = sub1
	orchestrator.failover = []*Client{sub1, sub2}

	hop := false
	orchestrator.OnFailover = func(f, tt RouteDecision) { hop = true }

	var calls []string
	_, err := failover(orchestrator, func(sub *Client) (Message, error) {
		calls = append(calls, sub.cfg.Provider)
		return Message{}, errors.New("400 invalid request body")
	})
	if err == nil {
		t.Fatal("expected fatal error to surface")
	}
	if len(calls) != 1 || calls[0] != "p1" {
		t.Fatalf("calls = %v, want only [p1]", calls)
	}
	if hop {
		t.Fatal("OnFailover should not fire for fatal error")
	}
}

// ensure the classification helpers are defensive for nil errors.
func TestErrorClassifiersNilSafe(t *testing.T) {
	if isRateLimitError(nil) || isServerError(nil) || isTimeoutError(nil) {
		t.Fatal("nil error should not match any classifier")
	}
	if providerDownError(nil) || failoverEligible(nil) {
		t.Fatal("nil error should not be provider-down or failover-eligible")
	}
}

// keep strings import used even if future refactors trim classification checks.
var _ = strings.ToLower
