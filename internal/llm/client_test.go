package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeModel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in, want string
	}{
		{"deepseek-v4-prodeepseek-v4-pro", "deepseek-v4-pro"},
		{"deepseek-chat", "deepseek-chat"},
		{"", ""},
		{"  gpt-4o-mini  ", "gpt-4o-mini"},
	}
	for _, tc := range cases {
		if got := normalizeModel(tc.in); got != tc.want {
			t.Fatalf("normalizeModel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNormalizeMessagesForAPI(t *testing.T) {
	t.Parallel()

	msgs := []Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "build something"},
		{
			Role: "assistant",
			ToolCalls: []ToolCall{{
				ID:   "call-1",
				Type: "function",
				Function: FunctionCall{
					Name:      "list_projects",
					Arguments: `{}`,
				},
			}},
		},
		{Role: "tool", ToolCallID: "call-1", Name: "list_projects", Content: ""},
	}

	client := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-chat"})
	raw, err := json.Marshal(chatRequest{Messages: client.normalizeMessagesForAPI(msgs)})
	if err != nil {
		t.Fatal(err)
	}
	payload := string(raw)
	if !strings.Contains(payload, `"content":""`) {
		t.Fatalf("assistant message should include empty content field: %s", payload)
	}
	if !strings.Contains(payload, `"(no output)"`) {
		t.Fatalf("tool message with empty output should be normalized: %s", payload)
	}
}

func TestBuildOpenAIGPT56RequestUsesCompatibleChatParameters(t *testing.T) {
	t.Parallel()

	client := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-5.6-terra"})
	body, err := client.buildChatRequestWithMax(
		[]Message{{Role: "user", Content: "build something"}},
		[]ToolDefinition{{
			Type: "function",
			Function: FunctionDefinition{
				Name:       "list_files",
				Parameters: map[string]any{"type": "object"},
			},
		}},
		true,
		4096,
	)
	if err != nil {
		t.Fatal(err)
	}

	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.MaxCompletionTokens != 4096 || request.MaxTokens != 0 {
		t.Fatalf("unexpected OpenAI token parameters: %#v", request)
	}
	if request.ReasoningEffort != "none" {
		t.Fatalf("reasoning_effort = %q, want none", request.ReasoningEffort)
	}
	if !request.Stream || len(request.Tools) != 1 {
		t.Fatalf("stream/tools were not preserved: %#v", request)
	}
	payload := string(body)
	if strings.Contains(payload, `"max_tokens"`) {
		t.Fatalf("GPT-5.6 request should not send deprecated max_tokens: %s", payload)
	}
}

func TestBuildLegacyOpenAIRequestKeepsMaxTokens(t *testing.T) {
	t.Parallel()

	client := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-4.1"})
	body, err := client.buildChatRequestWithMax([]Message{{Role: "user", Content: "hello"}}, nil, false, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.MaxTokens != 1024 || request.MaxCompletionTokens != 0 || request.ReasoningEffort != "" {
		t.Fatalf("unexpected legacy OpenAI parameters: %#v", request)
	}
}

func TestMergeToolCallsPreservesThoughtSignature(t *testing.T) {
	msg := Message{Role: "assistant"}
	mergeToolCalls(&msg, []ToolCall{
		{
			Index: 0,
			ID:    "call-1",
			Type:  "function",
			Function: FunctionCall{
				Name:      "list_projects",
				Arguments: `{}`,
			},
			ExtraContent: &ToolCallExtra{
				Google: &GoogleToolCallExtra{
					ThoughtSignature: "sig-abc123",
				},
			},
		},
	})

	if len(msg.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(msg.ToolCalls))
	}
	got := msg.ToolCalls[0].ExtraContent
	if got == nil || got.Google == nil || got.Google.ThoughtSignature != "sig-abc123" {
		t.Fatalf("thought signature not preserved: %#v", got)
	}

	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	payload := string(raw)
	if !json.Valid(raw) {
		t.Fatalf("invalid json: %s", payload)
	}
	for _, want := range []string{`"extra_content"`, `"thought_signature"`, `"sig-abc123"`} {
		if !strings.Contains(payload, want) {
			t.Fatalf("serialized message missing %q: %s", want, payload)
		}
	}
}

func TestMergeToolCallsMergesSignatureFromLaterChunk(t *testing.T) {
	msg := Message{Role: "assistant"}
	mergeToolCalls(&msg, []ToolCall{
		{
			Index: 0,
			ID:    "call-1",
			Type:  "function",
			Function: FunctionCall{
				Name: "list_projects",
			},
		},
	})
	mergeToolCalls(&msg, []ToolCall{
		{
			Index: 0,
			ID:    "call-1",
			ExtraContent: &ToolCallExtra{
				Google: &GoogleToolCallExtra{
					ThoughtSignature: "sig-late",
				},
			},
		},
	})

	got := msg.ToolCalls[0].ExtraContent
	if got == nil || got.Google == nil || got.Google.ThoughtSignature != "sig-late" {
		t.Fatalf("late thought signature not merged: %#v", got)
	}
}
