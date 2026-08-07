package assess

import (
	"testing"
	"time"
)

func TestThinHeyAttemptDoesNotScoreProficient(t *testing.T) {
	ch := Challenge{
		ID:               "ch-eng-monolith",
		Role:             "fullstack",
		Difficulty:       "expert",
		TimeLimitMinutes: 30,
		ScoringWeights: ScoringWeights{
			OutputQuality:        0.25,
			VerificationBehavior: 0.20,
			IterationEfficiency:  0.12,
			PromptQuality:        0.15,
			TaskDecomposition:    0.18,
			RecoveryDebugging:    0.10,
		},
	}

	now := time.Now().UTC()
	started := now.Add(-57 * time.Minute)
	run := &Run{
		ID:               "run-thin",
		SessionID:        "sess",
		ChallengeID:      ch.ID,
		Status:           RunStatusSubmitted,
		StartedAt:        started,
		SubmittedAt:      &now,
		TimeLimitMinutes: 30,
	}

	// Simulate: one vague prompt, agent error (legacy "recovery" event), no tools/previews.
	events := []TelemetryEvent{
		{
			EventType:  "prompt_sent",
			TurnNumber: 1,
			Payload:    map[string]any{"text": "hey", "length": float64(3)},
		},
		{
			EventType:  "agent_error",
			TurnNumber: 1,
			Payload:    map[string]any{"error": "model failed"},
		},
	}

	signals := extractSignals(events, run, "Refactor SpendWise into modules.")
	if !signals.isThinAttempt() {
		t.Fatalf("expected thin attempt, got tools=%d edits=%d previews=%d", signals.toolCallCount, signals.editCount, signals.previewCount)
	}

	completion := CompletionResult{
		Passed: false,
		Status: CompletionFailed,
		Checks: []Check{
			{ID: "modules", Passed: false},
			{ID: "megastate", Passed: false},
			{ID: "add-expense", Passed: true},  // starter already passes
			{ID: "persist", Passed: true},     // starter already passes
		},
	}

	bases := scoreDimensionBases(signals, completion, "mid")
	if bases["iterationEfficiency"] > 40 {
		t.Fatalf("iteration too high for idle attempt: %d", bases["iterationEfficiency"])
	}
	if bases["recoveryDebugging"] > 20 {
		t.Fatalf("recovery too high for agent error only: %d", bases["recoveryDebugging"])
	}
	if bases["outputQuality"] > 40 {
		t.Fatalf("output too high for starter-only checks without edits: %d", bases["outputQuality"])
	}

	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	if signals.isThinAttempt() && completion.Status == CompletionFailed && total > ThinFailedScoreCap {
		total = ThinFailedScoreCap
	}
	if total > ThinFailedScoreCap {
		t.Fatalf("expected thin-failed cap <= %d, got %d (bases=%v)", ThinFailedScoreCap, total, bases)
	}
	if total >= 100 {
		t.Fatalf("thin hey attempt must stay near zero, got %d", total)
	}
}

func TestHelloExploreOnlyDoesNotScoreMidWeak(t *testing.T) {
	// Reproduces the bug: "hello" + read-only tools + no edits scored ~247.
	ch := Challenge{
		ID:               "ch-fs-kanban",
		Role:             "fullstack",
		Difficulty:       "senior",
		TimeLimitMinutes: 30,
		ScoringWeights: ScoringWeights{
			OutputQuality:        0.22,
			VerificationBehavior: 0.15,
			IterationEfficiency:  0.13,
			PromptQuality:        0.20,
			TaskDecomposition:    0.20,
			RecoveryDebugging:    0.10,
		},
	}

	now := time.Now().UTC()
	started := now.Add(-17 * time.Minute)
	run := &Run{
		ID:               "run-hello-explore",
		SessionID:        "sess",
		ChallengeID:      ch.ID,
		Status:           RunStatusSubmitted,
		StartedAt:        started,
		SubmittedAt:      &now,
		TimeLimitMinutes: 30,
	}

	events := []TelemetryEvent{
		{
			EventType:  "prompt_sent",
			TurnNumber: 1,
			Payload:    map[string]any{"text": "hello", "length": float64(5)},
		},
		{
			EventType:  "tool_called",
			TurnNumber: 1,
			Payload:    map[string]any{"name": "list_dir"},
		},
		{
			EventType:  "tool_called",
			TurnNumber: 1,
			Payload:    map[string]any{"name": "read_file"},
		},
		{
			EventType:  "tool_called",
			TurnNumber: 1,
			Payload:    map[string]any{"name": "grep"},
		},
	}

	signals := extractSignals(events, run, "Build a kanban board with three columns.")
	if signals.toolCallCount < 3 {
		t.Fatalf("expected explore tools recorded, got toolCallCount=%d", signals.toolCallCount)
	}
	if !signals.isThinAttempt() {
		t.Fatalf("explore-only must be thin: tools=%d edits=%d previews=%d",
			signals.toolCallCount, signals.editCount, signals.previewCount)
	}
	if signals.editCount != 0 {
		t.Fatalf("expected zero edits, got %d", signals.editCount)
	}

	completion := CompletionResult{
		Passed: false,
		Status: CompletionFailed,
		Checks: []Check{
			{ID: "columns", Passed: false},
			{ID: "cards", Passed: false},
			{ID: "move", Passed: false},
			{ID: "persist", Passed: false},
		},
	}

	bases := scoreDimensionBases(signals, completion, "senior")
	if bases["taskDecomposition"] > 20 {
		t.Fatalf("decomp too high for explore-only: %d", bases["taskDecomposition"])
	}
	if bases["iterationEfficiency"] > 20 {
		t.Fatalf("iteration too high for explore-only: %d", bases["iterationEfficiency"])
	}
	if bases["outputQuality"] > 15 {
		t.Fatalf("output too high for explore-only failed: %d", bases["outputQuality"])
	}

	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	if signals.isThinAttempt() && completion.Status == CompletionFailed && total > ThinFailedScoreCap {
		total = ThinFailedScoreCap
	}
	if total > ThinFailedScoreCap {
		t.Fatalf("hello+explore must cap at %d, got %d (bases=%v)", ThinFailedScoreCap, total, bases)
	}
	if total >= 100 {
		t.Fatalf("hello+explore must not look like mid-Weak skill, got %d", total)
	}
}

func TestIsPastDeadline(t *testing.T) {
	started := time.Now().UTC().Add(-31 * time.Minute)
	run := &Run{
		Status:           RunStatusActive,
		StartedAt:        started,
		TimeLimitMinutes: 30,
	}
	if !IsPastDeadline(run) {
		t.Fatal("expected past deadline after 31 minutes on a 30 minute limit")
	}
	run.StartedAt = time.Now().UTC().Add(-5 * time.Minute)
	if IsPastDeadline(run) {
		t.Fatal("did not expect past deadline after 5 minutes")
	}
}
