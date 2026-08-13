package llm

import (
	"strings"
	"testing"
)

func TestSupportsVision(t *testing.T) {
	t.Parallel()

	cases := []struct {
		cfg  Config
		want bool
	}{
		{Config{Provider: "deepseek", Model: "deepseek-chat"}, false},
		{Config{Provider: "openai", Model: "gpt-4o-mini"}, true},
		{Config{Provider: "gemini", Model: "gemini-3.1-flash-lite"}, true},
		{Config{Provider: "gemini", Model: "gemini-3.5-flash"}, true},
		{Config{Provider: "moonshot", Model: "kimi-k3"}, true},
		{Config{Provider: "moonshot", Model: "kimi-k2.6"}, false},
		{Config{Provider: "openrouter", Model: "moonshotai/kimi-k3"}, true},
		{Config{Provider: "groq", Model: "llama-3.3-70b-versatile"}, false},
		{Config{Provider: "openrouter", Model: "deepseek/deepseek-chat"}, false},
		{Config{Provider: "openrouter", Model: "google/gemini-3.5-flash"}, true},
	}
	for _, tc := range cases {
		if got := SupportsVision(tc.cfg); got != tc.want {
			t.Fatalf("SupportsVision(%+v) = %v, want %v", tc.cfg, got, tc.want)
		}
	}
}

func TestFlattenVisionContent(t *testing.T) {
	t.Parallel()

	got := flattenVisionContent([]ContentPart{
		{Type: "text", Text: "fix this page"},
		{Type: "image_url", ImageURL: &ImageURL{URL: "data:image/png;base64,abc"}},
	})
	want := "fix this page\n\n[Note: 1 image(s) were attached but cannot be analyzed by the current model. Use Kimi K3, Gemini, OpenAI, or Anthropic Claude for vision support.]"
	if got != want {
		t.Fatalf("flattenVisionContent() = %q, want %q", got, want)
	}
}

func TestNormalizeMessagesStripsVisionForDeepSeek(t *testing.T) {
	t.Parallel()

	client := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-chat"})
	out := client.normalizeMessagesForAPI([]Message{
		BuildVisionMessage("describe this", []StoredImage{{DataURL: "data:image/png;base64,abc"}}),
	})
	text, ok := out[0].Content.(string)
	if !ok {
		t.Fatalf("expected flattened string content, got %#v", out[0].Content)
	}
	if !strings.Contains(text, "describe this") || !strings.Contains(text, "1 image(s) were attached") {
		t.Fatalf("unexpected flattened content: %q", text)
	}
}
