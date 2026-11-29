package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"spinui/internal/update"
)

type updateStatusMsg struct {
	st    update.Status
	err   error
	asked bool // the user typed /update, so report even "up to date"
}

type updateInstalledMsg struct {
	version string
	err     error
}

// startupUpdateCheck mentions a newer release once, on start. It uses the
// saved answer when it is less than a day old, and does nothing for source
// builds or when SPINUI_NO_UPDATE_CHECK is set.
func startupUpdateCheck(version string) tea.Cmd {
	if !update.IsRelease(version) || !update.Enabled() {
		return nil
	}
	return checkUpdates(version, false, false)
}

func checkUpdates(version string, force, asked bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		st, err := update.Check(ctx, version, force)
		return updateStatusMsg{st: st, err: err, asked: asked}
	}
}

func installUpdate(version string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		rel, err := update.Latest(ctx, version)
		if err != nil {
			return updateInstalledMsg{err: err}
		}
		target, err := update.Target()
		if err != nil {
			return updateInstalledMsg{err: err}
		}
		installed, err := update.Install(ctx, rel, target, version)
		return updateInstalledMsg{version: installed, err: err}
	}
}

// updateCommand handles /update (check now) and /update install, which
// installs only because the user typed it.
func (m *model) updateCommand(args []string) tea.Cmd {
	if len(args) > 0 && args[0] == "install" {
		m.push(&block{kind: kindNotice, text: "Downloading and checking the latest SpinUI release…"})
		return installUpdate(m.opts.Version)
	}
	m.push(&block{kind: kindNotice, text: "Checking GitHub for a newer SpinUI…"})
	return checkUpdates(m.opts.Version, true, true)
}

func (m *model) showUpdateStatus(msg updateStatusMsg) {
	if msg.err != nil {
		if msg.asked {
			m.push(&block{kind: kindError, text: msg.err.Error()})
		}
		return
	}
	st := msg.st
	switch {
	case msg.asked && !st.Available:
		m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("spinui %s is up to date.", st.Current)})
	case st.Available && !update.IsRelease(st.Current) && msg.asked:
		m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("This spinui was built from source (%s). The latest release is %s (%s). Type /update install to replace it.", st.Current, st.Latest, st.URL)})
	case st.Available && (msg.asked || st.Notify):
		m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("↑ SpinUI %s is available (you have %s). Type /update install to install it. What's new: %s", st.Latest, st.Current, st.URL)})
	}
}

func (m *model) showUpdateInstalled(msg updateInstalledMsg) {
	if msg.err != nil {
		m.push(&block{kind: kindError, text: "Update failed: " + msg.err.Error()})
		return
	}
	m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("✓ Updated to %s. Quit and start spinui again to use it.", msg.version)})
}
