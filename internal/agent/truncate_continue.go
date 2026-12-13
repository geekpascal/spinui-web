package agent

import (
	"regexp"
	"strings"
	"unicode"

	"spinui/internal/tools"
)

// Truncation recovery: when the model hits max output tokens it often either
// (a) keeps emitting prose until length again, or (b) stops with a short
// "I'll continue…" and no tools — which used to end the run. These helpers
// steer the model back to tool calls and allow a capped soft-resume.

const maxSoftResumesPerRun = 2
const maxIncompleteResumesPerRun = 8
const maxEmptyRepliesPerRun = 2

var openPlanTodoRe = regexp.MustCompile(`(?m)^\s*[-*]\s+\[\s\]`)

// truncRecovery tracks length-limit stalls within a single agent run.
type truncRecovery struct {
	consecutiveLength int
	softResumes       int
	awaitingResume    bool
	incompleteResumes int
	emptyReplies      int
	// askedForReply is set once tryEmptyReply has asked for the reply: what
	// comes back is that reply, not a stall.
	askedForReply bool
}

// emptyReplyPrompt asks for the reply a turn left out. It doesn't push toward
// tools: a model that thought "I should ask what they'd like to build" must be
// free to just ask.
func emptyReplyPrompt() string {
	return "Your last turn ended without a message or a tool call, so the user saw nothing. " +
		"Write your reply to the user now. If the task still needs work, make the next tool call instead."
}

// tryEmptyReply handles a turn that ended with thinking only: no text and no
// tool call. Some models (DeepSeek among them) do this now and then. It isn't
// a stall, so the run quietly asks for the reply instead of resuming the task.
func (t *truncRecovery) tryEmptyReply(text string) (prompt string, ok bool) {
	if t == nil || strings.TrimSpace(text) != "" || t.emptyReplies >= maxEmptyRepliesPerRun {
		return "", false
	}
	t.emptyReplies++
	t.askedForReply = true
	return emptyReplyPrompt(), true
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
	t.askedForReply = false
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
	if openPlan {
		// Often the work is done and only the boxes aren't: asking to build
		// "the next one" then had the model redo finished steps, or spend
		// its rounds until the step limit.
		return "The plan still has unticked steps. First tick every step you have already finished, " +
			"with manage_plan action=\"check\" and steps naming them: a finished step left unticked tells the user it isn't done. " +
			"Then, if a step is really left, do it now with a tool call; if none is, stop with a short summary."
	}
	return "You stopped without finishing. Do not only announce the next action. " +
		"Resume NOW with a tool call (edit_file, write_file, append_file, manage_plan, lint_code, or run_command)."
}

// looksLikePrematureStop reports a reply that ends by announcing work instead
// of doing it ("Let me fix that."). Only the last paragraph counts: an answer
// that says "I'll" somewhere in an explanation is finished, and so is one that
// ends by asking the user something or offering "let me know".
func looksLikePrematureStop(text string) bool {
	all := trimDecoration(strings.ToLower(strings.TrimSpace(text)))
	if all == "" {
		return true
	}
	s := all
	if i := strings.LastIndex(s, "\n\n"); i >= 0 {
		s = strings.TrimSpace(s[i+2:])
	}
	if strings.HasSuffix(s, "?") || waitsOnUser(all, s) {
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

// trimDecoration drops what a reply may end with after its last word or
// punctuation: spaces and emoji ("…and I'll go from there. 🚀").
func trimDecoration(s string) string {
	return strings.TrimRightFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.So, unicode.Sk, unicode.Cf) || r == '\ufe0f'
	})
}

// userInvites are phrases that hand the turn back to the user.
var userInvites = []string{
	"tell me", "let me know", "would you like", "do you want", "want me to",
	"should i ", "shall i ", "your call", "up to you", "if you'd like",
	"if you want", "if you'd prefer", "if you prefer", "if you'd rather",
	"say the word", "say so", "just say", "just ask", "when you're ready", "once you", "which one", "what would you",
	"what do you", "how would you",
}

// handOverRe matches a sentence that asks the user to hand something over.
var handOverRe = regexp.MustCompile(`(^|[.!:]\s+|\n|please\s+|just\s+)(paste|send|share|give|provide|upload|attach|drop|point me|add your|enter your)\b`)

// waitsOnUser reports a reply that ends by asking the user something, even when
// its last sentence isn't the question: "What would you like to build? …
// Tell me what it's for, and I'll go from there." all is the whole reply,
// last its final paragraph (both lower case).
func waitsOnUser(all, last string) bool {
	for _, phrase := range userInvites {
		if strings.Contains(last, phrase) {
			return true
		}
	}
	// A request for something only the user has: "Paste your key and I'll
	// add the server."
	if handOverRe.MatchString(last) {
		return true
	}
	// A question to the user ("…you…?") in the last two paragraphs.
	tail := all
	if i := strings.LastIndex(all, "\n\n"); i >= 0 {
		if j := strings.LastIndex(all[:i], "\n\n"); j >= 0 {
			tail = all[j+2:]
		}
	}
	for {
		q := strings.IndexByte(tail, '?')
		if q < 0 {
			return false
		}
		sentence := tail[:q]
		if k := strings.LastIndexAny(sentence, ".!\n"); k >= 0 {
			sentence = sentence[k+1:]
		}
		if strings.Contains(sentence, "you") {
			return true
		}
		tail = tail[q+1:]
	}
}

// smallTalk is a message that is only a greeting or thanks. It sets no task,
// so the agent's reply to it is never pushed into "keep going".
var smallTalk = map[string]bool{
	"hi": true, "hey": true, "hello": true, "hiya": true, "yo": true, "sup": true,
	"howdy": true, "hi there": true, "hey there": true, "hello there": true,
	"good morning": true, "good afternoon": true, "good evening": true, "gm": true,
	"thanks": true, "thank you": true, "thanks a lot": true, "thank you so much": true,
	"thx": true, "ty": true, "cool": true, "nice": true, "great": true, "awesome": true,
}

func isSmallTalk(task string) bool {
	s := strings.ToLower(userTextOf(task))
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r)
	}), " ")
	return smallTalk[s]
}

// userTextOf strips the workspace context SpinUI puts in front of the user's
// message.
func userTextOf(task string) string {
	s := strings.TrimSpace(task)
	if strings.HasPrefix(strings.ToLower(s), "[workspace context:") {
		if idx := strings.Index(s, "]\n\n"); idx >= 0 {
			s = strings.TrimSpace(s[idx+3:])
		}
	}
	return s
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
	// Still empty after tryEmptyReply's asks, or the reply it asked for:
	// neither is an announcement of work, so only an open plan keeps going.
	if (strings.TrimSpace(text) == "" || t.askedForReply) && !openPlan {
		t.askedForReply = false
		return "", false
	}
	t.askedForReply = false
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
