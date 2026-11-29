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

// fakeOllama serves Ollama's model list, per-model capabilities, and an
// OpenAI-compatible chat endpoint that calls a tool once, then answers.
func fakeOllama(t *testing.T, chatAuth *string) *httptest.Server {
	t.Helper()
	caps := map[string][]string{
		"qwen3:8b":         {"completion", "tools", "thinking"},
		"llava:7b":         {"completion", "vision"},
		"nomic-embed-text": {"embedding"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			fmt.Fprint(w, `{"models":[{"name":"qwen3:8b"},{"name":"llava:7b"},{"name":"nomic-embed-text"}]}`)
		case "/api/show":
			var req struct{ Model string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": caps[req.Model]})
		case "/v1/chat/completions":
			if chatAuth != nil {
				*chatAuth = r.Header.Get("Authorization")
			}
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			if !strings.Contains(string(body), `"role":"tool"`) {
				fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_build_number","arguments":"{}"}}]}}]}`+"\n\n")
				fmt.Fprint(w, "data: "+`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`+"\n\n")
			} else {
				fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"content":"Build 4817."}}]}`+"\n\n")
				fmt.Fprint(w, "data: "+`{"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":900,"completion_tokens":5,"total_tokens":905}}`+"\n\n")
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fakeLMStudio(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v0/models" {
			fmt.Fprint(w, `{"data":[{"id":"mistral-small-3","type":"llm"},{"id":"text-embedding-nomic","type":"embeddings"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// useLocalServers points detection at the given servers for one test.
func useLocalServers(t *testing.T, ollama, lmStudio string) {
	t.Helper()
	oldO, oldL := ollamaRoot, lmStudioRoot
	ollamaRoot, lmStudioRoot = ollama, lmStudio
	resetLocalCache()
	t.Cleanup(func() {
		ollamaRoot, lmStudioRoot = oldO, oldL
		resetLocalCache()
	})
}

func TestLocalModelsFromOllamaAndLMStudio(t *testing.T) {
	t.Setenv("LOCAL_BASE_URL", "")
	ollama, lm := fakeOllama(t, nil), fakeLMStudio(t)
	useLocalServers(t, ollama.URL, lm.URL)

	models := LocalModels(context.Background())
	var ids []string
	for _, m := range models {
		ids = append(ids, m.Server+":"+m.ID)
	}
	// Tool-capable (or unknown) first; embedding models are left out.
	want := "LM Studio:mistral-small-3,Ollama:qwen3:8b,Ollama:llava:7b"
	if strings.Join(ids, ",") != want {
		t.Fatalf("models = %v, want %s", ids, want)
	}
	if !models[2].Vision || models[2].CanUseTools() {
		t.Fatalf("llava should read images and lack tools: %+v", models[2])
	}

	p := LocalProvider(context.Background())
	if !p.Configured || p.NeedsKey || p.DefaultModel != "mistral-small-3" || len(p.NoTools) != 1 || p.NoTools[0] != "llava:7b" {
		t.Fatalf("provider = %+v", p)
	}
	if !strings.Contains(p.Description, "LM Studio and Ollama") {
		t.Fatalf("description = %q", p.Description)
	}
	found := false
	for _, listed := range Providers() {
		found = found || (listed.ID == LocalProviderID && len(listed.Models) == 3)
	}
	if !found {
		t.Fatal("Providers() does not list the detected local models")
	}
}

func TestResolveLocalConfig(t *testing.T) {
	t.Setenv("LOCAL_BASE_URL", "")
	t.Setenv("LOCAL_API_KEY", "")
	ollama, lm := fakeOllama(t, nil), fakeLMStudio(t)
	useLocalServers(t, ollama.URL, lm.URL)

	cfg, err := ResolveConfig(Config{Provider: "local", Model: "qwen3:8b"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != ollama.URL+"/v1" || cfg.APIKey != "local" {
		t.Fatalf("qwen3 should go to Ollama: %+v", cfg)
	}
	if cfg, _ = ResolveConfig(Config{Provider: "local"}); cfg.Model != "mistral-small-3" || cfg.BaseURL != lm.URL+"/v1" {
		t.Fatalf("no model named: should pick the first tool-capable one: %+v", cfg)
	}

	// A base URL from the caller is honoured on this computer only.
	if cfg, _ = ResolveConfig(Config{Provider: "local", Model: "qwen3:8b", BaseURL: "http://192.0.2.7:11434/v1"}); cfg.BaseURL != ollama.URL+"/v1" {
		t.Fatalf("a remote base URL from a request must be ignored: %+v", cfg)
	}
	if cfg, _ = ResolveConfig(Config{Provider: "local", Model: "x", BaseURL: "http://localhost:9999/v1/"}); cfg.BaseURL != "http://localhost:9999/v1" {
		t.Fatalf("a loopback base URL should be used: %+v", cfg)
	}
	// The user's own LOCAL_BASE_URL may point anywhere.
	t.Setenv("LOCAL_BASE_URL", "http://192.0.2.7:8000/v1")
	t.Setenv("LOCAL_API_KEY", "secret")
	resetLocalCache()
	if cfg, _ = ResolveConfig(Config{Provider: "local", Model: "x"}); cfg.BaseURL != "http://192.0.2.7:8000/v1" || cfg.APIKey != "secret" {
		t.Fatalf("LOCAL_BASE_URL / LOCAL_API_KEY not used: %+v", cfg)
	}
}

func TestResolveLocalWithNoServerExplainsWhatToDo(t *testing.T) {
	t.Setenv("LOCAL_BASE_URL", "")
	useLocalServers(t, "http://127.0.0.1:1", "http://127.0.0.1:1")
	_, err := ResolveConfig(Config{Provider: "local"})
	if err == nil || !strings.Contains(err.Error(), "no local model found") {
		t.Fatalf("err = %v", err)
	}
	if p := LocalProvider(context.Background()); p.Configured || !strings.Contains(p.Description, "install Ollama") {
		t.Fatalf("provider = %+v", p)
	}
}

func TestLocalToolLoopAndZeroCost(t *testing.T) {
	t.Setenv("LOCAL_BASE_URL", "")
	t.Setenv("LOCAL_API_KEY", "")
	var auth string
	ollama := fakeOllama(t, &auth)
	useLocalServers(t, ollama.URL, "http://127.0.0.1:1")

	cfg, err := ResolveConfig(Config{Provider: "local", Model: "qwen3:8b"})
	if err != nil {
		t.Fatal(err)
	}
	c := NewClientFromConfig(cfg)
	tools := []ToolDefinition{{Type: "function", Function: FunctionDefinition{Name: "get_build_number", Parameters: map[string]any{"type": "object"}}}}
	msgs := []Message{{Role: "user", Content: "build number?"}}
	first, err := c.StreamChat(context.Background(), msgs, tools, func(Message) {}, nil)
	if err != nil || len(first.ToolCalls) != 1 || first.ToolCalls[0].Function.Name != "get_build_number" {
		t.Fatalf("first = %+v, err = %v", first, err)
	}
	msgs = append(msgs, first, Message{Role: "tool", ToolCallID: "call_1", Content: "4817"})
	second, err := c.StreamChat(context.Background(), msgs, tools, func(Message) {}, nil)
	if err != nil || MessageString(second) != "Build 4817." {
		t.Fatalf("second = %+v, err = %v", second, err)
	}
	if auth != "Bearer local" {
		t.Fatalf("Authorization = %q", auth)
	}
	if cost := costUSDFor("local", "qwen3:8b", second.Usage); cost != 0 {
		t.Fatalf("local models must cost nothing, got %v", cost)
	}
	if SupportsVision(cfg) {
		t.Fatal("qwen3 (no vision capability) should not take images")
	}
	if !SupportsVision(Config{Provider: "local", Model: "llava:7b"}) {
		t.Fatal("llava reports vision")
	}
}
