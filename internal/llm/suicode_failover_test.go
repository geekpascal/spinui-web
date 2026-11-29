package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeModel is a stand-in Chat Completions endpoint for one model.
type fakeModel struct {
	hits      atomic.Int32
	delay     time.Duration // how long a quick (non-streaming) request takes
	status    int           // non-zero: answer every request with this status
	lastQuick atomic.Value  // body of the last non-streaming request
}

func (f *fakeModel) server(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		if f.status != 0 {
			w.WriteHeader(f.status)
			fmt.Fprint(w, `{"error":{"message":"Server busy, please try again later"}}`)
			return
		}
		if !strings.Contains(string(body), `"stream":true`) {
			f.lastQuick.Store(string(body))
			select {
			case <-time.After(f.delay):
			case <-r.Context().Done():
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"fix: tidy the header"}}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// deepseekPool is a SuiCode orchestrator over two DeepSeek models, as in an
// IDE session with only a DeepSeek key.
func deepseekPool(t *testing.T, pro, flash *fakeModel) (orch, proClient, flashClient *Client) {
	t.Helper()
	resetHealthForTest()
	proClient = NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-v4-pro", APIKey: "k", BaseURL: pro.server(t)})
	flashClient = NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-flash", APIKey: "k", BaseURL: flash.server(t)})
	proClient.failFast, flashClient.failFast = true, true
	orch = NewClientFromConfig(Config{Provider: "suicode", Model: "auto"})
	orch.router = &suiCodeRouter{}
	orch.routed = proClient
	orch.failover = []*Client{proClient, flashClient}
	return orch, proClient, flashClient
}

// The failure seen in a real run: commit messages are asked for under a short
// deadline, and when that deadline ran out the router blamed the model, hopped
// to the next one with the same expired deadline, and so marked every model
// down. The next agent step then failed with "no available SuiCode models".
func TestCallerDeadlineDoesNotMarkModelsDown(t *testing.T) {
	pro, flash := &fakeModel{delay: 2 * time.Second}, &fakeModel{delay: 2 * time.Second}
	orch, proClient, flashClient := deepseekPool(t, pro, flash)
	hopped := false
	orch.OnFailover = func(RouteDecision, RouteDecision, error) { hopped = true }

	for i := 0; i < 4; i++ { // one per commit in a long run
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
		_, err := orch.QuickComplete(ctx, "Write a commit message.", "diff --git a/x b/x", 512)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(fmt.Sprint(err), "deadline exceeded") {
			t.Fatalf("commit message %d: err = %v, want the caller's deadline", i, err)
		}
	}
	if hopped || flash.hits.Load() != 0 {
		t.Fatalf("an expired deadline must not hop to another model (hopped=%v, flash hits=%d)", hopped, flash.hits.Load())
	}
	if !proClient.healthAvailable() || !flashClient.healthAvailable() {
		t.Fatal("the caller's own deadline was counted against a model's health")
	}

	// The next agent step still works.
	reply, err := orch.StreamChat(context.Background(), []Message{{Role: "user", Content: "next step"}}, nil, func(Message) {}, nil)
	if err != nil || MessageString(reply) != "done" {
		t.Fatalf("next step: %q, %v", MessageString(reply), err)
	}
}

// When every model is cooling down, the router tries the one that recovers
// first instead of failing without trying.
func TestAllModelsCoolingDownStillTriesTheSoonest(t *testing.T) {
	pro, flash := &fakeModel{}, &fakeModel{}
	orch, proClient, flashClient := deepseekPool(t, pro, flash)
	old := maxCooldownWait
	maxCooldownWait = 40 * time.Millisecond
	t.Cleanup(func() { maxCooldownWait = old })

	busy := errors.New("deepseek API error 503: server busy")
	proClient.recordHealthFailure(busy)
	proClient.recordHealthFailure(busy)   // 20s cooldown
	flashClient.recordHealthFailure(busy) // 10s: recovers first
	if proClient.healthAvailable() || flashClient.healthAvailable() {
		t.Fatal("setup: both models should be cooling down")
	}

	start := time.Now()
	reply, err := orch.StreamChat(context.Background(), []Message{{Role: "user", Content: "go"}}, nil, func(Message) {}, nil)
	if err != nil || MessageString(reply) != "done" {
		t.Fatalf("reply %q, err %v", MessageString(reply), err)
	}
	if flash.hits.Load() != 1 || pro.hits.Load() != 0 {
		t.Fatalf("should try the model that recovers first once (flash %d, pro %d)", flash.hits.Load(), pro.hits.Load())
	}
	if waited := time.Since(start); waited < 40*time.Millisecond {
		t.Fatalf("should wait out (part of) the cooldown first, waited %v", waited)
	}
	if !flashClient.healthAvailable() {
		t.Fatal("a success should clear the model's cooldown")
	}
}

// When models really are failing, the error and the failover event say why.
func TestFailoverSaysWhyEachModelFailed(t *testing.T) {
	pro, flash := &fakeModel{status: 503}, &fakeModel{status: 503}
	orch, _, _ := deepseekPool(t, pro, flash)
	var reason error
	orch.OnFailover = func(_, _ RouteDecision, r error) { reason = r }

	_, err := orch.StreamChat(context.Background(), []Message{{Role: "user", Content: "go"}}, nil, func(Message) {}, nil)
	msg := fmt.Sprint(err)
	if !strings.Contains(msg, "deepseek-v4-pro:") || !strings.Contains(msg, "deepseek-flash:") || !strings.Contains(msg, "503") {
		t.Fatalf("error should name each model and its failure: %s", msg)
	}
	if reason == nil || !strings.Contains(reason.Error(), "503") {
		t.Fatalf("failover event reason = %v", reason)
	}
}

func TestDeepSeekQuickTasksDontThink(t *testing.T) {
	c := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-v4-pro"})
	quick, _ := c.buildChatRequestFor([]Message{{Role: "user", Content: "hi"}}, nil, false, 512, true)
	normal, _ := c.buildChatRequestFor([]Message{{Role: "user", Content: "hi"}}, nil, true, 512, false)
	if !strings.Contains(string(quick), `"thinking":{"type":"disabled"}`) {
		t.Fatalf("quick DeepSeek request should switch thinking off: %s", quick)
	}
	if strings.Contains(string(normal), `"thinking"`) {
		t.Fatalf("agent steps should keep DeepSeek's thinking: %s", normal)
	}
	other := NewClientFromConfig(Config{Provider: "groq", Model: "openai/gpt-oss-120b"})
	if body, _ := other.buildChatRequestFor([]Message{{Role: "user", Content: "hi"}}, nil, false, 512, true); strings.Contains(string(body), `"thinking"`) {
		t.Fatalf("only DeepSeek gets the thinking switch: %s", body)
	}

	// And a commit message request actually sends it.
	m := &fakeModel{}
	c = NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-flash", APIKey: "k", BaseURL: m.server(t)})
	if _, err := c.QuickComplete(context.Background(), "Write a commit message.", "diff", 512); err != nil {
		t.Fatal(err)
	}
	if body, _ := m.lastQuick.Load().(string); !strings.Contains(body, `"thinking":{"type":"disabled"}`) {
		t.Fatalf("QuickComplete body = %s", body)
	}
}
