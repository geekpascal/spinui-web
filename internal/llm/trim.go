package llm

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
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

	// imagePartChars is what one image counts toward the character budget.
	// Providers bill images by pixel size, not by the length of their base64
	// data: Claude bills about width×height/750 tokens and downsizes anything
	// past ~1.15 MP, so ~1,600 tokens at most; OpenAI's high detail is about
	// 1,100–1,500 tokens and Gemini's 258. 1,600 tokens × 3 chars per token
	// (charsPerToken) = 4,800 chars.
	imagePartChars = 4_800

	// foldBlock is how many old rounds pass 2 folds at a time. Folding in
	// blocks keeps the folded prefix, and with it the provider's prompt cache,
	// the same for several steps instead of changing on every request.
	foldBlock = 8

	// minTailToolChars is the least a tool result in the protected newest
	// round is cut to when that round alone does not fit the budget.
	minTailToolChars = 400
)

// TrimMessages returns a possibly-shortened copy of messages that stays within
// maxContextChars without losing semantic context.
func TrimMessages(messages []Message) []Message {
	return TrimMessagesForBudget(messages, maxContextChars)
}

// TrimMessagesForBudget shortens messages to fit within maxChars while keeping
// provider tool-call / tool-result pairing valid:
//
//  1. Head+tail trim on any oversized tool result.
//  2. Fold the oldest rounds: an assistant tool_call message and ALL of its
//     immediately following role="tool" replies become one compact assistant
//     summary, so no orphaned tool_result is ever sent. Rounds are folded in
//     blocks of foldBlock so the folded prefix stays put for several steps.
//  3. Emergency fallback: drop the oldest messages (keeping tool pairs
//     atomic) with a counter notice.
//  4. Last resort: shorten (never remove) the tool results of the protected
//     tail.
//
// Never folded or dropped: the system prompt, the first user message, the
// latest user message (the current task) and the protected tail (see
// protectedTail): the newest round with its results and anything after it.
// The request therefore still ends on the message it ended on; one that ended
// on tool results never ends on an assistant message after trimming.
func TrimMessagesForBudget(messages []Message, maxChars int) []Message {
	if len(messages) == 0 {
		return messages
	}
	if maxChars <= 0 {
		maxChars = maxContextChars
	}

	headCap, tailCap := toolMsgHead, toolMsgTail
	if maxChars < 120_000 {
		// Smaller context windows (e.g. 32K local models) need tighter per-tool
		// caps so one verbose output cannot crowd out the whole conversation.
		headCap = 2_400
		tailCap = 600
	}
	maxTool := headCap + tailCap + 64

	// ── Pass 1: head+tail trim on oversized tool outputs ──────────────────
	out := make([]Message, len(messages))
	copy(out, messages)
	for i, m := range out {
		if m.Role != "tool" {
			continue
		}
		s, ok := m.Content.(string)
		if !ok || len(s) <= maxTool {
			continue
		}
		out[i].Content = trimHeadTail(s, headCap, tailCap)
	}

	if estimateMessageChars(out) <= maxChars {
		return out
	}

	// ── Find the anchor: system + first user message must always be kept ──
	anchor := findAnchor(out)

	// ── Pass 2: atomically fold old rounds, oldest first ──────────────────
	// Walk from the anchor up to the protected tail. Once under budget, keep
	// going until a whole block of foldBlock rounds is folded: the next steps
	// then fit with the same folded prefix, instead of each step folding one
	// more round and invalidating the prompt cache from that point on.
	folded := 0
	for i := anchor; ; {
		tail, latestUser := protectedTail(out)
		if i >= tail {
			break
		}
		if folded%foldBlock == 0 && estimateMessageChars(out) <= maxChars {
			break
		}
		m := out[i]
		if i == latestUser {
			i++
			continue
		}
		// An assistant message with tool_calls MUST be compacted together with
		// every immediately following role="tool" reply; otherwise providers
		// reject the orphaned tool_result messages with HTTP 400. The tail
		// never starts on a tool message, so the run ends before the tail.
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			end := i + 1
			for end < len(out) && out[end].Role == "tool" {
				end++
			}
			round := compressToolRound(m, out[i+1:end])
			next := make([]Message, 0, len(out)-(end-i)+1)
			next = append(next, out[:i]...)
			next = append(next, round)
			next = append(next, out[end:]...)
			out = next
			folded++
			i++
			continue
		}
		// Compress large standalone (orphaned) tool messages in place.
		out[i] = compressMessage(m)
		i++
	}

	if estimateMessageChars(out) <= maxChars {
		return out
	}

	// ── Pass 3 (emergency): drop the oldest messages, rounds atomically ───
	// Everything before the tail has been folded by now. Skip the latest user
	// message and stop at the protected tail.
	dropped := 0
	for estimateMessageChars(out) > maxChars {
		tail, latestUser := protectedTail(out)
		j := anchor
		if j == latestUser {
			j++
		}
		if j >= tail {
			break
		}
		// Sweep any tool results that follow, so none is left orphaned.
		end := j + 1
		for end < len(out) && out[end].Role == "tool" {
			end++
		}
		if end > tail {
			break
		}
		dropped += end - j
		out = append(out[:j], out[end:]...)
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
		out = result
	}

	// ── Pass 4 (last resort): shorten tool results in the protected tail ──
	if excess := estimateMessageChars(out) - maxChars; excess > 0 {
		tail, _ := protectedTail(out)
		shrinkToolResults(out[tail:], excess)
	}
	return out
}

