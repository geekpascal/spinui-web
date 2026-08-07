package assess

import (
	"strings"
	"testing"
	"time"
)

func TestEnrichTimelinePlaybackBuildsTurns(t *testing.T) {
	start := mustParseTime("2026-07-13T10:00:00Z")
	submitted := mustParseTime("2026-07-13T10:12:00Z")
	run := &Run{StartedAt: start, SubmittedAt: &submitted}
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Timestamp: start.Add(30 * time.Second), TurnNumber: 1, Payload: map[string]any{"text": "Explore cart.js then fix the NaN total in calculateTotal."}},
		{EventType: "tool_called", Timestamp: start.Add(45 * time.Second), TurnNumber: 1, Payload: map[string]any{"name": "read_file", "args": `{"path":"cart.js"}`}},
		{EventType: "tool_called", Timestamp: start.Add(50 * time.Second), TurnNumber: 1, Payload: map[string]any{"name": "edit_file", "args": `{"path":"cart.js"}`}},
		{EventType: "preview_opened", Timestamp: start.Add(2 * time.Minute), Payload: map[string]any{}},
		{EventType: "prompt_sent", Timestamp: start.Add(4 * time.Minute), TurnNumber: 2, Payload: map[string]any{"text": "Explore cart.js then fix the NaN total in calculateTotal again."}},
		{EventType: "tool_called", Timestamp: start.Add(4*time.Minute + 20*time.Second), TurnNumber: 2, Payload: map[string]any{"name": "edit_file", "args": `{"path":"cart.js"}`}},
	}

	tl, dur := buildTimeline(events, run)
	tl, turns, mix := enrichTimelinePlayback(tl, dur, "Fix cart totals", "frontend")
	if len(turns) != 2 {
		t.Fatalf("turns = %d, want 2", len(turns))
	}
	if turns[0].Judgment != "good" {
		t.Fatalf("turn 1 judgment = %q, want good (explore→edit→verify)", turns[0].Judgment)
	}
	if !strings.Contains(turns[0].ScoreImpact, "verify") && !strings.Contains(turns[0].ScoreImpact, "Verification") && !strings.Contains(turns[0].ScoreImpact, "Process") {
		t.Fatalf("turn 1 score impact weak: %q", turns[0].ScoreImpact)
	}
	if !turns[1].Flagged || turns[1].Judgment != "warn" {
		t.Fatalf("turn 2 should be flagged warn, got flagged=%v judgment=%q impact=%q", turns[1].Flagged, turns[1].Judgment, turns[1].ScoreImpact)
	}
	if tl[turns[0].EventIndex].Judgment == "" {
		t.Fatal("prompt event should carry judgment")
	}
	if mix == nil || mix.DirectingPct+mix.WorkingPct+mix.VerifyingPct+mix.AwayPct != 100 {
		t.Fatalf("mix should sum to 100: %+v", mix)
	}
}

func TestLinkKeyMomentsJumpsToFlaggedTurn(t *testing.T) {
	turns := []TimelineTurn{
		{Number: 1, OffsetSec: 30, Judgment: "good", ScoreImpact: "Process: explore → edit → verify"},
		{Number: 2, OffsetSec: 240, Judgment: "warn", Flagged: true, ScoreImpact: "Verification: no preview", Result: "Edited without opening the live preview"},
	}
	timeline := []TimelineEvent{
		{Kind: "prompt", OffsetSec: 30, Turn: 1},
		{Kind: "edit", OffsetSec: 50, Turn: 1},
		{Kind: "preview", OffsetSec: 120, Turn: 1},
		{Kind: "prompt", OffsetSec: 240, Turn: 2},
		{Kind: "edit", OffsetSec: 260, Turn: 2},
		{Kind: "submit", OffsetSec: 700},
	}
	moments := []KeyMoment{
		{Kind: "warn", Description: "No preview opens detected — output was accepted without visual verification"},
		{Kind: "good", Description: "Explored the existing code before making changes"},
	}
	linked := linkKeyMoments(moments, timeline, turns)
	if !linked[0].Linked || linked[0].OffsetSec != 240 {
		t.Fatalf("warn moment should link to turn 2 @240, got linked=%v offset=%d", linked[0].Linked, linked[0].OffsetSec)
	}
	if !linked[1].Linked {
		t.Fatal("explore moment should be linked")
	}
}
