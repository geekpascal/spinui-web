package tui

import (
	"strings"
	"testing"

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
	if got := lastNotice(m); !strings.Contains(got, "Updated to v0.2.0") || !strings.Contains(got, "start spinui again") {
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
