package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// bigTools is about chars characters of tool definitions.
func bigTools(chars int) []ToolDefinition {
	return []ToolDefinition{{Type: "function", Function: FunctionDefinition{
		Name: "big", Description: strings.Repeat("d", chars), Parameters: map[string]any{"type": "object"},
	}}}
}

// longHistory is a conversation of rounds tool rounds, about 3,000 characters
// each.
func longHistory(rounds int) []Message {
	msgs := []Message{{Role: "system", Content: "You are a coding agent."}, {Role: "user", Content: "Fix the bug."}}
	for i := range rounds {
		id := fmt.Sprintf("call_%d", i)
		msgs = append(msgs,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"a.go"}`}}}},
			Message{Role: "tool", ToolCallID: id, Name: "read_file", Content: strings.Repeat("x", 2900)})
	}
	return msgs
}

// The tools, the conversation and the reply share one window, so together
// they must fit it. Groq's is the smallest among the hosted models.
func TestBudgetLeavesRoomForToolsAndReply(t *testing.T) {
	tools := bigTools(100_000) // what a project with MCP servers really sends
	for _, m := range []struct{ provider, model string }{
		{"groq", "openai/gpt-oss-120b"},
		{"openrouter", "some/unlisted-model"},
		{"anthropic", "claude-haiku-4-5"},
		{"anthropic", "claude-opus-5-5"},
		{"openai", "gpt-6-sol"},
		{"deepseek", "deepseek-flash"},
	} {
		const reply = 32_000
		window, _ := contextLimitsFor(m.provider, m.model)
		budget := contextCharBudget(m.provider, m.model, 0, tools, reply)
		if used := (budget+toolChars(tools))/charsPerToken + reply; used > window {
			t.Errorf("%s/%s: conversation, tools and reply come to %d tokens, over its %d window", m.provider, m.model, used, window)
		}
		if without := contextCharBudget(m.provider, m.model, 0, nil, reply); budget > without {
			t.Errorf("%s/%s: the budget grew with tools: %d > %d", m.provider, m.model, budget, without)
		}
	}
}

func TestBudgetFollowsTheModel(t *testing.T) {
	local := contextCharBudget(LocalProviderID, "qwen3:8b", 0, nil, 8_192)
	claude := contextCharBudget("anthropic", "claude-sonnet-5-5", 0, nil, 32_000)
	gemini := contextCharBudget("gemini", "gemini-4-hydrogen", 0, nil, 8_192)
	if !(local < claude && claude < gemini) {
		t.Fatalf("expected local (%d) < claude (%d) < gemini (%d)", local, claude, gemini)
	}
	// Claude's window is 1M, but its history is trimmed at 200K tokens, with
	// or without a lot of tools.
	if with := contextCharBudget("anthropic", "claude-sonnet-5-5", 0, bigTools(100_000), 32_000); claude != 600_000 || with != 600_000 {
		t.Fatalf("claude budget = %d, %d with tools, want 600000 for both", claude, with)
	}
	if got := contextCharBudget(LocalProviderID, "tiny", 0, bigTools(200_000), 8_192); got != minHistoryChars {
		t.Fatalf("budget with oversized tools = %d, want the %d floor", got, minHistoryChars)
	}
}

func TestIsContextOverflow(t *testing.T) {
	for _, msg := range []string{
		`anthropic API error 400: {"error":{"type":"invalid_request_error","message":"prompt is too long: 212034 tokens > 200000 maximum"}}`,
		`groq API error 400: {"error":{"message":"Please reduce the length of the messages or completion.","code":"context_length_exceeded"}}`,
		`deepseek API error 400: This model's maximum context length is 1048576 tokens.`,
		`gemini API error 400: The input token count (1200000) exceeds the maximum number of tokens allowed (1048576).`,
	} {
		if !isContextOverflow(errors.New(msg)) {
			t.Errorf("not seen as too long: %s", msg)
		}
	}
	for _, msg := range []string{
		`groq API error 413: Request too large for model on tokens per minute (TPM)`,
		`anthropic API error 529: overloaded`,
		`openai API error 400: Invalid schema for function`,
	} {
		if isContextOverflow(errors.New(msg)) {
			t.Errorf("seen as too long: %s", msg)
		}
	}
	if isContextOverflow(nil) {
		t.Error("nil seen as too long")
	}
}

