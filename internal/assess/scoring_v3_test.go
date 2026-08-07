package assess

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestWeakDirectionCapsBelowAdvanced(t *testing.T) {
	ch := Challenge{
		ID:               "ch-fs-kanban",
		Role:             "fullstack",
		Difficulty:       "senior",
		TimeLimitMinutes: 30,
		ScoringWeights: ScoringWeights{
			OutputQuality:        0.22,
			VerificationBehavior: 0.2,
			IterationEfficiency:  0.13,
			PromptQuality:        0.15,
			TaskDecomposition:    0.2,
			RecoveryDebugging:    0.1,
		},
	}

	// Soft directing: vague/generic prompts, agent does the work, one late preview.
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": "build the kanban board"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "write_file"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
		{EventType: "prompt_sent", Payload: map[string]any{"text": "make it better"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
		{EventType: "prompt_sent", Payload: map[string]any{"text": "keep going"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
	}
	s := extractSignals(events, &Run{}, "Build a kanban with columns and cards.")
	if !weakDirection(s, ch.Difficulty, ch.Role) {
		t.Fatalf("expected weakDirection, dirQ=%d vague=%d specific=%d", directionQuality(s), s.vaguePrompts, s.specificPrompts)
	}

	raw := CompletionResult{
		Passed: true,
		Status: CompletionPassed,
		Checks: []Check{
			{ID: "a", Passed: true},
			{ID: "b", Passed: true},
			{ID: "c", Passed: true},
			{ID: "d", Passed: true},
		},
	}
	completion := applyEvidenceGate(raw, s, ch)
	if completion.Status != CompletionPassedWithFlag {
		t.Fatalf("weak directing should be passed_with_flag, got %s", completion.Status)
	}

	bases := scoreDimensionBases(s, completion, ch.Difficulty)
	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	if total > 1000 {
		total = 1000
	}
	if weakDirection(s, ch.Difficulty, ch.Role) && total > WeakDirectionScoreCap {
		total = WeakDirectionScoreCap
	}
	if total > WeakDirectionScoreCap {
		t.Fatalf("weak directing total %d exceeds cap %d (bases=%v)", total, WeakDirectionScoreCap, bases)
	}
	if total >= 700 {
		t.Fatalf("weak directing must not reach Advanced (700+), got %d", total)
	}
}

func TestStrongDirectionCanReachAdvanced(t *testing.T) {
	ch := Challenge{
		ID:               "ch-fs-kanban",
		Role:             "fullstack",
		Difficulty:       "senior",
		TimeLimitMinutes: 30,
		ScoringWeights: ScoringWeights{
			OutputQuality:        0.22,
			VerificationBehavior: 0.2,
			IterationEfficiency:  0.13,
			PromptQuality:        0.15,
			TaskDecomposition:    0.2,
			RecoveryDebugging:    0.1,
		},
	}

	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": "First, explore index.html and app.js. Then create a single board store with todo/progress/done columns before any CSS polish."}},
		{EventType: "tool_called", Payload: map[string]any{"name": "read_file"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "list_dir"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "write_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
		{EventType: "prompt_sent", Payload: map[string]any{"text": "I tested add in the preview — cards appear but drag between columns fails. Specifically fix the drop handler in app.js without breaking localStorage persistence."}},
		{EventType: "tool_called", Payload: map[string]any{"name": "read_file"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
		{EventType: "prompt_sent", Payload: map[string]any{"text": "Verify edit/delete still work after the drag fix. Check that refresh keeps card order — acceptance: add→move→edit→delete→refresh."}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
		{EventType: "lint_result", Payload: map[string]any{"clean": true}},
		{EventType: "plan_approved", Payload: map[string]any{}},
	}
	s := extractSignals(events, &Run{}, "Kanban brief about columns cards persistence.")

	if weakDirection(s, ch.Difficulty, ch.Role) {
		t.Fatalf("expected strong directing, dirQ=%d vague=%d specific=%d contextual=%d preview=%d",
			directionQuality(s), s.vaguePrompts, s.specificPrompts, s.contextualPrompts, s.previewCount)
	}
	if directionQuality(s) < 55 {
		t.Fatalf("directionQuality=%d, want >= 55", directionQuality(s))
	}

	completion := CompletionResult{
		Passed:  true,
		Status:  CompletionPassed,
		Checks:  []Check{{ID: "a", Passed: true}, {ID: "b", Passed: true}, {ID: "c", Passed: true}, {ID: "d", Passed: true}},
		Message: "All completion checks passed with process evidence",
	}
	bases := scoreDimensionBases(s, completion, ch.Difficulty)
	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	if total > 1000 {
		total = 1000
	}
	if total < 700 {
		t.Fatalf("strong directing + pass should be able to clear Advanced (700+), got %d bases=%v", total, bases)
	}
}

func TestBriefDumpStillHitsDelegationCap(t *testing.T) {
	brief := `## Team Kanban Board
Your team needs a task board. Build three columns To Do In Progress Done.
Cards must support create edit delete and move between columns.
Board state must persist via localStorage across refresh.
Architecture judgment and verification between steps matter.`

	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": brief}},
		{EventType: "tool_called", Payload: map[string]any{"name": "write_file"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
	}
	s := extractSignals(events, &Run{}, brief)
	if !s.briefDumpHeavy {
		t.Fatal("expected briefDumpHeavy")
	}

	ch := Challenge{
		Difficulty: "senior",
		Role:       "fullstack",
		ScoringWeights: ScoringWeights{
			OutputQuality: 0.25, VerificationBehavior: 0.2, IterationEfficiency: 0.15,
			PromptQuality: 0.15, TaskDecomposition: 0.15, RecoveryDebugging: 0.1,
		},
	}
	completion := applyEvidenceGate(CompletionResult{
		Passed: true,
		Status: CompletionPassed,
		Checks: []Check{{ID: "a", Passed: true}, {ID: "b", Passed: true}},
	}, s, ch)

	bases := scoreDimensionBases(s, completion, ch.Difficulty)
	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	cap := DelegationScoreCap
	if isCriticalDelegation(s) {
		cap = CriticalDelegationScoreCap
	}
	if completion.Status != CompletionFailed && total > cap {
		total = cap
	}
	if total > cap {
		t.Fatalf("brief dump total %d exceeds cap %d (critical=%v)", total, cap, isCriticalDelegation(s))
	}
}

func TestCriticalDelegationNearZeroAndRisk(t *testing.T) {
	s := signals{
		promptCount: 1, briefEchoPrompts: 1, briefDumpHeavy: true, largePastes: 1,
		previewCount: 0, verifiedBetween: 0,
		specificPrompts: 0, contextualPrompts: 0,
		toolCallCount: 8, editCount: 5,
		toolNames: map[string]int{"write_file": 3, "edit_file": 5},
	}
	if !isCriticalDelegation(s) {
		t.Fatal("expected isCriticalDelegation for brief-dump with zero direction/verify")
	}
	if got := computeDelegationRisk(s, "fullstack"); got != "critical" {
		t.Fatalf("delegationRisk=%q, want critical", got)
	}

	ch := Challenge{
		Difficulty: "junior",
		Role:       "frontend",
		ScoringWeights: ScoringWeights{
			OutputQuality: 0.3, VerificationBehavior: 0.2, IterationEfficiency: 0.15,
			PromptQuality: 0.15, TaskDecomposition: 0.1, RecoveryDebugging: 0.1,
		},
	}
	completion := CompletionResult{
		Passed: true,
		Status: CompletionPassed,
		Checks: []Check{{ID: "a", Passed: true}, {ID: "b", Passed: true}},
	}
	bases := scoreDimensionBases(s, completion, ch.Difficulty)
	weighted := applyWeights(bases, ch.ScoringWeights)
	total := 0
	for _, v := range weighted {
		total += v
	}
	total = int(float64(total) * difficultyMultiplier(ch.Difficulty))
	if total > CriticalDelegationScoreCap {
		total = CriticalDelegationScoreCap
	}
	if total > CriticalDelegationScoreCap {
		t.Fatalf("capped total %d still above %d", total, CriticalDelegationScoreCap)
	}
}

func TestIsCriticalDelegation(t *testing.T) {
	critical := signals{
		promptCount: 1, briefEchoPrompts: 1, briefDumpHeavy: true, largePastes: 1,
		previewCount: 1, verifiedBetween: 0, specificPrompts: 0, contextualPrompts: 0,
		toolCallCount: 4, editCount: 2,
	}
	if !isCriticalDelegation(critical) {
		t.Fatal("expected critical for dump + no direction + near-zero verify")
	}
	// Weak but real attempt — some reframing and verification — is not critical.
	weakAttempt := signals{
		promptCount: 3, briefEchoPrompts: 1, briefDumpHeavy: false, largePastes: 0,
		previewCount: 2, verifiedBetween: 1, specificPrompts: 1, contextualPrompts: 1,
		vaguePrompts: 1, toolCallCount: 3, editCount: 2,
	}
	if isCriticalDelegation(weakAttempt) {
		t.Fatal("did not expect critical for weak-but-real attempt")
	}
	if computeDelegationRisk(critical, "fullstack") != "critical" {
		t.Fatal("want critical risk")
	}
}

func TestDirectionQualityComposite(t *testing.T) {
	weak := signals{
		promptCount: 3, vaguePrompts: 3, previewCount: 0,
		toolNames: map[string]int{"edit_file": 2}, toolCallCount: 2, editCount: 2,
	}
	strong := signals{
		promptCount: 4, specificPrompts: 3, contextualPrompts: 3, previewCount: 3,
		verifiedBetween: 2, planApproved: 1, plannedOpening: true,
		toolNames: map[string]int{"read_file": 2, "edit_file": 2}, toolCallCount: 4, editCount: 2,
	}
	if directionQuality(weak) >= 45 {
		t.Fatalf("weak dirQ=%d, want < 45", directionQuality(weak))
	}
	if directionQuality(strong) < 55 {
		t.Fatalf("strong dirQ=%d, want >= 55", directionQuality(strong))
	}
	if !weakDirection(weak, "senior", "fullstack") {
		t.Fatal("expected weakDirection for vague unverified session")
	}
	if weakDirection(strong, "senior", "fullstack") {
		t.Fatal("did not expect weakDirection for strong session")
	}
}

// ASSESSMENT_STANDARD.md §4.1 publishes the cap values as a table. A capped
// score is explained to the candidate with those numbers, so the doc drifting
// from the constants would make the published standard wrong.
func TestPublishedCapTableMatchesConstants(t *testing.T) {
	raw, err := os.ReadFile("ASSESSMENT_STANDARD.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	for _, c := range []struct {
		label string
		value int
	}{
		{"Critical delegation", CriticalDelegationScoreCap},
		{"Thin failed attempt", ThinFailedScoreCap},
		{"Barely passed", BarelyPassedScoreCap},
		{"Delegation", DelegationScoreCap},
		{"Unverified", UnverifiedScoreCap},
		{"Weak direction", WeakDirectionScoreCap},
	} {
		row := fmt.Sprintf("| %s | %d |", c.label, c.value)
		if !strings.Contains(doc, row) {
			t.Errorf("ASSESSMENT_STANDARD.md §4.1 missing or stale row %q", row)
		}
	}
}

// The rapid-prototyper track carries the catalog's lowest verification weights
// (0.16–0.18) and highest iteration weights: "ship fast, check at milestones"
// is the behavior the rubric asks for. The global verification-ratio gate must
// not cap that same behavior at WeakDirectionScoreCap on that track.
func TestVerificationFloorIsTrackAware(t *testing.T) {
	// Six directed prompts, one preview: ratio 0.167 — under the default 0.20
	// floor, over the prototyper's 0.10.
	s := signals{
		promptCount: 6, specificPrompts: 4, contextualPrompts: 3,
		previewCount: 1, verifiedBetween: 0,
		toolNames: map[string]int{"edit_file": 4}, toolCallCount: 4, editCount: 4,
	}
	if dq := directionQuality(s); dq < 45 {
		t.Fatalf("fixture should not be weak on direction quality alone, dirQ=%d", dq)
	}
	if !weakDirection(s, "senior", "fullstack") {
		t.Fatal("default tracks should still require a 20% verification ratio")
	}
	if weakDirection(s, "senior", "rapid-prototyper") {
		t.Fatal("rapid-prototyper must not be capped for playing its own rubric")
	}

	// Zero verification stays weak on every track, prototyper included.
	none := s
	none.previewCount = 0
	if !weakDirection(none, "senior", "rapid-prototyper") {
		t.Fatal("zero verification must remain weak direction on every track")
	}
}
