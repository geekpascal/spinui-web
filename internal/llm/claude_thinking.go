package llm

import (
	"os"
	"strings"
)

// claudeProfile records how a Claude model thinks, which decides the extra
// request fields SpinUI sends it. From Claude Opus 5.5, Sonnet 5.5, Haiku 5.5
// and Fable 5.1 on, thinking cannot be switched off, thinking blocks must go
// back unchanged in tool loops, and the API checks that the history before a
// replayed block was not edited.
type claudeProfile struct {
	adaptive  bool // thinks by default or always: reasoning shares max_tokens
	binding   bool // runs the history-editing check on replayed thinking blocks
	updates   bool // returns progress notes between tool calls (display "updates")
	fallbacks bool // accepts server-side refusal fallbacks ("default")
}

// claudeProfiles is checked in order, so longer IDs come before their
// prefixes (claude-opus-5-5 before claude-opus-5).
var claudeProfiles = []struct {
	prefix  string
	profile claudeProfile
}{
	{"claude-opus-5-6", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-sonnet-5-6", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-opus-5-5", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-sonnet-5-5", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-haiku-5-5", claudeProfile{adaptive: true, binding: true}},
	{"claude-fable-5-2", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-fable-5-1", claudeProfile{adaptive: true, binding: true, updates: true, fallbacks: true}},
	{"claude-mythos-5-2", claudeProfile{adaptive: true, binding: true, updates: true}},
	{"claude-mythos-5-1", claudeProfile{adaptive: true, binding: true, updates: true}},
	{"claude-fable-5", claudeProfile{adaptive: true, updates: true}},
	{"claude-opus-5", claudeProfile{adaptive: true, fallbacks: true}},
	{"claude-sonnet-5", claudeProfile{adaptive: true}},
}

func claudeProfileFor(model string) claudeProfile {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, entry := range claudeProfiles {
		if strings.HasPrefix(m, entry.prefix) {
			return entry.profile
		}
	}
	return claudeProfile{}
}

// maxTokens leaves room for reasoning, which counts toward max_tokens even
// when its text is not returned: a limit sized for a non-thinking model cuts
// replies off.
func (p claudeProfile) maxTokens(requested int, stream bool) int {
	if !p.adaptive {
		return requested
	}
	return roomForReasoning(requested, stream)
}

// applyClaudeProfile sets the thinking, effort and fallback fields a model
// takes and returns the beta values they need. SPINUI_CLAUDE_BETAS=off sends
// none of the beta fields, as an escape hatch if the API ever rejects them.
func (c *Client) applyClaudeProfile(req *anthropicRequest, p claudeProfile, quick bool) []string {
	if !p.adaptive {
		return nil
	}
	effort := claudeEffort()
	if quick {
		effort = "low" // titles and commit messages need little thought
	}
	if effort != "" {
		req.OutputConfig = &anthropicOutputConfig{Effort: effort}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SPINUI_CLAUDE_BETAS")), "off") {
		return nil
	}

	var betas []string
	if p.binding || (p.updates && !quick) {
		req.Thinking = &anthropicThinking{Type: "adaptive"}
	}
	if p.binding {
		// SpinUI trims long histories, which edits earlier turns. Drop the
		// thinking blocks that no longer match instead of failing the request.
		req.Thinking.BlockBinding = &anthropicBlockBinding{PrefixMismatchBehavior: "drop_block"}
		betas = append(betas, "thinking-binding-controls-2026-08-01")
	}
	if p.updates && !quick {
		req.Thinking.Display = "updates"
		betas = append(betas, "thinking-display-updates-2026-08-18")
	}
	if p.fallbacks {
		req.Fallbacks = "default"
		betas = append(betas, "server-side-fallback-2026-07-01")
	}
	return betas
}

// claudeEffort reads SPINUI_CLAUDE_EFFORT (low, medium, high, xhigh or max).
// Empty leaves the model's own default, medium on Opus 5.5 and 5.6. The per-session
// reasoning setting is not used: the IDE sends "low" for every provider, as
// Kimi's default, which would quietly downgrade Claude.
func claudeEffort() string {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("SPINUI_CLAUDE_EFFORT"))); v {
	case "low", "medium", "high", "xhigh", "max":
		return v
	}
	return ""
}

// lastFallbackIndex is the position of the last fallback block (where
// Anthropic switched models mid-reply), or -1.
func lastFallbackIndex(blocks []anthropicContentBlock) int {
	last := -1
	for i, b := range blocks {
		if b.Type == "fallback" {
			last = i
		}
	}
	return last
}

// echoableAnthropicBlocks returns the reply's content as it must be sent back
// on the next request, or nil when plain text and tool calls are enough.
// Before the last fallback block only text and fallback blocks are kept; the
// thinking and tool calls there belonged to the declined attempt.
func echoableAnthropicBlocks(blocks []anthropicContentBlock) []anthropicContentBlock {
	special := false
	for _, b := range blocks {
		if b.Type != "text" && b.Type != "tool_use" {
			special = true
			break
		}
	}
	if !special {
		return nil
	}
	last := lastFallbackIndex(blocks)
	out := make([]anthropicContentBlock, 0, len(blocks))
	for i, b := range blocks {
		if i < last && b.Type != "text" && b.Type != "fallback" {
			continue
		}
		if b.Type == "text" && b.Text == "" {
			continue // the API rejects empty text blocks
		}
		out = append(out, b)
	}
	return out
}

// savedAnthropicBlocks returns the blocks to replay for an assistant turn, or
// nil when the turn has none or was changed after the reply arrived (then it
// is rebuilt from its text and tool calls, without thinking).
func savedAnthropicBlocks(m Message) []anthropicContentBlock {
	if len(m.claudeBlocks) == 0 {
		return nil
	}
	var text strings.Builder
	var ids []string
	for _, b := range m.claudeBlocks {
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
		case "tool_use":
			ids = append(ids, b.ID)
		}
	}
	if text.String() != MessageString(m) || len(ids) != len(m.ToolCalls) {
		return nil
	}
	for i, id := range ids {
		if m.ToolCalls[i].ID != id {
			return nil
		}
	}
	return m.claudeBlocks
}

// applyAnthropicRefusal replaces a declined reply with a plain explanation.
// Partial output before a refusal is not a complete answer, and its tool
// calls must not run.
func applyAnthropicRefusal(m *Message, details *anthropicStopDetails) {
	reason := ""
	if details != nil && details.Category != "" {
		reason = " (" + details.Category + ")"
	}
	m.Content = "Claude declined this request" + reason + ". Rephrase it, or switch to another model in Settings."
	m.ToolCalls = nil
	m.claudeBlocks = nil
	m.FinishReason = "stop"
}
