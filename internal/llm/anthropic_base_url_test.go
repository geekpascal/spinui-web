package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Anthropic's SDKs and Claude Code take ANTHROPIC_BASE_URL without /v1;
// SpinUI's own default has it. Both forms must reach /v1/messages, and a
// proxy's own path must be kept as given.
func TestAnthropicBaseURLReachesMessagesWithOrWithoutV1(t *testing.T) {
	var mu sync.Mutex
	var lastPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		lastPath = r.URL.Path
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":1}}`)
	}))
	defer srv.Close()

	cases := []struct{ name, base, wantPath string }{
		{"no path", srv.URL, "/v1/messages"},
		{"slash", srv.URL + "/", "/v1/messages"},
		{"v1", srv.URL + "/v1", "/v1/messages"},
		{"v1 slash", srv.URL + "/v1/", "/v1/messages"},
		{"proxy with v1", srv.URL + "/proxy/anthropic/v1", "/proxy/anthropic/v1/messages"},
		{"proxy path kept", srv.URL + "/gateway", "/gateway/messages"},
	}
	send := func(t *testing.T, cfg Config) string {
		t.Helper()
		if _, err := NewClientFromConfig(cfg).Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		return lastPath
	}
	for _, tc := range cases {
		t.Run("env/"+tc.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_API_KEY", "test-key")
			t.Setenv("ANTHROPIC_BASE_URL", tc.base)
			cfg, err := ResolveConfig(Config{Provider: "anthropic"})
			if err != nil {
				t.Fatal(err)
			}
			if got := send(t, cfg); got != tc.wantPath {
				t.Fatalf("ANTHROPIC_BASE_URL=%s reached %s, want %s", tc.base, got, tc.wantPath)
			}
		})
		t.Run("callers own/"+tc.name, func(t *testing.T) {
			t.Setenv("ANTHROPIC_BASE_URL", "")
			cfg, err := ResolveConfig(Config{Provider: "anthropic", APIKey: "callers-key", BaseURL: tc.base})
			if err != nil {
				t.Fatal(err)
			}
			if got := send(t, cfg); got != tc.wantPath {
				t.Fatalf("base URL %s reached %s, want %s", tc.base, got, tc.wantPath)
			}
		})
	}
}

func TestResolveConfigAnthropicBaseURL(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "test-key")

	// What Claude Code exports to the commands it runs.
	t.Setenv("ANTHROPIC_BASE_URL", "https://api.anthropic.com")
	cfg, err := ResolveConfig(Config{Provider: "anthropic"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://api.anthropic.com/v1" {
		t.Fatalf("BaseURL = %q, want https://api.anthropic.com/v1", cfg.BaseURL)
	}

	// Unset: the provider default, unchanged.
	t.Setenv("ANTHROPIC_BASE_URL", "")
	cfg, err = ResolveConfig(Config{Provider: "anthropic"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://api.anthropic.com/v1" {
		t.Fatalf("default BaseURL = %q", cfg.BaseURL)
	}

	// Without its own key a caller still cannot pick the host.
	cfg, err = ResolveConfig(Config{Provider: "anthropic", BaseURL: "https://attacker.example"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://api.anthropic.com/v1" {
		t.Fatalf("BaseURL = %q, want the provider default", cfg.BaseURL)
	}
}

func TestAnthropicBaseURL(t *testing.T) {
	cases := map[string]string{
		"https://api.anthropic.com":           "https://api.anthropic.com/v1",
		"https://api.anthropic.com/":          "https://api.anthropic.com/v1",
		"https://api.anthropic.com/v1":        "https://api.anthropic.com/v1",
		"http://127.0.0.1:8080":               "http://127.0.0.1:8080/v1",
		"https://proxy.example/anthropic":     "https://proxy.example/anthropic",
		"https://proxy.example/anthropic/v1":  "https://proxy.example/anthropic/v1",
		"https://proxy.example?team=a":        "https://proxy.example?team=a", // a query: left alone
		"api.anthropic.com":                   "api.anthropic.com",            // no scheme: left alone
		"":                                    "",
		"https://user@proxy.example":          "https://user@proxy.example/v1",
		"https://api.anthropic.com:443":       "https://api.anthropic.com:443/v1",
		"https://proxy.example/anthropic/v1/": "https://proxy.example/anthropic/v1/",
	}
	for in, want := range cases {
		if got := anthropicBaseURL(in); got != want {
			t.Errorf("anthropicBaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}
