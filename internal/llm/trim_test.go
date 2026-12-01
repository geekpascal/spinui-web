package llm

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestContextCharBudgetScalesByModel(t *testing.T) {
	localBudget := contextCharBudget(LocalProviderID, "qwen3:8b")
	claudeBudget := contextCharBudget("anthropic", "claude-sonnet-5-5")
	geminiBudget := contextCharBudget("gemini", "gemini-4-hydrogen")

	if !(localBudget < claudeBudget && claudeBudget < geminiBudget) {
		t.Fatalf("expected local (%d) < claude (%d) < gemini (%d)", localBudget, claudeBudget, geminiBudget)
	}
	if localBudget != 96_000 {
		t.Fatalf("local budget = %d, want 96000", localBudget)
	}
	if claudeBudget != 600_000 {
		t.Fatalf("claude budget = %d, want 600000", claudeBudget)
	}
}

func TestTrimMessagesNeverLeavesOrphanedToolResults(t *testing.T) {
	bigOutput := strings.Repeat("x", 3000)
	msgs := []Message{
		{Role: "system", Content: "You are a coding agent."},
		{Role: "user", Content: "Fix the bug."},
		// Round 1 (should be compacted atomically — assistant + both tool results folded into 1 assistant msg)
		{Role: "assistant", Content: "Inspecting files", ToolCalls: []ToolCall{
			{ID: "call_1", Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"a.go"}`}},
			{ID: "call_2", Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"b.go"}`}},
		}},
		{Role: "tool", ToolCallID: "call_1", Name: "read_file", Content: bigOutput},
		{Role: "tool", ToolCallID: "call_2", Name: "read_file", Content: bigOutput},
		// Round 2 (should remain intact once budget is satisfied)
		{Role: "assistant", Content: "Editing", ToolCalls: []ToolCall{
			{ID: "call_3", Type: "function", Function: FunctionCall{Name: "edit_file", Arguments: `{"path":"a.go"}`}},
		}},
		{Role: "tool", ToolCallID: "call_3", Name: "edit_file", Content: "Edited a.go"},
	}

	// Tight budget forces Pass 2 compaction of Round 1 while keeping Round 2.
	trimmed := TrimMessagesForBudget(msgs, 2500)

	// Verify invariant: every role="tool" message MUST immediately follow an
	// assistant message with matching ToolCalls (or another tool message from
	// that same assistant turn).
	activeToolIDs := map[string]bool{}
	for i, m := range trimmed {
		switch m.Role {
		case "assistant":
			activeToolIDs = map[string]bool{}
			for _, tc := range m.ToolCalls {
				activeToolIDs[tc.ID] = true
			}
		case "tool":
			if !activeToolIDs[m.ToolCallID] {
				t.Fatalf("orphaned tool message at index %d (ToolCallID=%q): %#v", i, m.ToolCallID, trimmed)
			}
		default:
			activeToolIDs = map[string]bool{}
		}
	}

	// System and first user message must always survive.
	if trimmed[0].Role != "system" || trimmed[1].Role != "user" {
		t.Fatalf("anchor corrupted: %#v", trimmed[:2])
	}
	// Round 1 summary should mention read_file.
	if !strings.Contains(MessageString(trimmed[2]), "read_file") {
		t.Fatalf("expected compacted round 1 summary, got %q", MessageString(trimmed[2]))
	}
}

