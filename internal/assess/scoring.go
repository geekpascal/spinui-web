package assess

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"spinui/internal/agent"
	"spinui/internal/store"
)

// ScoreRun computes the HyperHat Score from telemetry and workspace state.
// Pipeline: completion checks → evidence gate → signal extraction →
// dimension bases → role weighting. Difficulty is represented by the task and
// cohort, never by inflating or suppressing demonstrated skill.
// The AI judge runs separately and asynchronously (see EnrichRunWithAIJudge).
func ScoreRun(run *Run, ch Challenge, sessionDir string) (*Score, error) {
	if run.TemplateVersion != "" && run.TemplateVersion != ch.TemplateVersion {
		return nil, fmt.Errorf("assessment template changed during the run (%s → %s); refusing to score against different criteria", run.TemplateVersion, ch.TemplateVersion)
	}
	if run.ScoringModelVersion != "" && run.ScoringModelVersion != ScoringModelVersion {
		return nil, fmt.Errorf("scoring model changed during the run (%s → %s); refusing to score with a different model", run.ScoringModelVersion, ScoringModelVersion)
	}
	templateVersion := run.TemplateVersion
	if templateVersion == "" {
		templateVersion = ch.TemplateVersion
	}
	scoringModelVersion := run.ScoringModelVersion
	if scoringModelVersion == "" {
		scoringModelVersion = ScoringModelVersion
	}
	events, err := ListEvents(run.ID)
	if err != nil {
		return nil, err
	}

	rawCompletion := evaluateCompletion(ch, filepath.Join(sessionDir, run.Project), newRubricGrader())
	signals := extractSignals(events, run, ch.Brief)
	completion := applyEvidenceGate(rawCompletion, signals, ch)

	dimBases := scoreDimensionBases(signals, completion, ch.Difficulty)
	weighted := applyWeights(dimBases, ch.ScoringWeights)
	active := activeWeightsMap(ch.ScoringWeights)

	total := 0
	for _, v := range weighted {
		total += v
	}
	if total > 1000 {
		total = 1000
	}
	if total < 0 {
		total = 0
	}
	// Process caps (ASSESSMENT_STANDARD.md §4.1). When one binds it *is* the
	// score, so record which — a capped result has to be explainable to the
	// candidate as the behavior that caused it, not as the rubric weights.
	// A cap only records when it actually lowers the total, so whatever ends up
	// recorded is the binding (lowest) cap regardless of evaluation order — and
	// a score that never hit a ceiling records nothing.
	var appliedCap *AppliedCap
	capTo := func(id, label string, value int, reason string) {
		if total > value {
			total = value
			appliedCap = &AppliedCap{ID: id, Label: label, Value: value, Reason: reason}
		}
	}

	if completion.Status == CompletionUnverified {
		capTo("unverified", "Unverified", UnverifiedScoreCap,
			"The completion criteria were met, but the session carries no credible process evidence, so the result cannot be scored as demonstrated skill.")
	} else if completion.Status == CompletionFailed {
		capTo("failed", "Criteria unmet", FailedScoreCap,
			"The session did not fulfill all required outcomes and integrity checks.")
	}
	// No edits and no verification = empty attempt. Read-only agent explore
	// must not look like mid-Weak skill (was ~247 for "hello" + file reads).
	emptyAttempt := signals.isThinAttempt()
	if (completion.Status == CompletionFailed || completion.Status == CompletionUnverified) && emptyAttempt {
		capTo("thin_failed", "Empty attempt", ThinFailedScoreCap,
			"No workspace edits and no verification — an explore-only session is not credited as AI skill.")
	}

	dirQ := directionQuality(signals)
	weakDir := weakDirection(signals, ch.Difficulty, ch.Role)
	criticalDelegation := isCriticalDelegation(signals)

	// Critical delegation is not a weak attempt — collapse the score near zero
	// so it cannot look like an ordinary Weak/Developing result.
	if criticalDelegation {
		capTo("critical_delegation", "Critical delegation", CriticalDelegationScoreCap,
			"The brief was handed to the agent verbatim with no original direction and effectively no verification. That is task handoff, not a skill band.")
	} else if signals.briefDumpHeavy {
		// --- Delegation penalty: brief-dump sessions get a hard score ceiling ---
		capTo("delegation", "Delegation", DelegationScoreCap,
			"The session was driven by pasting the challenge brief rather than restating the task, sequencing it, and adding constraints.")
	} else if signals.briefEchoPrompts > 0 && signals.briefEchoPrompts*2 >= signals.promptCount {
		capTo("brief_echo", "Heavy brief echo", DelegationScoreCap+30,
			"At least half of the prompts were mostly the brief pasted back, which limits the evidence of original direction.")
	}

	// --- Anti-gaming cap: if the candidate passed everything but only used ---
	// one or two giant pastes with zero verification, cap aggressively.
	if !criticalDelegation && completion.Status != CompletionFailed && signals.largePastes >= signals.promptCount && signals.promptCount <= 2 && signals.previewCount <= 1 && !signals.hasNonVisualVerification() {
		capTo("barely_passed", "Minimal engagement", BarelyPassedScoreCap,
			"The checks passed, but the whole session was one or two large pastes with no verification before submitting.")
	}

	// Weak directing cannot look Proficient+ even when checks are green.
	if !criticalDelegation && weakDir {
		capTo("weak_direction", "Weak direction", WeakDirectionScoreCap,
			"The directing was too thin — vague prompts, low specificity, or too little verification between turns — to read as Proficient.")
	}

	// Candidate-facing dimensions: omit zero-weight dims for this role.
	reportDims := map[string]int{}
	for k := range active {
		if v, ok := dimBases[k]; ok {
			reportDims[k] = v
		}
	}
	// Critical handoff / empty attempt: collapse every displayed dimension so
	// the chart cannot read as an ordinary Weak attempt with mid-range bars.
	if criticalDelegation || (emptyAttempt && (completion.Status == CompletionFailed || completion.Status == CompletionUnverified)) {
		for k, v := range reportDims {
			if v > 20 {
				reportDims[k] = 20
			}
		}
	}

	moments := buildKeyMoments(signals, completion, ch.Difficulty, ch.Role)
	timeline, timelineDur := buildTimeline(events, run)
	timeline, turns, mix := enrichTimelinePlayback(timeline, timelineDur, ch.Brief, ch.Role)
	moments = linkKeyMoments(moments, timeline, turns)
	stats := signals.stats(run, ch.Difficulty, completion)
	if stats != nil {
		stats.DirectionQuality = dirQ
		stats.WeakDirection = weakDir
	}

	return &Score{
		Total:                total,
		Percentile:           0,
		Dimensions:           reportDims,
		ActiveWeights:        active,
		KeyMoments:           moments,
		Completion:           completion,
		DifficultyMultiplier: 1,
		Stats:                stats,
		AppliedCap:           appliedCap,
		Timeline:             timeline,
		TimelineTurns:        turns,
		TimelineMix:          mix,
		TimelineDurationSec:  timelineDur,
		ScoringModelVersion:  scoringModelVersion,
		TemplateVersion:      templateVersion,
		CalibrationStatus:    ch.CalibrationStatus,
	}, nil
}

// EnrichRunWithAIJudge runs the LLM judge over an already-submitted run and,
// if it produces insights, persists them into the stored score. Intended to be
// called in a background goroutine after submit — the user is never blocked on
// it. Returns the updated score (or nil when nothing changed).
func EnrichRunWithAIJudge(runID string) *Score {
	run, err := GetRunByID(runID)
	if err != nil || run == nil || run.Score == nil {
		return nil
	}
	ch, err := GetChallenge(run.ChallengeID)
	if err != nil {
		return nil
	}
	events, err := ListEvents(run.ID)
	if err != nil {
		return nil
	}
	signals := extractSignals(events, run, ch.Brief)

	insights := runAIJudge(run, ch, signals, run.Score.Dimensions, run.Score.Completion)
	if insights == nil {
		return nil
	}

	score := run.Score
	score.AIInsights = insights
	if err := UpdateRunScore(run.ID, score); err != nil {
		return nil
	}
	return score
}

type signals struct {
	promptCount       int
	previewCount      int
	tabSwitches       int
	toolNames         map[string]int
	lintErrors        int
	lintClean         int
	readBeforeEdit    bool
	exploredFirst     bool // read/list tools ran before the first edit
	hasRecovery       bool
	agentErrors       int // raw agent error events (not evidence of skilled recovery)
	editCount         int // write/edit/patch tool calls
	avgPromptLen      int
	specificPrompts   int
	contextualPrompts int // prompts that reference files, errors, or observed behavior
	vaguePrompts      int // ultra-short "do it again" style prompts
	blindRetries      int // similar consecutive prompts without checking anything between
	verifiedBetween   int // prompts preceded by a preview/read since the last prompt
	plannedOpening    bool
	promptTexts       []string
	toolCallCount     int
	durationMinutes   int
	totalTokens       int  // LLM tokens consumed across all agent requests
	tokensEstimated   bool // any of the usage figures were estimated, not API-reported
	briefEchoPrompts  int  // prompts that are mostly a copy of the challenge brief
	briefDumpHeavy    bool // majority of prompts (or the opening) are brief dumps
	largePastes       int  // large pastes into the prompt box (paste telemetry)
	planReviewed      int
	planEdited        int
	planApproved      int
	planRevised       int
	candidateActions  int
	filesOpened       int
	manualFileChanges int
	clipboardActions  int
	terminalCommands  int
	planChanges       int
	attachmentsAdded  int
}

// isThinAttempt is true when the candidate never mutated the workspace and
// never verified output. Read-only explore tools do NOT count as real work —
// otherwise "hello" + list_dir scores like a mid-Weak attempt.
func (s signals) isThinAttempt() bool {
	return s.editCount == 0 && s.manualFileChanges == 0 && s.previewCount == 0 && !s.hasNonVisualVerification()
}

