package assess

import (
	"strings"
	"testing"
	"time"
)

func TestPromptSimilarity(t *testing.T) {
	if sim := promptSimilarity("fix the cart total bug", "fix the cart total bug"); sim < 0.99 {
		t.Fatalf("identical prompts: got %.2f", sim)
	}
	if sim := promptSimilarity("fix the cart total bug please", "please fix that cart total bug"); sim < 0.55 {
		t.Fatalf("near-identical prompts should score high: got %.2f", sim)
	}
	if sim := promptSimilarity("add a dark mode toggle", "write unit tests for parser"); sim > 0.2 {
		t.Fatalf("unrelated prompts should score low: got %.2f", sim)
	}
}

func TestPromptClassifiers(t *testing.T) {
	if !isContextualPrompt("the preview shows NaN in app.js when I click checkout") {
		t.Fatal("expected contextual prompt")
	}
	if isContextualPrompt("make something cool") {
		t.Fatal("expected non-contextual prompt")
	}
	if !isVaguePrompt("fix it") {
		t.Fatal("expected vague prompt")
	}
	if !isVaguePrompt("make it better") {
		t.Fatal("expected vague phrase")
	}
	if !isVaguePrompt("please continue") {
		t.Fatal("expected vague continue phrase")
	}
	if !isVaguePrompt("keep going") {
		t.Fatal("expected vague keep going")
	}
	if isVaguePrompt("update the discount logic in cart.js to cap at 50 percent") {
		t.Fatal("long prompt should not be vague")
	}
	if isVaguePrompt("the preview shows NaN in app.js when I click checkout — fix applyDiscount") {
		t.Fatal("contextual grounded prompt should not be vague")
	}
	if !looksPlanned("First, explore the code. Then fix the total calculation.") {
		t.Fatal("expected planned opening")
	}
	if looksPlanned("make dashboard") {
		t.Fatal("expected unplanned opening")
	}
}

