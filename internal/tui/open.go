package tui

import tea "github.com/charmbracelet/bubbletea"

// openDoneMsg reports how /open went.
type openDoneMsg struct {
	notice  *block
	started string // the IDE's address, when /open started it
	err     error
}

// openCommand handles /open: show this folder in the browser IDE, starting
// the IDE first when it isn't running. Starting takes a moment, so it runs
// off the event loop and the notice says what is happening.
func (m *model) openCommand() tea.Cmd {
	if m.opts.OpenInBrowser == nil {
		m.push(&block{kind: kindError, text: "Opening the browser IDE is not available here."})
		return nil
	}
	if m.opening {
		return nil
	}
	m.opening = true
	notice := m.push(&block{kind: kindNotice, text: "Opening this folder in the browser IDE…"})
	open, dir := m.opts.OpenInBrowser, m.sess.Dir
	return func() tea.Msg {
		started, err := open(dir)
		return openDoneMsg{notice: notice, started: started, err: err}
	}
}

func (m *model) showOpened(msg openDoneMsg) {
	m.opening = false
	b := msg.notice
	switch {
	case msg.err != nil:
		b.kind, b.tone, b.text = kindError, "", msg.err.Error()
	case msg.started != "":
		b.tone = "ok"
		b.text = "Started the browser IDE at " + msg.started + " and opened this folder. It keeps running after you quit."
	default:
		b.tone = "ok"
		b.text = "Opened this folder in the browser IDE."
	}
	b.invalidate()
}
