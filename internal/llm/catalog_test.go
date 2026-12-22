package llm

import (
	"strings"
	"testing"
)

// The catalog is what users pick from: every default must be a listed model,
// and no model a provider has retired may still be offered.
func TestCatalogDefaultsAreListedAndCurrent(t *testing.T) {
	for _, p := range providerCatalog {
		found := false
		for _, m := range catalogModelsForProvider(p.ID) {
			if m == p.DefaultModel {
				found = true
			}
			if next, retired := retiredModels[p.ID][m]; retired {
				t.Errorf("%s still offers retired model %s (replacement %s)", p.ID, m, next)
			}
		}
		if !found {
			t.Errorf("%s default model %q is not in the catalog", p.ID, p.DefaultModel)
		}
	}
	for _, spec := range modelCatalog {
		if spec.InputPriceUSD <= 0 || spec.OutputPriceUSD <= 0 {
			t.Errorf("%s/%s has no explicit price", spec.Provider, spec.Model)
		}
	}
	for provider, m := range retiredModels {
		for old, next := range m {
			listed := false
			for _, cur := range catalogModelsForProvider(provider) {
				listed = listed || cur == next
			}
			if !listed {
				t.Errorf("%s: %s maps to %s, which is not in the catalog", provider, old, next)
			}
		}
	}
}

func TestResolveConfigReplacesRetiredModels(t *testing.T) {
	cases := []struct{ provider, model, want string }{
		{"deepseek", "deepseek-chat", "deepseek-flash"},
		{"deepseek", "deepseek-v4-flash", "deepseek-flash"},
		{"deepseek", "deepseek-reasoner", "deepseek-v4-pro"},
		{"openai", "gpt-4o", "gpt-6-sol"},
		{"openai", "gpt-5-mini", "gpt-6-luna"},
		{"groq", "llama-3.3-70b-versatile", "openai/gpt-oss-120b"},
		{"openrouter", "anthropic/claude-sonnet-4", "anthropic/claude-sonnet-5.5"},
		{"gemini", "gemini-2.5-pro", "gemini-4-neon"},
		{"gemini", "gemini-1.5-flash", "gemini-4-hydrogen"},
		{"gemini", "gemini-flash-latest", "gemini-4-hydrogen"},
		// SpinUI offered both, but OpenAI's docs list neither (2026-12-22).
		{"openai", "gpt-6.1", "gpt-6.2-sol"},
		{"openai", "gpt-6.2", "gpt-6.2-sol"},
		// Still-served models pass through untouched, even when not listed.
		{"anthropic", "claude-sonnet-4-6", "claude-sonnet-4-6"},
		{"gemini", "gemini-3.1-pro-preview", "gemini-3.1-pro-preview"},
		{"gemini", "gemini-helium", "gemini-helium"}, // no version number to go by
		{"openai", "gpt-6.1-sol", "gpt-6.1-sol"},
		{"openrouter", "qwen/qwen3-32b", "qwen/qwen3-32b"},
	}
	for _, c := range cases {
		cfg, err := ResolveConfig(Config{Provider: c.provider, APIKey: "k", Model: c.model})
		if err != nil {
			t.Fatalf("%s/%s: %v", c.provider, c.model, err)
		}
		if cfg.Model != c.want {
			t.Errorf("%s/%s resolved to %s, want %s", c.provider, c.model, cfg.Model, c.want)
		}
	}
}

// The newest models can be picked, at the prices their providers list, without
// moving anyone off the default they have.
func TestNewestModelsAreOffered(t *testing.T) {
	for _, tc := range []struct {
		provider, model string
		in, out         float64
	}{
		{"anthropic", "claude-opus-5-6", 4, 20},
		{"anthropic", "claude-sonnet-5-6", 2, 10},
		{"openai", "gpt-6.3-astra", 8, 40},
		{"openai", "gpt-6.2-sol", 2, 10},
		{"openai", "gpt-6.1-terra", 1, 5},
		{"gemini", "gemini-helium", 1.5, 7.5},
		{"openrouter", "anthropic/claude-opus-5.6", 4, 20},
		{"openrouter", "anthropic/claude-sonnet-5.6", 2, 10},
		{"openrouter", "google/gemini-helium", 1.5, 7.5},
		{"openrouter", "openai/gpt-6.2-sol", 2, 10},
	} {
		listed := false
		for _, m := range catalogModelsForProvider(tc.provider) {
			listed = listed || m == tc.model
		}
		if !listed {
			t.Errorf("%s does not offer %s", tc.provider, tc.model)
			continue
		}
		if in, out := priceForModel(tc.provider, tc.model); in != tc.in || out != tc.out {
			t.Errorf("%s/%s costs %v in, %v out; want %v and %v", tc.provider, tc.model, in, out, tc.in, tc.out)
		}
		if window, _ := contextLimitsFor(tc.provider, tc.model); window < 1_000_000 {
			t.Errorf("%s/%s has a window of %d tokens, want at least 1M", tc.provider, tc.model, window)
		}
		if !SupportsVision(Config{Provider: tc.provider, Model: tc.model}) {
			t.Errorf("%s/%s reads images, but SpinUI would not send them", tc.provider, tc.model)
		}
	}
	for provider, want := range map[string]string{
		"anthropic": "claude-opus-5-5", "openai": "gpt-6-sol", "gemini": "gemini-4-hydrogen",
	} {
		if got := providerByID(provider).DefaultModel; got != want {
			t.Errorf("%s now defaults to %s, want %s", provider, got, want)
		}
	}
}

func TestOpenAIToolRequestsTurnReasoningOff(t *testing.T) {
	for _, model := range []string{"gpt-6-sol", "gpt-6-luna", "gpt-5.6-terra"} {
		c := NewClientFromConfig(Config{Provider: "openai", Model: model})
		body, err := c.buildChatRequest([]Message{{Role: "user", Content: "hi"}}, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		s := string(body)
		if !strings.Contains(s, `"max_completion_tokens":`) || strings.Contains(s, `"max_tokens":`) || !strings.Contains(s, `"reasoning_effort":"none"`) {
			t.Errorf("%s request = %s", model, s)
		}
	}
}

// `spinui setup` prints where to get a key before it asks for one, so a
// provider that needs a key must say where.
func TestProvidersThatNeedAKeySayWhereToGetOne(t *testing.T) {
	for _, p := range Providers() {
		if p.EnvKey != "" && p.NeedsKey && !strings.HasPrefix(p.KeyURL, "https://") {
			t.Errorf("%s has no page to get a key from: KeyURL is %q", p.ID, p.KeyURL)
		}
	}
}