func (s signals) stats(run *Run, difficulty string, completion CompletionResult) *SessionStats {
	st := &SessionStats{
		PromptCount:         s.promptCount,
		PreviewCount:        s.previewCount,
		ToolCallCount:       s.toolCallCount,
		EditCount:           s.editCount,
		TabSwitches:         s.tabSwitches,
		BlindRetries:        s.blindRetries,
		DurationMinutes:     s.durationMinutes,
		TokensUsed:          s.totalTokens,
		TokensEstimated:     s.tokensEstimated,
		BriefEchoPrompts:    s.briefEchoPrompts,
		ToolDiversity:       len(s.toolNames),
		LintClean:           s.lintClean,
		LintErrors:          s.lintErrors,
		HasRecovery:         s.hasRecovery,
		PlanApproved:        s.planApproved > 0,
		PlanEdited:          s.planEdited > 0,
		PlanRevised:         s.planRevised > 0,
		LargePastes:         s.largePastes,
		BriefDumpHeavy:      s.briefDumpHeavy,
		DelegationRisk:      computeDelegationRisk(s, runRole(run)),
		AntiPatterns:        computeAntiPatterns(s, completion, runRole(run)),
		CandidateActions:    s.candidateActions,
		FilesOpened:         s.filesOpened,
		ManualFileChanges:   s.manualFileChanges,
		ClipboardActions:    s.clipboardActions,
		TerminalCommands:    s.terminalCommands,
		PlanChanges:         s.planChanges,
		AttachmentsAdded:    s.attachmentsAdded,
		VerificationActions: s.verificationActions(),
	}
	if s.promptCount > 0 {
		// Candidate verification only: previews you opened + terminal commands
		// you ran. Agent tool calls (including run_command) must not inflate
		// this — otherwise a brief-dump session can show "100% verification"
		// while Verification scores 0.
		verifyHits := s.previewCount + s.terminalCommands
		st.VerificationRate = float64(verifyHits) / float64(s.promptCount)
		if st.VerificationRate > 1 {
			st.VerificationRate = 1
		}
		if s.totalTokens > 0 {
			st.TokensPerPrompt = s.totalTokens / s.promptCount
		}
	}
	if run != nil {
		st.TimeLimitMinutes = run.TimeLimitMinutes
		if difficulty == "" {
			difficulty = run.Difficulty
		}
	}
	soft, _ := tokenBudgets(difficulty)
	st.TokenBudget = soft
	st.TokenBand, st.TokenEfficiency = tokenEconomy(s, difficulty, completion)
	return st
}

// tokenBudgets returns soft (expected) and hard (excessive) token budgets for a
// challenge difficulty. Soft is the healthy collaboration envelope; hard is where
// thrashing / unfocused context clearly wastes AI capacity.
func tokenBudgets(difficulty string) (soft, hard int) {
	switch strings.ToLower(strings.TrimSpace(difficulty)) {
	case "entry":
		return 80_000, 160_000
	case "senior":
		return 180_000, 320_000
	case "expert":
		return 220_000, 400_000
	default: // mid
		return 120_000, 240_000
	}
}

// tokenEconomy rates how economically the candidate used LLM capacity for the
// outcome. Lean spend with real work scores high; dump/thrash spend scores low.
// Band is for report copy; efficiency is 0–100.
func tokenEconomy(s signals, difficulty string, completion CompletionResult) (band string, efficiency int) {
	if s.totalTokens <= 0 {
		return "unavailable", 0
	}
	soft, hard := tokenBudgets(difficulty)
	worked := s.editCount > 0
	ratio := float64(s.totalTokens) / float64(soft)

	switch {
	case !worked && s.totalTokens < soft/4:
		band, efficiency = "unavailable", 20
	case s.briefDumpHeavy && ratio >= 0.8:
		band, efficiency = "excessive", 25
	case s.totalTokens > hard:
		band, efficiency = "excessive", 20
	case ratio > 1.75:
		band, efficiency = "excessive", 30
	case ratio > 1.0:
		band, efficiency = "heavy", 50
	case ratio > 0.55:
		band, efficiency = "typical", 75
	default:
		band, efficiency = "lean", 92
	}

	// Outcome adjustments — economy only matters when direction produced work.
	if completion.Status == CompletionFailed || completion.Status == CompletionUnverified {
		efficiency = max(10, efficiency-15)
	} else if completion.Status == CompletionPassed && worked && ratio <= 1.0 {
		efficiency = min(100, efficiency+5)
	}
	if s.briefEchoPrompts > 0 {
		efficiency = max(10, efficiency-10)
	}
	// Very high tokens-per-prompt often means dumping huge context each turn.
	if s.promptCount > 0 {
		per := s.totalTokens / s.promptCount
		if per > 60_000 {
			efficiency = max(10, efficiency-12)
			if band == "lean" || band == "typical" {
				band = "heavy"
			}
		}
	}
	return band, min(100, max(0, efficiency))
}

func extractSignals(events []TelemetryEvent, run *Run, brief string) signals {
	s := signals{toolNames: make(map[string]int)}
	var genuineLen, genuineCount int
	sawRead := false
	sawEdit := false

	// Sequence-aware state for blind-retry / verification detection.
	var lastPromptText string
	checkedSinceLastPrompt := true // first prompt is never a "blind retry"

	for _, ev := range events {
		if actor, _ := ev.Payload["actor"].(string); actor == "candidate" {
			s.candidateActions++
		}
		switch ev.EventType {
		case "prompt_sent":
			text, _ := ev.Payload["text"].(string)
			s.promptCount++
			s.promptTexts = append(s.promptTexts, text)

			// A prompt that is mostly the brief pasted back is not evidence
			// of prompt skill — don't let it earn specificity/context/length
			// credit, and track it as a gaming signal.
			echo := isBriefEcho(text, brief)
			if echo {
				s.briefEchoPrompts++
			} else {
				genuineLen += len(text)
				genuineCount++
				if isSpecificPrompt(text, brief) {
					s.specificPrompts++
				}
				if isContextualPrompt(text) {
					s.contextualPrompts++
				}
				if s.promptCount == 1 && looksPlanned(text) {
					s.plannedOpening = true
				}
			}
			if isVaguePrompt(text) {
				s.vaguePrompts++
			}
			if lastPromptText != "" {
				if checkedSinceLastPrompt {
					s.verifiedBetween++
				} else if promptSimilarity(lastPromptText, text) > 0.55 {
					s.blindRetries++
				}
			}
			lastPromptText = text
			checkedSinceLastPrompt = false
		case "preview_opened":
			s.previewCount++
			checkedSinceLastPrompt = true
		case "tab_switch":
			s.tabSwitches++
		case "paste_detected":
			s.clipboardActions++
			if length, ok := ev.Payload["length"].(float64); ok && length > 300 {
				s.largePastes++
			}
		case "token_usage":
			if total, ok := ev.Payload["totalTokens"].(float64); ok {
				s.totalTokens += int(total)
			}
			if est, ok := ev.Payload["estimated"].(bool); ok && est {
				s.tokensEstimated = true
			}
		case "tool_called":
			name, _ := ev.Payload["name"].(string)
			s.toolNames[name]++
			s.toolCallCount++
			if isReadTool(name) {
				sawRead = true
				checkedSinceLastPrompt = true
				if !sawEdit {
					s.exploredFirst = true
				}
			}
			if isEditTool(name) {
				sawEdit = true
				s.editCount++
				if sawRead {
					s.readBeforeEdit = true
				}
			}
			if name == "run_command" {
				// Agent shell/tests are verification for non-UI tracks.
				checkedSinceLastPrompt = true
			}
		case "lint_result":
			if passed, ok := ev.Payload["clean"].(bool); ok {
				if passed {
					s.lintClean++
					// Clean lint after prior errors is real recovery evidence.
					if s.lintErrors > 0 {
						s.hasRecovery = true
					}
				} else {
					s.lintErrors++
				}
			}
		case "agent_error":
			s.agentErrors++
		case "recovery":
			// Legacy telemetry: only count as recovery when paired with later success signals.
			// Prefer lint-clean-after-error (above). Keep flag for older runs that also edited.
			if s.editCount > 0 || s.lintClean > 0 {
				s.hasRecovery = true
			}
		case "plan_reviewed":
			s.planReviewed++
		case "plan_edited":
			s.planEdited++
			s.planChanges++
		case "plan_approved":
			s.planApproved++
		case "plan_revised":
			s.planRevised++
			s.planChanges++
		case "file_opened":
			s.filesOpened++
		case "file_saved", "file_created", "file_deleted", "file_renamed", "file_copied", "file_moved":
			s.manualFileChanges++
		case "content_copied":
			s.clipboardActions++
		case "file_copy_staged", "file_cut_staged":
			// Staged only — do not count as a completed clipboard action.
		case "terminal_command":
			s.terminalCommands++
			checkedSinceLastPrompt = true
		case "command_decision":
			// Approving/running a shell command is an active verification step.
			if approved, _ := ev.Payload["approved"].(bool); approved {
				checkedSinceLastPrompt = true
			}
		case "attachment_added":
			s.attachmentsAdded++
		}
	}

	// Also pull agent event rounds from SQLite for tool diversity / gap-fill.
	if run.AgentID != "" {
		_, _, evRounds, err := store.LoadAgent(run.SessionID, run.AgentID)
		if err == nil {
			agentToolCalls := 0
			agentEdits := 0
			agentLintClean := 0
			agentErrors := 0
			agentToolNames := map[string]int{}
			agentSawRead := false
			agentSawEdit := false
			agentExploredFirst := false
			for _, round := range evRounds {
				for _, e := range round {
					if e.Type == "tool_call" {
						agentToolNames[e.Name]++
						agentToolCalls++
						if isEditTool(e.Name) {
							agentEdits++
							agentSawEdit = true
						}
						if isReadTool(e.Name) {
							agentSawRead = true
							if !agentSawEdit {
								agentExploredFirst = true
							}
						}
					}
					if e.Type == "lint" && e.Error == "" {
						agentLintClean++
					}
					if e.Type == "error" {
						agentErrors++
					}
				}
			}
			// Prefer assessment telemetry counts; use agent stream only to fill gaps.
			if s.toolCallCount == 0 {
				s.toolCallCount = agentToolCalls
				for name, n := range agentToolNames {
					s.toolNames[name] += n
				}
				if agentExploredFirst {
					s.exploredFirst = true
				}
				if agentSawRead && agentSawEdit {
					s.readBeforeEdit = true
				}
			}
			if s.editCount == 0 {
				s.editCount = agentEdits
			}
			if s.lintClean == 0 {
				s.lintClean = agentLintClean
			}
			if s.agentErrors == 0 {
				s.agentErrors = agentErrors
			}
		}
	}

	// Average length over genuine (non-echo) prompts only, so pasting the
	// brief can't inflate the "detailed prompts" signal.
	if genuineCount > 0 {
		s.avgPromptLen = genuineLen / genuineCount
	}
	// Heavy brief-dump sessions: most prompts are echoes, or the only prompts are dumps.
	if s.promptCount > 0 && s.briefEchoPrompts*2 >= s.promptCount {
		s.briefDumpHeavy = true
	}
	if s.promptCount > 0 && s.briefEchoPrompts == s.promptCount {
		s.briefDumpHeavy = true
	}
	if run != nil {
		end := time.Now().UTC()
		if run.SubmittedAt != nil {
			end = *run.SubmittedAt
		}
		if !run.StartedAt.IsZero() && end.After(run.StartedAt) {
			elapsed := end.Sub(run.StartedAt)
			s.durationMinutes = int(elapsed.Minutes())
			// Keep at least 1s so evidence-gate floors can fire on sub-minute sessions.
			if secs := int(elapsed.Seconds()); secs > 0 {
				if s.durationMinutes == 0 {
					s.durationMinutes = 1
				}
			}
		}
	}
	return s
}

