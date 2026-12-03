package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestCleanAPIKey(t *testing.T) {
	cases := map[string]string{
		"sk-ant-abc":          "sk-ant-abc",
		"  sk-ant-abc  ":      "sk-ant-abc",
		"sk-ant-abc\n":        "sk-ant-abc",
		"sk-ant-abc\r\n":      "sk-ant-abc",
		"\tsk-ant-abc":        "sk-ant-abc",
		`"sk-ant-abc"`:        "sk-ant-abc",
		`'sk-ant-abc'`:        "sk-ant-abc",
		`  " sk-ant-abc " `:   "sk-ant-abc",
		"\uFEFFsk-ant-abc":    "sk-ant-abc",
		"sk-ant-abc\u200B":    "sk-ant-abc",
		"\u00A0sk-ant-abc":    "sk-ant-abc",
		`"sk-ant-abc`:         `"sk-ant-abc`, // no matching quote: left alone
		`sk-"ant"-abc`:        `sk-"ant"-abc`,
		"":                    "",
		`""`:                  "",
		"  \n":                "",
		"sk-ant-a b":          "sk-ant-a b", // inside: setup and Settings refuse it
		"local":               "local",
		"gsk_0123456789abcde": "gsk_0123456789abcde",
	}
	for in, want := range cases {
		if got := CleanAPIKey(in); got != want {
			t.Errorf("CleanAPIKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// keyRecorder is a fake provider that answers Anthropic's Messages API, Chat
// Completions and OpenAI's Responses API, and records the key each request
// carried.
type keyRecorder struct {
	*httptest.Server
	mu   sync.Mutex
	keys []string
}

func newKeyRecorder(t *testing.T) *keyRecorder {
	t.Helper()
	k := &keyRecorder{}
	k.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/messages"):
			if r.Header.Get("anthropic-version") == "" || r.Header.Get("Authorization") != "" {
				t.Errorf("Anthropic headers: anthropic-version=%q, Authorization set=%v",
					r.Header.Get("anthropic-version"), r.Header.Get("Authorization") != "")
			}
			k.record(r.Header.Get("x-api-key"))
			_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":1}}`)
		case strings.HasSuffix(r.URL.Path, "/responses"):
			k.record(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			_, _ = io.WriteString(w, `{"id":"resp_1","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":3,"output_tokens":1,"total_tokens":4}}`)
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			k.record(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(k.Close)
	return k
}

func (k *keyRecorder) record(key string) {
	k.mu.Lock()
	k.keys = append(k.keys, key)
	k.mu.Unlock()
}

func (k *keyRecorder) last(t *testing.T) string {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.keys) == 0 {
		t.Fatal("no request reached the provider")
	}
	return k.keys[len(k.keys)-1]
}

// Each request path (Anthropic Messages, Chat Completions, OpenAI Responses)
// sends the key from the environment cleaned, and reads it again per request,
// so a key changed after the client was built is the one sent.
func TestEnvKeyIsSentCleanAndCurrentOnEveryRequestPath(t *testing.T) {
	cases := []struct{ provider, model string }{
		{"anthropic", "claude-opus-5-5"},
		{"deepseek", "deepseek-flash"},
		{"openai", "gpt-6-sol"}, // Chat Completions
		{"openai", "gpt-6.1"},   // Responses API
		{"gemini", ""},
		{"moonshot", ""},
		{"groq", ""},
		{"openrouter", ""},
	}
	for _, tc := range cases {
		t.Run(tc.provider+"/"+tc.model, func(t *testing.T) {
			p := providerByID(tc.provider)
			srv := newKeyRecorder(t)
			t.Setenv("OPENAI_USE_RESPONSES_API", "")
			t.Setenv(strings.ToUpper(p.ID)+"_BASE_URL", srv.URL)
			t.Setenv(p.EnvKey, "  key-one \r\n")

			cfg, err := ResolveConfig(Config{Provider: tc.provider, Model: tc.model})
			if err != nil {
				t.Fatal(err)
			}
			client := NewClientFromConfig(cfg)
			if _, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil); err != nil {
				t.Fatal(err)
			}
			if got := srv.last(t); got != "key-one" {
				t.Fatalf("sent %q, want key-one", got)
			}

			t.Setenv(p.EnvKey, `"key-two"`)
			if _, err := client.QuickComplete(context.Background(), "Be brief.", "hi", 16); err != nil {
				t.Fatal(err)
			}
			if got := srv.last(t); got != "key-two" {
				t.Fatalf("after the key changed, sent %q, want key-two", got)
			}
		})
	}
}

// A request that brings its own key (and so may name its own host) keeps
// that key: this machine's key must never go to the caller's host.
func TestCallersOwnKeyIsNotReplacedByTheEnvKey(t *testing.T) {
	srv := newKeyRecorder(t)
	t.Setenv("OPENAI_API_KEY", "sk-machine")
	cfg, err := ResolveConfig(Config{Provider: "openai", Model: "gpt-6-sol", APIKey: " sk-callers-own\n", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	client := NewClientFromConfig(cfg)
	t.Setenv("OPENAI_API_KEY", "sk-machine-changed")
	if _, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := srv.last(t); got != "sk-callers-own" {
		t.Fatalf("sent %q, want the caller's own key", got)
	}
}

// SuiCode's sub-models take their keys from the environment too.
func TestSuiCodeSubModelsSendTheCurrentKey(t *testing.T) {
	for _, p := range Providers() {
		if p.EnvKey != "" {
			t.Setenv(p.EnvKey, "")
		}
	}
	t.Setenv("DEEPSEEK_API_KEY", " ds-one\n")
	r := newSuiCodeRouter()
	var sub *Client
	for _, c := range append(append(r.fast, r.strong...), r.vision...) {
		if c.cfg.Provider == "deepseek" {
			sub = c
			break
		}
	}
	if sub == nil {
		t.Fatal("no DeepSeek sub-model in the SuiCode pool")
	}
	if got := sub.apiKey(); got != "ds-one" {
		t.Fatalf("sub-model key %q, want ds-one", got)
	}
	t.Setenv("DEEPSEEK_API_KEY", "ds-two")
	if got := sub.apiKey(); got != "ds-two" {
		t.Fatalf("after the key changed, sub-model key %q, want ds-two", got)
	}
}