func TestBlindRetryAndVerificationSignals(t *testing.T) {
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": "fix the cart total calculation bug"}},
		// no check in between → blind retry
		{EventType: "prompt_sent", Payload: map[string]any{"text": "fix the cart total calculation bug now"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
		// checked before this one → verified
		{EventType: "prompt_sent", Payload: map[string]any{"text": "the preview still shows NaN, look at applyDiscount in cart.js"}},
	}
	s := extractSignals(events, &Run{}, "")
	if s.promptCount != 3 {
		t.Fatalf("promptCount = %d, want 3", s.promptCount)
	}
	if s.blindRetries != 1 {
		t.Fatalf("blindRetries = %d, want 1", s.blindRetries)
	}
	if s.verifiedBetween != 1 {
		t.Fatalf("verifiedBetween = %d, want 1", s.verifiedBetween)
	}
	if s.contextualPrompts < 1 {
		t.Fatalf("contextualPrompts = %d, want >= 1", s.contextualPrompts)
	}
}

func TestBriefEchoDetection(t *testing.T) {
	brief := `## Ship the Analytics View
The dashboard is missing its analytics page. Add a chart showing weekly active users,
wire up the navigation link, and keep the design consistent with the existing cards.
Use the data in data.js. The chart must render on load and update when the range
selector changes. Do not break the existing overview page.`

	pasted := brief // candidate pastes the whole brief as their prompt
	if !isBriefEcho(pasted, brief) {
		t.Fatal("pasting the entire brief should be detected as an echo")
	}

	// Light paraphrase that still covers most of the brief must also flag.
	paraphrase := `Please do this task for me: The dashboard is missing its analytics page.
Add a chart showing weekly active users, wire up the navigation link, and keep the
design consistent with the existing cards. Use the data in data.js. The chart must
render on load and update when the range selector changes. Do not break the existing
overview page. Thanks.`
	if !isBriefEcho(paraphrase, brief) {
		t.Fatal("paraphrased brief dump should be detected as an echo")
	}

	genuine := "Start by reading data.js and the overview page markup. Then create analytics.html with a bar chart of weekly active users using the same card styles."
	if isBriefEcho(genuine, brief) {
		t.Fatal("a genuine prompt that reuses brief vocabulary should not be flagged")
	}

	short := "add the chart from the brief"
	if isBriefEcho(short, brief) {
		t.Fatal("short prompts should never be flagged as echoes")
	}
}

func TestBriefEchoGetsNoPromptCredit(t *testing.T) {
	brief := `Build a waitlist landing page that converts. Add email capture with validation,
a success state after signing up, and live social proof showing recent signups. The page
must be responsive and persist signups across refreshes using localStorage in app.js.`

	echoEvents := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": brief}},
		{EventType: "tool_called", Payload: map[string]any{"name": "write_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
	}
	genuineEvents := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": "First, read app.js. Then add an email input with validation that stores signups in localStorage and shows a success state. Verify in the preview."}},
		{EventType: "tool_called", Payload: map[string]any{"name": "read_file"}},
		{EventType: "tool_called", Payload: map[string]any{"name": "edit_file"}},
	}

	echoSig := extractSignals(echoEvents, &Run{}, brief)
	genuineSig := extractSignals(genuineEvents, &Run{}, brief)

	if echoSig.briefEchoPrompts != 1 {
		t.Fatalf("briefEchoPrompts = %d, want 1", echoSig.briefEchoPrompts)
	}
	if !echoSig.briefDumpHeavy {
		t.Fatal("a single pasted-brief session should be marked briefDumpHeavy")
	}
	if echoSig.plannedOpening {
		t.Fatal("a pasted brief must not count as a planned opening")
	}

	completion := CompletionResult{Passed: true, Status: CompletionPassed}
	echoDims := scoreDimensionBases(echoSig, completion, "mid")
	genuineDims := scoreDimensionBases(genuineSig, completion, "mid")
	if echoDims["promptQuality"] >= genuineDims["promptQuality"] {
		t.Fatalf("pasted brief scored promptQuality %d, genuine scored %d — echo must score lower",
			echoDims["promptQuality"], genuineDims["promptQuality"])
	}
	if echoDims["iterationEfficiency"] >= genuineDims["iterationEfficiency"] {
		t.Fatalf("pasted brief scored iterationEfficiency %d, genuine scored %d — dump must not look more efficient",
			echoDims["iterationEfficiency"], genuineDims["iterationEfficiency"])
	}
	if echoDims["iterationEfficiency"] > 70 {
		t.Fatalf("brief-dump iterationEfficiency = %d, want <= 70", echoDims["iterationEfficiency"])
	}
}

func TestBriefDumpEvidenceGate(t *testing.T) {
	brief := `Build a waitlist landing page that converts. Add email capture with validation,
a success state after signing up, and live social proof showing recent signups. The page
must be responsive and persist signups across refreshes using localStorage in app.js.`
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": brief}},
		{EventType: "tool_called", Payload: map[string]any{"name": "write_file"}},
		{EventType: "preview_opened", Payload: map[string]any{}},
	}
	s := extractSignals(events, &Run{}, brief)
	raw := CompletionResult{Passed: true, Status: CompletionPassed, Checks: []Check{{ID: "ok", Passed: true}}}
	ch := Challenge{Role: "frontend", Difficulty: "mid", TimeLimitMinutes: 45}
	gated := applyEvidenceGate(raw, s, ch)
	if gated.Status != CompletionUnverified {
		t.Fatalf("brief-dump delegation status = %s, want unverified", gated.Status)
	}
	if gated.Passed {
		t.Fatal("brief-dump delegation must not count as a verified pass")
	}
}

func TestTokenUsageSignals(t *testing.T) {
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Payload: map[string]any{"text": "fix the cart bug in cart.js"}},
		{EventType: "token_usage", Payload: map[string]any{"totalTokens": float64(120000), "estimated": false}},
		{EventType: "token_usage", Payload: map[string]any{"totalTokens": float64(250000), "estimated": true}},
	}
	s := extractSignals(events, &Run{}, "")
	if s.totalTokens != 370000 {
		t.Fatalf("totalTokens = %d, want 370000", s.totalTokens)
	}
	if !s.tokensEstimated {
		t.Fatal("tokensEstimated should be true when any event was estimated")
	}

	lean := signals{toolNames: map[string]int{}, promptCount: 3, totalTokens: 40000}
	heavy := signals{toolNames: map[string]int{}, promptCount: 3, totalTokens: 400000}
	completion := CompletionResult{Passed: true}
	if scoreDimensionBases(heavy, completion, "mid")["iterationEfficiency"] >= scoreDimensionBases(lean, completion, "mid")["iterationEfficiency"] {
		t.Fatal("heavy token usage should lower iteration efficiency")
	}

	st := lean.stats(&Run{Difficulty: "mid", TimeLimitMinutes: 45}, "mid", completion)
	if st.TokenBudget != 120_000 {
		t.Fatalf("TokenBudget = %d, want 120000", st.TokenBudget)
	}
	if st.TokenBand != "lean" {
		t.Fatalf("TokenBand = %q, want lean", st.TokenBand)
	}
	if st.TokenEfficiency < 80 {
		t.Fatalf("TokenEfficiency = %d, want >= 80 for lean spend", st.TokenEfficiency)
	}
	heavyStats := heavy.stats(&Run{Difficulty: "mid"}, "mid", completion)
	if heavyStats.TokenBand != "excessive" {
		t.Fatalf("TokenBand = %q, want excessive", heavyStats.TokenBand)
	}
}

