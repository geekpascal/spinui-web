package agent

import (
	"regexp"
	"strings"

	"spinui/internal/tools"
)

// Truncation recovery: when the model hits max output tokens it often either
// (a) keeps emitting prose until length again, or (b) stops with a short
// "I'll continue…" and no tools — which used to end the run. These helpers
// steer the model back to tool calls and allow a capped soft-resume.

const maxSoftResumesPerRun = 2
const maxIncompleteResumesPerRun = 8

var openPlanTodoRe = regexp.MustCompile(`(?m)^\s*[-*]\s+\[\s\]`)

// truncRecovery tracks length-limit stalls within a single agent run.
type truncRecovery struct {
	consecutiveLength int
	softResumes       int
	awaitingResume    bool
	incompleteResumes int
}

func (t *truncRecovery) noteLength() {
	t.consecutiveLength++
	t.awaitingResume = true
}

func (t *truncRecovery) noteSalvageOrIncompleteTool() {
	t.awaitingResume = true
}

func (t *truncRecovery) noteToolProgress() {
	t.consecutiveLength = 0
	t.awaitingResume = false
}

// lengthContinuePrompt is injected when finish_reason=length with no tool calls.
func lengthContinuePrompt(consecutive int) string {
	base := "Your previous reply was cut off by the output token limit. " +
		"Resume the unfinished work NOW with a tool call " +
		"(edit_file, append_file, write_file, or run_command). " +
		"Do not continue long prose. Keep each write under ~6000 characters; " +
		"prefer edit_file for partial changes and append_file for the rest of a large file."
	if consecutive >= 2 {
		return base + " You have hit the length limit repeatedly — stop rewriting whole files; " +
			"use smaller edit_file / append_file chunks only."
	}
	return base
}

// toolLengthContinuePrompt is injected after tool calls when finish_reason=length
// (often mid-tool JSON that was salvaged or rejected as incomplete).
func toolLengthContinuePrompt() string {
	return "Your output was cut off mid-tool-call by the token limit. " +
		"Continue immediately: if a file write was partial, read_file to verify, " +
		"then append_file (or edit_file) for the remainder in small chunks. " +
		"Do not only describe the next step — call a tool."
}

// softResumePrompt is injected once/twice when the model stops without tools
// right after a truncation episode instead of ending the run.
func softResumePrompt() string {
	return "You stopped after being truncated, without calling a tool. " +
		"The task is not finished. Resume now with a tool call " +
		"(edit_file / append_file / run_command as needed). " +
		"Do not only summarize what you will do."
}

// trySoftResume returns a resume prompt if we should keep the loop going.
func (t *truncRecovery) trySoftResume() (prompt string, ok bool) {
	if t == nil || !t.awaitingResume || t.softResumes >= maxSoftResumesPerRun {
		return "", false
	}
	t.softResumes++
	t.awaitingResume = false
	t.consecutiveLength = 0
	return softResumePrompt(), true
}

func incompleteResumePrompt(openPlan bool) string {
	msg := "You stopped without finishing. Do not only announce the next action. " +
		"Resume NOW with a tool call (edit_file, write_file, append_file, manage_plan, lint_code, or run_command)."
	if openPlan {
		msg += " The approved plan still has unchecked todos — implement the next one immediately and tick it when done."
	}
	return msg
}

// looksLikePrematureStop reports a reply that ends by announcing work instead
// of doing it ("Let me fix that."). Only the last paragraph counts: an answer
// that says "I'll" somewhere in an explanation is finished, and so is one that
// ends by asking the user something or offering "let me know".
func looksLikePrematureStop(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" {
		return true
	}
	if i := strings.LastIndex(s, "\n\n"); i >= 0 {
		s = strings.TrimSpace(s[i+2:])
	}
	if strings.HasSuffix(s, "?") {
		return false // waiting on the user, not stalled
	}
	for _, polite := range []string{"let me know", "let me explain", "let me clarify"} {
		s = strings.ReplaceAll(s, polite, "")
	}
	markers := []string{
		"let me ", "let's ",
		"i'll ", "i will ", "i am going to ", "i'm going to ",
		"next i'll ", "now i'll ", "now let ",
		"one more", "one bug", "except one",
		"re-lint", "relint",
		"hang on", "give me a moment",
		"i'm about to", "i am about to",
	}
	for _, m := range markers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return strings.HasSuffix(s, "...") || strings.HasSuffix(s, "…") || strings.HasSuffix(s, ":")
}

// announcementOnly is the longest reply that can be a bare "Let me look at
// the files." from a model that has not used a tool yet this turn.
const announcementOnly = 280

func userAskedToContinue(task string) bool {
	s := strings.ToLower(strings.TrimSpace(task))
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "[workspace context:") {
		if idx := strings.Index(s, "]\n\n"); idx >= 0 {
			s = strings.TrimSpace(s[idx+3:])
		}
	}
	if s == "?" || s == "??" || s == "and?" {
		return true
	}
	needles := []string{
		"continue", "keep going", "keep working", "finish it", "finish the",
		"resume", "are you done", "you done", "not done", "why did you stop",
		"don't stop", "do not stop", "still incomplete", "not finished",
	}
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func planHasOpenTodos(reg *tools.Registry) bool {
	if reg == nil {
		return false
	}
	active := strings.TrimSpace(reg.ActiveProjectName())
	if active == "" {
		return false
	}
	candidates := []string{active + "/.spinui/plan.md"}
	if id := strings.TrimSpace(reg.ActiveAgent()); id != "" {
		candidates = append(candidates, active+"/.spinui/plan-"+id+".md")
	}
	for _, path := range candidates {
		data, ok := reg.ReadFile(path)
		if !ok || data == "" {
			continue
		}
		if openPlanTodoRe.MatchString(data) {
			return true
		}
	}
	return false
}

func (t *truncRecovery) tryIncompleteResume(text string, openPlan, sawTools, userContinue bool) (prompt string, ok bool) {
	if t == nil || t.incompleteResumes >= maxIncompleteResumesPerRun {
		return "", false
	}
	premature := looksLikePrematureStop(text)
	if !premature && !(openPlan && (sawTools || userContinue)) {
		return "", false
	}
	// A turn with no tool work and no plan is a conversation: only a short
	// bare announcement counts as stalling. Long answers are finished.
	if premature && !sawTools && !openPlan && len(strings.TrimSpace(text)) > announcementOnly {
		return "", false
	}
	t.incompleteResumes++
	return incompleteResumePrompt(openPlan), true
}
