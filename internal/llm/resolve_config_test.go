package llm

import "testing"

// A request must not be able to send this machine's API key to a host of its
// choosing: without its own key, the caller's base URL is ignored.
func TestResolveConfigIgnoresBaseURLWhenKeyComesFromEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-env-secret")
	t.Setenv("OPENAI_BASE_URL", "")

	cfg, err := ResolveConfig(Config{Provider: "openai", BaseURL: "https://attacker.example/v1"})
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("BaseURL = %q, want the provider default", cfg.BaseURL)
	}
	if cfg.APIKey != "sk-env-secret" {
		t.Fatalf("APIKey not filled from env")
	}
}

func TestResolveConfigHonoursBaseURLWithOwnKey(t *testing.T) {
	cfg, err := ResolveConfig(Config{Provider: "openai", APIKey: "sk-mine", BaseURL: "https://proxy.example/v1/"})
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.BaseURL != "https://proxy.example/v1" {
		t.Fatalf("BaseURL = %q, want the caller's proxy", cfg.BaseURL)
	}
}

func TestResolveConfigUsesProviderBaseURLFromEnv(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "gsk-env")
	t.Setenv("GROQ_BASE_URL", "https://groq-proxy.internal/v1")

	cfg, err := ResolveConfig(Config{Provider: "groq"})
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.BaseURL != "https://groq-proxy.internal/v1" {
		t.Fatalf("BaseURL = %q, want GROQ_BASE_URL", cfg.BaseURL)
	}
}

func TestDefaultConfigRequiresApproval(t *testing.T) {
	if DefaultConfig().AutoApprove {
		t.Fatal("DefaultConfig must not auto-approve shell commands")
	}
}
