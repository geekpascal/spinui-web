// Package tui is SpinUI's full-screen terminal interface: a chat with the
// agent about the current folder, with streaming replies, live tool activity,
// and approval prompts for commands, plans and questions.
package tui

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"spinui/internal/localrun"
)

// Run takes over the terminal until the user quits.
func Run(sess *localrun.Session, opts Options) error {
	// Ask the terminal for its background before Bubble Tea owns stdin, and
	// follow it after that (termtheme.go).
	dark := lipgloss.HasDarkBackground()
	m := newModel(sess, opts, dark)
	popts := []tea.ProgramOption{tea.WithAltScreen(), tea.WithMouseCellMotion()}
	m.term = newTerminal(os.Stdin, os.Stdout)
	if m.term != nil {
		// Focus reports say when the terminal is back in use, a good moment
		// to ask for its background again (termtheme.go).
		popts = append(popts, tea.WithInput(m.term.in), tea.WithOutput(m.term.out), tea.WithReportFocus())
	}
	p := tea.NewProgram(m, popts...)
	m.out = p
	if m.term != nil {
		m.term.onAnswer(func(dark bool) { go p.Send(themeMsg{dark: dark}) })
		defer m.term.write(resetSchemeUpdates)
	}
	// Ask for Shift+Enter to arrive apart from Enter (see keys.go), and put
	// the terminal back afterwards.
	fmt.Fprint(os.Stdout, enableModifiedKeys)
	defer fmt.Fprint(os.Stdout, resetModifiedKeys)
	_, err := p.Run()
	if m.cancel != nil {
		m.cancel()
	}
	m.stopPreviews()
	m.closePlanPage()
	return err
}
