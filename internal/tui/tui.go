// Package tui is SpinUI's full-screen terminal interface: a chat with the
// agent about the current folder, with streaming replies, live tool activity,
// and approval prompts for commands, plans and questions.
package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"spinui/internal/localrun"
)

// Run takes over the terminal until the user quits.
func Run(sess *localrun.Session, opts Options) error {
	// Ask the terminal for its background once, before Bubble Tea owns stdin.
	dark := lipgloss.HasDarkBackground()
	m := newModel(sess, opts, dark)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	m.out = p
	_, err := p.Run()
	if m.cancel != nil {
		m.cancel()
	}
	return err
}
