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

func TestOpenAIResponsesRouting(t *testing.T) {
	const own, proxy = "https://api.openai.com/v1", "http://localhost:4000/v1"
	cases := []struct {
		provider, model, baseURL string
		env                      string
		want                     bool
	}{
		{"openai", "gpt-6.1", own, "", true},
		{"openai", "gpt-6.2", own, "", true},
		{"openai", "gpt-6-astra", own, "", true},
		{"openai", "o3-pro", own, "", true},
		{"openai", "o4-mini", own, "", true},
		// Chat Completions takes their tools only with thinking off.
		{"openai", "gpt-6-sol", own, "", true},
		{"openai", "gpt-6-luna", "https://eu.api.openai.com/v1", "", true},
		{"openai", "gpt-6-sol", own, "0", false},
		// A compatible server may not have /responses.
		{"openai", "gpt-6-sol", proxy, "", false},
		{"openai", "gpt-6-sol", "https://api.openai.com.example.net/v1", "", false},
		{"openai", "gpt-6-sol", proxy, "1", true},
		{"openai", "gpt-6.1", proxy, "", true},
		{"openai", "gpt-4o", own, "", false},
		{"anthropic", "claude-opus-5-5", "", "1", false},
	}
	for _, tc := range cases {
		t.Setenv("OPENAI_USE_RESPONSES_API", tc.env)
		c := NewClientFromConfig(Config{Provider: tc.provider, Model: tc.model, BaseURL: tc.baseURL})
		if got := c.usesOpenAIResponses(); got != tc.want {
			t.Errorf("usesOpenAIResponses(%s/%s at %s env=%q) = %v, want %v", tc.provider, tc.model, tc.baseURL, tc.env, got, tc.want)
		}
	}
}

func TestBuildOpenAIResponsesRequestConvertsMessagesToolsAndImages(t *testing.T) {
	t.Setenv("SPINUI_OPENAI_EFFORT", "high")
	c := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6.2"})
	body, err := c.buildOpenAIResponsesRequest([]Message{
		{Role: "system", Content: "Be concise."},
		BuildVisionMessage("Inspect", []StoredImage{{DataURL: "data:image/png;base64,aGVsbG8=", MimeType: "image/png"}}),
		{Role: "assistant", Content: "Reading file.", ToolCalls: []ToolCall{{
			ID: "call_1", Type: "function",
			Function: FunctionCall{Name: "read_file", Arguments: `{"path":"main.go"}`},
		}}},
		{Role: "tool", ToolCallID: "call_1", Content: "package main"},
	}, []ToolDefinition{{
		Type: "function",
		Function: FunctionDefinition{
			Name: "read_file", Description: "Read file",
			Parameters: map[string]any{"type": "object"},
		},
	}}, true, 4096, false)
	if err != nil {
		t.Fatal(err)
	}
	var req openAIResponsesRequest
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatal(err)
	}
	if req.Instructions != "Be concise." || req.MaxOutputTokens != 32000 || !req.Stream || len(req.Tools) != 1 {
		t.Fatalf("unexpected request metadata: %#v", req)
	}
	if req.Reasoning == nil || req.Reasoning.Effort != "high" {
		t.Fatalf("expected reasoning effort high, got %#v", req.Reasoning)
	}
	s := string(body)
	for _, want := range []string{`"type":"input_image"`, `"type":"function_call"`, `"call_id":"call_1"`, `"type":"function_call_output"`, `"output":"package main"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("request missing %s: %s", want, s)
		}
	}
}

func TestOpenAIResponsesChatParsesToolCallsAndCachedUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %q, want /v1/responses", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing auth header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"id":"resp_1",
			"status":"completed",
			"output":[
				{"type":"reasoning","summary":[{"type":"summary_text","text":"Checking main.go"}]},
				{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Let me read it."}]},
				{"type":"function_call","id":"fc_1","call_id":"call_99","name":"read_file","arguments":"{\"path\":\"main.go\"}"}
			],
			"usage":{"input_tokens":1000,"output_tokens":40,"total_tokens":1040,"input_tokens_details":{"cached_tokens":750}}
		}`)
	}))
	defer srv.Close()

	c := NewClientFromConfig(Config{Provider: "openai", APIKey: "test-key", BaseURL: srv.URL + "/v1", Model: "gpt-6.1"})
	msg, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "Read main.go"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if MessageString(msg) != "Let me read it." || msg.ReasoningContent != "Checking main.go" || msg.FinishReason != "tool_calls" {
		t.Fatalf("unexpected msg: %#v", msg)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_99" || msg.ToolCalls[0].Function.Name != "read_file" {
		t.Fatalf("unexpected tool calls: %#v", msg.ToolCalls)
	}
	if msg.Usage == nil || msg.Usage.PromptTokens != 1000 || msg.Usage.CacheReadInputTokens != 750 || msg.Usage.CompletionTokens != 40 {
		t.Fatalf("unexpected usage: %#v", msg.Usage)
	}
}

