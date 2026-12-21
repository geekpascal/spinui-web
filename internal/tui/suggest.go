package tui

// suggest.go — the suggested next message (agent/suggest.go) in the
// terminal: once a turn finishes, the session's model is asked for the
// message the user is most likely to send next, and it shows dimmed in the
// empty box, where the placeholder is. Tab puts it in the box, and Enter
// sends it as anything typed; typing or Esc hides it, and the next turn
// takes it away. /suggestions turns it off (the IDE's Settings switch is the
// same one).

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
	"spinui/internal/config"
)

// promptPlaceholder is what the empty box says when there's no suggestion.
const promptPlaceholder = "Ask SpinUI to build, fix or explain something…"

// suggestTimeout bounds the suggestion request.
const suggestTimeout = 30 * time.Second

// suggestionMsg brings a turn's suggested next message ("" for none).
type suggestionMsg struct {
	run  int
	text string
}

// askSuggestion asks for the message to suggest after turn run, which
// finished. It asks nothing when suggestions are off.
func (m *model) askSuggestion(run int) tea.Cmd {
	config.Refresh() // switched off in the IDE since
	if !agent.SuggestionsEnabled() || m.suggest == nil || !m.recap.Finished() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), suggestTimeout)
	m.suggestCancel = cancel
	recap, suggest := m.recap, m.suggest
	return func() tea.Msg {
		defer cancel()
		text, _ := suggest(ctx, recap)
		return suggestionMsg{run: run, text: text}
	}
}

// showSuggestion puts a turn's suggestion in the empty box, if it's still
// for the latest turn and the box is still empty and idle.
func (m *model) showSuggestion(msg suggestionMsg) {
	text := strings.TrimSpace(msg.text)
	if text == "" || msg.run != m.runID || m.running || m.pending != nil || m.mode != modePrompt || m.input.Value() != "" {
		return
	}
	m.suggestion = text
	m.input.Placeholder = text
	m.fitInput()
	m.refresh()
}

// clearSuggestion hides the suggestion, and drops one still being asked for.
func (m *model) clearSuggestion() {
	if m.suggestCancel != nil {
		m.suggestCancel()
		m.suggestCancel = nil
	}
	if m.suggestion == "" {
		return
	}
	m.suggestion = ""
	m.input.Placeholder = promptPlaceholder
	m.fitInput()
}

// suggestionShown reports whether the empty box shows a suggestion.
func (m *model) suggestionShown() bool {
	return m.suggestion != "" && m.input.Value() == "" && m.mode == modePrompt && m.pending == nil
}

// acceptSuggestion is Tab on a shown suggestion: it goes in the box, to
// edit or send.
func (m *model) acceptSuggestion() {
	text := m.suggestion
	m.clearSuggestion()
	m.input.SetValue(text)
	m.input.CursorEnd()
	m.fitInput()
}

// hideSuggestionOnceTyped hides the suggestion once the box holds anything:
// typed, pasted, or taken from history.
func (m *model) hideSuggestionOnceTyped() {
	if m.suggestion != "" && m.input.Value() != "" {
		m.clearSuggestion()
	}
}

// placeholderRows is how many rows the textarea draws placeholder in: it
// wraps it as bubbles' placeholderView does.
func placeholderRows(text string, width int) int {
	if width < 1 {
		return 1
	}
	wrapped := ansi.Hardwrap(ansi.Wordwrap(text, width, ""), width, true)
	return max(len(strings.Split(strings.TrimSpace(wrapped), "\n")), 1)
}

// suggestionsCommand is /suggestions: it turns the suggested next message
// on or off, for the IDE too.
func (m *model) suggestionsCommand() {
	config.Refresh()
	on := !agent.SuggestionsEnabled()
	if err := agent.SetSuggestionsEnabled(on); err != nil {
		m.push(&block{kind: kindError, text: "Couldn't save the setting: " + err.Error()})
		return
	}
	if on {
		m.push(&block{kind: kindNotice, tone: "ok", text: "Suggestions on: after each turn a likely next message shows in the box, and Tab fills it in. Each costs one small extra request."})
		return
	}
	m.clearSuggestion()
	m.push(&block{kind: kindNotice, text: "Suggestions off: no next message is suggested after a turn. /suggestions turns them back on."})
}
