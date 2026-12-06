package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"spinui/internal/llm"
	"spinui/internal/localrun"
	"spinui/internal/update"
)

func lastNotice(m *model) string {
	for i := len(m.blocks) - 1; i >= 0; i-- {
		if b := m.blocks[i]; b.kind == kindNotice || b.kind == kindError {
			return b.text
		}
	}
	return ""
}

func TestUpdateNoticeOnlyWhenItShould(t *testing.T) {
	m := newTestModel(t)
	before := len(m.blocks)

	// Startup check found nothing new: say nothing.
	m.Update(updateStatusMsg{st: update.Status{Current: "v0.1.0", Latest: "v0.1.0", Enabled: true}})
	if len(m.blocks) != before {
		t.Fatalf("an up-to-date startup check should be silent: %q", lastNotice(m))
	}

	// Startup check found a release: one notice that says how to install.
	m.Update(updateStatusMsg{st: update.Status{Current: "v0.1.0", Latest: "v0.2.0", URL: "https://example.invalid/notes", Available: true, Notify: true, Enabled: true}})
	if got := lastNotice(m); !strings.Contains(got, "SpinUI v0.2.0 is available") || !strings.Contains(got, "/update install") {
		t.Fatalf("notice = %q", got)
	}

	// Asked with /update and up to date: say so.
	m.Update(updateStatusMsg{st: update.Status{Current: "v0.2.0", Latest: "v0.2.0"}, asked: true})
	if got := lastNotice(m); !strings.Contains(got, "up to date") {
		t.Fatalf("notice = %q", got)
	}

	// A failed install is reported, a successful one says to restart.
	m.Update(updateInstalledMsg{version: "v0.2.0"})
	if got := lastNotice(m); !strings.Contains(got, "Updated to v0.2.0") || !strings.Contains(got, "/restart") {
		t.Fatalf("notice = %q", got)
	}
}

func TestStartupCheckSkipsSourceBuildsAndOptOut(t *testing.T) {
	if startupUpdateCheck("5ca97f4") != nil || startupUpdateCheck("test") != nil {
		t.Fatal("source builds must not check on start")
	}
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "1")
	if startupUpdateCheck("v0.1.0") != nil {
		t.Fatal("SPINUI_NO_UPDATE_CHECK=1 must stop the startup check")
	}
}

func TestRestartSavesTheConversationAndQuits(t *testing.T) {
	m := newTestModel(t)
	var handedOver string
	m.opts.Restart = func(file string) { handedOver = file }

	m.running = true
	if cmd := m.command("/restart"); cmd != nil || handedOver != "" {
		t.Fatal("must not restart while a task is running")
	}
	if got := lastNotice(m); !strings.Contains(got, "Wait for the current task") {
		t.Fatalf("notice = %q", got)
	}

	m.running = false
	cmd := m.command("/restart")
	if cmd == nil || handedOver == "" || !m.quitting {
		t.Fatalf("restart did not hand over and quit (file %q, quitting %v)", handedOver, m.quitting)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("restart should quit the program so the terminal is restored first")
	}
	t.Cleanup(func() { _ = os.Remove(handedOver) })
	if _, err := os.Stat(handedOver); err != nil {
		t.Fatalf("conversation file missing: %v", err)
	}
}

func TestResumedConversationIsShown(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-not-real")
	sess, err := localrun.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(sess, Options{Version: "v0.2.2", Resumed: []llm.Message{
		{Role: "user", Content: "add a dark mode toggle"},
		{Role: "assistant", Content: "Done: the toggle is in the header."},
	}}, true)
	var kinds []string
	for _, b := range m.blocks {
		kinds = append(kinds, fmt.Sprint(b.kind)+":"+b.text)
	}
	joined := strings.Join(kinds, "|")
	if !strings.Contains(joined, "add a dark mode toggle") || !strings.Contains(joined, "the toggle is in the header") || !strings.Contains(joined, "Restarted on spinui v0.2.2") {
		t.Fatalf("restored conversation not shown: %s", joined)
	}
}

// An update that installed itself shows one line above the box, as Claude
// Code's does, instead of a notice in the transcript; it stays until
// /restart, and the command menu takes its place while open.
func TestAutoInstalledUpdateShowsALineAboveTheBox(t *testing.T) {
	m := newTestModel(t)
	m.opts.Restart = func(string) {}
	before, height := len(m.blocks), lipgloss.Height(m.View())

	m.Update(updateInstalledMsg{version: "v0.2.0", auto: true})
	if len(m.blocks) != before {
		t.Errorf("an update that installed itself added %q to the transcript", lastNotice(m))
	}
	lines := strings.Split(view(m), "\n")
	box := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "╭") {
			box = i
		}
	}
	if box < 1 || !strings.HasSuffix(strings.TrimRight(lines[box-1], " "), "✔ Update installed · /restart to apply") {
		t.Fatalf("no update line right above the box:\n%s", view(m))
	}
	if strings.TrimSpace(lines[box-1]) == lines[box-1] {
		t.Errorf("the line isn't right-aligned: %q", lines[box-1])
	}
	if h := lipgloss.Height(m.View()); h != height {
		t.Errorf("view is %d rows with the line, %d without: the transcript should give up the row", h, height)
	}

	typeKeys(m, "/re")
	if strings.Contains(view(m), "Update installed") {
		t.Error("the line should give way to the command menu")
	}
	m.input.Reset()
	m.fitInput()
	if !strings.Contains(view(m), "Update installed") {
		t.Error("the line should come back when the menu closes")
	}

	// Installed: the hourly look stops.
	if _, cmd := m.Update(autoUpdateTickMsg{}); cmd != nil {
		t.Error("kept looking for updates after one was installed")
	}
}

func TestStartupInstallsUnlessAutoUpdateIsOff(t *testing.T) {
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "")
	t.Setenv("SPINUI_NO_AUTO_UPDATE", "")
	if startupUpdateCheck("v0.1.0") == nil || autoUpdateTick("v0.1.0") == nil {
		t.Fatal("a release build should look for an update to install")
	}
	if autoUpdateTick("5ca97f4") != nil {
		t.Fatal("source builds must not install updates")
	}
	t.Setenv("SPINUI_NO_AUTO_UPDATE", "1")
	if autoUpdateTick("v0.1.0") != nil {
		t.Fatal("SPINUI_NO_AUTO_UPDATE=1 must stop the hourly install")
	}
	if startupUpdateCheck("v0.1.0") == nil {
		t.Fatal("SPINUI_NO_AUTO_UPDATE=1 should still check and say a release is available")
	}
}