func TestScoreDimensionBasesPenalizesBlindRetries(t *testing.T) {
	completion := CompletionResult{Passed: true}
	base := signals{toolNames: map[string]int{}, promptCount: 3, previewCount: 2, verifiedBetween: 2}
	careless := base
	careless.blindRetries = 3
	careless.verifiedBetween = 0

	good := scoreDimensionBases(base, completion, "mid")
	bad := scoreDimensionBases(careless, completion, "mid")
	if bad["verificationBehavior"] >= good["verificationBehavior"] {
		t.Fatal("blind retries should lower verification score")
	}
	if bad["iterationEfficiency"] >= good["iterationEfficiency"] {
		t.Fatal("blind retries should lower iteration score")
	}
	for k, v := range bad {
		if v < 0 || v > 200 {
			t.Fatalf("%s out of range: %d", k, v)
		}
	}
}

func TestIntegrityChecksDoNotAwardOutcomeCredit(t *testing.T) {
	s := signals{toolNames: map[string]int{"edit_file": 1}, editCount: 1, promptCount: 1}
	completion := CompletionResult{
		Passed: false, Status: CompletionFailed,
		OutcomePassed: 1, OutcomeTotal: 2,
		IntegrityPassed: 2, IntegrityTotal: 2,
		Checks: []Check{
			{ID: "behavior", Kind: "outcome", Passed: true},
			{ID: "acceptance", Kind: "outcome", Passed: false},
			{ID: "lock-a", Kind: "integrity", Passed: true},
			{ID: "lock-b", Kind: "integrity", Passed: true},
		},
	}
	got := scoreDimensionBases(s, completion, "mid")["outputQuality"]
	// Failed completion with real work: 25 + 1/2 of the 90-point outcome
	// range. Counting integrity as merit would incorrectly produce 115.
	if got != 70 {
		t.Fatalf("outputQuality = %d, want 70 from outcome checks only", got)
	}
}

func TestParseJudgeResponse(t *testing.T) {
	raw := "Here is my review:\n```json\n{\"patternSummary\":\"Good verification habits observed.\",\"promptTips\":[\"Be more specific in prompts\"],\"coachNote\":\"Keep iterating with purpose.\"}\n```"
	got := parseJudgeResponse(raw)
	if got == nil {
		t.Fatal("expected parsed insights")
	}
	if got.CoachNote != "Keep iterating with purpose." || len(got.PromptTips) != 2 || got.PatternSummary == "" {
		if got.PatternSummary == "" || got.CoachNote == "" || len(got.PromptTips) == 0 {
			t.Fatalf("expected all fields populated, got %+v", got)
		}
	}
	if parseJudgeResponse("no json here") != nil {
		t.Fatal("expected nil for non-JSON response")
	}
	if parseJudgeResponse("{}") != nil {
		t.Fatal("expected nil for empty insights")
	}
}

