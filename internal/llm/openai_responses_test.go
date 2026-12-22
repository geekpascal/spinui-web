package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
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
		{"openai", "gpt-6.1-terra", proxy, "", true},
		{"openai", "gpt-6.2-sol", proxy, "", true},
		{"openai", "gpt-6.3-astra", proxy, "", true},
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
	c := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6-sol"})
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

// From GPT-6.2 on, OpenAI puts the instructions field after the conversation
// and bills it in full on every step. The system prompt has to come first in
// the input, where it is cached.
func TestSystemPromptIsCachedFromGPT62(t *testing.T) {
	for model, first := range map[string]bool{
		"gpt-6-sol": false, "gpt-6-luna": false, "gpt-6.1-terra": false,
		"gpt-6.2-sol": true, "gpt-6.3-astra": true, "gpt-6.10-sol": true,
	} {
		c := NewClientFromConfig(Config{Provider: "openai", Model: model})
		body, err := c.buildOpenAIResponsesRequest([]Message{
			{Role: "system", Content: "Be concise."},
			{Role: "user", Content: "hi"},
		}, nil, true, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		var req struct {
			Instructions string `json:"instructions"`
			Input        []struct {
				Type    string `json:"type"`
				Role    string `json:"role"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"input"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if !first {
			if req.Instructions != "Be concise." || len(req.Input) != 1 {
				t.Errorf("%s: %s, want the prompt in instructions", model, body)
			}
			continue
		}
		if req.Instructions != "" || len(req.Input) != 2 {
			t.Errorf("%s: %s, want the prompt in the input only", model, body)
			continue
		}
		in := req.Input[0]
		if in.Type != "message" || in.Role != "developer" || len(in.Content) != 1 || in.Content[0].Type != "input_text" || in.Content[0].Text != "Be concise." {
			t.Errorf("%s: the input starts with %+v, want the system prompt", model, in)
		}
	}
}

// GPT-6.2 and later always think: OpenAI rejects effort "none" and says to
// use "low" in its place, and in place of "minimal".
func TestEffortSettingNeverTurnsOffThinkingFromGPT62(t *testing.T) {
	for _, tc := range []struct{ model, set, want string }{
		{"gpt-6-sol", "none", "none"},
		{"gpt-6.1-terra", "none", "none"},
		{"gpt-6.2-sol", "none", "low"},
		{"gpt-6.3-astra", "minimal", "low"},
		{"gpt-6.3-astra", "xhigh", "xhigh"},
		{"gpt-6.3-astra", "", "medium"},
	} {
		t.Setenv("SPINUI_OPENAI_EFFORT", tc.set)
		if got := openAIReasoningEffort(tc.model, false); got != tc.want {
			t.Errorf("%s with effort %q sends %q, want %q", tc.model, tc.set, got, tc.want)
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

// The three replies of a two-step tool loop: read a file, read another, answer.
var reasoningLoopReplies = [][]string{
	{
		`{"id":"rs_1","type":"reasoning","summary":[],"encrypted_content":"enc-one"}`,
		`{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"main.go\"}"}`,
	},
	{
		`{"id":"rs_2","type":"reasoning","summary":[],"encrypted_content":"enc-two"}`,
		`{"id":"msg_2","type":"message","status":"completed","role":"assistant","phase":"commentary","content":[{"type":"output_text","annotations":[],"text":"Now its test."}]}`,
		`{"id":"fc_2","type":"function_call","status":"completed","call_id":"call_2","name":"read_file","arguments":"{\"path\":\"main_test.go\"}"}`,
	},
	{
		`{"id":"rs_3","type":"reasoning","summary":[],"encrypted_content":"enc-three"}`,
		`{"id":"msg_3","type":"message","status":"completed","role":"assistant","phase":"final_answer","content":[{"type":"output_text","annotations":[],"text":"Both read."}]}`,
	},
}

// openAIStandIn answers each request with the next reply in turn, as a JSON
// body or as a stream (with each item's output_item.done event, or with the
// items only in response.completed), and keeps the request bodies.
func openAIStandIn(t *testing.T, replies [][]string, how string) (*httptest.Server, *[]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("request body isn't JSON: %v", err)
		}
		mu.Lock()
		n := len(bodies)
		bodies = append(bodies, body)
		mu.Unlock()
		if n >= len(replies) {
			http.Error(w, "no more replies", http.StatusBadRequest)
			return
		}
		output := "[" + strings.Join(replies[n], ",") + "]"
		usage := `{"input_tokens":100,"output_tokens":20,"total_tokens":120}`
		if how == "json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"resp","status":"completed","output":`+output+`,"usage":`+usage+`}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		var events []string
		for i, item := range replies[n] {
			var it struct {
				Type    string `json:"type"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			}
			_ = json.Unmarshal([]byte(item), &it)
			events = append(events, fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":%s}`, i, item))
			if it.Type == "message" {
				delta, _ := json.Marshal(it.Content[0].Text)
				events = append(events, fmt.Sprintf(`{"type":"response.output_text.delta","output_index":%d,"delta":%s}`, i, delta))
			}
			if how == "stream" {
				events = append(events, fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`, i, item))
			}
		}
		final := `{"status":"completed","usage":` + usage + `}`
		if how == "stream-final-only" {
			final = `{"status":"completed","output":` + output + `,"usage":` + usage + `}`
		}
		events = append(events, `{"type":"response.completed","response":`+final+`}`)
		for _, ev := range events {
			_, _ = io.WriteString(w, "data: "+ev+"\n\n")
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

// runToolLoop does what the agent does: each reply goes into the history as
// it came, then a result for each of its tool calls, until a reply calls none.
func runToolLoop(t *testing.T, c *Client, stream bool) []Message {
	t.Helper()
	msgs := []Message{{Role: "system", Content: "Be brief."}, {Role: "user", Content: "Read main.go and its test"}}
	tools := []ToolDefinition{{Type: "function", Function: FunctionDefinition{
		Name: "read_file", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}},
	}}}
	for step := 0; step < 5; step++ {
		var reply Message
		var err error
		if stream {
			reply, err = c.StreamChat(context.Background(), msgs, tools, nil, nil)
		} else {
			reply, err = c.Chat(context.Background(), msgs, tools)
		}
		if err != nil {
			t.Fatalf("step %d: %v", step+1, err)
		}
		msgs = append(msgs, reply)
		if len(reply.ToolCalls) == 0 {
			return msgs
		}
		for _, tc := range reply.ToolCalls {
			msgs = append(msgs, Message{Role: "tool", ToolCallID: tc.ID, Content: "contents of " + tc.Function.Arguments})
		}
	}
	t.Fatal("the loop didn't end")
	return nil
}

// inputOf lists a request's input items as type:id, the id being a message's
// role, a call's call_id, or a reasoning item's own id.
func inputOf(body map[string]any) []string {
	var out []string
	items, _ := body["input"].([]any)
	for _, x := range items {
		it, _ := x.(map[string]any)
		key := it["type"].(string) + ":"
		switch it["type"] {
		case "message":
			key += it["role"].(string)
		case "function_call", "function_call_output":
			key += it["call_id"].(string)
		default:
			key += fmt.Sprint(it["id"])
		}
		out = append(out, key)
	}
	return out
}

// itemOf returns the input item of a request with this type and id.
func itemOf(body map[string]any, typ, id string) map[string]any {
	items, _ := body["input"].([]any)
	for _, x := range items {
		it, _ := x.(map[string]any)
		if it["type"] == typ && (it["id"] == id || it["call_id"] == id) {
			return it
		}
	}
	return nil
}

func TestOpenAIResponsesSendsReasoningBackInTheToolLoop(t *testing.T) {
	t.Setenv("OPENAI_USE_RESPONSES_API", "1") // the stand-in isn't api.openai.com
	for _, how := range []string{"json", "stream", "stream-final-only"} {
		t.Run(how, func(t *testing.T) {
			srv, bodies := openAIStandIn(t, reasoningLoopReplies, how)
			c := NewClientFromConfig(Config{Provider: "openai", APIKey: "test-key", BaseURL: srv.URL + "/v1", Model: "gpt-6-sol"})
			msgs := runToolLoop(t, c, how != "json")
			if got := MessageString(msgs[len(msgs)-1]); got != "Both read." {
				t.Fatalf("answer = %q", got)
			}
			if len(*bodies) != 3 {
				t.Fatalf("%d requests, want 3", len(*bodies))
			}
			want := [][]string{
				{"message:user"},
				{"message:user", "reasoning:rs_1", "function_call:call_1", "function_call_output:call_1"},
				{"message:user", "reasoning:rs_1", "function_call:call_1", "function_call_output:call_1",
					"reasoning:rs_2", "message:assistant", "function_call:call_2", "function_call_output:call_2"},
			}
			for i, body := range *bodies {
				if got := inputOf(body); !reflect.DeepEqual(got, want[i]) {
					t.Errorf("request %d input:\n got %v\nwant %v", i+1, got, want[i])
				}
				if inc, _ := json.Marshal(body["include"]); string(inc) != `["reasoning.encrypted_content"]` {
					t.Errorf("request %d include = %s", i+1, inc)
				}
				if body["store"] != false {
					t.Errorf("request %d store = %v", i+1, body["store"])
				}
			}
			// Each item goes back exactly as it came, encrypted content and all.
			for _, c := range []struct {
				req       int
				typ, id   string
				reply, at int
			}{
				{2, "reasoning", "rs_1", 0, 0}, {2, "function_call", "call_1", 0, 1},
				{3, "reasoning", "rs_1", 0, 0}, {3, "reasoning", "rs_2", 1, 0},
				{3, "message", "msg_2", 1, 1}, {3, "function_call", "call_2", 1, 2},
			} {
				var sent map[string]any
				_ = json.Unmarshal([]byte(reasoningLoopReplies[c.reply][c.at]), &sent)
				if got := itemOf((*bodies)[c.req-1], c.typ, c.id); !reflect.DeepEqual(got, sent) {
					t.Errorf("request %d sends %s %s as\n %v\nnot as it came:\n %v", c.req, c.typ, c.id, got, sent)
				}
			}
		})
	}
}

func TestOpenAIResponsesSendsAChangedTurnBackWithoutReasoning(t *testing.T) {
	t.Setenv("OPENAI_USE_RESPONSES_API", "1")
	srv, bodies := openAIStandIn(t, reasoningLoopReplies[:1], "json")
	c := NewClientFromConfig(Config{Provider: "openai", APIKey: "test-key", BaseURL: srv.URL + "/v1", Model: "gpt-6-sol"})
	reply, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "Read main.go"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := reply
	changed.ToolCalls = []ToolCall{reply.ToolCalls[0]}
	changed.ToolCalls[0].Function.Arguments = `{"path":"project/main.go"}`
	result := Message{Role: "tool", ToolCallID: "call_1", Content: "package main"}

	for _, tc := range []struct {
		name  string
		model string
		turn  Message
		args  string
	}{
		{"its tool call was changed", "gpt-6-sol", changed, `{"path":"project/main.go"}`},
		{"another model wrote it", "gpt-6-luna", reply, `{"path":"main.go"}`},
	} {
		other := NewClientFromConfig(Config{Provider: "openai", Model: tc.model})
		raw, err := other.buildOpenAIResponsesRequest([]Message{{Role: "user", Content: "Read main.go"}, tc.turn, result}, nil, false, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		want := []string{"message:user", "function_call:call_1", "function_call_output:call_1"}
		if got := inputOf(body); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: input %v, want %v", tc.name, got, want)
		}
		if call := itemOf(body, "function_call", "call_1"); call["arguments"] != tc.args || call["id"] != nil {
			t.Errorf("%s: function call sent as %v", tc.name, call)
		}
	}
	if len(*bodies) != 1 {
		t.Fatalf("%d requests", len(*bodies))
	}
}

func TestOpenAIResponsesWithoutReasoningSendsWhatItDidBefore(t *testing.T) {
	// A reply with no encrypted reasoning: one from a model that doesn't
	// reason, or a reasoning item that can't go back.
	replies := [][]string{
		{
			`{"id":"rs_1","type":"reasoning","summary":[]}`,
			`{"id":"msg_1","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","annotations":[],"text":"Reading."}]}`,
			`{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"read_file","arguments":"{\"path\":\"main.go\"}"}`,
		},
		{`{"id":"msg_2","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","annotations":[],"text":"Done."}]}`},
	}
	t.Setenv("OPENAI_USE_RESPONSES_API", "1")
	for _, model := range []string{"gpt-6-sol", "gpt-4o"} {
		t.Run(model, func(t *testing.T) {
			srv, bodies := openAIStandIn(t, replies, "json")
			c := NewClientFromConfig(Config{Provider: "openai", APIKey: "test-key", BaseURL: srv.URL + "/v1", Model: model})
			msgs := runToolLoop(t, c, false)
			if len(msgs) != 5 || len(*bodies) != 2 {
				t.Fatalf("%d messages, %d requests", len(msgs), len(*bodies))
			}
			second := (*bodies)[1]
			want := []string{"message:user", "message:assistant", "function_call:call_1", "function_call_output:call_1"}
			if got := inputOf(second); !reflect.DeepEqual(got, want) {
				t.Errorf("input %v, want %v", got, want)
			}
			// Rebuilt from the text and calls, as before: no ids, no status.
			items, _ := second["input"].([]any)
			if m, _ := items[1].(map[string]any); m["id"] != nil || m["status"] != nil {
				t.Errorf("assistant message sent as %v", m)
			}
			_, include := second["include"]
			_, reasoning := second["reasoning"]
			if wantReasoning := model == "gpt-6-sol"; include != wantReasoning || reasoning != wantReasoning {
				t.Errorf("include sent: %v, reasoning sent: %v, want both %v", include, reasoning, wantReasoning)
			}
		})
	}
}

func TestOpenAIQuickRequestsDontAskForEncryptedReasoning(t *testing.T) {
	c := NewClientFromConfig(Config{Provider: "openai", Model: "gpt-6-sol"})
	raw, err := c.buildOpenAIResponsesRequest([]Message{{Role: "user", Content: "Title this"}}, nil, false, 100, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "include") {
		t.Errorf("a quick request asks for encrypted reasoning: %s", raw)
	}
}
