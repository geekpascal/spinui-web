//go:build live

// Live checks against real providers. They spend a little money, so they run
// only when asked for, with that provider's key in the environment:
//
//	DEEPSEEK_API_KEY=... go test -tags live -run Live -v ./internal/llm
//
// Each provider is skipped when its key is not set. SPINUI_LIVE_MODELS
// limits the run to names containing one of its comma-separated parts, e.g.
// SPINUI_LIVE_MODELS=deepseek or SPINUI_LIVE_MODELS=anthropic/claude-opus-5-5.
package llm

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

var liveTargets = []struct{ provider, model, envKey string }{
	{"deepseek", "deepseek-flash", "DEEPSEEK_API_KEY"},
	{"deepseek", "deepseek-v4-pro", "DEEPSEEK_API_KEY"},
	{"anthropic", "claude-opus-5-5", "ANTHROPIC_API_KEY"},
	{"anthropic", "claude-haiku-5-5", "ANTHROPIC_API_KEY"},
	{"openai", "gpt-6-luna", "OPENAI_API_KEY"},
	{"gemini", "gemini-4-hydrogen", "GEMINI_API_KEY"},
	{"moonshot", "kimi-k3.1-pro", "MOONSHOT_API_KEY"},
	{"groq", "openai/gpt-oss-120b", "GROQ_API_KEY"},
	{"openrouter", "deepseek/deepseek-v4.1-flash", "OPENROUTER_API_KEY"},
}

// TestLiveToolLoop runs one full tool round trip: the model must call the
// tool, get its result back, and answer with what the tool returned.
func TestLiveToolLoop(t *testing.T) {
	only := os.Getenv("SPINUI_LIVE_MODELS")
	for _, target := range liveTargets {
		target := target
		name := target.provider + "/" + target.model
		t.Run(name, func(t *testing.T) {
			if only != "" && !selected(name, only) {
				t.Skip("not selected")
			}
			if strings.TrimSpace(os.Getenv(target.envKey)) == "" {
				t.Skip(target.envKey + " not set")
			}
			cfg, err := ResolveConfig(Config{Provider: target.provider, Model: target.model})
			if err != nil {
				t.Fatal(err)
			}
			c := NewClientFromConfig(cfg)
			tools := []ToolDefinition{{Type: "function", Function: FunctionDefinition{
				Name:        "get_build_number",
				Description: "Returns the current build number of the project.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			}}}
			messages := []Message{
				{Role: "system", Content: "You are a coding agent. Use tools when they can answer."},
				{Role: "user", Content: "What is the current build number? Use the tool, then reply with just the number."},
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()

			first, err := c.StreamChat(ctx, messages, tools, func(Message) {}, nil)
			if err != nil {
				t.Fatalf("first turn: %v", err)
			}
			if len(first.ToolCalls) == 0 {
				t.Fatalf("no tool call; reply: %q", MessageString(first))
			}
			messages = append(messages, first)
			for _, call := range first.ToolCalls {
				messages = append(messages, Message{Role: "tool", ToolCallID: call.ID, Name: call.Function.Name, Content: "4817"})
			}
			second, err := c.StreamChat(ctx, messages, tools, func(Message) {}, nil)
			if err != nil {
				t.Fatalf("second turn (after the tool result): %v", err)
			}
			if !strings.Contains(MessageString(second), "4817") {
				t.Fatalf("answer does not use the tool result: %q", MessageString(second))
			}
			t.Logf("ok: %d tool call(s), thinking blocks kept: %d, reasoning text: %d chars, answer %q",
				len(first.ToolCalls), len(first.claudeBlocks), len(first.ReasoningContent), strings.TrimSpace(MessageString(second)))
		})
	}
}

func selected(name, only string) bool {
	for _, part := range strings.Split(only, ",") {
		if part = strings.TrimSpace(part); part != "" && strings.Contains(name, part) {
			return true
		}
	}
	return false
}

// TestLiveVision sends a small solid-red image to each catalog model marked
// Vision and checks the model can see it.
func TestLiveVision(t *testing.T) {
	const redPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAF0lEQVR4nGP4z8BAEiJN9aiGUQ1DSgMAkPn/Afnh+ngAAAAASUVORK5CYII="
	only := os.Getenv("SPINUI_LIVE_MODELS")
	for _, target := range liveTargets {
		target := target
		name := target.provider + "/" + target.model
		t.Run(name, func(t *testing.T) {
			if only != "" && !selected(name, only) {
				t.Skip("not selected")
			}
			if strings.TrimSpace(os.Getenv(target.envKey)) == "" {
				t.Skip(target.envKey + " not set")
			}
			cfg, err := ResolveConfig(Config{Provider: target.provider, Model: target.model})
			if err != nil {
				t.Fatal(err)
			}
			if !SupportsVision(cfg) {
				t.Skip("not marked as vision-capable")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			msg := BuildVisionMessage("What single colour fills this image? Answer with one word.", []StoredImage{{DataURL: redPNG, MimeType: "image/png"}})
			reply, err := NewClientFromConfig(cfg).StreamChat(ctx, []Message{msg}, nil, func(Message) {}, nil)
			if err != nil {
				t.Fatalf("vision request: %v", err)
			}
			if !strings.Contains(strings.ToLower(MessageString(reply)), "red") {
				t.Fatalf("model did not see the image: %q", MessageString(reply))
			}
		})
	}
}

// TestLiveQuickComplete asks each model for a commit message, the short side
// task SpinUI runs after every agent commit. It must answer within the 20s
// the commit summarizer allows (DeepSeek runs it with thinking switched off).
func TestLiveQuickComplete(t *testing.T) {
	only := os.Getenv("SPINUI_LIVE_MODELS")
	diff := "diff --git a/styles.css b/styles.css\n@@ -1,3 +1,4 @@\n :root {\n+  --accent: #e8a33d;\n   --bg: #14110f;\n }\n"
	for _, target := range liveTargets {
		target := target
		name := target.provider + "/" + target.model
		t.Run(name, func(t *testing.T) {
			if only != "" && !selected(name, only) {
				t.Skip("not selected")
			}
			if strings.TrimSpace(os.Getenv(target.envKey)) == "" {
				t.Skip(target.envKey + " not set")
			}
			cfg, err := ResolveConfig(Config{Provider: target.provider, Model: target.model})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			start := time.Now()
			text, err := NewClientFromConfig(cfg).QuickComplete(ctx, "Write a one-line conventional commit message for this diff. Reply with the message only.", diff, 512)
			if err != nil {
				t.Fatalf("after %v: %v", time.Since(start).Round(time.Millisecond), err)
			}
			if strings.TrimSpace(text) == "" {
				t.Fatal("empty commit message")
			}
			t.Logf("%v: %q", time.Since(start).Round(time.Millisecond), text)
		})
	}
}
