package assess

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInit(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	list := ListChallenges()
	if len(list) < 20 {
		t.Fatalf("expected full AI-fluency challenge set (>=20), got %d", len(list))
	}
	ch, err := GetChallenge("ch-fe-landing-glowup")
	if err != nil {
		t.Fatal(err)
	}
	if ch.TimeLimitMinutes != 30 {
		t.Fatalf("unexpected time limit: %d", ch.TimeLimitMinutes)
	}
	if ch.Role != "frontend" || ch.Difficulty != "entry" {
		t.Fatalf("unexpected role/difficulty: %s/%s", ch.Role, ch.Difficulty)
	}
}

// Starters and challenge definitions must stay 1:1. An orphan starter is dead
// weight embedded into every binary; a challenge with no starter fails at
// launch, in front of a candidate on the clock.
func TestStartersAndChallengesMatch(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	dirs, err := starterFS.ReadDir("starters")
	if err != nil {
		t.Fatal(err)
	}
	starters := map[string]bool{}
	for _, d := range dirs {
		if d.IsDir() {
			starters[d.Name()] = true
		}
	}
	for _, ch := range ListChallenges() {
		if !starters[ch.ID] {
			t.Errorf("challenge %s has no starter directory", ch.ID)
		}
		delete(starters, ch.ID)
	}
	for name := range starters {
		t.Errorf("orphan starter %q has no challenge JSON", name)
	}
}

func TestEveryTrackLevelHasChallenge(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	tracks := []string{
		"frontend", "fullstack", "ai-engineer", "rapid-prototyper",
		"data-analyst", "qa-debugging", "tech-writer",
	}
	levels := []string{"entry", "mid", "senior", "expert"}
	seen := map[string]string{}
	for _, ch := range ListChallenges() {
		key := ch.Role + "/" + ch.Difficulty
		if prev, ok := seen[key]; ok {
			t.Fatalf("duplicate challenge for %s: %s and %s", key, prev, ch.ID)
		}
		seen[key] = ch.ID
	}
	for _, track := range tracks {
		for _, level := range levels {
			key := track + "/" + level
			if _, ok := seen[key]; !ok {
				t.Fatalf("missing challenge for %s", key)
			}
		}
	}
}

func TestSeedStarter(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SeedStarter(dir, "ch-proto-linkhub"); err != nil {
		t.Fatal(err)
	}
	if _, err := GetChallenge("ch-proto-linkhub"); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateCompletionStarterFails(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	ch, err := GetChallenge("ch-fe-analytics-view")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SeedStarter(dir, ch.ProjectName); err != nil {
		t.Fatal(err)
	}
	result := evaluateCompletion(ch, filepath.Join(dir, ch.ProjectName), nil)
	if result.Passed {
		t.Fatal("starter project should not pass completion checks")
	}
}

func TestEvidenceGateUnverified(t *testing.T) {
	raw := CompletionResult{
		Passed: true,
		Checks: []Check{{ID: "x", Passed: true}},
	}
	s := signals{promptCount: 0, previewCount: 0, durationMinutes: 1}
	ch := Challenge{Role: "frontend", Difficulty: "mid", TimeLimitMinutes: 30}
	out := applyEvidenceGate(raw, s, ch)
	if out.Status != CompletionUnverified {
		t.Fatalf("expected unverified, got %s", out.Status)
	}
	if !out.Evidence.FloorTriggered {
		t.Fatal("expected floorTriggered")
	}
}

func TestEvidenceGatePassedWithFlag(t *testing.T) {
	raw := CompletionResult{
		Passed: true,
		Checks: []Check{{ID: "x", Passed: true}},
	}
	s := signals{promptCount: 3, previewCount: 0, toolCallCount: 0, durationMinutes: 20}
	ch := Challenge{Role: "frontend", Difficulty: "mid", TimeLimitMinutes: 30}
	out := applyEvidenceGate(raw, s, ch)
	if out.Status != CompletionPassedWithFlag {
		t.Fatalf("expected passed_with_flag, got %s", out.Status)
	}
}

func TestEvidenceGateBriefOnlyUnverified(t *testing.T) {
	raw := CompletionResult{
		Passed: true,
		Checks: []Check{{ID: "x", Passed: true}},
	}
	s := signals{promptCount: 2, briefEchoPrompts: 2, previewCount: 0, durationMinutes: 20}
	ch := Challenge{Role: "fullstack", Difficulty: "mid", TimeLimitMinutes: 45}
	out := applyEvidenceGate(raw, s, ch)
	if out.Status != CompletionUnverified {
		t.Fatalf("expected unverified for brief-only, got %s", out.Status)
	}
}

func TestCoalesceKeepsPrompts(t *testing.T) {
	events := make([]TimelineEvent, 0, 200)
	events = append(events, TimelineEvent{Kind: "session", OffsetSec: 0, Body: "start"})
	for i := 0; i < 150; i++ {
		events = append(events, TimelineEvent{
			Kind:      "edit",
			OffsetSec: i + 1,
			Body:      "Edited file",
		})
	}
	// Prompts buried in the middle must survive coalescing.
	events = append(events, TimelineEvent{Kind: "prompt", OffsetSec: 40, Body: "Prompt #1: fix cart"})
	events = append(events, TimelineEvent{Kind: "prompt", OffsetSec: 80, Body: "Prompt #2: add chart"})
	events = append(events, TimelineEvent{Kind: "preview", OffsetSec: 90, Body: "Preview opened"})
	events = append(events, TimelineEvent{Kind: "submit", OffsetSec: 200, Body: "submitted"})

	got := coalesceTimeline(events, 120)
	prompts := 0
	previews := 0
	for _, ev := range got {
		if ev.Kind == "prompt" {
			prompts++
		}
		if ev.Kind == "preview" {
			previews++
		}
	}
	if prompts != 2 {
		t.Fatalf("expected 2 prompts kept, got %d (len=%d)", prompts, len(got))
	}
	if previews != 1 {
		t.Fatalf("expected preview kept, got %d", previews)
	}
}

func TestDifficultyMultiplier(t *testing.T) {
	for _, level := range []string{"entry", "mid", "senior", "expert"} {
		if difficultyMultiplier(level) != 1.0 {
			t.Fatalf("%s must use the common criterion-referenced scale", level)
		}
	}
}

func TestStandardTimeLimits(t *testing.T) {
	want := map[string]int{"entry": 30, "mid": 40, "senior": 50, "expert": 60}
	for level, minutes := range want {
		if got := standardTimeLimit(level); got != minutes {
			t.Fatalf("%s limit = %d, want %d", level, got, minutes)
		}
	}
}

func TestChallengeMetadataIsHonestPilot(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	for _, summary := range ListChallenges() {
		// Standard v4 §6 requires a version bump whenever a template changes
		// materially, so versions legitimately differ between challenges. What
		// must hold is that every version is recorded — a report has to be able
		// to name the template that produced its score.
		if strings.TrimSpace(summary.TemplateVersion) == "" {
			t.Fatalf("%s has no template version", summary.ID)
		}
		if summary.CalibrationStatus != "pilot" || summary.Pool != "validation" {
			t.Fatalf("%s must remain pilot/validation until calibrated", summary.ID)
		}
	}
}
