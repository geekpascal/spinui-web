package agent

import (
	"context"

	"spinui/internal/steps"
	"spinui/internal/tools"
)

// Event is a single update streamed to the UI during a run.
// Supported event types:
//
//   - "token"            — streaming LLM output (Content is the delta)
//   - "reasoning"        — streaming model thinking / reasoning_content (Content is the delta)
//   - "step"             — agent step counter (Step field)
//   - "context"          — context profile selected (Name: minimal/moderate/full)
//   - "skills"           — skills loaded for this run (Content: comma-separated skill names)
//   - "config"           — provider/model info (Name: model, Output: baseURL)
//   - "route"            — SuiCode orchestrator routing decision (Name: role, Content: provider, Output: model, Args: reason)
//   - "failover"         — SuiCode orchestrator hopped to a fallback model (Name: from provider, Content: from model, Output: to provider, Args: to model)
//   - "tool_call"        — model requested a tool (Name: tool name, Args: JSON args)
//   - "tool_step"        — a tool that takes a while says what it's doing (Name and Args: the call, Content: the step, Output: how far it is, Going: true until the step is over)
//   - "tool_result"      — tool returned (Name, Output, Error, Path, Change, etc.)
//   - "command_approval" — run_command needs approval (ApprovalID, Command, Name: cwd)
//   - "tool_approval"    — an MCP tool needs approval (ApprovalID, Name: tool, Content: server, Args: JSON args)
//   - "plan_approval"    — manage_plan set needs review (ApprovalID, Content, Path: plan file, Name: project)
//   - "user_question"    — ask_user follow-ups (ApprovalID, Args: questions JSON)
//   - "lint"             — self-healing lint feedback (Content: formatted lint output)
//   - "git_commit"       — the turn's commit in a project SpinUI created (Name: project, Output: commit hash)
//   - "git_checkpoint"   — the open project's state at a turn's start or end, for undo (Name: project, Content: "start" or "end", Output: hash); not shown
//   - "agent_title"      — session tab title from truncated first user message
//   - "retry"            — transient network failure; auto-reconnecting (Step: attempt, Content: status)
//   - "retry_ok"         — reconnection succeeded; run continues
//   - "prefetch"         — background cache warm-up started (Name: detected project type, Content: status)
//   - "test"             — auto-test passed for a mutated project (Name: project, Content: command + " passed")
//   - "test_failure"     — auto-test failed for a mutated project (Name: project, Content: command, Output: test output, RolledBack: project was reset)
//   - "error_pattern"    — a recurring failure was recognised (Content: corrective guidance, Step)
//   - "continue"         — the agent is nudging itself on after a cut-off or stalled reply (Content: why)
//   - "usage"            — token usage for one LLM request (PromptTokens/CompletionTokens/TotalTokens, CostUSD, LatencyMs)
//   - "budget"           — spend budget exceeded; routing toward cheaper models (Content: status, CostUSD)
//   - "done"             — final answer (Answer, Partial: true if step limit reached)
//   - "error"            — unrecoverable error (Error)
//   - "suggestion"       — the message the user is most likely to send next, asked for once a turn finished (Content; suggest.go). Not part of a run's stream: the IDE fetches it after the run ends
type Event struct {
	Type         string `json:"type"`
	Step         int    `json:"step,omitempty"`
	Content      string `json:"content,omitempty"`
	Name         string `json:"name,omitempty"`
	Args         string `json:"args,omitempty"`
	Output       string `json:"output,omitempty"`
	Error        string `json:"error,omitempty"`
	Answer       string `json:"answer,omitempty"`
	Partial      bool   `json:"partial,omitempty"`
	Going        bool   `json:"going,omitempty"`
	Path         string `json:"path,omitempty"`
	Change       string `json:"change,omitempty"`
	OldContent   string `json:"oldContent,omitempty"`
	NewContent   string `json:"newContent,omitempty"`
	LinesAdded   int    `json:"linesAdded,omitempty"`
	LinesRemoved int    `json:"linesRemoved,omitempty"`
	// ExitCode is a command's exit status (Type == "tool_result" for
	// run_command); a non-zero one also sets Error, so every UI marks it failed.
	ExitCode int `json:"exitCode,omitempty"`
	// Shots are screenshots a page check saved (Type == "tool_result" for
	// check_page), served by the IDE by file name.
	Shots []tools.Shot `json:"shots,omitempty"`
	// Problems are what a page check found, split up for the IDE's list.
	Problems   []tools.PageProblem `json:"problems,omitempty"`
	ApprovalID string              `json:"approvalId,omitempty"`
	Command    string              `json:"command,omitempty"`
	// Summary is what an MCP tool does, from its own description
	// (Type == "tool_approval"), so the card can say it in words.
	Summary string `json:"summary,omitempty"`

	// RolledBack reports that a failed auto-test reset the project
	// (Type == "test_failure"). The UI warns about it, so it must be
	// accurate: only set it when the reset actually succeeded.
	RolledBack bool `json:"rolledBack,omitempty"`

	// Token usage (Type == "usage")
	PromptTokens     int  `json:"promptTokens,omitempty"`
	CompletionTokens int  `json:"completionTokens,omitempty"`
	TotalTokens      int  `json:"totalTokens,omitempty"`
	UsageEstimated   bool `json:"usageEstimated,omitempty"`

	// Cost / latency instrumentation (Type == "usage" or "budget")
	CostUSD   float64 `json:"costUSD,omitempty"`
	LatencyMs int64   `json:"latencyMs,omitempty"`

	// At is when the event happened, in milliseconds since the run started.
	// The IDE server sets it, so the agent pane can say how long each thought
	// and the whole turn took, live and when the chat is reopened.
	At int64 `json:"at,omitempty"`
}

// EventHandler receives live agent updates. Return false to stop the run.
type EventHandler func(Event) bool

// withSteps returns a context for one tool call whose steps go out as
// "tool_step" events. args are the ones its tool_call event had, so a UI can
// tell whose steps they are. Call end when the tool returns.
func withSteps(ctx context.Context, step int, name, args string, emit func(Event) bool) (_ context.Context, end func()) {
	return steps.Listen(ctx, func(u steps.Update) {
		emit(Event{Type: "tool_step", Step: step, Name: name, Args: args, Content: u.Text, Output: u.Count, Going: u.Going})
	})
}
