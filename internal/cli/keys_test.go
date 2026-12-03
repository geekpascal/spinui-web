package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/agent"
	"spinui/internal/config"
	"spinui/internal/llm"
	"spinui/internal/localrun"
	"spinui/internal/store"
)

// The key a user saves with `spinui setup` must be the one the terminal UI
// sends, for every provider:
//   - even when spinui runs inside a SpinUI checkout whose .env holds an older
//     key (that .env used to win, and Anthropic answered 401 "invalid
//     x-api-key" after the user had set a good key);
//   - when the paste had spaces or a line break around the key;
//   - when the key is changed while spinui runs (`spinui setup` in another
//     terminal), without a restart.
func TestTerminalChatSendsTheKeyTheUserSaved(t *testing.T) {
	for _, p := range keyedProviders() {
		t.Run(p.ID, func(t *testing.T) {
			isolateSettings(t)
			fake := newFakeProvider(t)
			t.Setenv(strings.ToUpper(p.ID)+"_BASE_URL", fake.URL)

			// spinui is started from a SpinUI checkout with an old key in .env.
			checkout := t.TempDir()
			writeFile(t, filepath.Join(checkout, "go.mod"), "module spinui\n")
			writeFile(t, filepath.Join(checkout, ".env"), p.EnvKey+"=stale-key-in-the-checkout\n")
			chdir(t, checkout)

			// spinui setup: the hidden paste had spaces and a line break around it.
			const first = "first-key-0001"
			warnings, err := saveProviderKey(p, "  "+first+" \r\n")
			if err != nil {
				t.Fatal(err)
			}
			if len(warnings) != 0 {
				t.Fatalf("unexpected override warnings: %q", warnings)
			}

			// setup exits; a new spinui starts without what setup set in its
			// own environment, and main loads the settings.
			config.Load()
			LoadEnv()
			sess, err := localrun.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if got := sess.Config().Provider; got != p.ID {
				t.Fatalf("provider = %q, want %q", got, p.ID)
			}
			runTurn(t, sess)
			fake.expectOnly(t, first)

			// spinui setup in another terminal saves a new key while this
			// terminal UI keeps running. That process writes the file only,
			// so this one has to read it again.
			const second = "second-key-0002"
			global, err := GlobalEnvPath()
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, global, fmt.Sprintf("%s=\" %s\\n\"\nSPINUI_PROVIDER=%s\n", p.EnvKey, second, p.ID))
			runTurn(t, sess)
			fake.expectOnly(t, second)
		})
	}
}

// A key saved in the IDE's Settings is set in that process at once; a client
// that was already built must send it from its next request on.
func TestKeySavedInThisProcessReachesTheBuiltClient(t *testing.T) {
	for _, p := range keyedProviders() {
		t.Run(p.ID, func(t *testing.T) {
			isolateSettings(t)
			fake := newFakeProvider(t)
			t.Setenv(strings.ToUpper(p.ID)+"_BASE_URL", fake.URL)
			LoadEnv()

			if _, err := SetGlobalValue(p.EnvKey, "old-key"); err != nil {
				t.Fatal(err)
			}
			cfg, err := llm.ResolveConfig(llm.Config{Provider: p.ID})
			if err != nil {
				t.Fatal(err)
			}
			client := llm.NewClientFromConfig(cfg)
			if _, err := client.QuickComplete(context.Background(), "Be brief.", "hi", 16); err != nil {
				t.Fatal(err)
			}
			fake.expectOnly(t, "old-key")

			if _, err := SetGlobalValue(p.EnvKey, "new-key"); err != nil {
				t.Fatal(err)
			}
			if _, err := client.QuickComplete(context.Background(), "Be brief.", "hi", 16); err != nil {
				t.Fatal(err)
			}
			fake.expectOnly(t, "new-key")
		})
	}
}

// A key exported in the shell still wins (a test IDE runs with blank keys on
// purpose), but setup says so instead of reporting the key as working.
func TestSetupWarnsWhenTheShellOverridesTheSavedKey(t *testing.T) {
	isolateSettings(t)
	LoadEnv()
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-exported-in-zshrc")
	p := providerFor(t, "anthropic")

	warnings, err := saveProviderKey(p, "sk-ant-new")
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "ANTHROPIC_API_KEY is also set in your shell") {
		t.Fatalf("warnings = %q, want one about ANTHROPIC_API_KEY in the shell", warnings)
	}
	for _, w := range warnings {
		if strings.Contains(w, "sk-ant-") {
			t.Fatalf("a warning shows a key: %q", w)
		}
	}
}

func TestSaveProviderKeyRefusesABrokenPaste(t *testing.T) {
	isolateSettings(t)
	LoadEnv()
	p := providerFor(t, "anthropic")
	for _, pasted := range []string{"", "  \n", "sk-ant-first half\nsecond-half"} {
		if _, err := saveProviderKey(p, pasted); err == nil {
			t.Errorf("saveProviderKey(%q) saved a broken key", pasted)
		}
	}
	if v := os.Getenv("ANTHROPIC_API_KEY"); v != "" {
		t.Fatalf("a broken key was applied (%d chars)", len(v))
	}
}