// A provider that still finds the request too long gets a shorter one at
// once, and the next step of the run fits the first time.
func TestTooLongRequestIsTrimmedAndSentAgain(t *testing.T) {
	const limit = 150_000 // bytes the server takes
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sizes = append(sizes, len(body))
		if len(body) > limit {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"Please reduce the length of the messages or completion.","code":"context_length_exceeded"}}`)
			return
		}
		var req struct {
			Messages []Message `json:"messages"`
		}
		if err := json.Unmarshal(body, &req); err != nil || len(req.Messages) < 3 || MessageString(req.Messages[1]) != "Fix the bug." {
			t.Errorf("the trimmed request lost the task: %v", err)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewClientFromConfig(Config{Provider: "groq", Model: "openai/gpt-oss-120b", BaseURL: srv.URL, APIKey: "test"})
	retried := false
	onRetry := func(int, int, error) { retried = true }
	history := longHistory(90)
	msg, err := c.StreamChat(context.Background(), history, nil, nil, onRetry)
	if err != nil || MessageString(msg) != "done" {
		t.Fatalf("reply = %q, %v (sizes %v)", MessageString(msg), err, sizes)
	}
	if len(sizes) < 2 || retried {
		t.Fatalf("sizes %v, shown as a connection problem: %v", sizes, retried)
	}
	sizes = nil
	if _, err := c.StreamChat(context.Background(), append(history, longHistory(1)[2:]...), nil, nil, onRetry); err != nil || len(sizes) != 1 {
		t.Fatalf("next step: %v, sizes %v, want one request", err, sizes)
	}
}

// A request that can't get any shorter reports the provider's error instead
// of being sent over and over.
func TestTooLongRequestGivesUpWhenNothingIsLeftToTrim(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"maximum context length is 10 tokens"}}`)
	}))
	defer srv.Close()
	c := NewClientFromConfig(Config{Provider: "groq", Model: "openai/gpt-oss-120b", BaseURL: srv.URL, APIKey: "test"})
	_, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "maximum context length") || calls != 1 {
		t.Fatalf("err = %v after %d calls, want the provider's error after 1", err, calls)
	}
}

func TestFullClaudeWindowCountsAsCutOff(t *testing.T) {
	if got := normalizeAnthropicStopReason("model_context_window_exceeded"); got != "length" {
		t.Fatalf("stop reason = %q, want length, so the run continues", got)
	}
}

// Quick tasks (titles, commit messages) ask for a few dozen tokens, which
// reasoning alone would use up.
func TestOpenAIReasoningHasRoomForTheAnswer(t *testing.T) {
	c := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6-luna"})
	for _, tc := range []struct {
		model     string
		requested int
		stream    bool
		want      int
	}{
		{"gpt-6-luna", 64, false, 16000},
		{"gpt-6-sol", 8192, true, 32000},
		{"gpt-6-sol", 64000, true, 64000},
		{"gpt-4o", 64, false, 64},
	} {
		c.cfg.Model = tc.model
		body, err := c.buildOpenAIResponsesRequest([]Message{{Role: "user", Content: "hi"}}, nil, tc.stream, tc.requested, true)
		if err != nil {
			t.Fatal(err)
		}
		var req openAIResponsesRequest
		if err := json.Unmarshal(body, &req); err != nil || req.MaxOutputTokens != tc.want {
			t.Errorf("%s asked for %d: max_output_tokens = %d, want %d (%v)", tc.model, tc.requested, req.MaxOutputTokens, tc.want, err)
		}
	}
}

// Gemini 4 and Helium think at high effort by default, and Google counts that
// toward max_tokens.
func TestGeminiThinkingHasRoomForTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		provider, model string
		requested       int
		stream          bool
		want            int
	}{
		{"gemini", "gemini-helium", 8192, true, 32000},
		{"gemini", "gemini-helium", 64, false, 16000},
		{"gemini", "gemini-helium", 64000, true, 64000},
		{"gemini", "gemini-4-hydrogen", 8192, true, 32000},
		{"gemini", "gemini-3.5-flash-lite", 8192, true, 8192}, // barely thinks by default
		{"deepseek", "deepseek-flash", 8192, true, 8192},
	} {
		c := NewClientFromConfig(Config{Provider: tc.provider, Model: tc.model})
		body, err := c.buildChatRequestWithMax([]Message{{Role: "user", Content: "hi"}}, nil, tc.stream, tc.requested)
		if err != nil {
			t.Fatal(err)
		}
		var req chatRequest
		if err := json.Unmarshal(body, &req); err != nil || req.MaxTokens != tc.want {
			t.Errorf("%s asked for %d: max_tokens = %d, want %d (%v)", tc.model, tc.requested, req.MaxTokens, tc.want, err)
		}
	}
}

// With a large system prompt and many tools a small window is full before
// the conversation starts. The model still has to see its last steps, or it
// does them again.
func TestSmallWindowKeepsTheLastSteps(t *testing.T) {
	c := NewClientFromConfig(Config{Provider: LocalProviderID, Model: "some-model", BaseURL: "http://localhost:1/v1"})
	history := longHistory(5)
	history[0].Content = strings.Repeat("rule ", 9_000) // 45,000 characters
	for i := range history {
		if history[i].Role == "tool" {
			history[i].Content = "done"
		}
	}
	tools := bigTools(40_000)
	sent := TrimMessagesForBudget(history, c.historyBudget(history, tools, 8_192))
	if len(sent) != len(history) {
		t.Fatalf("%d of %d messages sent; five short steps should all stay", len(sent), len(history))
	}
}
