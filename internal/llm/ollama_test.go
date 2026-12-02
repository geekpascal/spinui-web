package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOllamaNative serves Ollama's own API: /api/version, /api/show and a
// streaming /api/chat. reply decides each answer from the request.
func fakeOllamaNative(t *testing.T, contextLength int, reply func(req ollamaChatRequest) []string) (*httptest.Server, *[]ollamaChatRequest) {
	t.Helper()
	var mu sync.Mutex
	var seen []ollamaChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			fmt.Fprint(w, `{"version":"0.12.0"}`)
		case "/api/show":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"capabilities": []string{"completion", "tools"},
				"model_info":   map[string]any{"qwen2.context_length": contextLength},
			})
		case "/api/chat":
			var req ollamaChatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			mu.Lock()
			seen = append(seen, req)
			mu.Unlock()
			for _, line := range reply(req) {
				fmt.Fprintln(w, line)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func localClient(base string) *Client {
	return NewClientFromConfig(Config{Provider: LocalProviderID, BaseURL: base + "/v1", Model: "qwen2.5-coder:3b", APIKey: "local"})
}

func TestOllamaNativeUsesFullContext(t *testing.T) {
	t.Setenv("SPINUI_LOCAL_CONTEXT", "")
	t.Setenv("SPINUI_LOCAL_TEMPERATURE", "")
	srv, seen := fakeOllamaNative(t, 131072, func(req ollamaChatRequest) []string {
		last := req.Messages[len(req.Messages)-1]
		if last.Role != "tool" {
			return []string{
				`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"list_dir","arguments":{"path":"."}}}]},"done":false}`,
				`{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","prompt_eval_count":5000,"eval_count":20}`,
			}
		}
		return []string{
			`{"message":{"role":"assistant","content":"Two "},"done":false}`,
			`{"message":{"role":"assistant","content":"files."},"done":true,"done_reason":"stop","prompt_eval_count":5100,"eval_count":3}`,
		}
	})
	c := localClient(srv.URL)
	if !c.usesOllamaNative() {
		t.Fatal("an Ollama server should be reached through /api/chat")
	}
	var streamed strings.Builder
	msg, err := c.StreamChat(context.Background(), []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "what's here?"},
	}, coreTools(), func(m Message) {
		if s, ok := m.Content.(string); ok {
			streamed.WriteString(s)
		}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "list_dir" || msg.ToolCalls[0].ID == "" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if msg.FinishReason != "tool_calls" || msg.Usage == nil || msg.Usage.PromptTokens != 5000 {
		t.Errorf("finish %q usage %+v", msg.FinishReason, msg.Usage)
	}
	req := (*seen)[0]
	if req.Options["num_ctx"] != float64(32768) {
		t.Errorf("num_ctx = %v, want 32768 (capped)", req.Options["num_ctx"])
	}
	if req.Options["num_predict"] != float64(8192) || req.Options["temperature"] != 0.2 {
		t.Errorf("options = %v", req.Options)
	}
	if len(req.Tools) != len(coreTools()) || !req.Stream {
		t.Errorf("tools %d stream %v", len(req.Tools), req.Stream)
	}

	// The tool result goes back named after its tool, with object arguments.
	msg2, err := c.StreamChat(context.Background(), []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "what's here?"},
		msg,
		{Role: "tool", ToolCallID: msg.ToolCalls[0].ID, Content: "a.go\nb.go"},
	}, coreTools(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if MessageString(msg2) != "Two files." {
		t.Errorf("reply = %q", MessageString(msg2))
	}
	sent := (*seen)[1].Messages
	call, result := sent[2], sent[3]
	if len(call.ToolCalls) != 1 || string(call.ToolCalls[0].Function.Arguments) != `{"path":"."}` {
		t.Errorf("call sent back as %+v", call)
	}
	if result.Role != "tool" || result.ToolName != "list_dir" {
		t.Errorf("result sent back as %+v", result)
	}
}

func TestOllamaNativeContextOverrideAndSmallModels(t *testing.T) {
	srv, seen := fakeOllamaNative(t, 8192, func(ollamaChatRequest) []string {
		return []string{`{"message":{"role":"assistant","content":"ok"},"done":true,"done_reason":"stop"}`}
	})
	c := localClient(srv.URL)
	t.Setenv("SPINUI_LOCAL_TEMPERATURE", "default")
	if _, err := c.QuickComplete(context.Background(), "s", "u", 50); err != nil {
		t.Fatal(err)
	}
	// A model built for 8K runs at 8K.
	if got := (*seen)[0].Options; got["num_ctx"] != float64(8192) || got["temperature"] != nil {
		t.Errorf("options = %v", got)
	}
	t.Setenv("SPINUI_LOCAL_CONTEXT", "16384")
	if _, err := c.QuickComplete(context.Background(), "s", "u", 50); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[1].Options["num_ctx"]; got != float64(16384) {
		t.Errorf("num_ctx = %v, want the override", got)
	}
}

func TestOllamaNativeRunsTextToolCalls(t *testing.T) {
	t.Setenv("SPINUI_LOCAL_CONTEXT", "")
	// qwen2.5-coder writes its calls as JSON text rather than tool calls.
	srv, _ := fakeOllamaNative(t, 32768, func(ollamaChatRequest) []string {
		parts := []string{"```json\n", `{"name": "create_file", `, `"arguments": {"file_path": "site/index.html", `, `"content": "<h1>Hi</h1>"}}`, "\n```"}
		var out []string
		for _, p := range parts {
			b, _ := json.Marshal(map[string]any{"message": map[string]any{"role": "assistant", "content": p}, "done": false})
			out = append(out, string(b))
		}
		return append(out, `{"message":{"role":"assistant","content":""},"done":true,"done_reason":"stop"}`)
	})
	var streamed strings.Builder
	msg, err := localClient(srv.URL).StreamChat(context.Background(), []Message{{Role: "user", Content: "build"}}, coreTools(), func(m Message) {
		if s, ok := m.Content.(string); ok {
			streamed.WriteString(s)
		}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "write_file" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if args := argsOf(t, msg.ToolCalls[0]); args["path"] != "site/index.html" {
		t.Errorf("args = %v", args)
	}
	if MessageString(msg) != "" || streamed.String() != "" || msg.FinishReason != "tool_calls" {
		t.Errorf("content %q streamed %q finish %q", MessageString(msg), streamed.String(), msg.FinishReason)
	}
}

func TestNotOllamaKeepsChatCompletions(t *testing.T) {
	// LM Studio and llama.cpp have no /api/version.
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	if localClient(srv.URL).usesOllamaNative() {
		t.Error("a server without /api/version should keep /v1")
	}
}

func TestOllamaNativeStopsWhenACallRepeats(t *testing.T) {
	t.Setenv("SPINUI_LOCAL_CONTEXT", "")
	call := `{"name": "write_file", "arguments": {"path": "a.html", "content": "<p>hi</p>"}}` + "\n"
	sent := make(chan int, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			fmt.Fprint(w, `{"version":"0.12.0"}`)
		case "/api/show":
			fmt.Fprint(w, `{"capabilities":["completion","tools"]}`)
		case "/api/chat":
			// The same call, over and over, until the client hangs up.
			n := 0
			for ; n < 200; n++ {
				b, _ := json.Marshal(map[string]any{"message": map[string]any{"role": "assistant", "content": call}, "done": false})
				if _, err := fmt.Fprintln(w, string(b)); err != nil {
					break
				}
				w.(http.Flusher).Flush()
				if r.Context().Err() != nil {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			sent <- n
		}
	}))
	t.Cleanup(srv.Close)
	msg, err := localClient(srv.URL).StreamChat(context.Background(), []Message{{Role: "user", Content: "build"}}, coreTools(), func(Message) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "write_file" {
		t.Fatalf("tool calls = %+v, want one write_file", msg.ToolCalls)
	}
	if !strings.Contains(msg.ToolCalls[0].Function.Arguments, `"<p>hi</p>"`) {
		t.Errorf("arguments escaped: %s", msg.ToolCalls[0].Function.Arguments)
	}
	if n := <-sent; n > 20 {
		t.Errorf("the server wrote %d copies before the request ended", n)
	}
}

func TestTextCallsGoBackAsText(t *testing.T) {
	c := localClient("http://127.0.0.1:1")
	calls, _ := ParseTextToolCalls(`{"name": "write_file", "arguments": {"path": "a.html", "content": "<p>hi</p>"}}`, coreTools())
	out := c.toOllamaMessages([]Message{
		{Role: "user", Content: "build"},
		{Role: "assistant", Content: "", ToolCalls: calls},
		{Role: "tool", ToolCallID: calls[0].ID, Content: "Wrote 9 bytes"},
	}, 100_000)
	if len(out[1].ToolCalls) != 0 || !strings.Contains(out[1].Content, `{"name": "write_file", "arguments": {"path": "a.html", "content": "<p>hi</p>"}}`) {
		t.Errorf("assistant sent back as %+v", out[1])
	}
	if out[2].ToolName != "write_file" {
		t.Errorf("tool result named %q", out[2].ToolName)
	}
}