func TestOpenAIResponsesStreamParsesTextReasoningToolCallsAndUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, strings.Join([]string{
			`data: {"type":"response.reasoning_summary_text.delta","delta":"Thinking..."}`,
			`data: {"type":"response.output_text.delta","delta":"Checking "}`,
			`data: {"type":"response.output_text.delta","delta":"files."}`,
			`data: {"type":"response.output_item.added","output_index":1,"item":{"id":"fc_2","type":"function_call","call_id":"call_42","name":"grep_files","arguments":""}}`,
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_2","output_index":1,"delta":"{\"query\":"}`,
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_2","output_index":1,"delta":"\"main\"}"}`,
			`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":500,"output_tokens":25,"total_tokens":525,"input_tokens_details":{"cached_tokens":400}}}}`,
			"",
		}, "\n\n"))
	}))
	defer srv.Close()

	c := NewClientFromConfig(Config{Provider: "openai", APIKey: "test-key", BaseURL: srv.URL + "/v1", Model: "gpt-6.2"})
	var streamedText, streamedReason strings.Builder
	msg, err := c.StreamChat(context.Background(), []Message{{Role: "user", Content: "Search main"}}, nil, func(delta Message) {
		streamedText.WriteString(MessageString(delta))
		streamedReason.WriteString(delta.ReasoningContent)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if streamedText.String() != "Checking files." || MessageString(msg) != "Checking files." {
		t.Fatalf("unexpected text: stream=%q final=%q", streamedText.String(), MessageString(msg))
	}
	if streamedReason.String() != "Thinking..." || msg.ReasoningContent != "Thinking..." {
		t.Fatalf("unexpected reasoning: stream=%q final=%q", streamedReason.String(), msg.ReasoningContent)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_42" || msg.ToolCalls[0].Function.Arguments != `{"query":"main"}` {
		t.Fatalf("unexpected tool calls: %#v", msg.ToolCalls)
	}
	if msg.FinishReason != "tool_calls" {
		t.Fatalf("FinishReason = %q, want tool_calls", msg.FinishReason)
	}
	if msg.Usage == nil || msg.Usage.PromptTokens != 500 || msg.Usage.CacheReadInputTokens != 400 || msg.Usage.CompletionTokens != 25 {
		t.Fatalf("unexpected usage: %#v", msg.Usage)
	}
}

// responsesBody builds a request body and decodes it into a generic map.
func responsesBody(t *testing.T, c *Client, quick bool) map[string]any {
	t.Helper()
	body, err := c.buildOpenAIResponsesRequest([]Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi"},
	}, []ToolDefinition{{Type: "function", Function: FunctionDefinition{
		Name: "read_file", Parameters: map[string]any{"type": "object"},
	}}}, false, 512, quick)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpenAIResponsesEffortIgnoresIDEDefault(t *testing.T) {
	t.Setenv("SPINUI_OPENAI_EFFORT", "")
	// The IDE sends "low" (its Kimi default) for every provider.
	c := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6.2", ReasoningEffort: "low"})

	agentReq := responsesBody(t, c, false)
	reasoning, _ := agentReq["reasoning"].(map[string]any)
	if reasoning["effort"] != "medium" {
		t.Fatalf("agent request effort = %v, want medium (the IDE's hidden low must not apply)", agentReq["reasoning"])
	}
	if _, ok := reasoning["summary"]; ok {
		t.Fatalf("reasoning summary requested; unverified organizations get a 400: %v", reasoning)
	}

	quick := responsesBody(t, c, true)
	if r, _ := quick["reasoning"].(map[string]any); r["effort"] != "low" {
		t.Fatalf("quick request effort = %v, want low", quick["reasoning"])
	}

	t.Setenv("SPINUI_OPENAI_EFFORT", "high")
	if r, _ := responsesBody(t, c, false)["reasoning"].(map[string]any); r["effort"] != "high" {
		t.Fatalf("SPINUI_OPENAI_EFFORT=high not honoured: %v", r)
	}
}

func TestOpenAIResponsesOmitsReasoningForNonReasoningModels(t *testing.T) {
	t.Setenv("OPENAI_USE_RESPONSES_API", "1")
	for _, model := range []string{"gpt-4o-2024-11-20", "gpt-4.1-mini", "gpt-6-chat-latest"} {
		c := NewClientFromConfig(Config{Provider: "openai", Model: model})
		if !c.usesOpenAIResponses() {
			t.Fatalf("%s should route to the Responses API with the opt-in set", model)
		}
		for _, quick := range []bool{false, true} {
			if r, ok := responsesBody(t, c, quick)["reasoning"]; ok {
				t.Fatalf("%s (quick=%v) sent reasoning %v; non-reasoning models reject it", model, quick, r)
			}
		}
	}
	for _, model := range []string{"gpt-6.1", "o3-pro", "o4-mini", "gpt-6-codex", "ft:o4-mini:acme::x"} {
		if !openAIAcceptsReasoning(model) {
			t.Fatalf("%s should take the reasoning field", model)
		}
	}
}

func TestOpenAIResponsesToolsNotStrictAndNotStored(t *testing.T) {
	body := responsesBody(t, NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6.1"}), false)
	if store, ok := body["store"]; !ok || store != false {
		t.Fatalf("store = %v (present %v), want false", store, ok)
	}
	tools, _ := body["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", body["tools"])
	}
	if strict, ok := tools[0].(map[string]any)["strict"]; !ok || strict != false {
		t.Fatalf("tool strict = %v (present %v), want false", strict, ok)
	}
}

func streamOnce(t *testing.T, events ...string) (Message, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range events {
			_, _ = io.WriteString(w, "data: "+ev+"\n\n")
		}
	}))
	defer srv.Close()
	c := NewClientFromConfig(Config{Provider: "openai", APIKey: "k", BaseURL: srv.URL, Model: "gpt-6.1"})
	return c.openaiResponsesStreamChatOnce(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil, nil)
}

