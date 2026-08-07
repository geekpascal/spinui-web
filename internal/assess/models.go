package assess

import "time"

// Challenge defines an assessment task loaded from embedded JSON.
type Challenge struct {
	ID               string          `json:"id"`
	Title            string          `json:"title"`
	Role             string          `json:"role"`
	StartingState    string          `json:"startingState"`
	Difficulty       string          `json:"difficulty"`
	TimeLimitMinutes int             `json:"timeLimitMinutes"`
	ProjectName      string          `json:"projectName"`
	Brief            string          `json:"brief"`
	SuccessCriteria  SuccessCriteria `json:"successCriteria"`
	ScoringWeights   ScoringWeights  `json:"scoringWeights"`
	// Summary and Skills are the buyer-facing claims about what a challenge
	// measures. They are validated against the checks a challenge actually
	// runs, so the catalog cannot advertise judgment a template never scores.
	Summary           string   `json:"summary,omitempty"`
	Skills            []string `json:"skills,omitempty"`
	TemplateVersion   string   `json:"templateVersion,omitempty"`
	CalibrationStatus string   `json:"calibrationStatus,omitempty"`
	Pool              string   `json:"pool,omitempty"`
}

// SuccessCriteria describes how to verify task completion.
type SuccessCriteria struct {
	Checks []CheckSpec `json:"checks"`
}

// CheckSpec is a declarative, data-driven completion check defined in the
// challenge JSON. Supported types:
//
//	contains_any     — passes when any needle appears in the project (or File)
//	not_contains     — passes when no needle appears (used to verify bug fixes)
//	file_exists      — passes when File exists in the project
//	min_files        — passes when at least Min files with extension Ext exist
//	command_succeeds — runs Command in the project dir; passes on exit 0
//	file_sha256      — File's SHA-256 must equal Sha256 (integrity / anti-tamper)
//	rubric_graded    — scores a candidate-authored reasoning artifact against
//	                   Rubric's criteria; the only check type that inspects the
//	                   content of an argument rather than its structure
type CheckSpec struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Type    string   `json:"type"`
	File    string   `json:"file,omitempty"`
	Needles []string `json:"needles,omitempty"`
	Ext     string   `json:"ext,omitempty"`
	Min     int      `json:"min,omitempty"`
	Command string   `json:"command,omitempty"`
	Sha256  string   `json:"sha256,omitempty"`
	Detail  string   `json:"detail,omitempty"`

	// Rubric configures a rubric_graded check. Required for that type, unused
	// by every other.
	Rubric *RubricSpec `json:"rubric,omitempty"`
}

// ScoringWeights are dimension weights (should sum to ~1.0).
type ScoringWeights struct {
	OutputQuality        float64 `json:"outputQuality"`
	VerificationBehavior float64 `json:"verificationBehavior"`
	IterationEfficiency  float64 `json:"iterationEfficiency"`
	PromptQuality        float64 `json:"promptQuality"`
	TaskDecomposition    float64 `json:"taskDecomposition"`
	RecoveryDebugging    float64 `json:"recoveryDebugging"`
}

// RunStatus tracks assessment lifecycle.
type RunStatus string

const (
	RunStatusActive    RunStatus = "active"
	RunStatusSubmitted RunStatus = "submitted"
	RunStatusExpired   RunStatus = "expired"
)

// Run is one candidate attempt at a challenge.
type Run struct {
	ID                   string     `json:"id"`
	SessionID            string     `json:"sessionId"`
	ChallengeID          string     `json:"challengeId"`
	TemplateVersion      string     `json:"templateVersion,omitempty"`
	ScoringModelVersion  string     `json:"scoringModelVersion,omitempty"`
	AgentID              string     `json:"agentId,omitempty"`
	Project              string     `json:"project,omitempty"`
	Role                 string     `json:"role"`
	Difficulty           string     `json:"difficulty"`
	Status               RunStatus  `json:"status"`
	StartedAt            time.Time  `json:"startedAt"`
	SubmittedAt          *time.Time `json:"submittedAt,omitempty"`
	TimeLimitMinutes     int        `json:"timeLimitMinutes"`
	ScoreTotal           int        `json:"scoreTotal,omitempty"`
	Score                *Score     `json:"score,omitempty"`
	ExternalAssessmentID string     `json:"externalAssessmentId,omitempty"`
	ExternalReturnURL    string     `json:"externalReturnUrl,omitempty"`
}