// promptSimilarity is the Jaccard similarity of the two prompts' word sets.
func promptSimilarity(a, b string) float64 {
	setA := wordSet(a)
	setB := wordSet(b)
	if len(setA) == 0 || len(setB) == 0 {
		return 0
	}
	inter := 0
	for w := range setA {
		if setB[w] {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func wordSet(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(strings.ToLower(text)) {
		w = strings.Trim(w, ".,!?:;\"'()[]{}")
		if len(w) > 2 {
			out[w] = true
		}
	}
	return out
}

// isContextualPrompt detects prompts grounded in the actual project: file
// names, error text, or references to something the candidate observed.
func isContextualPrompt(text string) bool {
	t := strings.ToLower(text)
	patterns := []string{
		".js", ".ts", ".tsx", ".jsx", ".html", ".css", ".md", ".py", ".json",
		"error", "console", "traceback", "stack", "line ",
		"function", "the preview", "i see", "i tested", "when i click",
		"it shows", "it renders", "still broken", "instead of", "regression",
		"failing", "undefined", "null", "nan", "`",
	}
	for _, p := range patterns {
		if strings.Contains(t, p) {
			return true
		}
	}
	return false
}

// isVaguePrompt flags low-effort direction ("fix it", "try again", "continue").
func isVaguePrompt(text string) bool {
	t := strings.TrimSpace(strings.ToLower(text))
	if t == "" {
		return true
	}
	words := strings.Fields(t)
	if len(words) == 0 {
		return true
	}
	if len(words) < 4 {
		return true
	}

	vaguePhrases := []string{
		"fix it",
		"fix this",
		"fix that",
		"fix the bugs",
		"fix the bug",
		"make it better",
		"make it work",
		"try again",
		"do it again",
		"keep going",
		"continue",
		"continue please",
		"go ahead",
		"do the rest",
		"finish it",
		"finish this",
		"looks good",
		"looks fine",
		"lgtm",
		"please fix",
		"please continue",
		"do it",
		"build it",
		"implement it",
		"same again",
		"one more time",
		"just do it",
		"you know what to do",
	}
	for _, p := range vaguePhrases {
		if t == p || strings.HasPrefix(t, p+" ") || strings.HasSuffix(t, " "+p) {
			return true
		}
	}

	// Short, ungrounded prompts are low-effort (file/error context exempts them).
	if len(words) < 6 && !isContextualPrompt(text) {
		return true
	}
	return false
}

// isBriefEcho reports whether a prompt is substantially a copy (or near-copy)
// of the challenge brief. Catches verbatim dumps, light paraphrases, and
// "brief + filler" dilution that the old containment-only check missed.
func isBriefEcho(text, brief string) bool {
	brief = strings.TrimSpace(brief)
	text = strings.TrimSpace(text)
	if brief == "" || text == "" {
		return false
	}
	briefWords := wordSet(brief)
	promptWords := wordSet(text)
	if len(briefWords) < 15 || len(promptWords) < 20 {
		return false
	}

	overlap := 0
	for w := range promptWords {
		if briefWords[w] {
			overlap++
		}
	}
	containment := float64(overlap) / float64(len(promptWords)) // prompt ⊆ brief
	coverage := float64(overlap) / float64(len(briefWords))     // brief ⊆ prompt
	jaccard := 0.0
	union := len(promptWords) + len(briefWords) - overlap
	if union > 0 {
		jaccard = float64(overlap) / float64(union)
	}

	// Length ratio: pasted briefs are usually a large fraction of the brief size.
	lenRatio := float64(len(text)) / float64(len(brief))

	switch {
	// Classic verbatim / near-verbatim dump.
	case len(promptWords) >= 25 && containment > 0.75:
		return true
	// Most of the brief appears inside the prompt (paraphrase / reorder).
	case coverage > 0.55 && len(promptWords) >= 25:
		return true
	// Prompt is roughly brief-sized and shares a large vocabulary.
	case lenRatio >= 0.55 && lenRatio <= 1.8 && jaccard > 0.40 && coverage > 0.40:
		return true
	// Dilution: long prompt that still covers a large chunk of the brief.
	case len(promptWords) >= 40 && coverage > 0.45 && containment > 0.50:
		return true
	default:
		return false
	}
}

// looksPlanned detects an opening prompt that shows decomposition intent.
func looksPlanned(text string) bool {
	t := strings.ToLower(text)
	markers := []string{"first", "step 1", "1.", "start by", "then", "before", "plan", "let's begin", "explore"}
	hits := 0
	for _, m := range markers {
		if strings.Contains(t, m) {
			hits++
		}
	}
	// A single incidental "then" inside a pasted brief is not planning.
	return hits >= 2 || (hits == 1 && (strings.Contains(t, "step 1") || strings.Contains(t, "start by") || strings.Contains(t, "let's begin")))
}

// directionQuality scores how well the candidate directed the agent (0–100).
func directionQuality(s signals) int {
	q := 35
	if s.promptCount <= 0 {
		return 10
	}
	specificRate := float64(s.specificPrompts) / float64(s.promptCount)
	contextualRate := float64(s.contextualPrompts) / float64(s.promptCount)
	vagueRate := float64(s.vaguePrompts) / float64(s.promptCount)
	echoRate := float64(s.briefEchoPrompts) / float64(s.promptCount)
	verifyRate := float64(s.verificationActions()) / float64(s.promptCount)

	q += int(specificRate * 30)
	q += int(contextualRate * 25)
	q -= int(vagueRate * 35)
	q -= int(echoRate * 40)
	if verifyRate > 1 {
		verifyRate = 1
	}
	q += int(verifyRate * 20)
	q -= min(20, s.blindRetries*6)

	if s.briefDumpHeavy {
		q = min(q, 25)
	}
	if !s.briefDumpHeavy && s.planApproved > 0 {
		q += 8
		if s.planEdited > 0 {
			q += 5
		}
	} else if s.plannedOpening && s.briefEchoPrompts == 0 {
		q += 5
	}
	return min(100, max(0, q))
}

// weakDirection is true when the session lacks credible AI directing skill.
// role selects the track's verification floor — see verificationFloor.
func weakDirection(s signals, difficulty, role string) bool {
	if s.briefDumpHeavy {
		return true
	}
	if s.promptCount == 0 {
		return true
	}
	if s.briefEchoPrompts > 0 && s.briefEchoPrompts*2 >= s.promptCount {
		return true
	}
	if s.vaguePrompts > 0 && s.vaguePrompts*2 >= s.promptCount {
		return true
	}

	directed := s.specificPrompts + s.contextualPrompts
	if directed == 0 {
		return true
	}
	if float64(directed)/float64(s.promptCount) < 0.25 && s.vaguePrompts > 0 {
		return true
	}

	// Multi-prompt sessions with almost no verification are not directed work.
	if s.promptCount >= 2 && s.verificationActions() == 0 && s.verifiedBetween == 0 {
		return true
	}
	if s.promptCount >= 3 && float64(s.verificationActions())/float64(s.promptCount) < verificationFloor(role) && s.verifiedBetween == 0 {
		return true
	}

	minP := minPromptsForLevel(difficulty)
	planEngaged := s.planApproved > 0 || s.planRevised > 0 || s.plannedOpening
	if s.promptCount < minP && !planEngaged && s.contextualPrompts == 0 {
		return true
	}

	return directionQuality(s) < 45
}

func scoreDimensionBases(s signals, completion CompletionResult, difficulty string) map[string]int {
	dims := map[string]int{}
	thin := s.isThinAttempt()
	// Real work means the candidate (via the agent) mutated the workspace.
	// Read/list/grep alone must not unlock iteration or decomposition floors.
	worked := s.editCount > 0
	dirQ := directionQuality(s)

	// --- Output quality: objective completion + lint hygiene ---
	// Starter projects often already pass some checks — only credit progress
	// when the candidate actually mutated the workspace (or fully passed).
	outputBase := 25
	passedN, totalN := completion.OutcomePassed, completion.OutcomeTotal
	// Legacy and synthetic results may not carry the v4 outcome counters.
	if totalN == 0 {
		for _, c := range completion.Checks {
			if c.Kind == "integrity" {
				continue
			}
			totalN++
			if c.Passed {
				passedN++
			}
		}
	}
	switch completion.Status {
	case CompletionPassed:
		if totalN > 0 && passedN == totalN {
			outputBase = 155
		} else if totalN > 0 {
			outputBase = 25 + (passedN*130)/totalN
		} else if completion.Passed {
			outputBase = 155
		}
	case CompletionPassedWithFlag:
		if totalN > 0 {
			outputBase = 25 + (passedN*90)/totalN
		} else {
			outputBase = 100
		}
	case CompletionUnverified:
		outputBase = 35
	default: // failed
		if !worked {
			// Idle / explore-only / no-edit attempts: no starter partial credit.
			outputBase = 5
		} else if totalN > 0 {
			outputBase = 25 + (passedN*90)/totalN
		}
	}
	if worked && s.lintClean > 0 && s.lintErrors == 0 {
		outputBase = min(200, outputBase+20)
	}
	// Delivery alone must not look Elite when directing was weak.
	if completion.Status == CompletionPassed || completion.Status == CompletionPassedWithFlag {
		switch {
		case dirQ < 40:
			outputBase = int(float64(outputBase) * 0.45)
		case dirQ < 55:
			outputBase = int(float64(outputBase) * 0.65)
		case dirQ < 70:
			outputBase = int(float64(outputBase) * 0.85)
		}
		// A green result the candidate never looked at is a claim, not evidence.
		if s.verificationActions() == 0 {
			outputBase = min(outputBase, 90)
		}
	}
	dims["outputQuality"] = clampDim(outputBase)

	// --- Verification: did they check output before re-prompting? ---
	verifyRate := 0.0
	if s.promptCount > 0 {
		verifyRate = float64(s.verificationActions()) / float64(s.promptCount)
		if verifyRate > 1 {
			verifyRate = 1
		}
	}
	verifyScore := int(verifyRate * 120)
	if s.promptCount > 1 {
		// Reward the habit of checking between turns, not just total opens.
		verifiedRate := float64(s.verifiedBetween) / float64(s.promptCount-1)
		verifyScore += int(verifiedRate * 45)
	}
	// Top credit requires a sustained habit, not one check late in the session.
	if verifyRate >= 0.6 && s.verifiedBetween >= 2 {
		verifyScore = min(200, verifyScore+15)
	}
	verifyScore -= s.blindRetries * 25
	if s.verificationActions() == 0 {
		verifyScore = min(verifyScore, 20)
	}
	dims["verificationBehavior"] = clampDim(verifyScore)

	// --- Iteration efficiency: directness only counts when work happened ---
	// Brief-dump sessions must not look "efficient" just because one paste
	// made the agent do everything. Verified short paths earn efficiency.
	iterScore := 30
	if s.promptCount == 0 {
		iterScore = 15
	} else if worked {
		iterScore = 85
		if s.verifiedBetween > 0 || verifyRate >= 0.4 {
			iterScore = 125
		}
		if s.promptCount <= 4 && (s.verifiedBetween >= 2 || verifyRate >= 0.6) && dirQ >= 65 {
			iterScore = 160
		}
		if s.promptCount > 4 {
			iterScore = max(40, iterScore-(s.promptCount-4)*12)
		}
		// Efficient only if completion progressed or criteria passed.
		if completion.Status == CompletionFailed && passedN == 0 {
			iterScore = min(iterScore, 55)
		}
	} else {
		// Prompts without edits is low engagement, not efficiency.
		iterScore = 25
		if s.vaguePrompts > 0 && s.vaguePrompts >= s.promptCount {
			iterScore = 8
		}
		if thin {
			iterScore = min(iterScore, 12)
		}
	}
	iterScore -= s.blindRetries * 10
	softBudget, hardBudget := tokenBudgets(difficulty)
	if s.totalTokens > hardBudget {
		iterScore -= 35
	} else if softBudget > 0 && s.totalTokens > softBudget {
		over := float64(s.totalTokens-softBudget) / float64(hardBudget-softBudget)
		iterScore -= 10 + int(over*20)
	}
	if s.promptCount > 0 && s.totalTokens/s.promptCount > 60_000 {
		iterScore -= 12
	}
	if s.briefDumpHeavy {
		iterScore = min(iterScore, 40)
	} else if s.briefEchoPrompts > 0 {
		iterScore = min(iterScore, 70)
		iterScore -= s.briefEchoPrompts * 15
	}
	if s.largePastes > 0 && s.briefEchoPrompts > 0 {
		iterScore = min(iterScore, 60)
	}
	if dirQ < 45 {
		iterScore = min(iterScore, 70)
	} else if dirQ < 60 {
		iterScore = min(iterScore, 110)
	}
	if thin {
		iterScore = min(iterScore, 20)
	}
	dims["iterationEfficiency"] = clampDim(iterScore)

	// --- Prompt quality: specificity, context grounding, low vagueness ---
	promptScore := 20
	if s.avgPromptLen > 80 {
		promptScore += 15
	}
	if s.avgPromptLen > 200 {
		promptScore += 10
	}
	if s.promptCount > 0 {
		promptScore += (s.specificPrompts * 55) / s.promptCount
		promptScore += (s.contextualPrompts * 45) / s.promptCount
		promptScore -= (s.vaguePrompts * 65) / s.promptCount
		promptScore -= (s.briefEchoPrompts * 95) / s.promptCount
	}
	if s.briefDumpHeavy {
		promptScore = min(promptScore, 30)
	} else if s.briefEchoPrompts > 0 {
		promptScore = min(promptScore, 60)
	}
	if s.largePastes > 0 {
		promptScore -= min(60, s.largePastes*25)
	}
	if thin {
		promptScore = min(promptScore, 18)
	}
	dims["promptQuality"] = clampDim(promptScore)

	// --- Decomposition: tool range, explore-before-edit, planned opening, plan review ---
	diversity := len(s.toolNames)
	decompScore := 20
	if worked {
		decompScore = 40 + min(55, diversity*11)
		if s.readBeforeEdit {
			decompScore += 25
		}
		if s.exploredFirst {
			decompScore += 20
		}
	} else if !thin && diversity > 0 {
		// Non-empty sessions with tools but no edits yet — modest credit only.
		decompScore = 25 + min(20, diversity*5)
	}
	if worked && s.plannedOpening && !s.briefDumpHeavy && s.briefEchoPrompts == 0 {
		decompScore += 20
	}
	if s.planApproved > 0 && !s.briefDumpHeavy {
		decompScore += 30
		if s.planEdited > 0 {
			decompScore += 18
		}
	} else if s.planApproved > 0 && s.briefDumpHeavy {
		decompScore += 5
	} else if s.planReviewed > 0 && s.planRevised > 0 {
		decompScore += 12
	}
	if s.briefDumpHeavy {
		decompScore = min(decompScore, 55)
	}
	if dirQ < 45 {
		decompScore = min(decompScore, 75)
	} else if dirQ < 60 {
		decompScore = min(decompScore, 110)
	}
	if thin {
		decompScore = min(decompScore, 12)
	}
	dims["taskDecomposition"] = clampDim(decompScore)

	// --- Recovery: only reward diagnosed fix after breakage — not raw agent errors ---
	recoveryScore := 20 // quiet sessions don't earn a free mid-band
	if worked && s.agentErrors == 0 && s.lintErrors == 0 {
		recoveryScore = 30
	}
	if s.agentErrors > 0 || s.lintErrors > 0 {
		recoveryScore = 15
	}
	if s.hasRecovery {
		recoveryScore = 130
	}
	if s.lintErrors > 0 && s.lintClean > s.lintErrors {
		recoveryScore = max(recoveryScore, 140)
	}
	if thin && !s.hasRecovery {
		recoveryScore = min(recoveryScore, 8)
	}
	recoveryScore -= s.blindRetries * 18
	dims["recoveryDebugging"] = clampDim(recoveryScore)

	return dims
}

func clampDim(v int) int {
	if v < 0 {
		return 0
	}
	if v > 200 {
		return 200
	}
	return v
}

func applyWeights(bases map[string]int, w ScoringWeights) map[string]int {
	weighted := map[string]int{}
	weighted["outputQuality"] = int(float64(bases["outputQuality"]) * w.OutputQuality * 5)
	weighted["verificationBehavior"] = int(float64(bases["verificationBehavior"]) * w.VerificationBehavior * 5)
	weighted["iterationEfficiency"] = int(float64(bases["iterationEfficiency"]) * w.IterationEfficiency * 5)
	weighted["promptQuality"] = int(float64(bases["promptQuality"]) * w.PromptQuality * 5)
	weighted["taskDecomposition"] = int(float64(bases["taskDecomposition"]) * w.TaskDecomposition * 5)
	weighted["recoveryDebugging"] = int(float64(bases["recoveryDebugging"]) * w.RecoveryDebugging * 5)
	return weighted
}

func activeWeightsMap(w ScoringWeights) map[string]float64 {
	all := map[string]float64{
		"outputQuality":        w.OutputQuality,
		"verificationBehavior": w.VerificationBehavior,
		"iterationEfficiency":  w.IterationEfficiency,
		"promptQuality":        w.PromptQuality,
		"taskDecomposition":    w.TaskDecomposition,
		"recoveryDebugging":    w.RecoveryDebugging,
	}
	out := map[string]float64{}
	for k, v := range all {
		if v > 0 {
			out[k] = v
		}
	}
	return out
}

func applyEvidenceGate(raw CompletionResult, s signals, ch Challenge) CompletionResult {
	out := raw
	budgetSec := ch.TimeLimitMinutes * 60
	if budgetSec <= 0 {
		budgetSec = 30 * 60
	}
	durationSec := s.durationMinutes * 60
	out.Evidence = EvidenceGate{
		PromptCount:   s.promptCount,
		PreviewCount:  s.previewCount,
		DurationSec:   durationSec,
		TimeBudgetSec: budgetSec,
	}

	if !raw.Passed {
		out.Status = CompletionFailed
		out.Passed = false
		out.Message = "Some completion criteria were not met"
		for i := range out.Checks {
			if out.Checks[i].Passed {
				out.Checks[i].Status = "met"
			} else {
				out.Checks[i].Status = "unmet"
			}
		}
		return out
	}

	minPrompts := minPromptsForLevel(ch.Difficulty)
	timeFloor := int(float64(budgetSec) * 0.15)
	tooFastThin := durationSec > 0 && durationSec < timeFloor && s.promptCount < minPrompts
	noProcess := s.promptCount == 0 && s.previewCount == 0
	// Brief-only "direction" is not credible AI collaboration evidence.
	briefOnly := s.promptCount > 0 && s.briefEchoPrompts >= s.promptCount && s.previewCount == 0
	// Dumping the brief then opening preview once is still delegation, not fluency.
	briefDumpDelegation := s.briefDumpHeavy && s.specificPrompts == 0 && s.contextualPrompts == 0
	weakDir := weakDirection(s, ch.Difficulty, ch.Role)
	visualTrack := challengeExpectsLivePreview(ch.Role)
	missingVisualEvidence := visualTrack && s.previewCount == 0
	missingNonVisualEvidence := !visualTrack && !s.hasNonVisualVerification()

	switch {
	case noProcess || tooFastThin || briefOnly || briefDumpDelegation:
		out.Status = CompletionUnverified
		out.Passed = false
		out.Evidence.FloorTriggered = true
		switch {
		case noProcess:
			out.Evidence.Reason = "Criteria met, but no prompts or preview opens — HyperHat has no process evidence to credit as AI skill"
		case briefOnly:
			out.Evidence.Reason = "Only brief-echo prompts with no verification — that is delegation, not demonstrated AI fluency"
		case briefDumpDelegation:
			out.Evidence.Reason = "Session was driven by pasting the challenge brief — restating goals, constraints, and steps in your own words is required for a verified score"
		default:
			out.Evidence.Reason = "Session finished far under the time budget with too little agent direction to trust as skill evidence"
		}
		out.Message = out.Evidence.Reason
		for i := range out.Checks {
			out.Checks[i].Status = "unverified"
		}
	case s.briefEchoPrompts > 0 && s.briefEchoPrompts*2 >= s.promptCount:
		out.Status = CompletionPassedWithFlag
		out.Passed = true
		out.Evidence.Reason = "Heavy brief-paste prompting — score reflects limited original direction even if the agent finished the work"
		out.Message = out.Evidence.Reason
		for i := range out.Checks {
			out.Checks[i].Status = "met"
		}
	case weakDir:
		out.Status = CompletionPassedWithFlag
		out.Passed = true
		out.Evidence.Reason = "Checks passed, but directing was too thin (vague prompts, little verification, or low specificity) for a clean verified pass"
		out.Message = out.Evidence.Reason
		for i := range out.Checks {
			out.Checks[i].Status = "met"
		}
	case missingVisualEvidence:
		out.Status = CompletionPassedWithFlag
		out.Passed = true
		out.Evidence.Reason = "Automated checks passed, but no live preview was opened for this visual task"
		out.Message = out.Evidence.Reason
		for i := range out.Checks {
			out.Checks[i].Status = "met"
		}
	case missingNonVisualEvidence:
		out.Status = CompletionPassedWithFlag
		out.Passed = true
		out.Evidence.Reason = "Automated checks passed, but the session contains no test, terminal, lint, or read-after-edit verification evidence"
		out.Message = out.Evidence.Reason
		for i := range out.Checks {
			out.Checks[i].Status = "met"
		}
	default:
		out.Status = CompletionPassed
		out.Passed = true
		out.Message = "All completion checks passed with process evidence"
		for i := range out.Checks {
			out.Checks[i].Status = "met"
		}
	}
	return out
}

func minPromptsForLevel(difficulty string) int {
	switch strings.ToLower(difficulty) {
	case "entry":
		return 2
	case "mid":
		return 4
	case "senior", "expert":
		return 5
	default:
		return 4
	}
}

func scoreDimensions(s signals, w ScoringWeights, completion CompletionResult, difficulty string) map[string]int {
	bases := scoreDimensionBases(s, completion, difficulty)
	return applyWeights(bases, w)
}

// buildTimeline turns raw telemetry into a scrubber-ready event list with
// full prompt bodies and file paths for the report inspector.
func buildTimeline(events []TelemetryEvent, run *Run) ([]TimelineEvent, int) {
	if run == nil || run.StartedAt.IsZero() {
		return nil, 0
	}
	start := run.StartedAt.UTC()
	end := start
	if run.SubmittedAt != nil {
		end = run.SubmittedAt.UTC()
	}

	out := make([]TimelineEvent, 0, len(events)+2)
	out = append(out, TimelineEvent{
		At:        start,
		OffsetSec: 0,
		Kind:      "session",
		Label:     "Assessment started",
		Actor:     "system",
		Body:      "Session started — Assessment run began",
	})

	promptN := 0
	lastAt := start
	for _, ev := range events {
		at := ev.Timestamp.UTC()
		if at.IsZero() {
			// Keep the event on the scrubber rather than dropping it silently.
			at = lastAt
		}
		if at.Before(start) {
			at = start
		}
		if at.After(end) {
			end = at
		}
		lastAt = at
		offset := int(at.Sub(start).Seconds())
		if offset < 0 {
			offset = 0
		}

		switch ev.EventType {
		case "prompt_sent":
			promptN++
			text, _ := ev.Payload["text"].(string)
			text = strings.TrimSpace(text)
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      "prompt",
				Label:     fmt.Sprintf("Ask %d", promptN),
				Actor:     "candidate",
				Body:      clipTextPreserve(text, 12000),
				Turn:      ev.TurnNumber,
			})
		case "preview_opened":
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      "preview",
				Label:     "Opened live preview",
				Actor:     "candidate",
				Body:      "Live preview was opened to verify the result",
				Turn:      ev.TurnNumber,
			})
		case "diff_viewed":
			path := payloadString(ev.Payload, "path")
			out = append(out, candidateTimelineEvent(at, offset, ev, "explore",
				"Reviewed diff for "+baseOr(path, "file"),
				"Opened the Diff view to inspect agent changes to "+valueOr(path, "a file"),
				nonEmptyStrings(path)))
		case "tool_called":
			name, _ := ev.Payload["name"].(string)
			if name == "" {
				continue
			}
			files := toolPaths(ev.Payload)
			kind := "tool"
			label := humanToolName(name)
			detail := "Ran " + name
			body := ""
			switch {
			case name == "run_command":
				// Prefer "terminal" so the inspector labels this as a command
				// and adjacent shell calls are not coalesced into "Ran run_command".
				kind = "terminal"
				label = "Run command"
				cmd := toolArgString(ev.Payload, "command")
				cwd := toolArgString(ev.Payload, "cwd")
				if cmd != "" {
					body = "$ " + cmd
					if cwd != "" {
						body += "\n\nWorking directory: " + cwd
					}
				} else {
					detail = "Command string was not recorded in tool args"
				}
			case isEditTool(name):
				kind = "edit"
				if len(files) == 1 {
					label = "Edited " + filepath.Base(files[0])
					detail = "Modified " + files[0]
				} else if len(files) > 1 {
					label = fmt.Sprintf("Edited %d files", len(files))
					detail = "Modified " + strings.Join(files, ", ")
				} else {
					label = "Edited files"
					detail = "File edit via " + name
				}
			case isReadTool(name):
				kind = "explore"
				if len(files) == 1 {
					label = "Explored " + filepath.Base(files[0])
					detail = "Read " + files[0]
				} else if len(files) > 1 {
					label = fmt.Sprintf("Explored %d files", len(files))
					detail = "Read " + strings.Join(files, ", ")
				} else {
					label = "Explored codebase"
					detail = "Read via " + name
				}
			default:
				if hint := toolArgHint(ev.Payload); hint != "" {
					detail = hint
				}
			}
			if body == "" {
				body = label + " — " + detail
			}
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      kind,
				Label:     label,
				Actor:     "agent",
				Body:      body,
				Turn:      ev.TurnNumber,
				Files:     files,
				ToolName:  name,
				ToolCount: 1,
			})
		case "token_usage":
			// Token burn is scored via stats, not shown on the scrubber.
			continue
		case "lint_result":
			clean, _ := ev.Payload["clean"].(bool)
			label := "Lint errors"
			detail := "Issues found"
			if clean {
				label = "Lint clean"
				detail = "No lint issues"
			}
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      "lint",
				Label:     label,
				Actor:     "system",
				Body:      label + " — " + detail,
				Turn:      ev.TurnNumber,
			})
		case "recovery":
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      "recovery",
				Label:     "Agent recovery",
				Actor:     "agent",
				Body:      "Recovery / error handled — An error occurred and was handled during the session",
				Turn:      ev.TurnNumber,
			})
		case "tab_switch":
			out = append(out, TimelineEvent{
				At:        at,
				OffsetSec: offset,
				Kind:      "focus",
				Label:     "Left assessment window",
				Actor:     "candidate",
				Body:      "Left the assessment tab — Focus left the assessment window",
				Turn:      ev.TurnNumber,
			})
		case "paste_detected":
			body := fmt.Sprintf("%d characters pasted into %s", payloadInt(ev.Payload, "length"), valueOr(payloadString(ev.Payload, "source"), "Studio"))
			if pasted := payloadString(ev.Payload, "text"); pasted != "" {
				body += "\n\nPasted content:\n" + clipTextPreserve(pasted, 12000)
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "clipboard", "Pasted content", body, nil))
		case "plan_approved":
			out = append(out, candidateTimelineEvent(at, offset, ev, "plan", "Approved implementation plan",
				detailWithContent("Candidate approved the agent plan", planBodyFromPayload(ev.Payload)), nil))
		case "plan_revised":
			out = append(out, candidateTimelineEvent(at, offset, ev, "plan", "Requested plan revisions", planRevisionBody(ev.Payload), nil))
		case "plan_edited":
			out = append(out, candidateTimelineEvent(at, offset, ev, "plan", "Edited plan: "+valueOr(payloadString(ev.Payload, "action"), "updated"),
				detailWithContent("Candidate edited the plan", planBodyFromPayload(ev.Payload)), nil))
		case "plan_reviewed":
			out = append(out, candidateTimelineEvent(at, offset, ev, "plan", "Reviewed implementation plan",
				detailWithContent("Plan presented for candidate review", planBodyFromPayload(ev.Payload)), nil))
		case "file_opened":
			path := payloadString(ev.Payload, "path")
			out = append(out, candidateTimelineEvent(at, offset, ev, "navigate", "Opened "+baseOr(path, "file"),
				"Opened "+path+" from "+valueOr(payloadString(ev.Payload, "source"), "Studio"), nonEmptyStrings(path)))
		case "file_closed":
			path := payloadString(ev.Payload, "path")
			out = append(out, candidateTimelineEvent(at, offset, ev, "navigate", "Closed "+baseOr(path, "file"), "Closed "+path, nonEmptyStrings(path)))
		case "file_saved":
			path := payloadString(ev.Payload, "path")
			out = append(out, candidateTimelineEvent(at, offset, ev, "candidate_edit", "Saved "+baseOr(path, "file"), fileChangeBody(ev.Payload), nonEmptyStrings(path)))
		case "file_created", "file_deleted":
			path := payloadString(ev.Payload, "path")
			verb := "Created"
			if ev.EventType == "file_deleted" {
				verb = "Deleted"
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "candidate_file", verb+" "+baseOr(path, "item"), verb+" "+path, nonEmptyStrings(path)))
		case "file_renamed", "file_copied", "file_moved":
			path, newPath := payloadString(ev.Payload, "path"), payloadString(ev.Payload, "newPath")
			verb := map[string]string{"file_renamed": "Renamed", "file_copied": "Copied", "file_moved": "Moved"}[ev.EventType]
			out = append(out, candidateTimelineEvent(at, offset, ev, "candidate_file", verb+" "+baseOr(path, "item"),
				fmt.Sprintf("%s %s → %s", verb, path, newPath), nonEmptyStrings(path, newPath)))
		case "file_copy_staged", "file_cut_staged":
			path := payloadString(ev.Payload, "path")
			verb := "Staged copy of"
			if ev.EventType == "file_cut_staged" {
				verb = "Staged cut of"
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "clipboard", verb+" "+baseOr(path, "item"),
				verb+" "+path+" (clipboard only — paste not completed yet)", nonEmptyStrings(path)))
		case "content_copied":
			path := payloadString(ev.Payload, "path")
			body := fmt.Sprintf("Copied %d characters from %s", payloadInt(ev.Payload, "length"), valueOr(payloadString(ev.Payload, "source"), "Studio"))
			if copied := payloadString(ev.Payload, "text"); copied != "" {
				body += "\n\nCopied content:\n" + clipTextPreserve(copied, 12000)
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "clipboard", "Copied content", body, nonEmptyStrings(path)))
		case "selection_added_to_chat":
			path := payloadString(ev.Payload, "path")
			body := fmt.Sprintf("Added lines %d–%d from %s to the prompt\n\n%s", payloadInt(ev.Payload, "startLine"), payloadInt(ev.Payload, "endLine"), path, clipTextPreserve(payloadString(ev.Payload, "text"), 12000))
			out = append(out, candidateTimelineEvent(at, offset, ev, "steer", "Added code selection to chat", body, nonEmptyStrings(path)))
		case "quick_edit_requested":
			path := payloadString(ev.Payload, "path")
			body := "Instruction:\n" + payloadString(ev.Payload, "instruction") + "\n\nSelected code:\n" + payloadString(ev.Payload, "selectedText")
			out = append(out, candidateTimelineEvent(at, offset, ev, "steer", "Requested quick edit", clipTextPreserve(body, 12000), nonEmptyStrings(path)))
		case "view_changed":
			to := payloadString(ev.Payload, "to")
			out = append(out, candidateTimelineEvent(at, offset, ev, "navigate", "Opened "+to+" view", fmt.Sprintf("Switched from %s to %s", payloadString(ev.Payload, "from"), to), nonEmptyStrings(payloadString(ev.Payload, "path"))))
		case "terminal_command":
			out = append(out, candidateTimelineEvent(at, offset, ev, "terminal", "Ran terminal command", "$ "+payloadString(ev.Payload, "command")+"\n\nWorking directory: "+payloadString(ev.Payload, "cwd"), nil))
		case "attachment_added":
			path := payloadString(ev.Payload, "path")
			name := valueOr(payloadString(ev.Payload, "name"), baseOr(path, "context"))
			out = append(out, candidateTimelineEvent(at, offset, ev, "attachment", "Attached "+name, "Added context from "+valueOr(payloadString(ev.Payload, "source"), "Studio"), nonEmptyStrings(path)))
		case "agent_thread_created", "agent_thread_switched":
			label := "Created a new agent thread"
			if ev.EventType == "agent_thread_switched" {
				label = "Switched agent thread"
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "navigate", label, valueOr(payloadString(ev.Payload, "title"), label), nil))
		case "command_decision":
			approved, _ := ev.Payload["approved"].(bool)
			auto, _ := ev.Payload["auto"].(bool)
			label := "Rejected agent command"
			if approved && auto {
				label = "Auto-approved agent command"
			} else if approved {
				label = "Approved agent command"
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "steer", label,
				"$ "+payloadString(ev.Payload, "command")+"\n\nWorking directory: "+payloadString(ev.Payload, "cwd"), nil))
		case "agent_stopped":
			out = append(out, candidateTimelineEvent(at, offset, ev, "steer", "Stopped the agent", "Candidate interrupted the active agent run", nil))
		case "conversation_reverted":
			body := "Candidate reverted the conversation and workspace to an earlier turn"
			if prompt := payloadString(ev.Payload, "prompt"); prompt != "" {
				body += "\n\nPrompt restored for editing:\n" + clipTextPreserve(prompt, 12000)
			}
			out = append(out, candidateTimelineEvent(at, offset, ev, "steer", "Reverted to an earlier prompt", body, nil))
		}
	}

	if run.SubmittedAt != nil {
		submitAt := run.SubmittedAt.UTC()
		if submitAt.After(end) {
			end = submitAt
		}
		out = append(out, TimelineEvent{
			At:        submitAt,
			OffsetSec: int(submitAt.Sub(start).Seconds()),
			Kind:      "submit",
			Label:     "Assessment submitted",
			Actor:     "candidate",
			Body:      "Assessment submitted",
		})
	}

	duration := int(end.Sub(start).Seconds())
	if duration < 1 {
		duration = 1
	}
	// Preserve candidate actions in detail while still coalescing dense agent-tool noise.
	out = coalesceTimeline(out, 500)
	return out, duration
}

