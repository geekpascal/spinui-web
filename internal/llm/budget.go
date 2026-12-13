package llm

import (
	"encoding/json"
	"log/slog"
	"strings"
)

const (
	// charsPerToken is the rough size of a token in the text SpinUI sends
	// (code, JSON, prose). Claude's usage reports on real sessions come to
	// about 3.1.
	charsPerToken = 3

	// minHistoryChars is the least conversation kept besides the system
	// prompt, when the window is so small or the prompt and tools so large
	// that less would fit. With only the newest round to go by, a model
	// repeats the steps it has just done. The estimate errs on the safe side,
	// so this often fits after all, and shrinkHistory is there if it doesn't.
	minHistoryChars = 24_000

	// maxOverflowRetries is how many times a request the provider calls too
	// long is trimmed harder and sent again.
	maxOverflowRetries = 3
)

// contextCharBudget is how many characters of messages SpinUI sends a model,
// the system prompt's systemChars included. The tool definitions and the
// reply share the model's window with the messages, so both are taken off
// first, and a tenth is left over because characters only estimate tokens. A
// model with a trim limit (modelSpec's TrimTokens) is trimmed there when that
// comes first.
func contextCharBudget(provider, model string, systemChars int, tools []ToolDefinition, maxTokens int) int {
	window, trim := contextLimitsFor(provider, model)
	budget := (window-max(maxTokens, 0))*charsPerToken*9/10 - toolChars(tools)
	if trim > 0 {
		budget = min(budget, trim*charsPerToken)
	}
	return min(max(budget, systemChars+minHistoryChars), maxContextChars)
}

// toolChars is the size of the tool definitions as they are sent.
func toolChars(tools []ToolDefinition) int {
	if len(tools) == 0 {
		return 0
	}
	raw, err := json.Marshal(tools)
	if err != nil {
		return 0
	}
	return len(raw)
}

// historyBudget is contextCharBudget for this client's model, or less once
// the provider has called a request too long (see shrinkHistory).
func (c *Client) historyBudget(messages []Message, tools []ToolDefinition, maxTokens int) int {
	systemChars := 0
	for _, m := range messages {
		if m.Role == "system" {
			systemChars += estimateMessageChars([]Message{m})
		}
	}
	budget := contextCharBudget(c.cfg.Provider, c.cfg.Model, systemChars, tools, maxTokens)
	if learned := int(c.learnedBudget.Load()); learned > 0 {
		return min(budget, learned)
	}
	return budget
}

// shrinkHistory lowers the client's budget after the provider refused a
// request as too long, so the next one is trimmed to about 60% of it. The
// lower budget stays for the rest of the client's life: later steps of the
// run fit at once instead of being refused first. It returns false when there
// is nothing left to trim.
func (c *Client) shrinkHistory(messages []Message, tools []ToolDefinition) bool {
	budget := c.historyBudget(messages, tools, c.maxOutputTokens())
	sent := estimateMessageChars(TrimMessagesForBudget(messages, budget))
	next := min(budget, sent) * 6 / 10
	if estimateMessageChars(TrimMessagesForBudget(messages, next)) >= sent {
		return false
	}
	c.learnedBudget.Store(int64(next))
	slog.Warn("request too long for the model, trimming the conversation further",
		"provider", c.cfg.Provider, "model", c.cfg.Model, "chars", sent, "budget", next)
	return true
}

// trimToFit sends a request, and when the provider calls it too long, trims
// the conversation harder and sends it again at once.
func (c *Client) trimToFit(messages []Message, tools []ToolDefinition, send func() (Message, error)) (Message, error) {
	msg, err := send()
	for i := 0; i < maxOverflowRetries && isContextOverflow(err) && c.shrinkHistory(messages, tools); i++ {
		msg, err = send()
	}
	return msg, err
}

// isContextOverflow reports whether a provider refused a request because it
// does not fit the model's context window. Each provider words it its own way.
func isContextOverflow(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{
		"prompt is too long",                   // Anthropic
		"context_length_exceeded",              // OpenAI, Groq
		"maximum context length",               // OpenAI, DeepSeek, OpenRouter
		"reduce the length of the messages",    // Groq
		"exceeds the maximum number of tokens", // Gemini
		"exceeded model token limit",           // Moonshot
		"exceed_context_size",                  // llama.cpp
		"exceeds the available context size",   // llama.cpp
		"exceeds the context window",           // OpenAI Responses
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}