// TelemetryEvent is a structured observation during an assessment run.
type TelemetryEvent struct {
	ID         int64          `json:"id,omitempty"`
	RunID      string         `json:"runId"`
	TurnNumber int            `json:"turnNumber,omitempty"`
	EventType  string         `json:"eventType"`
	Timestamp  time.Time      `json:"timestamp"`
	Payload    map[string]any `json:"payload,omitempty"`
}

// Score is the multi-dimensional assessment result (0–1000 total).
type Score struct {
	Total                int                `json:"total"`
	Percentile           int                `json:"percentile,omitempty"`
	Dimensions           map[string]int     `json:"dimensions"`
	ActiveWeights        map[string]float64 `json:"activeWeights,omitempty"`
	KeyMoments           []KeyMoment        `json:"keyMoments"`
	Completion           CompletionResult   `json:"completion"`
	DifficultyMultiplier float64            `json:"difficultyMultiplier"`
	Stats                *SessionStats      `json:"stats,omitempty"`
	Timeline             []TimelineEvent    `json:"timeline,omitempty"`
	TimelineTurns        []TimelineTurn     `json:"timelineTurns,omitempty"`
	TimelineMix          *TimelineMix       `json:"timelineMix,omitempty"`
	TimelineDurationSec  int                `json:"timelineDurationSec,omitempty"`
	AIInsights           *AIInsights        `json:"aiInsights,omitempty"`
	AppliedCap           *AppliedCap        `json:"appliedCap,omitempty"`
	ScoringModelVersion  string             `json:"scoringModelVersion,omitempty"`
	TemplateVersion      string             `json:"templateVersion,omitempty"`
	CalibrationStatus    string             `json:"calibrationStatus,omitempty"`
}

// SessionStats summarizes how the candidate collaborated with the AI agent.
type SessionStats struct {
	PromptCount         int      `json:"promptCount"`
	PreviewCount        int      `json:"previewCount"`
	ToolCallCount       int      `json:"toolCallCount"`
	EditCount           int      `json:"editCount,omitempty"`
	TabSwitches         int      `json:"tabSwitches"`
	BlindRetries        int      `json:"blindRetries"`
	DurationMinutes     int      `json:"durationMinutes"`
	TimeLimitMinutes    int      `json:"timeLimitMinutes,omitempty"`
	TokensUsed          int      `json:"tokensUsed"`
	TokensEstimated     bool     `json:"tokensEstimated,omitempty"`
	TokensPerPrompt     int      `json:"tokensPerPrompt,omitempty"`
	TokenBudget         int      `json:"tokenBudget,omitempty"`     // soft expected budget for this difficulty
	TokenEfficiency     int      `json:"tokenEfficiency,omitempty"` // 0–100 economy rating
	TokenBand           string   `json:"tokenBand,omitempty"`       // lean|typical|heavy|excessive|unavailable
	BriefEchoPrompts    int      `json:"briefEchoPrompts,omitempty"`
	VerificationRate    float64  `json:"verificationRate,omitempty"`    // candidate verification hits (preview opens + terminal cmds) / prompts, capped at 1
	VerificationActions int      `json:"verificationActions,omitempty"` // preview, terminal, test, and clean-lint evidence used by scoring
	ToolDiversity       int      `json:"toolDiversity,omitempty"`
	LintClean           int      `json:"lintClean,omitempty"`
	LintErrors          int      `json:"lintErrors,omitempty"`
	HasRecovery         bool     `json:"hasRecovery,omitempty"`
	PlanApproved        bool     `json:"planApproved,omitempty"`
	PlanEdited          bool     `json:"planEdited,omitempty"`
	PlanRevised         bool     `json:"planRevised,omitempty"`
	DelegationRisk      string   `json:"delegationRisk,omitempty"` // low | medium | high | critical
	AntiPatterns        []string `json:"antiPatterns,omitempty"`   // human-readable flags about gaming/delegation
	LargePastes         int      `json:"largePastes,omitempty"`
	BriefDumpHeavy      bool     `json:"briefDumpHeavy,omitempty"`
	DirectionQuality    int      `json:"directionQuality,omitempty"` // 0–100 composite of how well the candidate directed
	WeakDirection       bool     `json:"weakDirection,omitempty"`    // true when directing is too thin for Advanced+
	CandidateActions    int      `json:"candidateActions,omitempty"`
	FilesOpened         int      `json:"filesOpened,omitempty"`
	ManualFileChanges   int      `json:"manualFileChanges,omitempty"`
	ClipboardActions    int      `json:"clipboardActions,omitempty"`
	TerminalCommands    int      `json:"terminalCommands,omitempty"`
	PlanChanges         int      `json:"planChanges,omitempty"`
	AttachmentsAdded    int      `json:"attachmentsAdded,omitempty"`
}

