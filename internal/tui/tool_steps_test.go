package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
)

// The status line says what a tool that takes a while is doing, in the room
// there is.
func TestStatusLineShowsTheToolsStep(t *testing.T) {
	m := newTestModel(t)
	m.running, m.runStarted = true, time.Now()
	const args = `{"url":"https://www.coursera.org/"}`
	event := func(typ, content, count string, going bool) {
		// As the agent's events are written down, so the test reads the same
		// whatever the struct has.
		line, _ := json.Marshal(map[string]any{"type": typ, "name": "take_design", "args": args, "content": content, "output": count, "going": going})
		var e agent.Event
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatal(err)
		}
		m.applyEvent(e)
	}
	status := func(width int) string {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 34})
		line := m.statusView()
		if w := lipgloss.Width(line); w > width {
			t.Errorf("in %d columns the line is %d wide: %q", width, w, ansi.Strip(line))
		}
		return ansi.Strip(line)
	}
	has := func(line, want string) {
		t.Helper()
		if !strings.Contains(line, want) {
			t.Errorf("the status line is %q, want %q in it", line, want)
		}
	}

	event("tool_call", "", "", false)
	has(status(120), "Taking the design of coursera.org…")
	event("tool_step", "Opening it at phone size", "", true)
	has(status(120), "Taking the design of coursera.org: opening it at phone size  ")
	event("tool_step", "Scrolling through it at phone size", "201 files", true)
	has(status(120), "Taking the design of coursera.org: scrolling through it at phone size, 201 files  ")
	has(status(70), " Scrolling through it at phone size, 201 files  ")
	has(status(44), " Scrolling through i")

	// Over: the line keeps it until the next, or until the tool is done.
	event("tool_step", "Scrolled through it at phone size", "225 files", false)
	has(status(120), ": scrolling through it at phone size, 201 files  ")
	event("tool_result", "", "", false)
	if line := status(120); strings.Contains(line, "phone size") {
		t.Errorf("the tool is done, and the status line is still %q", line)
	}

	event("tool_call", "", "", false)
	event("tool_step", "Downloading the rest", "", true)
	m.stop()
	has(status(120), "Stopping…")
}