func TestBuildTimeline(t *testing.T) {
	start := mustParseTime("2026-07-13T10:00:00Z")
	submitted := mustParseTime("2026-07-13T10:12:00Z")
	run := &Run{
		StartedAt:        start,
		SubmittedAt:      &submitted,
		TimeLimitMinutes: 30,
	}
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Timestamp: start.Add(30 * time.Second), TurnNumber: 1, Payload: map[string]any{"text": "First, explore cart.js then fix the NaN total."}},
		{EventType: "tool_called", Timestamp: start.Add(45 * time.Second), TurnNumber: 1, Payload: map[string]any{"name": "read_file", "args": `{"path":"cart.js"}`}},
		{EventType: "tool_called", Timestamp: start.Add(50 * time.Second), TurnNumber: 1, Payload: map[string]any{"name": "edit_file", "args": `{"path":"cart.js"}`}},
		{EventType: "token_usage", Timestamp: start.Add(55 * time.Second), TurnNumber: 1, Payload: map[string]any{"totalTokens": float64(4200)}},
		{EventType: "preview_opened", Timestamp: start.Add(2 * time.Minute), Payload: map[string]any{}},
		{EventType: "lint_result", Timestamp: start.Add(3 * time.Minute), Payload: map[string]any{"clean": true}},
		{EventType: "tab_switch", Timestamp: start.Add(5 * time.Minute), Payload: map[string]any{"hidden": true}},
	}

	tl, dur := buildTimeline(events, run)
	if dur < 12*60 {
		t.Fatalf("duration = %d, want >= 720", dur)
	}
	if len(tl) < 5 {
		t.Fatalf("timeline too short: %d events", len(tl))
	}
	if tl[0].Kind != "session" {
		t.Fatalf("first event kind = %s, want session", tl[0].Kind)
	}
	if tl[len(tl)-1].Kind != "submit" {
		t.Fatalf("last event kind = %s, want submit", tl[len(tl)-1].Kind)
	}

	kinds := map[string]bool{}
	for _, e := range tl {
		kinds[e.Kind] = true
		if e.Kind == "prompt" && !strings.Contains(e.Body, "explore cart.js") {
			t.Fatalf("prompt detail should be truncated text, got %q", e.Body)
		}
		if e.Kind == "edit" && !strings.Contains(e.Body, "cart.js") {
			t.Fatalf("edit label should mention file, got %q", e.Body)
		}
	}
	for _, want := range []string{"prompt", "explore", "edit", "preview", "lint", "focus"} {
		if !kinds[want] {
			t.Fatalf("missing kind %s in timeline", want)
		}
	}
	if kinds["tokens"] {
		t.Fatal("token events should not appear on the scrubber timeline")
	}
}

func TestBuildTimelineCapturesCandidateStudioActivity(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	submitted := start.Add(5 * time.Minute)
	run := &Run{StartedAt: start, SubmittedAt: &submitted}
	longPrompt := strings.TrimSpace(strings.Repeat("direction with constraints ", 20))
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Timestamp: start.Add(time.Second), TurnNumber: 1, Payload: map[string]any{"text": longPrompt, "actor": "candidate"}},
		{EventType: "file_opened", Timestamp: start.Add(2 * time.Second), Payload: map[string]any{"path": "src/cart.js", "source": "explorer", "actor": "candidate"}},
		{EventType: "content_copied", Timestamp: start.Add(3 * time.Second), Payload: map[string]any{"path": "src/cart.js", "source": "editor", "length": float64(12), "text": "const x = 1;", "actor": "candidate"}},
		{EventType: "plan_edited", Timestamp: start.Add(4 * time.Second), Payload: map[string]any{"action": "added step", "content": "# Plan\n\n- [ ] Test cart", "actor": "candidate"}},
		{EventType: "terminal_command", Timestamp: start.Add(5 * time.Second), Payload: map[string]any{"command": "npm test", "cwd": "project", "actor": "candidate"}},
	}

	timeline, _ := buildTimeline(events, run)
	wantKinds := map[string]bool{"prompt": false, "navigate": false, "clipboard": false, "plan": false, "terminal": false}
	for _, event := range timeline {
		if _, ok := wantKinds[event.Kind]; ok {
			wantKinds[event.Kind] = true
		}
		if event.Kind == "prompt" && event.Body != longPrompt {
			t.Fatalf("full candidate prompt was not preserved: got %d chars, want %d", len(event.Body), len(longPrompt))
		}
		if event.Kind == "clipboard" && !strings.Contains(event.Body, "const x = 1;") {
			t.Fatalf("copied content missing from timeline body: %q", event.Body)
		}
		if event.Actor == "candidate" && event.Label == "" {
			t.Fatalf("candidate event %q has no concrete label", event.Kind)
		}
	}
	for kind, found := range wantKinds {
		if !found {
			t.Fatalf("candidate activity kind %q missing from timeline", kind)
		}
	}
}