// TimelineEvent is one scrubber milestone. Body holds the full prompt (or a
// short description); Files lists paths touched by tool calls.
type TimelineEvent struct {
	At          time.Time `json:"at"`
	OffsetSec   int       `json:"offsetSec"`
	Kind        string    `json:"kind"`
	Label       string    `json:"label,omitempty"`
	Actor       string    `json:"actor,omitempty"`
	Turn        int       `json:"turn,omitempty"`
	Body        string    `json:"body,omitempty"`
	Files       []string  `json:"files,omitempty"`
	ToolName    string    `json:"toolName,omitempty"`
	ToolCount   int       `json:"toolCount,omitempty"`
	Judgment    string    `json:"judgment,omitempty"`    // good | warn | neutral
	ScoreImpact string    `json:"scoreImpact,omitempty"` // human-readable turn impact
	Flagged     bool      `json:"flagged,omitempty"`
}

// TimelineTurn is one candidate prompt and the agent/candidate work that followed
// until the next prompt — the unit of assessment playback.
type TimelineTurn struct {
	Number       int      `json:"number"`
	OffsetSec    int      `json:"offsetSec"`
	EndOffsetSec int      `json:"endOffsetSec"`
	Label        string   `json:"label,omitempty"`
	Prompt       string   `json:"prompt,omitempty"`
	AgentSummary string   `json:"agentSummary,omitempty"`
	Result       string   `json:"result,omitempty"`
	Files        []string `json:"files,omitempty"`
	Judgment     string   `json:"judgment,omitempty"` // good | warn | neutral
	ScoreImpact  string   `json:"scoreImpact,omitempty"`
	Flagged      bool     `json:"flagged,omitempty"`
	EventIndex   int      `json:"eventIndex"` // index into Score.Timeline for the prompt
}

// TimelineMix is a coarse time-use split for the playback header.
type TimelineMix struct {
	DirectingPct int `json:"directingPct"`
	WorkingPct   int `json:"workingPct"`
	VerifyingPct int `json:"verifyingPct"`
	AwayPct      int `json:"awayPct"`
}

// KeyMoment is one callout insight surfaced on the report.
type KeyMoment struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Kind        string `json:"kind"` // strength, growth, observation
	OffsetSec   int    `json:"offsetSec,omitempty"`
	Turn        int    `json:"turn,omitempty"`
	Linked      bool   `json:"linked,omitempty"`
}

// AIInsights holds async LLM-judge analysis (ethical guard: always positive/neutral tone).
type AIInsights struct {
	PatternSummary string   `json:"patternSummary,omitempty"`
	PromptTips     []string `json:"promptTips,omitempty"`
	CoachNote      string   `json:"coachNote,omitempty"`
}

// ScoringModelVersion tracks which scoring pipeline produced the result.
const ScoringModelVersion = "v4.1.0"