func TestTrimMessagesEmergencyDropKeepsToolPairsAtomic(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "task"},
	}
	for i := 0; i < 10; i++ {
		id := "call_" + string(rune('a'+i))
		msgs = append(msgs,
			Message{Role: "assistant", Content: strings.Repeat("thinking ", 40), ToolCalls: []ToolCall{
				{ID: id, Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"f.go"}`}},
			}},
			Message{Role: "tool", ToolCallID: id, Name: "read_file", Content: strings.Repeat("code ", 40)},
		)
	}

	trimmed := TrimMessagesForBudget(msgs, 900)
	for i, m := range trimmed {
		if m.Role == "tool" {
			// Must have a preceding assistant message with matching ToolCallID.
			found := false
			for j := i - 1; j >= 0; j-- {
				if trimmed[j].Role == "tool" {
					continue
				}
				if trimmed[j].Role == "assistant" {
					for _, tc := range trimmed[j].ToolCalls {
						if tc.ID == m.ToolCallID {
							found = true
						}
					}
				}
				break
			}
			if !found {
				t.Fatalf("orphaned tool message after emergency drop at index %d: %#v", i, trimmed)
			}
		}
	}
}

// checkToolPairing fails the test unless every assistant tool call is answered
// by the tool messages right after it and every tool message answers one.
func checkToolPairing(t *testing.T, msgs []Message) {
	t.Helper()
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role == "tool" {
			t.Fatalf("tool message %d (%q) does not follow an assistant tool call", i, m.ToolCallID)
		}
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		want := map[string]bool{}
		for _, tc := range m.ToolCalls {
			want[tc.ID] = true
		}
		for i+1 < len(msgs) && msgs[i+1].Role == "tool" {
			i++
			if !want[msgs[i].ToolCallID] {
				t.Fatalf("tool message %d answers unknown call %q", i, msgs[i].ToolCallID)
			}
			delete(want, msgs[i].ToolCallID)
		}
		if len(want) > 0 {
			t.Fatalf("assistant tool calls without results: %v", want)
		}
	}
}

func toolRound(id string, outputChars int) []Message {
	return []Message{
		{Role: "assistant", Content: "step " + id, ToolCalls: []ToolCall{
			{ID: id, Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"` + id + `.go"}`}},
		}},
		{Role: "tool", ToolCallID: id, Name: "read_file", Content: strings.Repeat("x", outputChars)},
	}
}

