package agent

// suggest.go — the next message SpinUI suggests once a turn has finished.
//
// When a turn ends with its answer (not a stop, not an error), the IDE and
// the terminal app ask the session's own model, on its quick path, for the
// one message the user is most likely to send next: what is wrong or left to
// do in the work just done. It shows as dimmed text in the empty box; Tab
// puts it in the box and Enter sends it, as with anything typed. It costs one
// small request per turn, and SPINUI_NO_SUGGESTIONS=1 (the Settings switch,
// /suggestions in the terminal) turns it off.
//
// The request is made after the turn has ended, so the box is free at once
// and the suggestion comes a moment later.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"spinui/internal/config"
	"spinui/internal/llm"
)

// SuggestionsOffEnv turns suggested next messages off when set to 1.
const SuggestionsOffEnv = "SPINUI_NO_SUGGESTIONS"

// SuggestionsEnabled reports whether a finished turn suggests a next
// message. It does unless SPINUI_NO_SUGGESTIONS says otherwise.
func SuggestionsEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(SuggestionsOffEnv)))
	return v == "" || v == "0" || v == "false" || v == "no" || v == "off"
}

// SetSuggestionsEnabled saves the switch in the settings file, which the IDE
// and the terminal app share.
func SetSuggestionsEnabled(on bool) error {
	value := "1"
	if on {
		value = ""
	}
	_, err := config.SetValue(SuggestionsOffEnv, value)
	return err
}

// TurnRecap is the end of the conversation a suggestion is asked from: the
// user's last message, the final answer, the tool calls and what was still
// failing when the turn ended. Note builds it from the turn's events.
type TurnRecap struct {
	Task    string // the user's last message, as they wrote it
	Answer  string // the agent's final answer
	Partial bool   // the turn stopped at the step limit
	Calls   []string

	failures []turnFailure
	finished bool
}

// turnFailure is a command, test or check that failed. key names what
// failed, so the same thing passing later takes it off the list.
type turnFailure struct {
	key  string
	text string
}

// NewTurnRecap starts the recap of a turn that task began.
func NewTurnRecap(task string) *TurnRecap {
	return &TurnRecap{Task: strings.TrimSpace(userTextOf(task))}
}

// Finished reports whether the turn ended with its answer.
func (r *TurnRecap) Finished() bool { return r != nil && r.finished }

// Failures lists what was still failing when the turn ended.
func (r *TurnRecap) Failures() []string {
	out := make([]string, 0, len(r.failures))
	for _, f := range r.failures {
		out = append(out, f.text)
	}
	return out
}

// Note folds one of the turn's events into the recap.
func (r *TurnRecap) Note(e Event) {
	if r == nil {
		return
	}
	switch e.Type {
	case "tool_call":
		r.Calls = append(r.Calls, callLine(e.Name, e.Args))
	case "tool_result":
		key := failureKey(e.Name, e.Args)
		switch {
		case e.Error != "":
			r.fail(key, resultFailure(e))
		case e.Name == "check_page" && len(e.Problems) > 0:
			var titles []string
			for _, p := range e.Problems {
				titles = append(titles, p.Title)
			}
			r.fail(key, callLine(e.Name, e.Args)+" found: "+clip(strings.Join(titles, "; "), 300))
		default:
			r.pass(key)
		}
	case "test_failure":
		text := fmt.Sprintf("auto-test `%s` failed in %s", e.Content, e.Name)
		if tail := lastLines(e.Output, 6, 400); tail != "" {
			text += ":\n" + tail
		}
		if e.RolledBack {
			text += "\n(the project was reset to before the change)"
		}
		r.fail("test:"+e.Name+":"+e.Content, text)
	case "test":
		r.pass("test:" + e.Name + ":" + strings.TrimSuffix(e.Content, " passed"))
	case "done":
		r.Answer, r.Partial, r.finished = e.Answer, e.Partial, true
	}
}

func (r *TurnRecap) fail(key, text string) {
	r.pass(key)
	r.failures = append(r.failures, turnFailure{key: key, text: text})
}

// pass takes key off the failures: it was run again and worked.
func (r *TurnRecap) pass(key string) {
	kept := r.failures[:0]
	for _, f := range r.failures {
		if f.key != key {
			kept = append(kept, f)
		}
	}
	r.failures = kept
}

// maxRecapCalls is how many tool calls the prompt lists; a long turn's
// later calls say most about where it ended.
const maxRecapCalls = 30