// coalesceTimeline merges adjacent same-kind tool clips and drops excess
// mid-session noise while always keeping prompts, previews, recoveries, and bookends.
func coalesceTimeline(events []TimelineEvent, maxEvents int) []TimelineEvent {
	if len(events) == 0 {
		return events
	}
	merged := make([]TimelineEvent, 0, len(events))
	for _, ev := range events {
		if n := len(merged); n > 0 {
			prev := &merged[n-1]
			if (ev.Kind == "edit" || ev.Kind == "explore" || ev.Kind == "tool") &&
				prev.Kind == ev.Kind &&
				ev.OffsetSec-prev.OffsetSec <= 8 {
				addCount := ev.ToolCount
				if addCount < 1 {
					addCount = 1
				}
				prev.ToolCount += addCount
				prev.Files = mergeUniqueStrings(prev.Files, ev.Files)
				switch prev.Kind {
				case "edit":
					if len(prev.Files) == 1 {
						prev.Body = "Edited " + filepath.Base(prev.Files[0])
					} else if len(prev.Files) > 1 {
						prev.Body = "Edited " + strings.Join(prev.Files, ", ")
					} else if prev.ToolCount > 1 {
						prev.Body = fmt.Sprintf("Edited files ×%d", prev.ToolCount)
					}
				case "explore":
					if len(prev.Files) == 1 {
						prev.Body = "Explored " + filepath.Base(prev.Files[0])
					} else if len(prev.Files) > 1 {
						prev.Body = "Explored " + strings.Join(prev.Files, ", ")
					} else if prev.ToolCount > 1 {
						prev.Body = fmt.Sprintf("Explored codebase ×%d", prev.ToolCount)
					}
				default:
					if prev.ToolCount > 1 {
						prev.Body = fmt.Sprintf("%s ×%d", humanToolName(prev.ToolName), prev.ToolCount)
					}
				}
				continue
			}
		}
		if ev.ToolCount <= 0 && (ev.Kind == "edit" || ev.Kind == "explore" || ev.Kind == "tool") {
			ev.ToolCount = 1
		}
		merged = append(merged, ev)
	}
	if len(merged) <= maxEvents {
		return merged
	}

	priority := func(ev TimelineEvent) bool {
		if ev.Actor == "candidate" {
			return true
		}
		switch ev.Kind {
		case "session", "submit", "prompt", "preview", "recovery", "lint", "plan":
			return true
		default:
			return false
		}
	}

	keep := make([]TimelineEvent, 0, maxEvents)
	keptIdx := map[int]bool{}
	for i, ev := range merged {
		if priority(ev) {
			keep = append(keep, ev)
			keptIdx[i] = true
		}
	}
	if len(keep) >= maxEvents {
		sort.SliceStable(keep, func(i, j int) bool { return keep[i].OffsetSec < keep[j].OffsetSec })
		return keep
	}
	// Fill remaining slots with evenly sampled work/focus events.
	if len(keep) < maxEvents {
		filler := make([]TimelineEvent, 0, len(merged))
		for i, ev := range merged {
			if !keptIdx[i] {
				filler = append(filler, ev)
			}
		}
		slots := maxEvents - len(keep)
		for i := 0; i < slots && len(filler) > 0; i++ {
			idx := 0
			if slots > 1 && len(filler) > 1 {
				idx = (i * (len(filler) - 1)) / (slots - 1)
			} else if len(filler) > 1 {
				idx = len(filler) / 2
			}
			keep = append(keep, filler[idx])
			// Remove taken slot so we don't duplicate.
			filler = append(filler[:idx], filler[idx+1:]...)
		}
	}
	sort.SliceStable(keep, func(i, j int) bool {
		if keep[i].OffsetSec == keep[j].OffsetSec {
			return keep[i].Kind < keep[j].Kind
		}
		return keep[i].OffsetSec < keep[j].OffsetSec
	})
	if len(keep) > maxEvents {
		keep = keep[:maxEvents]
	}
	return keep
}

