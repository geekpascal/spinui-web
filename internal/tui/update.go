package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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
	auto    bool // installed by itself, not by /update install
}

// startupUpdateCheck looks for a newer release on start. With auto-update
// on (the default) it installs one in the background; with
// SPINUI_NO_AUTO_UPDATE it only says one is available. It uses the saved
// answer when it is under an hour old, and does nothing for source builds
// or when SPINUI_NO_UPDATE_CHECK is set.
func startupUpdateCheck(version string) tea.Cmd {
	if !update.IsRelease(version) || !update.Enabled() {
		return nil
	}
	if update.AutoEnabled() {
		return autoUpdate(version)
	}
	return checkUpdates(version, false, false)
}

// autoUpdateEvery is how often a long session looks again. A look asks
// GitHub when the saved answer is about an hour old, so a session and an
// IDE running side by side don't both ask.
const autoUpdateEvery = time.Hour

// autoUpdateTickMsg is the hourly look for a release to install.
type autoUpdateTickMsg struct{}

func autoUpdateTick(version string) tea.Cmd {
	if !update.IsRelease(version) || !update.AutoEnabled() {
		return nil
	}
	return tea.Tick(autoUpdateEvery, func(time.Time) tea.Msg { return autoUpdateTickMsg{} })
}

// autoUpdate installs a newer release without asking. It says nothing when
// there is none, or when another spinui is installing it (the once-a-minute
// look at the program on disk notices when that one is done). When the
// install fails, as in a folder this user can't write, it says a release is
// available, as before auto-update.
func autoUpdate(version string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		target, err := update.Target()
		if err == nil {
			var installed string
			installed, err = update.AutoInstall(ctx, version, target)
			if err == nil {
				if installed == "" {
					return nil
				}
				return updateInstalledMsg{version: installed, auto: true}
			}
		}
		st, err := update.Check(ctx, version, false)
		return updateStatusMsg{st: st, err: err}
	}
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
	m.notifiedInstalled = true
	m.updateReady = msg.version
	if !msg.auto {
		m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("✓ Updated to %s. Type /restart to switch to it now; this conversation comes with you.", msg.version)})
	}
	m.layout()
}

// updateLineView is the line above the text box once a newer spinui is
// installed, until /restart switches to it: "✔ Update installed · /restart
// to apply", as Claude Code says it. The command menu takes its place while
// it is open.
func (m *model) updateLineView() string {
	if m.updateReady == "" || len(m.menuItems()) > 0 {
		return ""
	}
	text := "✔ Update installed · /restart to apply"
	if m.opts.Restart == nil {
		text = "✔ Update installed · restart spinui to apply"
	}
	line := sOK.Render(text)
	return strings.Repeat(" ", max(m.width-lipgloss.Width(line)-1, 0)) + line
}

// installedCheckMsg is the once-a-minute look at whether an update (from
// another terminal or the IDE) has replaced the spinui program on disk.
type installedCheckMsg struct{}

func watchInstalled() tea.Cmd {
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return installedCheckMsg{} })
}

// noticeInstalled shows the update line once a newer spinui is installed
// than the one running here, by another terminal UI, the IDE or `spinui
// update`. It reports whether it showed it.
func (m *model) noticeInstalled() bool {
	if m.notifiedInstalled || m.opts.Restart == nil {
		return false
	}
	v, ok := update.InstalledUpdate()
	if !ok || v == m.opts.Version {
		return false
	}
	m.notifiedInstalled = true
	m.updateReady = v
	m.layout()
	return true
}

// restartCommand handles /restart: save the conversation, quit cleanly, and
// let the CLI start the spinui now on disk with it.
func (m *model) restartCommand() tea.Cmd {
	if m.running {
		m.push(&block{kind: kindNotice, tone: "warn", text: "Wait for the current task to finish (or press Ctrl+C) before restarting."})
		return nil
	}
	if m.opts.Restart == nil {
		m.push(&block{kind: kindError, text: "Restarting isn't available here. Quit and start spinui again."})
		return nil
	}
	file, err := m.sess.SaveConversation()
	if err != nil {
		m.push(&block{kind: kindError, text: "Could not save this conversation for the restart: " + err.Error()})
		return nil
	}
	m.opts.Restart(file)
	m.quitting = true
	return m.quit()
}