// ── helpers ───────────────────────────────────────────────────────────────

// keyedProviders are the providers `spinui setup` offers a key for.
func keyedProviders() []llm.Provider {
	var out []llm.Provider
	for _, p := range llm.Providers() {
		if p.EnvKey != "" {
			out = append(out, p)
		}
	}
	return out
}

func providerFor(t *testing.T, id string) llm.Provider {
	t.Helper()
	for _, p := range llm.Providers() {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no provider %q", id)
	return llm.Provider{}
}

// isolateSettings gives the test its own settings and data folders and an
// environment with no provider keys or base URLs, so nothing reaches a real
// provider or the user's own settings.
func isolateSettings(t *testing.T) {
	t.Helper()
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	names := []string{"SPINUI_PROVIDER", "SPINUI_MODEL", "SPINUI_ENV_FILE", "DEEPSEEK_MODEL",
		"LOCAL_API_KEY", "LOCAL_BASE_URL", "OPENAI_USE_RESPONSES_API", "TAVILY_API_KEY"}
	for _, p := range llm.Providers() {
		if p.EnvKey != "" {
			names = append(names, p.EnvKey)
		}
		names = append(names, strings.ToUpper(p.ID)+"_BASE_URL")
	}
	for _, name := range names {
		t.Setenv(name, "") // restored when the test ends
		os.Unsetenv(name)
	}
	// Forget what this test's settings files set before t.Setenv restores
	// the environment (cleanups run last-registered first).
	t.Cleanup(func() { config.Load() })

	if store.DB != nil {
		_ = store.Close()
		store.DB = nil
	}
	t.Cleanup(func() {
		if store.DB != nil {
			_ = store.Close()
			store.DB = nil
		}
	})
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runTurn(t *testing.T, sess *localrun.Session) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	answer, err := sess.Run(ctx, "hi",
		func(agent.Event) bool { return true },
		func(context.Context, string, string) (bool, string, error) { return false, "", nil })
	if err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	if !strings.Contains(answer, "Hello from the fake provider") {
		t.Fatalf("answer = %q", answer)
	}
}

// fakeProvider answers like Anthropic's Messages API and the OpenAI-style
// Chat Completions API the other providers use, and records the key each
// request carried. Like the real thing, it refuses a key it wasn't given.
type fakeProvider struct {
	*httptest.Server
	mu   sync.Mutex
	keys []string
	bad  []string // problems with a request's headers
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	f := &fakeProvider{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeProvider) serve(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Stream bool `json:"stream"`
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)

	f.mu.Lock()
	var key string
	switch {
	case strings.HasSuffix(r.URL.Path, "/messages"):
		key = r.Header.Get("x-api-key")
		if r.Header.Get("anthropic-version") == "" {
			f.bad = append(f.bad, "Anthropic request without an anthropic-version header")
		}
		if r.Header.Get("Authorization") != "" {
			f.bad = append(f.bad, "Anthropic request with an Authorization header")
		}
	case strings.HasSuffix(r.URL.Path, "/chat/completions"), strings.HasSuffix(r.URL.Path, "/responses"):
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			f.bad = append(f.bad, "request without a Bearer Authorization header")
		}
		key = strings.TrimPrefix(auth, "Bearer ")
	default:
		f.bad = append(f.bad, "unexpected path "+r.URL.Path)
	}
	f.keys = append(f.keys, key)
	f.mu.Unlock()

	const text = "Hello from the fake provider."
	if strings.HasSuffix(r.URL.Path, "/messages") {
		if !body.Stream {
			writeJSONBody(w, map[string]any{
				"id": "msg_1", "type": "message", "role": "assistant",
				"content":     []map[string]any{{"type": "text", "text": text}},
				"stop_reason": "end_turn",
				"usage":       map[string]int{"input_tokens": 5, "output_tokens": 3},
			})
			return
		}
		writeSSE(w,
			`{"type":"message_start","message":{"usage":{"input_tokens":5,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"`+text+`"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`,
			`{"type":"message_stop"}`)
		return
	}
	if !body.Stream {
		writeJSONBody(w, map[string]any{
			"choices": []map[string]any{{
				"message":       map[string]any{"role": "assistant", "content": text},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8},
		})
		return
	}
	writeSSE(w,
		`{"choices":[{"index":0,"delta":{"role":"assistant","content":"`+text+`"}}]}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`,
		`[DONE]`)
}

// expectOnly checks that every request since the last check carried want,
// and that there was at least one.
func (f *fakeProvider) expectOnly(t *testing.T, want string) {
	t.Helper()
	f.mu.Lock()
	keys, bad := f.keys, f.bad
	f.keys, f.bad = nil, nil
	f.mu.Unlock()
	for _, b := range bad {
		t.Error(b)
	}
	if len(keys) == 0 {
		t.Fatal("no request reached the provider")
	}
	for i, k := range keys {
		if k != want {
			t.Errorf("request %d sent key %q, want %q", i+1, k, want)
		}
	}
}

func writeJSONBody(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeSSE(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		fmt.Fprintf(w, "data: %s\n\n", e)
	}
}