func truncateForTimeline(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if max <= 0 || len(s) <= max {
		return s
	}
	// Avoid cutting mid-rune.
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func clipTextPreserve(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func payloadString(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	v, _ := payload[key].(string)
	return strings.TrimSpace(v)
}

func payloadInt(payload map[string]any, key string) int {
	if payload == nil {
		return 0
	}
	switch v := payload[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		n, _ := strconv.Atoi(v.String())
		return n
	default:
		return 0
	}
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func baseOr(path, fallback string) string {
	if strings.TrimSpace(path) == "" {
		return fallback
	}
	return filepath.Base(path)
}

func nonEmptyStrings(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

func candidateTimelineEvent(at time.Time, offset int, ev TelemetryEvent, kind, label, body string, files []string) TimelineEvent {
	return TimelineEvent{
		At: at, OffsetSec: offset, Kind: kind, Label: label, Actor: "candidate",
		Turn: ev.TurnNumber, Body: strings.TrimSpace(body), Files: nonEmptyStrings(files...),
	}
}

func detailWithContent(detail, content string) string {
	if strings.TrimSpace(content) == "" {
		return detail
	}
	return detail + "\n\nPlan content:\n" + content
}

func planRevisionBody(payload map[string]any) string {
	body := "Candidate requested changes instead of approving the plan"
	if feedback := payloadString(payload, "feedback"); feedback != "" {
		body += "\n\nFeedback:\n" + clipTextPreserve(feedback, 12000)
	}
	return detailWithContent(body, planBodyFromPayload(payload))
}

func fileChangeBody(payload map[string]any) string {
	removed, added := payloadString(payload, "removed"), payloadString(payload, "added")
	if removed == "" && added == "" {
		return "Candidate saved the file"
	}
	return fmt.Sprintf("Manual editor change (%d removed, %d added characters)\n\nRemoved:\n%s\n\nAdded:\n%s",
		payloadInt(payload, "removedLength"), payloadInt(payload, "addedLength"), removed, added)
}

func planBodyFromPayload(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	for _, key := range []string{"text", "body", "plan", "content", "revision"} {
		if v, ok := payload[key].(string); ok && strings.TrimSpace(v) != "" {
			return clipTextPreserve(v, 8000)
		}
	}
	return ""
}

func mergeUniqueStrings(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, s := range append(append([]string{}, a...), b...) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func toolArgsMap(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	switch v := payload["args"].(type) {
	case map[string]any:
		return v
	case string:
		raw := strings.TrimSpace(v)
		if raw == "" {
			return nil
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return nil
		}
		return m
	default:
		return nil
	}
}

func toolArgString(payload map[string]any, key string) string {
	if s := payloadString(payload, key); s != "" {
		return s
	}
	args := toolArgsMap(payload)
	if args == nil {
		return ""
	}
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

// toolArgHint pulls the most useful argument for timeline display.
// Priority mirrors llm.extractArgHint: path > command > query/pattern > url.
func toolArgHint(payload map[string]any) string {
	for _, key := range []string{"path", "file", "filepath", "target", "command", "query", "pattern", "url"} {
		if s := toolArgString(payload, key); s != "" {
			return clipTextPreserve(s, 200)
		}
	}
	return ""
}

func toolPaths(payload map[string]any) []string {
	if payload == nil {
		return nil
	}
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		// Prefer workspace-relative paths; still keep basename-only if that's all we have.
		out = mergeUniqueStrings(out, []string{p})
	}
	for _, key := range []string{"path", "file", "filepath", "target"} {
		if v, ok := payload[key].(string); ok {
			add(v)
		}
	}
	if arr, ok := payload["paths"].([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	}
	args := toolArgsMap(payload)
	if args != nil {
		for _, key := range []string{"path", "file", "filepath", "target"} {
			if p, ok := args[key].(string); ok {
				add(p)
			}
		}
		if arr, ok := args["paths"].([]any); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					add(s)
				}
			}
		}
	} else if raw, ok := payload["args"].(string); ok {
		if p := pathFromArgsJSON(raw); p != "" {
			add(p)
		}
	}
	return out
}

func toolPathHint(payload map[string]any) string {
	paths := toolPaths(payload)
	if len(paths) == 0 {
		return ""
	}
	return filepath.Base(paths[0])
}

func pathFromArgsJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Lightweight extract — avoid pulling full file contents into the timeline.
	for _, key := range []string{`"path"`, `"file"`, `"filepath"`, `"target"`} {
		idx := strings.Index(raw, key)
		if idx < 0 {
			continue
		}
		rest := raw[idx+len(key):]
		colon := strings.Index(rest, ":")
		if colon < 0 {
			continue
		}
		rest = strings.TrimSpace(rest[colon+1:])
		if !strings.HasPrefix(rest, `"`) {
			continue
		}
		rest = rest[1:]
		end := strings.Index(rest, `"`)
		if end <= 0 {
			continue
		}
		return rest[:end]
	}
	return ""
}

func humanToolName(name string) string {
	name = strings.ReplaceAll(name, "_", " ")
	if name == "" {
		return "Tool call"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func formatCompactInt(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func buildKeyMoments(s signals, completion CompletionResult, difficulty, role string) []KeyMoment {
	var moments []KeyMoment
	if s.plannedOpening {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Opened with a structured, step-by-step prompt — a strong sign of planning"})
	}
	if s.planApproved > 0 {
		msg := "Reviewed and approved the agent plan before execution"
		if s.planEdited > 0 {
			msg = "Edited the agent plan, then approved it — strong task decomposition"
		}
		moments = append(moments, KeyMoment{Kind: "good", Description: msg})
	} else if s.planRevised > 0 {
		moments = append(moments, KeyMoment{Kind: "info", Description: "Sent plan revisions instead of approving — the agent had to re-propose"})
	}
	if s.exploredFirst {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Explored the existing code before making changes"})
	} else if s.readBeforeEdit {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Read code alongside editing — good grounding"})
	}
	if s.previewCount >= 2 {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Used the live preview to verify changes as you went"})
	}
	if s.promptCount > 0 && s.previewCount == 0 {
		if challengeExpectsLivePreview(role) {
			moments = append(moments, KeyMoment{Kind: "warn", Description: "No preview opens detected — output was accepted without visual verification"})
		} else if !s.hasNonVisualVerification() {
			moments = append(moments, KeyMoment{Kind: "warn", Description: "Little verification detected — no tests, terminal checks, or other output checks before submission"})
		}
	}
	if !challengeExpectsLivePreview(role) && s.hasNonVisualVerification() && s.previewCount == 0 {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Verified with tests or terminal checks — live preview was not required for this track"})
	}
	if s.blindRetries > 0 {
		moments = append(moments, KeyMoment{Kind: "warn", Description: fmt.Sprintf("%d near-identical retry prompt(s) without checking the result in between — diagnose before re-prompting", s.blindRetries)})
	}
	if s.promptCount > 0 && s.contextualPrompts*2 >= s.promptCount {
		moments = append(moments, KeyMoment{Kind: "good", Description: "Prompts referenced concrete files, errors, and observed behavior — the agent had real context"})
	}
	if s.vaguePrompts >= 2 {
		moments = append(moments, KeyMoment{Kind: "warn", Description: "Several very short prompts — give the agent constraints and context, not just commands"})
	}
	if s.briefEchoPrompts > 0 {
		moments = append(moments, KeyMoment{Kind: "warn", Description: fmt.Sprintf("%d prompt(s) mostly pasted from the challenge brief — we score how you direct the agent, not whether you can copy the task text", s.briefEchoPrompts)})
	}
	if s.briefDumpHeavy {
		moments = append(moments, KeyMoment{Kind: "warn", Description: "Heavy brief-dump session — Iteration Efficiency and Task Decomposition were capped"})
	} else if weakDirection(s, difficulty, role) {
		moments = append(moments, KeyMoment{Kind: "warn", Description: "Directing quality was too thin for Advanced — HyperHat rewards specific prompts, verification between turns, and real task framing"})
	}
	if isCriticalDelegation(s) {
		moments = append(moments, KeyMoment{Kind: "warn", Description: "Critical delegation — the brief was handed to the agent with near-zero verification. This is not scored as a Weak attempt; it is task handoff."})
	}
	if s.totalTokens > 0 {
		band, eff := tokenEconomy(s, difficulty, completion)
		soft, _ := tokenBudgets(difficulty)
		switch band {
		case "excessive":
			moments = append(moments, KeyMoment{Kind: "warn", Description: fmt.Sprintf("Heavy AI usage (~%s tokens vs ~%s expected for this level, economy %d/100) — tighter, grounded prompts usually score better", formatCompactInt(s.totalTokens), formatCompactInt(soft), eff)})
		case "heavy":
			moments = append(moments, KeyMoment{Kind: "warn", Description: fmt.Sprintf("Above-typical AI usage (~%s tokens, economy %d/100) — watch for wide context dumps and unfocused retries", formatCompactInt(s.totalTokens), eff)})
		case "lean":
			moments = append(moments, KeyMoment{Kind: "good", Description: fmt.Sprintf("Lean AI usage (~%s tokens, economy %d/100) — focused direction with efficient context", formatCompactInt(s.totalTokens), eff)})
		case "typical":
			moments = append(moments, KeyMoment{Kind: "info", Description: fmt.Sprintf("Typical AI usage for this level (~%s tokens, economy %d/100)", formatCompactInt(s.totalTokens), eff)})
		}
	}
	switch completion.Status {
	case CompletionUnverified:
		moments = append(moments, KeyMoment{Kind: "warn", Description: completion.Evidence.Reason})
	case CompletionPassedWithFlag:
		moments = append(moments, KeyMoment{Kind: "warn", Description: completion.Evidence.Reason})
	case CompletionPassed:
		moments = append(moments, KeyMoment{Kind: "good", Description: "Task criteria met with process evidence — you directed and verified the agent"})
	default:
		moments = append(moments, KeyMoment{Kind: "warn", Description: completion.Message})
	}
	if s.tabSwitches > 3 {
		moments = append(moments, KeyMoment{Kind: "warn", Description: "Multiple tab switches detected during the session"})
	}
	return moments
}

// evaluateCompletion runs each declarative CheckSpec against the project files.
// grader scores rubric_graded checks and may be nil, in which case those checks
// report `unverified` instead of passing — see gradeRubric.
func evaluateCompletion(ch Challenge, projectDir string, grader RubricGrader) CompletionResult {
	result := CompletionResult{Passed: true}
	for _, spec := range ch.SuccessCriteria.Checks {
		check := runCheck(spec, projectDir, grader)
		if !check.Passed {
			result.Passed = false
		}
		if check.Status == "unverified" {
			result.UngradedChecks++
		}
		if check.Kind == "integrity" {
			result.IntegrityTotal++
			if check.Passed {
				result.IntegrityPassed++
			}
		} else {
			result.OutcomeTotal++
			if check.Passed {
				result.OutcomePassed++
			}
		}
		result.Checks = append(result.Checks, check)
	}
	switch {
	case result.UngradedChecks > 0:
		// A reasoning artifact that could not be graded is an open question,
		// not a candidate failure. Say so, so the report never reads as if the
		// candidate got it wrong.
		result.Message = fmt.Sprintf("%d reasoning artifact(s) await grading — score is provisional", result.UngradedChecks)
	case !result.Passed:
		result.Message = "Some completion criteria were not met"
	default:
		result.Message = "All completion checks passed"
	}
	return result
}

func runCheck(spec CheckSpec, projectDir string, grader RubricGrader) Check {
	check := Check{ID: spec.ID, Label: spec.Label, Kind: "outcome"}
	if spec.Type == "file_sha256" {
		check.Kind = "integrity"
	}
	switch spec.Type {
	case "rubric_graded":
		res := gradeRubric(context.Background(), derefRubric(spec.Rubric), projectDir, grader)
		check.Passed = res.Passed
		check.Detail = res.Detail
		if res.Unverified {
			check.Status = "unverified"
		}
	case "contains_any":
		check.Passed, check.Detail = containsAny(projectDir, spec.File, spec.Needles)
	case "not_contains":
		found, detail := containsAny(projectDir, spec.File, spec.Needles)
		check.Passed = !found
		if found {
			check.Detail = "issue still present: " + detail
		}
	case "file_exists":
		_, err := os.Stat(filepath.Join(projectDir, filepath.Clean(spec.File)))
		check.Passed = err == nil
		if !check.Passed {
			check.Detail = spec.File + " is missing"
		}
	case "min_files":
		count := countFilesWithExt(projectDir, spec.Ext)
		check.Passed = count >= spec.Min
		if !check.Passed {
			check.Detail = fmt.Sprintf("found %d %s file(s), need at least %d", count, spec.Ext, spec.Min)
		}
	case "command_succeeds":
		check.Passed, check.Detail = commandSucceeds(projectDir, spec.Command)
	case "file_sha256":
		check.Passed, check.Detail = fileMatchesSHA256(projectDir, spec.File, spec.Sha256)
	default:
		check.Passed = false
		check.Detail = "unknown check type — failed closed"
	}
	// A rubric check's own detail names the criteria that fell short, which is
	// far more actionable than the challenge's generic failure line.
	if !check.Passed && spec.Detail != "" && spec.Type != "rubric_graded" {
		check.Detail = spec.Detail
	}
	return check
}

// derefRubric lets a malformed challenge fail as an unmet check rather than a
// panic. Well-formed challenges are guaranteed a rubric by validateChallenge.
func derefRubric(spec *RubricSpec) RubricSpec {
	if spec == nil {
		return RubricSpec{}
	}
	return *spec
}

// commandSucceeds runs a challenge-authored command (e.g. "node test.js",
// "python check.py") inside the project directory and passes on exit code 0.
// Commands come from our embedded challenge JSONs, never from users. This is
// what lets challenges verify real Python/Node/Go behavior instead of just
// grepping source text.
func commandSucceeds(projectDir, command string) (bool, string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return false, "no verification command configured"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = projectDir
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return false, "verification command timed out"
	}
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if len(detail) > 300 {
			detail = detail[:300] + "…"
		}
		if detail == "" {
			detail = err.Error()
		}
		return false, detail
	}
	return true, ""
}

// containsAny reports whether any needle appears (case-insensitive) in the
// given file, or in any text file of the project when file is empty.
func containsAny(dir, file string, needles []string) (bool, string) {
	var candidates []string
	if file != "" {
		candidates = []string{file}
	} else {
		if _, err := os.Stat(dir); err != nil {
			return false, "project directory not found"
		}
		candidates = listProjectTextFiles(dir)
	}
	for _, name := range candidates {
		data, err := os.ReadFile(filepath.Join(dir, filepath.Clean(name)))
		if err != nil {
			continue
		}
		text := strings.ToLower(string(data))
		for _, n := range needles {
			if strings.Contains(text, strings.ToLower(n)) {
				return true, "found in " + name
			}
		}
	}
	return false, "not found in project files"
}

// listProjectTextFiles returns project-relative paths of every text file in
// the tree, recursing into subfolders but skipping dependency/VCS noise.
func listProjectTextFiles(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && skipScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if isTextProjectFile(d.Name()) {
			if rel, err := filepath.Rel(dir, path); err == nil {
				out = append(out, rel)
			}
		}
		return nil
	})
	return out
}

// skipScanDir names folders that never carry candidate-authored signal.
func skipScanDir(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", "node_modules", "__pycache__":
		return true
	}
	return false
}

func isTextProjectFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".js", ".mjs", ".cjs", ".html", ".css", ".md", ".json", ".txt",
		".yml", ".yaml", ".py", ".ts", ".tsx", ".jsx", ".csv", ".sql",
		".toml", ".ini", ".cfg", ".xml", ".svg", ".sh":
		return true
	}
	return false
}

func fileMatchesSHA256(dir, file, want string) (bool, string) {
	want = strings.TrimSpace(strings.ToLower(want))
	if file == "" || want == "" {
		return false, "file_sha256 requires file and sha256"
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.Clean(file)))
	if err != nil {
		return false, file + " is missing"
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return false, "file hash does not match expected integrity checksum"
	}
	return true, ""
}

// countFilesWithExt counts files with the given extension across the whole
// project tree, skipping dependency/VCS folders.
func countFilesWithExt(dir, ext string) int {
	count := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && skipScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ext) {
			count++
		}
		return nil
	})
	return count
}

func difficultyMultiplier(_ string) float64 {
	// Retained for backwards-compatible report JSON and older call sites. v4
	// scores are criterion-referenced; difficulty no longer changes the scale.
	return 1.0
}

func isReadTool(name string) bool {
	switch name {
	case "read_file", "list_dir", "list_projects", "grep_files", "diff_files", "git_history", "list_images",
		// Legacy / alternate names seen in older streams:
		"grep", "glob":
		return true
	}
	return false
}

