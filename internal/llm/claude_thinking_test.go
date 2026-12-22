package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeClaude streams the given SSE events and records each request.
type fakeClaude struct {
	events  []string
	bodies  []string
	headers []http.Header
}

func (f *fakeClaude) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.bodies = append(f.bodies, string(body))
		f.headers = append(f.headers, r.Header.Clone())
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range f.events {
			fmt.Fprintf(w, "data: %s\n\n", e)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func claudeClient(model, baseURL string) *Client {
	return NewClientFromConfig(Config{Provider: "anthropic", Model: model, APIKey: "k", BaseURL: baseURL})
}

const thinkingThenToolStream = `{"type":"message_start","message":{"usage":{"input_tokens":10}}}
{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}
{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Checking the handler first."}}
{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig-1"}}
{"type":"content_block_stop","index":0}
{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}
{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Reading it."}}
{"type":"content_block_stop","index":1}
{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{}}}
{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}
{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"main.go\"}"}}
{"type":"content_block_stop","index":2}
{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":42}}`

func TestClaudeThinkingIsKeptAndSentBackUnchanged(t *testing.T) {
	fake := &fakeClaude{events: strings.Split(thinkingThenToolStream, "\n")}
	c := claudeClient("claude-opus-5-5", fake.server(t).URL)

	var progress []string
	prompt := []Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "fix the handler"}}
	reply, err := c.anthropicStreamChatOnce(context.Background(), prompt, nil, func(m Message) {
		if m.ReasoningContent != "" {
			progress = append(progress, m.ReasoningContent)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.ToolCalls) != 1 || reply.ToolCalls[0].Function.Arguments != `{"path":"main.go"}` || reply.Content != "Reading it." {
		t.Fatalf("reply = %+v", reply)
	}
	if len(progress) != 1 || progress[0] != "Checking the handler first." {
		t.Fatalf("progress notes = %q", progress)
	}

	// The request carried the thinking controls Opus 5.5 takes.
	first := fake.bodies[0]
	for _, want := range []string{
		`"thinking":{"type":"adaptive","display":"updates","block_binding":{"prefix_mismatch_behavior":"drop_block"}}`,
		`"fallbacks":"default"`,
		`"max_tokens":32000`,
	} {
		if !strings.Contains(first, want) {
			t.Errorf("first request missing %s: %s", want, first)
		}
	}
	beta := fake.headers[0].Get("anthropic-beta")
	for _, want := range []string{"thinking-binding-controls-2026-08-01", "thinking-display-updates-2026-08-18", "server-side-fallback-2026-07-01"} {
		if !strings.Contains(beta, want) {
			t.Errorf("anthropic-beta %q missing %s", beta, want)
		}
	}

	// Next step of the tool loop: the thinking block goes back first, exactly.
	next := append(prompt, reply, Message{Role: "tool", ToolCallID: "toolu_1", Content: "package main"})
	body, err := c.buildAnthropicRequest(next, nil, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Messages []struct {
			Role    string            `json:"role"`
			Content []json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatal(err)
	}
	assistant := req.Messages[1]
	if assistant.Role != "assistant" || len(assistant.Content) != 3 {
		t.Fatalf("assistant turn = %s", body)
	}
	var thinking map[string]string
	_ = json.Unmarshal(assistant.Content[0], &thinking)
	if thinking["type"] != "thinking" || thinking["thinking"] != "Checking the handler first." || thinking["signature"] != "sig-1" {
		t.Fatalf("thinking block not replayed unchanged: %s", assistant.Content[0])
	}
	if !strings.Contains(string(assistant.Content[2]), `"input":{"path":"main.go"}`) {
		t.Fatalf("tool_use block = %s", assistant.Content[2])
	}
}

// A 5.6 model rejects a long chat SpinUI has trimmed unless the request says
// what to do with thinking that no longer matches, just as 5.5 does. Their IDs
// also start with the older claude-opus-5 and claude-sonnet-5.
func TestClaude56TakesTheSameControlsAs55(t *testing.T) {
	for _, pair := range [][2]string{
		{"claude-opus-5-6", "claude-opus-5-5"},
		{"claude-sonnet-5-6", "claude-sonnet-5-5"},
	} {
		if got, want := claudeProfileFor(pair[0]), claudeProfileFor(pair[1]); got != want {
			t.Errorf("%s = %+v, want %+v as for %s", pair[0], got, want, pair[1])
		}
	}
	body, _ := claudeClient("claude-opus-5-6", "").buildAnthropicRequest([]Message{{Role: "user", Content: "go"}}, nil, true, 0)
	if want := `"block_binding":{"prefix_mismatch_behavior":"drop_block"}`; !strings.Contains(string(body), want) {
		t.Errorf("request missing %s: %s", want, body)
	}
}

func TestClaudeEditedTurnIsRebuiltWithoutThinking(t *testing.T) {
	fake := &fakeClaude{events: strings.Split(thinkingThenToolStream, "\n")}
	c := claudeClient("claude-opus-5-5", fake.server(t).URL)
	reply, err := c.anthropicStreamChatOnce(context.Background(), []Message{{Role: "user", Content: "go"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	reply.Content = "Reading it. (edited)" // e.g. history trimming rewrote the turn
	body, _ := c.buildAnthropicRequest([]Message{{Role: "user", Content: "go"}, reply}, nil, true, 0)
	if strings.Contains(string(body), `"type":"thinking"`) || !strings.Contains(string(body), "(edited)") {
		t.Fatalf("an edited turn must not replay its old thinking: %s", body)
	}
}

func TestClaudeFallbackDropsTheDeclinedAttempt(t *testing.T) {
	stream := `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}
{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"declined"}}
{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}
{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Looking "}}
{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_declined","name":"run","input":{}}}
{"type":"content_block_start","index":3,"content_block":{"type":"fallback","from":{"model":"claude-opus-5-5"},"to":{"model":"claude-opus-4-8"}}}
{"type":"content_block_start","index":4,"content_block":{"type":"text","text":""}}
{"type":"content_block_delta","index":4,"delta":{"type":"text_delta","text":"at the logs."}}
{"type":"content_block_start","index":5,"content_block":{"type":"tool_use","id":"toolu_ok","name":"read_file","input":{}}}
{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`
	fake := &fakeClaude{events: strings.Split(stream, "\n")}
	c := claudeClient("claude-opus-5-5", fake.server(t).URL)
	reply, err := c.anthropicStreamChatOnce(context.Background(), []Message{{Role: "user", Content: "go"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.ToolCalls) != 1 || reply.ToolCalls[0].ID != "toolu_ok" {
		t.Fatalf("only the fallback model's tool call may run: %+v", reply.ToolCalls)
	}
	if reply.Content != "Looking at the logs." {
		t.Fatalf("content = %q", reply.Content)
	}
	body, _ := c.buildAnthropicRequest([]Message{{Role: "user", Content: "go"}, reply}, nil, true, 0)
	s := string(body)
	if strings.Contains(s, "declined") || !strings.Contains(s, `"type":"fallback"`) || !strings.Contains(s, "toolu_ok") {
		t.Fatalf("echo after a fallback must drop the declined attempt and keep the boundary: %s", s)
	}
}

func TestClaudeRefusalIsExplainedNotShownAsAnAnswer(t *testing.T) {
	stream := `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}
{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Here is how to"}}
{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"category":"cyber"}},"usage":{"output_tokens":3}}`
	fake := &fakeClaude{events: strings.Split(stream, "\n")}
	c := claudeClient("claude-sonnet-5-5", fake.server(t).URL)
	reply, err := c.anthropicStreamChatOnce(context.Background(), []Message{{Role: "user", Content: "go"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(MessageString(reply), "Claude declined this request (cyber).") || len(reply.ToolCalls) != 0 || reply.FinishReason != "stop" {
		t.Fatalf("reply = %+v", reply)
	}
}

func TestClaudeRequestShapesByModel(t *testing.T) {
	cases := []struct {
		model          string
		quick          bool
		want, notWant  []string
		betaWant       string
		maxTokensFloor int
	}{
		{model: "claude-haiku-5-5", want: []string{`"block_binding"`}, notWant: []string{`"display"`, `"fallbacks"`}, betaWant: "thinking-binding-controls-2026-08-01", maxTokensFloor: 32000},
		{model: "claude-opus-5-5", quick: true, want: []string{`"effort":"low"`, `"block_binding"`}, notWant: []string{`"display"`}, maxTokensFloor: 16000},
		{model: "claude-sonnet-4-6", notWant: []string{`"thinking"`, `"fallbacks"`, `"output_config"`}},
	}
	for _, tc := range cases {
		c := claudeClient(tc.model, "http://unused")
		body, betas, err := c.buildAnthropicRequestWith([]Message{{Role: "user", Content: "hi"}}, nil, !tc.quick, 1024, tc.quick)
		if err != nil {
			t.Fatal(err)
		}
		s := string(body)
		for _, w := range tc.want {
			if !strings.Contains(s, w) {
				t.Errorf("%s: missing %s in %s", tc.model, w, s)
			}
		}
		for _, w := range tc.notWant {
			if strings.Contains(s, w) {
				t.Errorf("%s: unexpected %s in %s", tc.model, w, s)
			}
		}
		if tc.betaWant != "" && !strings.Contains(strings.Join(betas, ","), tc.betaWant) {
			t.Errorf("%s: betas %v missing %s", tc.model, betas, tc.betaWant)
		}
		var req anthropicRequest
		_ = json.Unmarshal(body, &req)
		floor := tc.maxTokensFloor
		if floor == 0 {
			floor = 1024
		}
		if req.MaxTokens != floor {
			t.Errorf("%s: max_tokens = %d, want %d", tc.model, req.MaxTokens, floor)
		}
		if tc.model == "claude-sonnet-4-6" && len(betas) != 0 {
			t.Errorf("older model got betas %v", betas)
		}
	}
}

func TestClaudeBetasCanBeSwitchedOff(t *testing.T) {
	t.Setenv("SPINUI_CLAUDE_BETAS", "off")
	t.Setenv("SPINUI_CLAUDE_EFFORT", "high")
	c := claudeClient("claude-opus-5-5", "http://unused")
	body, betas, _ := c.buildAnthropicRequestWith([]Message{{Role: "user", Content: "hi"}}, nil, true, 0, false)
	s := string(body)
	if len(betas) != 0 || strings.Contains(s, `"thinking"`) || strings.Contains(s, `"fallbacks"`) || !strings.Contains(s, `"effort":"high"`) {
		t.Fatalf("betas=%v body=%s", betas, s)
	}
}