func TestOpenAIResponsesStreamErrorsAreClassified(t *testing.T) {
	cases := []struct {
		name      string
		event     string
		wantText  string
		retryable bool
	}{
		{"top-level rate limit", `{"type":"error","code":"rate_limit_exceeded","message":"Rate limit reached for gpt-6.1","param":null,"sequence_number":3}`, "Rate limit reached for gpt-6.1", true},
		{"top-level server error", `{"type":"error","code":"server_error","message":"The server had an error while processing your request.","sequence_number":3}`, "The server had an error", true},
		{"nested form", `{"type":"error","error":{"type":"server_error","message":"Upstream overloaded"}}`, "Upstream overloaded", true},
		{"failed response", `{"type":"response.failed","response":{"status":"failed","error":{"code":"server_error","message":"Something went wrong"}}}`, "Something went wrong", true},
		{"bad request", `{"type":"error","code":"invalid_prompt","message":"Invalid prompt","sequence_number":3}`, "Invalid prompt", false},
	}
	for _, tc := range cases {
		_, err := streamOnce(t, tc.event)
		if err == nil || !strings.Contains(err.Error(), tc.wantText) {
			t.Fatalf("%s: err = %v, want it to contain %q", tc.name, err, tc.wantText)
		}
		if got := isRetryableError(err); got != tc.retryable {
			t.Fatalf("%s: isRetryableError(%v) = %v, want %v", tc.name, err, got, tc.retryable)
		}
		if tc.retryable && !providerDownError(err) {
			t.Fatalf("%s: %v should count as the provider being down, like an HTTP 429/5xx", tc.name, err)
		}
	}
}

func TestOpenAIResponsesStreamErrorKeepsPartialOutput(t *testing.T) {
	msg, err := streamOnce(t,
		`{"type":"response.output_text.delta","delta":"Half of "}`,
		`{"type":"response.output_text.delta","delta":"an answer"}`,
		`{"type":"error","code":"server_error","message":"The server had an error","sequence_number":4}`,
	)
	if err == nil {
		t.Fatal("expected an error")
	}
	if MessageString(msg) != "Half of an answer" {
		t.Fatalf("partial output lost on error: %q", MessageString(msg))
	}
}
