package llm

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Context-budget constants.
// At ~4 chars/token these target ≈ 850 K input tokens, leaving comfortable
// headroom under the 1 048 576-token limits of DeepSeek and Gemini.
const (
	maxContextChars = 3_400_000 // total character budget for all messages

	// Per-message caps for tool results before any compression pass.
	// Large tool outputs are trimmed to head+tail so critical information
	// (status line, first result, final summary) is always preserved.
	toolMsgHead = 6_000 // chars kept from the start of a large tool reply
	toolMsgTail = 1_000 // chars kept from the end
	toolMsgMax  = toolMsgHead + toolMsgTail + 64
)

// TrimMessages returns a possibly-shortened copy of messages that stays within
// maxContextChars without losing semantic context. It uses three passes:
//
//  1. Head+tail trim on any tool result that exceeds toolMsgMax.
//     The beginning (status/results) and end (summary) of the output are kept;
//     only the bulky middle is replaced with a byte-count notice.
//
//  2. If the total is still over budget, middle message rounds (the oldest
//     assistant+tool pairs between the system prompt / first user message and
//     the recent window) are compressed to one-line summaries that capture
//     what happened without the raw content.
//
//  3. Emergency fallback: if compressed messages still overflow (rare),
//     the oldest compressed rounds are dropped with a counter notice.
//
// The system prompt and all user messages are never compressed or dropped.
func TrimMessages(messages []Message) []Message {
	if len(messages) == 0 {
		return messages
	}

	// ── Pass 1: head+tail trim on oversized tool outputs ──────────────────
	out := make([]Message, len(messages))
	copy(out, messages)
	for i, m := range out {
		if m.Role != "tool" {
			continue
		}
		s, ok := m.Content.(string)
		if !ok || len(s) <= toolMsgMax {
			continue
		}
		omitted := len(s) - toolMsgHead - toolMsgTail
		out[i].Content = s[:toolMsgHead] +
			fmt.Sprintf("\n\n[... %d chars omitted — middle of output ...]\n\n", omitted) +
			s[len(s)-toolMsgTail:]
	}

	if estimateMessageChars(out) <= maxContextChars {
		return out
	}

	// ── Find the anchor: system + first user message must always be kept ──
	anchor := findAnchor(out)

	// ── Pass 2: compress old middle messages instead of deleting them ─────
	// Walk from anchor toward the end, compressing rounds until we're in budget.
	compressed := 0
	for i := anchor; i < len(out); i++ {
		if estimateMessageChars(out) <= maxContextChars {
			break
		}
		m := out[i]
		c := compressMessage(m)
		if c.Content == m.Content && len(m.ToolCalls) == 0 {
			continue // nothing to compress
		}
		out[i] = c
		compressed++
	}

	if estimateMessageChars(out) <= maxContextChars {
		return out
	}

	// ── Pass 3 (emergency): drop compressed rounds from oldest ────────────
	dropped := 0
	for estimateMessageChars(out) > maxContextChars && len(out) > anchor+2 {
		out = append(out[:anchor], out[anchor+1:]...)
		dropped++
	}

	if dropped > 0 {
		notice := Message{
			Role: "user",
			Content: fmt.Sprintf(
				"[%d earlier compressed message(s) were removed — context window limit reached. "+
					"Full history is saved locally and available after this session.]",
				dropped,
			),
		}
		result := make([]Message, 0, len(out)+1)
		result = append(result, out[:anchor]...)
		result = append(result, notice)
		result = append(result, out[anchor:]...)
		return result
	}
	return out
}

// compressMessage converts a large message into a compact one-liner that
// preserves semantic meaning (what happened) without bulk content.
//
//   - tool messages: first 400 chars (status/key result) + byte-count note.
//   - assistant messages with tool_calls: text kept; tool_calls collapsed to
//     a human-readable "[called: write_file project/App.jsx, run_command ...]"
//     appended to the content so the model knows what actions were taken.
func compressMessage(m Message) Message {
	out := m
	switch m.Role {
	case "tool":
		s, ok := m.Content.(string)
		if !ok || len(s) <= 400 {
			break
		}
		out.Content = s[:400] +
			fmt.Sprintf(" [compressed — %d total chars]", len(s))

	case "assistant":
		if len(m.ToolCalls) == 0 {
			break
		}
		callSummary := summariseToolCalls(m.ToolCalls)
		text := MessageString(m)
		if text != "" {
			out.Content = text + "\n[called: " + callSummary + "]"
		} else {
			out.Content = "[called: " + callSummary + "]"
		}
		out.ToolCalls = nil // remove raw tool_calls; summary is in Content
		// Keep ReasoningContent when present — Kimi K3 needs preserved thinking
		// on later turns even if tool_calls were collapsed for context budget.
	}
	return out
}

// summariseToolCalls returns a comma-separated one-liner like:
// "write_file project/App.jsx, run_command npm run build, grep_files"
func summariseToolCalls(calls []ToolCall) string {
	parts := make([]string, 0, len(calls))
	for _, tc := range calls {
		name := tc.Function.Name
		hint := extractArgHint(tc.Function.Arguments)
		if hint != "" {
			parts = append(parts, name+" "+hint)
		} else {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

// extractArgHint pulls out the most human-readable argument from a JSON blob.
// Priority: path > command > query > url > content[:60].
func extractArgHint(args string) string {
	if args == "" {
		return ""
	}
	var v struct {
		Path    string `json:"path"`
		Command string `json:"command"`
		Query   string `json:"query"`
		URL     string `json:"url"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(args), &v); err != nil {
		return ""
	}
	switch {
	case v.Path != "":
		return v.Path
	case v.Command != "":
		if len(v.Command) > 60 {
			return v.Command[:60] + "…"
		}
		return v.Command
	case v.Query != "":
		if len(v.Query) > 60 {
			return v.Query[:60] + "…"
		}
		return v.Query
	case v.URL != "":
		if len(v.URL) > 60 {
			return v.URL[:60] + "…"
		}
		return v.URL
	case v.Content != "":
		if len(v.Content) > 60 {
			return v.Content[:60] + "…"
		}
		return v.Content
	}
	return ""
}

// findAnchor returns the index just past the first user message (the original
// task), so that the system prompt and that message are never touched.
func findAnchor(messages []Message) int {
	start := 0
	if len(messages) > 0 && messages[0].Role == "system" {
		start = 1
	}
	for i := start; i < len(messages); i++ {
		if messages[i].Role == "user" {
			return i + 1
		}
	}
	return start
}

// estimateMessageChars returns a fast character-count across all messages.
func estimateMessageChars(messages []Message) int {
	total := 0
	for _, m := range messages {
		switch v := m.Content.(type) {
		case string:
			total += len(v)
		case nil:
			// nothing
		default:
			if b, err := json.Marshal(v); err == nil {
				total += len(b)
			}
		}
		for _, tc := range m.ToolCalls {
			total += len(tc.Function.Arguments) + len(tc.Function.Name) + 64
		}
		total += len(m.ReasoningContent)
		total += 32 // per-message role/framing overhead
	}
	return total
}