func TestBuildTimelineRecordsRunCommand(t *testing.T) {
	start := mustParseTime("2026-07-13T10:00:00Z")
	submitted := mustParseTime("2026-07-13T10:05:00Z")
	run := &Run{StartedAt: start, SubmittedAt: &submitted}
	events := []TelemetryEvent{
		{EventType: "tool_called", Timestamp: start.Add(20 * time.Second), TurnNumber: 3, Payload: map[string]any{
			"name": "run_command",
			"args": `{"command":"npm test -- --runInBand","cwd":"shop-app"}`,
		}},
		{EventType: "tool_called", Timestamp: start.Add(40 * time.Second), TurnNumber: 3, Payload: map[string]any{
			"name": "web_search",
			"args": `{"query":"express session cookie options"}`,
		}},
	}

	timeline, _ := buildTimeline(events, run)
	var sawCommand, sawSearch bool
	for _, event := range timeline {
		if event.ToolName == "run_command" {
			sawCommand = true
			if event.Kind != "terminal" {
				t.Fatalf("run_command kind = %q, want terminal", event.Kind)
			}
			if !strings.Contains(event.Body, "npm test -- --runInBand") {
				t.Fatalf("run_command body missing exact command: %q", event.Body)
			}
			if !strings.Contains(event.Body, "shop-app") {
				t.Fatalf("run_command body missing cwd: %q", event.Body)
			}
			if strings.Contains(event.Body, "Ran run_command") {
				t.Fatalf("run_command body still uses opaque summary: %q", event.Body)
			}
		}
		if event.ToolName == "web_search" {
			sawSearch = true
			if !strings.Contains(event.Body, "express session cookie options") {
				t.Fatalf("web_search body missing query: %q", event.Body)
			}
		}
	}
	if !sawCommand {
		t.Fatal("run_command event missing from timeline")
	}
	if !sawSearch {
		t.Fatal("web_search event missing from timeline")
	}
}

func TestSessionStatsExtras(t *testing.T) {
	s := signals{
		toolNames:       map[string]int{"read_file": 2, "edit_file": 1},
		promptCount:     4,
		previewCount:    2,
		totalTokens:     8000,
		lintClean:       1,
		hasRecovery:     true,
		durationMinutes: 18,
		editCount:       1,
		toolCallCount:   3,
	}
	st := s.stats(&Run{TimeLimitMinutes: 30, Difficulty: "mid"}, "mid", CompletionResult{Passed: true, Status: CompletionPassed})
	if st.ToolDiversity != 2 {
		t.Fatalf("ToolDiversity = %d, want 2", st.ToolDiversity)
	}
	if st.VerificationRate < 0.49 || st.VerificationRate > 0.51 {
		t.Fatalf("VerificationRate = %v, want 0.5", st.VerificationRate)
	}
	if st.TokensPerPrompt != 2000 {
		t.Fatalf("TokensPerPrompt = %d, want 2000", st.TokensPerPrompt)
	}
	if st.TimeLimitMinutes != 30 || !st.HasRecovery {
		t.Fatalf("unexpected stats: %+v", st)
	}
	if st.TokensUsed != 8000 || st.TokenBudget != 120_000 || st.TokenBand != "lean" {
		t.Fatalf("token stats unexpected: used=%d budget=%d band=%s", st.TokensUsed, st.TokenBudget, st.TokenBand)
	}
}

func TestVerificationRateIgnoresAgentRunCommand(t *testing.T) {
	// Brief-dump style session: agent ran tests, candidate never previewed or
	// typed a terminal command. Must not report 100% verification.
	s := signals{
		toolNames:        map[string]int{"run_command": 4, "read_file": 3, "edit_file": 2},
		promptCount:      2,
		previewCount:     0,
		verifiedBetween:  1, // agent reads between prompts
		terminalCommands: 0,
		editCount:        2,
		toolCallCount:    9,
	}
	st := s.stats(&Run{TimeLimitMinutes: 30, Difficulty: "expert", Role: "debugging"}, "expert", CompletionResult{})
	if st.VerificationRate != 0 {
		t.Fatalf("VerificationRate = %v, want 0 (agent tools must not count as candidate verification)", st.VerificationRate)
	}

	withCandidateChecks := s
	withCandidateChecks.previewCount = 1
	withCandidateChecks.terminalCommands = 1
	st2 := withCandidateChecks.stats(&Run{TimeLimitMinutes: 30}, "expert", CompletionResult{})
	// 2 hits / 2 prompts = 1.0
	if st2.VerificationRate != 1 {
		t.Fatalf("VerificationRate = %v, want 1.0 from 1 preview + 1 terminal / 2 prompts", st2.VerificationRate)
	}
}

