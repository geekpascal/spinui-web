package llm

import (
	"os"
	"strings"
)

// usesKimiCompletions reports whether this client should apply Moonshot/Kimi
// Chat Completions options (reasoning_effort, thinking, larger completion budget).
func (c *Client) usesKimiCompletions() bool {
	if strings.EqualFold(strings.TrimSpace(c.cfg.Provider), "moonshot") {
		return true
	}
	return isKimiModel(c.cfg.Model)
}

// IsKimiModel reports whether a model id belongs to the Kimi family, so callers
// outside this package (e.g. model-specific prompt reinforcement) can branch on it.
func IsKimiModel(model string) bool {
	return isKimiModel(model)
}

func isKimiModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return false
	}
	return strings.Contains(m, "kimi-k3") ||
		strings.Contains(m, "kimi-k2.7") ||
		strings.Contains(m, "kimi-k2.6") ||
		strings.Contains(m, "moonshotai/kimi")
}

func isKimiK3(model string) bool {
	return strings.Contains(strings.ToLower(model), "kimi-k3")
}

func isKimiK27Code(model string) bool {
	m := strings.ToLower(model)
	return strings.Contains(m, "kimi-k2.7-code") || strings.Contains(m, "kimi-k2.7")
}

// applyKimiRequestOptions configures Moonshot-compatible Chat Completions fields.
//
// Kimi K3: always thinks; effort via top-level reasoning_effort (low|high|max).
// Kimi K2.7 Code: enable Preserved Thinking via the thinking block.
// Completion budget uses max_completion_tokens to match Moonshot's K3 docs.
func (c *Client) applyKimiRequestOptions(req *chatRequest, maxTokens int) {
	req.MaxCompletionTokens = maxTokens
	model := c.cfg.Model

	switch {
	case isKimiK3(model):
		req.ReasoningEffort = c.kimiReasoningEffort()
	case isKimiK27Code(model):
		// Preserved Thinking is required for K2.7 Code tool loops.
		req.Thinking = &thinkingConfig{Type: "enabled", Keep: "all"}
	case strings.EqualFold(c.cfg.Provider, "moonshot") && !strings.Contains(strings.ToLower(model), "kimi-k2"):
		// Moonshot default / unknown IDs treated like K3.
		req.ReasoningEffort = c.kimiReasoningEffort()
	}
}

// kimiReasoningEffort resolves K3 thinking depth.
// Priority: request config → KIMI_REASONING_EFFORT env → high.
//
// "low" was the previous default and it showed: K3 skipped the research and
// design tool calls the prompt asks for and went straight to code, producing
// thin, unresearched UI. "high" restores planning and tool selection quality;
// Moonshot's own "max" default is slower still without a matching payoff in
// these agent loops. Set KIMI_REASONING_EFFORT=low to trade quality for speed.
func (c *Client) kimiReasoningEffort() string {
	if v := normalizeReasoningEffort(c.cfg.ReasoningEffort); v != "" {
		return v
	}
	if v := normalizeReasoningEffort(os.Getenv("KIMI_REASONING_EFFORT")); v != "" {
		return v
	}
	return "high"
}

func normalizeReasoningEffort(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "low", "high", "max":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return ""
	}
}