// CompletionStatus is one of passed | passed_with_flag | failed | unverified.
type CompletionStatus string

const (
	CompletionPassed         CompletionStatus = "passed"
	CompletionPassedWithFlag CompletionStatus = "passed_with_flag"
	CompletionFailed         CompletionStatus = "failed"
	CompletionUnverified     CompletionStatus = "unverified"
)

// CompletionResult captures whether the work met the success criteria and how
// process telemetry maps the candidate's evidence trail.
type CompletionResult struct {
	Passed          bool             `json:"passed"`
	Status          CompletionStatus `json:"status,omitempty"`
	Checks          []Check          `json:"checks"`
	OutcomePassed   int              `json:"outcomePassed,omitempty"`
	OutcomeTotal    int              `json:"outcomeTotal,omitempty"`
	IntegrityPassed int              `json:"integrityPassed,omitempty"`
	IntegrityTotal  int              `json:"integrityTotal,omitempty"`
	Message         string           `json:"message,omitempty"`
	Evidence        EvidenceGate     `json:"evidence,omitempty"`
	// UngradedChecks counts reasoning artifacts that could not be scored
	// because no grader was available. Non-zero means the result is
	// provisional: the candidate did not fail these, they were not judged.
	UngradedChecks int `json:"ungradedChecks,omitempty"`
}

// AppliedCap records which process ceiling produced the final score. When a cap
// binds, it — not the weighted dimensions — is the score, so the report has to
// be able to explain the number as the behavior that triggered it.
// See ASSESSMENT_STANDARD.md §4.1.
type AppliedCap struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  int    `json:"value"`
	Reason string `json:"reason"`
}

// UnverifiedScoreCap — criteria met with no credible process evidence is not
// demonstrated skill; it stays inside the Insufficient Evidence band.
const UnverifiedScoreCap = 349

// FailedScoreCap — failed completion must not reach the Developing band.
const FailedScoreCap = 429

// ThinFailedScoreCap — failed completion with no real workspace work stays
// near zero. Read-only exploration without edits/previews counts.
const ThinFailedScoreCap = 39

// DelegationScoreCap — brief-dump / heavy-echo sessions without full critical
// signals cannot look Developing+.
const DelegationScoreCap = 199

// BarelyPassedScoreCap — passed but with 1-2 giant pastes and near-zero
// verification. This looks like "paste brief, paste output" with no process.
const BarelyPassedScoreCap = 149

// WeakDirectionScoreCap — checks may pass, but weak AI directing cannot look
// Proficient+. Caps inside the Developing band (450–599).
const WeakDirectionScoreCap = 499

// CriticalDelegationScoreCap — paste-the-brief / zero-direction sessions are
// not a skill band. Near-zero score; report uses Delegated, not Weak.
const CriticalDelegationScoreCap = 79

// EvidenceGate records whether process telemetry corroborates the outcome.
type EvidenceGate struct {
	PromptCount    int    `json:"promptCount"`
	PreviewCount   int    `json:"previewCount"`
	DurationSec    int    `json:"durationSec"`
	TimeBudgetSec  int    `json:"timeBudgetSec"`
	FloorTriggered bool   `json:"floorTriggered"`
	Reason         string `json:"reason,omitempty"`
}

// Check is one success criterion result.
type Check struct {
	ID     string `json:"id"`
	Label  string `json:"label,omitempty"`
	Kind   string `json:"kind,omitempty"` // outcome | integrity
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
	Status string `json:"status,omitempty"` // met | unmet | unverified
}

// ChallengeSummary is public metadata for listing challenges.
type ChallengeSummary struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Role              string `json:"role"`
	StartingState     string `json:"startingState"`
	Difficulty        string `json:"difficulty"`
	TimeLimitMinutes  int    `json:"timeLimitMinutes"`
	TemplateVersion   string `json:"templateVersion,omitempty"`
	CalibrationStatus string `json:"calibrationStatus,omitempty"`
	Pool              string `json:"pool,omitempty"`
}
