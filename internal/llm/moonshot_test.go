package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildKimiK3RequestPreservesReasoningAndEffort(t *testing.T) {
	// The suite may run with KIMI_REASONING_EFFORT set in the ambient env
	// (e.g. loaded from .env). Clear it so this test exercises the "high"
	// quality default, not whatever the host environment happens to use.
	// Note: t.Setenv forbids t.Parallel(), so this test runs sequentially.
	t.Setenv("KIMI_REASONING_EFFORT", "")

	client := NewClientFromConfig(Config{Provider: "moonshot", Model: "kimi-k3"})
	body, err := client.buildChatRequestWithMax(
		[]Message{
			{Role: "user", Content: "build a page"},
			{
				Role:             "assistant",
				Content:          "",
				ReasoningContent: "I should list projects first.",
				ToolCalls: []ToolCall{{
					ID:   "call-1",
					Type: "function",
					Function: FunctionCall{
						Name:      "list_projects",
						Arguments: `{}`,
					},
				}},
			},
			{Role: "tool", ToolCallID: "call-1", Name: "list_projects", Content: "[]"},
		},
		[]ToolDefinition{{
			Type: "function",
			Function: FunctionDefinition{
				Name:       "list_projects",
				Parameters: map[string]any{"type": "object"},
			},
		}},
		true,
		65536,
	)
	if err != nil {
		t.Fatal(err)
	}

	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.MaxCompletionTokens != 65536 || request.MaxTokens != 0 {
		t.Fatalf("unexpected token params: %#v", request)
	}
	// "low" made K3 skip the research and design tool calls the system prompt
	// asks for, so the default trades some speed for tool-use quality.
	if request.ReasoningEffort != "high" {
		t.Fatalf("reasoning_effort = %q, want high (quality default)", request.ReasoningEffort)
	}
	if request.Thinking != nil {
		t.Fatalf("K3 should not send thinking block: %#v", request.Thinking)
	}

	payload := string(body)
	if !strings.Contains(payload, `"reasoning_content":"I should list projects first."`) {
		t.Fatalf("preserved thinking missing from request: %s", payload)
	}
	if strings.Contains(payload, `"max_tokens"`) {
		t.Fatalf("Kimi request should use max_completion_tokens: %s", payload)
	}
}

func TestBuildKimiK27RequestEnablesThinking(t *testing.T) {
	t.Parallel()

	client := NewClientFromConfig(Config{Provider: "moonshot", Model: "kimi-k2.7-code"})
	body, err := client.buildChatRequestWithMax(
		[]Message{{Role: "user", Content: "hi"}},
		nil,
		false,
		8192,
	)
	if err != nil {
		t.Fatal(err)
	}
	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.ReasoningEffort != "" {
		t.Fatalf("K2.7 should not set reasoning_effort: %#v", request)
	}
	if request.Thinking == nil || request.Thinking.Type != "enabled" || request.Thinking.Keep != "all" {
		t.Fatalf("unexpected thinking config: %#v", request.Thinking)
	}
}

func TestReasoningContentRoundTripJSON(t *testing.T) {
	t.Parallel()

	raw := []byte(`{"role":"assistant","content":"done","reasoning_content":"plan A then B","tool_calls":[{"id":"1","type":"function","function":{"name":"list_dir","arguments":"{}"}}]}`)
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.ReasoningContent != "plan A then B" {
		t.Fatalf("reasoning_content not unmarshaled: %#v", msg)
	}
	out, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"reasoning_content":"plan A then B"`) {
		t.Fatalf("reasoning_content not remarsaled: %s", out)
	}
}

func TestKimiReasoningEffortFromConfig(t *testing.T) {
	t.Parallel()
	client := NewClientFromConfig(Config{Provider: "moonshot", Model: "kimi-k3", ReasoningEffort: "max"})
	body, err := client.buildChatRequestWithMax([]Message{{Role: "user", Content: "hi"}}, nil, false, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var request chatRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.ReasoningEffort != "max" {
		t.Fatalf("reasoning_effort = %q, want max from config", request.ReasoningEffort)
	}
}

func TestKimiDefaultMaxOutputTokens(t *testing.T) {
	t.Setenv("MAX_OUTPUT_TOKENS", "8192")
	t.Setenv("KIMI_MAX_OUTPUT_TOKENS", "")
	client := NewClientFromConfig(Config{Provider: "moonshot", Model: "kimi-k3"})
	if got := client.maxOutputTokens(); got != 131072 {
		t.Fatalf("maxOutputTokens() = %d, want 131072 despite small MAX_OUTPUT_TOKENS", got)
	}
}