// protectedTail returns where the protected end of the conversation starts,
// and the index of the latest user message (-1 if there is none). The tail is
// the newest round: the last assistant message with tool calls, its results
// and anything after them (such as a nudge from the agent). Once an assistant
// reply has answered that round and a user message came after it, the tail is
// that latest user message and anything after it. The tail never starts on a
// tool message.
func protectedTail(msgs []Message) (start, latestUser int) {
	latestUser, lastRound, lastReply := -1, -1, -1
	for i, m := range msgs {
		switch {
		case m.Role == "user":
			latestUser = i
		case m.Role == "assistant" && len(m.ToolCalls) > 0:
			lastRound = i
		case m.Role == "assistant":
			lastReply = i
		}
	}
	switch {
	case lastRound >= 0 && (lastRound > latestUser || lastReply < lastRound):
		return lastRound, latestUser
	case latestUser >= 0:
		return latestUser, latestUser
	}
	start = len(msgs) - 1
	for start > 0 && msgs[start].Role == "tool" {
		start--
	}
	return start, latestUser
}

// shrinkToolResults cuts the longest tool results in msgs down to one shared
// length so that together they shrink by about excess chars, keeping at least
// minTailToolChars of each. Results are shortened, never removed, so every
// tool call keeps its answer.
func shrinkToolResults(msgs []Message, excess int) {
	var idx []int
	total, longest := 0, 0
	for i, m := range msgs {
		s, ok := m.Content.(string)
		if m.Role != "tool" || !ok || len(s) <= minTailToolChars {
			continue
		}
		idx = append(idx, i)
		total += len(s)
		longest = max(longest, len(s))
	}
	if len(idx) == 0 {
		return
	}
	// Each cut adds an omission note of about 52 chars; allow 64.
	target := total - excess - 64*len(idx)
	kept := func(limit int) int {
		sum := 0
		for _, i := range idx {
			sum += min(len(msgs[i].Content.(string)), limit)
		}
		return sum
	}
	// Binary search for the largest limit that sheds enough.
	lo, hi := minTailToolChars, longest
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if kept(mid) <= target {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	for _, i := range idx {
		if s := msgs[i].Content.(string); len(s) > lo {
			head := lo * 4 / 5
			msgs[i].Content = trimHeadTail(s, head, lo-head)
		}
	}
}

// trimHeadTail keeps the first head and last tail bytes of s (moved to rune
// boundaries) and replaces the middle with an omission note.
func trimHeadTail(s string, head, tail int) string {
	head, tail = max(head, 0), max(tail, 0)
	if head+tail >= len(s) {
		return s
	}
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	start := len(s) - tail
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[:head] +
		fmt.Sprintf("\n\n[... %d chars omitted — middle of output ...]\n\n", start-head) +
		s[start:]
}

// compressToolRound collapses an assistant tool-call turn and all of its
// immediately following tool result messages into a single assistant text
// summary, keeping provider message schemas valid (no orphaned tool_result).
func compressToolRound(assistant Message, toolResults []Message) Message {
	out := assistant
	out.ToolCalls = nil
	out.claudeBlocks = nil
	out.openaiItems = nil

	var b strings.Builder
	if text := strings.TrimSpace(MessageString(assistant)); text != "" {
		if len(text) > 600 {
			text = text[:600] + "…"
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	b.WriteString("[called: ")
	b.WriteString(summariseToolCalls(assistant.ToolCalls))
	b.WriteString("]")
	if len(toolResults) > 0 {
		b.WriteString("\n[results:")
		for _, tr := range toolResults {
			snippet := strings.TrimSpace(MessageString(tr))
			snippet = strings.ReplaceAll(snippet, "\n", " ")
			if len(snippet) > 160 {
				snippet = snippet[:160] + "…"
			}
			label := tr.Name
			if label == "" {
				label = "tool"
			}
			b.WriteString(" ")
			b.WriteString(label)
			b.WriteString("=")
			b.WriteString(snippet)
			b.WriteString(";")
		}
		b.WriteString("]")
	}
	out.Content = b.String()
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
		out.openaiItems = nil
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
// Images count imagePartChars each, not the length of their data.
func estimateMessageChars(messages []Message) int {
	total := 0
	for _, m := range messages {
		total += contentChars(m.Content)
		for _, tc := range m.ToolCalls {
			total += len(tc.Function.Arguments) + len(tc.Function.Name) + 64
		}
		total += len(m.ReasoningContent)
		total += openAIReasoningChars(m)
		total += 32 // per-message role/framing overhead
	}
	return total
}

// contentChars estimates one message's content: text by its length, each
// image at the fixed imagePartChars.
func contentChars(content any) int {
	switch v := content.(type) {
	case nil:
		return 0
	case string:
		return len(v)
	case []ContentPart:
		n := 0
		for _, p := range v {
			if p.Type == "image_url" || p.ImageURL != nil {
				n += imagePartChars
			} else {
				n += len(p.Text) + 16
			}
		}
		return n
	case []any:
		// Content decoded from JSON (a restored session) has generic parts.
		n := 0
		for _, part := range v {
			if p, ok := part.(map[string]any); ok && (p["type"] == "image_url" || p["image_url"] != nil) {
				n += imagePartChars
				continue
			}
			n += contentChars(part)
		}
		return n
	default:
		if b, err := json.Marshal(v); err == nil {
			return len(b)
		}
		return 0
	}
}
