package agent

// Truncation recovery: when the model hits max output tokens it often either
// (a) keeps emitting prose until length again, or (b) stops with a short
// "I'll continue…" and no tools — which used to end the run. These helpers
// steer the model back to tool calls and allow a capped soft-resume.

const maxSoftResumesPerRun = 2

// truncRecovery tracks length-limit stalls within a single agent run.
type truncRecovery struct {
	consecutiveLength int
	softResumes       int
	awaitingResume    bool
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