// parallelRound is one assistant turn that calls read_file n times at once.
func parallelRound(prefix string, n, outputChars int) []Message {
	assistant := Message{Role: "assistant", Content: "reading"}
	var results []Message
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s%d", prefix, i)
		assistant.ToolCalls = append(assistant.ToolCalls, ToolCall{
			ID: id, Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"x.go"}`},
		})
		results = append(results, Message{Role: "tool", ToolCallID: id, Name: "read_file", Content: strings.Repeat("y", outputChars)})
	}
	return append([]Message{assistant}, results...)
}

func TestEstimateCountsImagesAtFixedSize(t *testing.T) {
	img := "data:image/png;base64," + strings.Repeat("A", 700_000) // a ~525 KB PNG
	msg := BuildVisionMessage("Match this screenshot", []StoredImage{{DataURL: img, MimeType: "image/png"}})
	got := estimateMessageChars([]Message{msg})
	if got > 10_000 {
		t.Fatalf("image message counted as %d chars; images should count at a fixed size, not by base64 length", got)
	}
	if got < 4_000 {
		t.Fatalf("image message counted as %d chars; an image costs over a thousand tokens", got)
	}

	// The same message after a JSON round trip, as restored from disk.
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var restored Message
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if got := estimateMessageChars([]Message{restored}); got > 10_000 {
		t.Fatalf("restored image message counted as %d chars", got)
	}
}

func TestTrimKeepsHistoryWhenTaskHasLargeImage(t *testing.T) {
	img := "data:image/png;base64," + strings.Repeat("A", 700_000)
	msgs := []Message{
		{Role: "system", Content: "You are a coding agent."},
		BuildVisionMessage("Make the page look like this screenshot", []StoredImage{{DataURL: img, MimeType: "image/png"}}),
	}
	for i := 0; i < 12; i++ {
		msgs = append(msgs, toolRound(fmt.Sprintf("c%d", i), 2_000)...)
	}
	for _, budget := range []int{contextCharBudget("anthropic", "claude-sonnet-5-5"), contextCharBudget(LocalProviderID, "qwen3:8b")} {
		trimmed := TrimMessagesForBudget(msgs, budget)
		if len(trimmed) != len(msgs) {
			t.Fatalf("budget %d: trimmed %d messages to %d; a screenshot must not push out the tool history", budget, len(msgs), len(trimmed))
		}
		if last := trimmed[len(trimmed)-1]; last.Role != "tool" || MessageString(last) != strings.Repeat("x", 2_000) {
			t.Fatalf("budget %d: latest tool result changed: %s %.60q", budget, last.Role, MessageString(last))
		}
	}
}

func TestTrimNeverFoldsNewestRound(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: strings.Repeat("s", 30_000)}, // system prompt + project rules
		{Role: "user", Content: "Fix it"},
	}
	msgs = append(msgs, toolRound("a", 2_000)...)
	msgs = append(msgs, parallelRound("p", 25, 3_000)...)

	budget := contextCharBudget(LocalProviderID, "qwen3:8b")
	trimmed := TrimMessagesForBudget(msgs, budget)
	checkToolPairing(t, trimmed)
	last := trimmed[len(trimmed)-1]
	if last.Role != "tool" {
		t.Fatalf("request ended on %s, want the newest tool result: %.120q", last.Role, MessageString(last))
	}
	newest := trimmed[len(trimmed)-26]
	if newest.Role != "assistant" || len(newest.ToolCalls) != 25 {
		t.Fatalf("newest round was folded: %s with %d tool calls", newest.Role, len(newest.ToolCalls))
	}
	if trimmed[1].Role != "user" || MessageString(trimmed[1]) != "Fix it" {
		t.Fatalf("task message lost: %#v", trimmed[1])
	}
	if got := estimateMessageChars(trimmed); got > budget {
		t.Fatalf("trimmed request is %d chars, over the %d budget", got, budget)
	}

	// On Claude a folded newest round would leave the request ending on an
	// assistant message, which thinking models reject.
	claude := []Message{{Role: "system", Content: strings.Repeat("s", 30_000)}, {Role: "user", Content: "Fix it"}}
	claude = append(claude, parallelRound("q", 90, 7_000)...)
	c := NewClientFromConfig(Config{Provider: "anthropic", Model: "claude-sonnet-5-5", APIKey: "k", BaseURL: "http://127.0.0.1:1"})
	body, _, err := c.buildAnthropicRequestWith(claude, nil, true, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatal(err)
	}
	lastMsg := req.Messages[len(req.Messages)-1]
	if lastMsg.Role != "user" || len(lastMsg.Content) != 90 || lastMsg.Content[0].Type != "tool_result" {
		t.Fatalf("Anthropic request should end with the 90 tool results, got role %s with %d blocks", lastMsg.Role, len(lastMsg.Content))
	}
}

func TestTrimEmergencyDropKeepsCurrentTask(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: strings.Repeat("s", 20_000)},
		{Role: "user", Content: "old task"},
		{Role: "user", Content: "current task"},
		{Role: "assistant", Content: strings.Repeat("plan ", 16_000)}, // 80K chars, nothing to fold
	}
	msgs = append(msgs, toolRound("r1", 3_000)...)
	msgs = append(msgs, toolRound("r2", 3_000)...)

	budget := contextCharBudget(LocalProviderID, "qwen3:8b")
	trimmed := TrimMessagesForBudget(msgs, budget)
	checkToolPairing(t, trimmed)
	found := false
	for _, m := range trimmed {
		if m.Role == "user" && MessageString(m) == "current task" {
			found = true
		}
	}
	if !found {
		t.Fatalf("emergency drop removed the current task: %#v", trimmed)
	}
	last := trimmed[len(trimmed)-1]
	if last.Role != "tool" || last.ToolCallID != "r2" {
		t.Fatalf("request should end with the newest tool result, got %s %q", last.Role, last.ToolCallID)
	}
	if got := estimateMessageChars(trimmed); got > budget {
		t.Fatalf("trimmed request is %d chars, over the %d budget", got, budget)
	}
}

// Once a conversation outgrows its budget, the folded prefix should stay the
// same across most steps so the provider's prompt cache keeps hitting.
func TestTrimKeepsFoldedPrefixStableAcrossSteps(t *testing.T) {
	msgs := []Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "task"}}
	const budget = 200_000
	var prev []Message
	overBudgetSteps, prefixChanges := 0, 0
	for step := 0; step < 120; step++ {
		msgs = append(msgs, toolRound(fmt.Sprintf("r%d", step), 5_000)...)
		cur := TrimMessagesForBudget(msgs, budget)
		checkToolPairing(t, cur)
		if estimateMessageChars(msgs) > budget && prev != nil {
			overBudgetSteps++
			// The previous request, minus its newest round, should be an
			// unchanged prefix of this one.
			for i := 0; i < len(prev)-2; i++ {
				if i >= len(cur) || cur[i].Role != prev[i].Role || MessageString(cur[i]) != MessageString(prev[i]) || len(cur[i].ToolCalls) != len(prev[i].ToolCalls) {
					prefixChanges++
					break
				}
			}
		}
		prev = cur
	}
	if overBudgetSteps < 40 {
		t.Fatalf("test setup: only %d steps were over budget", overBudgetSteps)
	}
	if prefixChanges*4 > overBudgetSteps {
		t.Fatalf("folded prefix changed on %d of %d over-budget steps; it should change only every few steps", prefixChanges, overBudgetSteps)
	}
}
