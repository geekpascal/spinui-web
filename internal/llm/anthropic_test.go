package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProvidersIncludeAnthropicAndExcludeOllama(t *testing.T) {
	var anthropic *Provider
	var openai *Provider
	for _, provider := range Providers() {
		provider := provider
		if provider.ID == "ollama" {
			t.Fatal("ollama should not be exposed in the Studio provider list")
		}
		if provider.ID == "anthropic" {
			anthropic = &provider
		}
		if provider.ID == "openai" {
			openai = &provider
		}
	}
	if anthropic == nil {
		t.Fatal("anthropic provider is missing")
	}
	if anthropic.EnvKey != "ANTHROPIC_API_KEY" || anthropic.DefaultModel == "" || len(anthropic.Models) == 0 {
		t.Fatalf("anthropic provider is incomplete: %#v", anthropic)
	}
	if openai == nil || openai.DefaultModel != "gpt-6-sol" {
		t.Fatalf("OpenAI provider should default to GPT-6 Sol: %#v", openai)
	}
}

func TestResolveConfigRejectsRemovedProvider(t *testing.T) {
	if _, err := ResolveConfig(Config{Provider: "ollama", Model: "qwen2.5-coder"}); err == nil {
		t.Fatal("expected removed provider to be rejected")
	}
}

func TestBuildAnthropicRequestConvertsToolsResultsAndImages(t *testing.T) {
	client := NewClientFromConfig(Config{Provider: "anthropic", Model: "claude-sonnet-4-6"}) // thinks only when asked
	body, err := client.buildAnthropicRequest([]Message{
		{Role: "system", Content: "You are a coding agent."},
		BuildVisionMessage("Inspect this", []StoredImage{{DataURL: "data:image/png;base64,aGVsbG8=", MimeType: "image/png"}}),
		{Role: "assistant", ToolCalls: []ToolCall{{
			ID: "toolu_1", Type: "function",
			Function: FunctionCall{Name: "read_file", Arguments: `{"path":"app.go"}`},
		}}},
		{Role: "tool", ToolCallID: "toolu_1", Content: "package main"},
	}, []ToolDefinition{{
		Type: "function",
		Function: FunctionDefinition{
			Name: "read_file", Description: "Read a file",
			Parameters: map[string]any{"type": "object"},
		},
	}}, false, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var request anthropicRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if request.System != "You are a coding agent." || request.MaxTokens != 2048 || len(request.Tools) != 1 {
		t.Fatalf("unexpected request metadata: %#v", request)
	}
	serialized := string(body)
	for _, want := range []string{`"type":"image"`, `"media_type":"image/png"`, `"type":"tool_use"`, `"type":"tool_result"`, `"tool_use_id":"toolu_1"`} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("request missing %s: %s", want, serialized)
		}
	}
}

func TestAnthropicChatUsesNativeHeadersAndParsesToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" || r.Header.Get("anthropic-version") != anthropicAPIVersion {
			t.Errorf("missing Anthropic headers: %#v", r.Header)
		}
		requestBody, _ := io.ReadAll(r.Body)
		if strings.Contains(string(requestBody), `"stream":true`) {
			t.Error("non-streaming chat unexpectedly requested a stream")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"Checking."},{"type":"tool_use","id":"toolu_2","name":"list_files","input":{"path":"."}}],"stop_reason":"tool_use","usage":{"input_tokens":12,"output_tokens":7}}`)
	}))
	defer server.Close()

	client := NewClientFromConfig(Config{Provider: "anthropic", APIKey: "test-key", BaseURL: server.URL + "/v1", Model: "claude-sonnet-5"})
	message, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "List files"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if MessageString(message) != "Checking." || message.FinishReason != "tool_calls" || len(message.ToolCalls) != 1 {
		t.Fatalf("unexpected message: %#v", message)
	}
	if message.ToolCalls[0].Function.Arguments != `{"path":"."}` {
		t.Fatalf("unexpected tool arguments: %q", message.ToolCalls[0].Function.Arguments)
	}
	if message.Usage == nil || message.Usage.TotalTokens != 19 {
		t.Fatalf("unexpected usage: %#v", message.Usage)
	}
}

func TestAnthropicStreamParsesTextToolArgumentsAndUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, strings.Join([]string{
			`data: {"type":"message_start","message":{"usage":{"input_tokens":20,"output_tokens":1}}}`,
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"I will check."}}`,
			`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_3","name":"read_file","input":{}}}`,
			`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}`,
			`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"main.go\"}"}}`,
			`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`,
			`data: {"type":"message_stop"}`,
			"",
		}, "\n\n"))
	}))
	defer server.Close()

	client := NewClientFromConfig(Config{Provider: "anthropic", APIKey: "test-key", BaseURL: server.URL, Model: "claude-sonnet-5"})
	var streamed strings.Builder
	message, err := client.StreamChat(context.Background(), []Message{{Role: "user", Content: "Check main"}}, nil, func(delta Message) {
		streamed.WriteString(MessageString(delta))
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if streamed.String() != "I will check." || MessageString(message) != "I will check." {
		t.Fatalf("unexpected streamed text %q / final %#v", streamed.String(), message.Content)
	}
	if len(message.ToolCalls) != 1 || message.ToolCalls[0].Function.Arguments != `{"path":"main.go"}` {
		t.Fatalf("unexpected tool calls: %#v", message.ToolCalls)
	}
	if message.Usage == nil || message.Usage.PromptTokens != 20 || message.Usage.CompletionTokens != 9 {
		t.Fatalf("unexpected usage: %#v", message.Usage)
	}
}