func TestAntiPatternsPreviewFlagIsRoleAware(t *testing.T) {
	completion := CompletionResult{Passed: true, Status: CompletionPassed}
	withToolsNoPreview := signals{
		toolNames:        map[string]int{"run_command": 2, "edit_file": 1},
		promptCount:      2,
		previewCount:     0,
		toolCallCount:    7,
		editCount:        1,
		terminalCommands: 4,
	}

	frontendFlags := computeAntiPatterns(withToolsNoPreview, completion, "frontend")
	if !containsFlag(frontendFlags, "No preview opens") {
		t.Fatalf("frontend should flag missing preview, got %v", frontendFlags)
	}

	fullstackFlags := computeAntiPatterns(withToolsNoPreview, completion, "fullstack")
	if containsFlag(fullstackFlags, "No preview opens") {
		t.Fatalf("fullstack with terminal/tests should not flag missing preview, got %v", fullstackFlags)
	}
	if containsFlag(fullstackFlags, "Little verification") {
		t.Fatalf("fullstack with terminal/tests should not flag little verification, got %v", fullstackFlags)
	}

	noVerify := signals{
		toolNames:     map[string]int{"write_file": 1},
		promptCount:   2,
		previewCount:  0,
		toolCallCount: 1,
		editCount:     1,
	}
	aiFlags := computeAntiPatterns(noVerify, completion, "ai-engineer")
	if !containsFlag(aiFlags, "Little verification") {
		t.Fatalf("non-visual track with no checks should flag little verification, got %v", aiFlags)
	}
}

func TestExtractSignalsRecordsTerminalAsVerification(t *testing.T) {
	start := mustParseTime("2026-07-13T10:00:00Z")
	run := &Run{StartedAt: start, Role: "fullstack"}
	events := []TelemetryEvent{
		{EventType: "prompt_sent", Timestamp: start, Payload: map[string]any{"text": "Fix the failing tests in cart.js"}},
		{EventType: "terminal_command", Timestamp: start.Add(time.Second), Payload: map[string]any{"command": "npm test", "cwd": "app", "actor": "candidate"}},
		{EventType: "prompt_sent", Timestamp: start.Add(2 * time.Second), Payload: map[string]any{"text": "Fix the failing tests in cart.js again"}},
		{EventType: "tool_called", Timestamp: start.Add(3 * time.Second), Payload: map[string]any{"name": "append_file", "args": `{"path":"a.js"}`}},
		{EventType: "tool_called", Timestamp: start.Add(4 * time.Second), Payload: map[string]any{"name": "grep_files", "args": `{"pattern":"todo"}`}},
		{EventType: "file_saved", Timestamp: start.Add(5 * time.Second), Payload: map[string]any{"path": "cart.js", "actor": "candidate"}},
	}
	s := extractSignals(events, run, "Fix cart totals")
	if s.terminalCommands != 1 {
		t.Fatalf("terminalCommands = %d, want 1", s.terminalCommands)
	}
	if s.blindRetries != 0 {
		t.Fatalf("blindRetries = %d, want 0 after terminal check between similar prompts", s.blindRetries)
	}
	if s.verifiedBetween != 1 {
		t.Fatalf("verifiedBetween = %d, want 1", s.verifiedBetween)
	}
	if s.editCount != 1 {
		t.Fatalf("editCount = %d, want 1 for append_file", s.editCount)
	}
	if s.toolNames["append_file"] != 1 || s.toolNames["grep_files"] != 1 {
		t.Fatalf("toolNames = %v, want append_file and grep_files counted", s.toolNames)
	}
	if s.isThinAttempt() {
		t.Fatal("manual save + terminal + edits should not be a thin attempt")
	}
}

func containsFlag(flags []string, needle string) bool {
	for _, f := range flags {
		if strings.Contains(f, needle) {
			return true
		}
	}
	return false
}

func mustParseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}