// prompt is the request's user message.
func (r *TurnRecap) prompt() string {
	var b strings.Builder
	b.WriteString("The developer's last message:\n")
	b.WriteString(clip(r.Task, 1500))
	b.WriteString("\n\nThe agent's final answer:\n")
	b.WriteString(headTail(strings.TrimSpace(r.Answer), 600, 1400))
	if r.Partial {
		b.WriteString("\n\nThe turn stopped at its step limit before the work was finished.")
	}
	if n := len(r.Calls); n > 0 {
		fmt.Fprintf(&b, "\n\nTool calls this turn (%d):\n", n)
		calls := r.Calls
		if n > maxRecapCalls {
			fmt.Fprintf(&b, "- … %d earlier calls\n", n-maxRecapCalls)
			calls = calls[n-maxRecapCalls:]
		}
		for _, c := range calls {
			b.WriteString("- " + c + "\n")
		}
	} else {
		b.WriteString("\n\nThe agent called no tools this turn.\n")
	}
	if fails := r.Failures(); len(fails) > 0 {
		b.WriteString("\nStill failing when the turn ended:\n")
		for _, f := range fails {
			b.WriteString("- " + f + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// SuggestSystemPrompt is what the suggestion request asks. Stand-in models in
// tests know the request by its first line.
const SuggestSystemPrompt = `You predict the next message a developer will send to their coding agent, right after the agent finished a turn.

You get the developer's last message, the agent's final answer, the tools it called, and anything still failing when the turn ended.

Reply with the single message the developer is most likely to send next, as they would type it: in their own voice, one short line of at most 12 words. Aim it at what is wrong or still left to do in the work just done: a failing test or check to fix, a step the answer says remains, a question the answer asked them, or a quick check of the result.

Rules:
- Plain text only: no quotes, no labels, no explanation, no emoji.
- Never thank, praise or greet.
- Don't repeat the developer's last message.
- If the turn was small talk, a question that was fully answered, or there's no clear next step, reply with exactly: NONE`

// suggestMaxTokens leaves room for a model that thinks a little even on its
// quick path; the reply itself is one line.
const suggestMaxTokens = 400

// maxSuggestionRunes is the longest suggestion shown: anything longer isn't
// the one short line that was asked for.
const maxSuggestionRunes = 140

// SuggestNext asks client, on its quick path, for the message the user is
// most likely to send after the turn r recaps. It returns "" when the turn
// didn't finish, when it was small talk, or when the model sees no clear
// next step; it makes no request in the first two cases.
func SuggestNext(ctx context.Context, client *llm.Client, r *TurnRecap) (string, error) {
	if client == nil || !r.Finished() {
		return "", nil
	}
	if len(r.Calls) == 0 && isSmallTalk(r.Task) {
		return "", nil
	}
	raw, err := client.QuickComplete(ctx, SuggestSystemPrompt, r.prompt(), suggestMaxTokens)
	if err != nil {
		return "", err
	}
	return cleanSuggestion(raw, r.Task), nil
}

var (
	thinkBlockRE      = regexp.MustCompile(`(?s)<think>.*?</think>`)
	suggestionLabelRE = regexp.MustCompile(`(?i)^(?:next message|suggested message|suggestion|developer|user|you|me)\s*:\s*`)
	noneRE            = regexp.MustCompile(`(?i)^none\b`)
)

// cleanSuggestion makes the model's reply one plain line, or "" when it
// isn't a usable suggestion.
func cleanSuggestion(raw, task string) string {
	s := thinkBlockRE.ReplaceAllString(raw, "")
	line := ""
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			line = l
			break
		}
	}
	line = strings.TrimLeft(line, "-*>• ")
	line = suggestionLabelRE.ReplaceAllString(line, "")
	for {
		trimmed := strings.TrimSpace(line)
		trimmed = trimPair(trimmed, `"`, `"`)
		trimmed = trimPair(trimmed, "“", "”")
		trimmed = trimPair(trimmed, "'", "'")
		trimmed = trimPair(trimmed, "`", "`")
		trimmed = trimPair(trimmed, "*", "*")
		if trimmed == line {
			break
		}
		line = trimmed
	}
	line = strings.Join(strings.Fields(line), " ")
	if line == "" || noneRE.MatchString(strings.Trim(line, ".!*_ ")) {
		return ""
	}
	if utf8.RuneCountInString(line) > maxSuggestionRunes {
		return ""
	}
	if strings.EqualFold(strings.TrimRight(line, ".!? "), strings.TrimRight(strings.TrimSpace(task), ".!? ")) {
		return ""
	}
	return line
}

func trimPair(s, open, close string) string {
	if len(s) >= len(open)+len(close) && strings.HasPrefix(s, open) && strings.HasSuffix(s, close) {
		return strings.TrimSpace(s[len(open) : len(s)-len(close)])
	}
	return s
}

// callLine is a tool call as one short line: the tool and what it was given
// most, "run_command(go test ./...)".
func callLine(name, args string) string {
	if arg := mainArg(args); arg != "" {
		return name + "(" + clip(arg, 100) + ")"
	}
	return name
}

// mainArg is the argument that says most about a call: its command, path,
// address or query.
func mainArg(args string) string {
	var m map[string]any
	if json.Unmarshal([]byte(args), &m) != nil {
		return ""
	}
	for _, k := range []string{"command", "path", "url", "query", "pattern", "name", "action", "from"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.Join(strings.Fields(v), " ")
		}
	}
	return ""
}

func failureKey(name, args string) string { return name + ":" + mainArg(args) }

// resultFailure says what a failed tool result was, with the end of its
// output for a command.
func resultFailure(e Event) string {
	text := callLine(e.Name, e.Args) + " failed"
	if e.Name == "run_command" && e.ExitCode != 0 {
		text = fmt.Sprintf("%s failed (exit %d)", callLine(e.Name, e.Args), e.ExitCode)
		if tail := lastLines(e.Output, 6, 400); tail != "" {
			return text + ":\n" + tail
		}
	}
	if msg := firstLineOf(e.Error); msg != "" && !strings.HasPrefix(msg, "exit status") {
		text += ": " + clip(msg, 200)
	}
	return text
}

func firstLineOf(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(s)
}

// lastLines is the last n lines of s, at most max bytes, indented to sit
// under a list item.
func lastLines(s string, n, max int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.TrimSpace(strings.Join(lines, "\n"))
	if len(out) > max {
		cut := out[len(out)-max:]
		for cut != "" && !utf8.RuneStart(cut[0]) {
			cut = cut[1:]
		}
		out = "…" + cut
	}
	if out == "" {
		return ""
	}
	return "  " + strings.ReplaceAll(out, "\n", "\n  ")
}

// clip shortens s to at most n runes, ending it with "…".
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// headTail keeps the start and the end of a long text, where an answer says
// what it did and what is left.
func headTail(s string, head, tail int) string {
	r := []rune(s)
	if len(r) <= head+tail {
		return s
	}
	return strings.TrimSpace(string(r[:head])) + "\n[…]\n" + strings.TrimSpace(string(r[len(r)-tail:]))
}