func isEditTool(name string) bool {
	switch name {
	case "edit_file", "write_file", "append_file", "delete_file", "delete_dir",
		// Legacy:
		"apply_patch":
		return true
	}
	return false
}

func runRole(run *Run) string {
	if run == nil {
		return ""
	}
	return run.Role
}

// challengeExpectsLivePreview is true when visual/UI checks are a core part of
// demonstrating skill for this track (not every role ships a browser UI).
func challengeExpectsLivePreview(role string) bool {
	switch role {
	case "frontend", "rapid-prototyper":
		return true
	default:
		return false
	}
}

// verificationFloor is the minimum share of prompts that must carry
// verification evidence before directing reads as "never checked the agent".
//
// Tracks whose rubric deliberately de-emphasizes verification must not be
// failed by a global gate that contradicts the weights they were scored
// against: rapid-prototyper carries the catalog's lowest verification weights
// (0.16–0.18) and its highest iteration weights, so a candidate playing that
// track correctly — ship fast, check at the milestones — would otherwise trip
// WeakDirectionScoreCap for doing exactly what the challenge asked.
//
// Zero verification remains weak on every track; this only moves the ratio.
func verificationFloor(role string) float64 {
	switch role {
	case "rapid-prototyper":
		return 0.10
	default:
		return 0.20
	}
}

// verificationActions is the evidence set used by the scored Verification
// dimension. Candidate-only activity remains separately reported in
// VerificationRate; this count also credits tests and lint run by the agent as
// part of a directed workflow.
func (s signals) verificationActions() int {
	count := s.previewCount + s.terminalCommands + s.lintClean
	if s.toolNames != nil {
		count += s.toolNames["run_command"]
	}
	return count
}

// hasNonVisualVerification is true when the candidate checked work via tests,
// terminal, lint, or read-after-edit — forms of verification that matter more
// than a live preview on backend / docs / AI tracks.
func (s signals) hasNonVisualVerification() bool {
	if s.terminalCommands > 0 || s.lintClean > 0 {
		return true
	}
	if s.toolNames != nil && s.toolNames["run_command"] > 0 {
		return true
	}
	if s.readBeforeEdit && s.editCount > 0 {
		return true
	}
	return false
}

func isSpecificPrompt(text, brief string) bool {
	t := strings.ToLower(text)
	words := strings.Fields(text)
	// Long alone is not specific — pasted briefs are long.
	if isBriefEcho(text, brief) {
		return false
	}
	keywords := []string{
		"because", "specifically", "instead", "without breaking",
		"verify", "check that", "acceptance", "must not", "don't change",
		"read ", "start by", "step 1", "then create", "then update",
	}
	hits := 0
	for _, k := range keywords {
		if strings.Contains(t, k) {
			hits++
		}
	}
	// Require real directive structure, not just word count.
	if hits >= 2 {
		return true
	}
	if hits >= 1 && len(words) >= 12 && len(words) < 120 {
		return true
	}
	// File-grounded instruction of moderate length.
	if isContextualPrompt(text) && len(words) >= 10 && len(words) < 100 {
		return true
	}
	return false
}

// isCriticalDelegation is true when process telemetry shows task handoff —
// brief pasted back, no original direction, verification near zero — not a
// weak-but-real attempt.
func isCriticalDelegation(s signals) bool {
	noOriginalDirection := s.specificPrompts == 0 && s.contextualPrompts == 0
	nearZeroVerify := s.previewCount <= 1 && s.verifiedBetween == 0

	if s.briefDumpHeavy && noOriginalDirection && nearZeroVerify {
		return true
	}
	// Entire prompt stream is brief echo with no reframing.
	if s.promptCount > 0 && s.briefEchoPrompts >= s.promptCount && noOriginalDirection && nearZeroVerify {
		return true
	}
	// One or two giant pastes dominate input, with echoes and no verification.
	if s.promptCount > 0 && s.promptCount <= 2 &&
		s.largePastes >= s.promptCount &&
		s.briefEchoPrompts > 0 &&
		noOriginalDirection &&
		s.previewCount <= 1 {
		return true
	}
	return false
}

// computeDelegationRisk assesses how much the candidate relied on copy-paste
// vs. original framing of the task.
func computeDelegationRisk(s signals, role string) string {
	if isCriticalDelegation(s) {
		return "critical"
	}
	if s.briefDumpHeavy {
		if s.specificPrompts == 0 || s.previewCount <= 1 {
			return "high"
		}
		return "medium"
	}
	if s.briefEchoPrompts > 1 && s.briefEchoPrompts*2 >= s.promptCount {
		if s.specificPrompts == 0 {
			return "high"
		}
		return "medium"
	}
	if s.largePastes > 0 && s.briefEchoPrompts > 0 {
		return "medium"
	}
	if s.toolCallCount > 0 && s.editCount > 0 && s.specificPrompts > 0 && s.contextualPrompts > 0 {
		return "low"
	}
	if s.briefEchoPrompts == 0 && s.specificPrompts > 0 && s.previewCount > 0 && directionQuality(s) >= 55 {
		return "low"
	}
	if weakDirection(s, "", role) {
		return "high"
	}
	return "medium"
}

// computeAntiPatterns produces human-readable flags about gaming or weak process.
func computeAntiPatterns(s signals, completion CompletionResult, role string) []string {
	var flags []string
	if isCriticalDelegation(s) {
		flags = append(flags, "Critical delegation: the brief was handed off verbatim with near-zero verification — scored as task handoff, not skill")
	}
	if s.isThinAttempt() && (completion.Status == CompletionFailed || completion.Status == CompletionUnverified) {
		flags = append(flags, "Empty attempt: no workspace edits and no verification — greetings or explore-only sessions are not credited as AI skill")
	}
	if s.briefDumpHeavy {
		flags = append(flags, "Brief-dump: the entire challenge brief was pasted without reframing — no evidence of task understanding")
	}
	if s.largePastes >= s.promptCount && s.promptCount > 0 && s.promptCount <= 2 {
		flags = append(flags, "Minimal engagement: nearly all input was a single large paste")
	}
	if s.promptCount > 0 && s.previewCount == 0 && s.toolCallCount > 0 {
		if challengeExpectsLivePreview(role) {
			flags = append(flags, "No preview opens: output was never visually verified before submission")
		} else if !s.hasNonVisualVerification() {
			flags = append(flags, "Little verification: no tests, terminal checks, or other output checks before submission")
		}
	}
	if s.blindRetries >= 3 {
		flags = append(flags, "Blind retries: repeated prompts without checking intermediate results")
	}
	if s.promptCount > 3 && s.verifiedBetween == 0 && s.previewCount > 0 {
		flags = append(flags, "Preview-only: all verification happened at the end — no iterative checking between turns")
	}
	if completion.Status == CompletionPassed && s.promptCount == 1 && s.briefEchoPrompts == 1 {
		flags = append(flags, "Single-prompt pass: task was completed with one echoed brief — strong delegation signal")
	}
	if s.vaguePrompts > 0 && s.vaguePrompts*2 >= s.promptCount {
		flags = append(flags, "Vague direction: most prompts were generic — 'fix it', 'make it better' — rather than specific instructions")
	}
	if weakDirection(s, "", role) && !s.briefDumpHeavy {
		flags = append(flags, "Weak directing: not enough specific, contextual, or verified guidance to credit as strong AI fluency")
	}
	return flags
}

// OnAgentEvent logs tool and lint events from the agent stream.
func OnAgentEvent(sessionID string, turn int, e agent.Event) {
	payload := map[string]any{"name": e.Name}
	switch e.Type {
	case "tool_call":
		payload["args"] = e.Args
		LogEventForSession(sessionID, turn, "tool_called", payload)
	case "tool_result":
		payload["success"] = e.Error == ""
		LogEventForSession(sessionID, turn, "tool_result", payload)
	case "lint":
		LogEventForSession(sessionID, turn, "lint_result", map[string]any{
			"clean": e.Error == "" && !strings.Contains(e.Content, "error"),
		})
	case "usage":
		LogEventForSession(sessionID, turn, "token_usage", map[string]any{
			"promptTokens":     e.PromptTokens,
			"completionTokens": e.CompletionTokens,
			"totalTokens":      e.TotalTokens,
			"estimated":        e.UsageEstimated,
		})
	case "error":
		// Agent errors are failure signals — not recovery credit.
		LogEventForSession(sessionID, turn, "agent_error", map[string]any{"error": e.Error})
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
