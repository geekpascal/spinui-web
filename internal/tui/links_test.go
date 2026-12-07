package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestHyperlinksOnlyWhereTheTerminalShowsAHand(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		tty  bool
		want bool
	}{
		{"VS Code or Cursor", map[string]string{"TERM_PROGRAM": "vscode"}, true, true},
		{"iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app"}, true, true},
		{"WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm"}, true, true},
		{"Ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, true, true},
		{"kitty", map[string]string{"TERM": "xterm-kitty"}, true, true},
		{"Windows Terminal", map[string]string{"WT_SESSION": "4c1f"}, true, true},
		{"GNOME Terminal", map[string]string{"VTE_VERSION": "7600"}, true, true},
		{"old VTE", map[string]string{"VTE_VERSION": "5000"}, true, false},
		{"Terminal.app", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, true, false},
		{"Claude's Terminal panel", map[string]string{"TERM_PROGRAM": "claude-desktop"}, true, false},
		{"tmux in Cursor", map[string]string{"TERM_PROGRAM": "vscode", "TMUX": "/tmp/tmux-501/default,1,0"}, true, false},
		{"unknown terminal", map[string]string{"TERM": "xterm-256color"}, true, false},
		{"not a terminal", map[string]string{"TERM_PROGRAM": "vscode"}, false, false},
		{"turned on", map[string]string{"TERM_PROGRAM": "Apple_Terminal", "FORCE_HYPERLINK": "1"}, true, true},
		{"turned off", map[string]string{"TERM_PROGRAM": "vscode", "FORCE_HYPERLINK": "0"}, true, false},
	}
	for _, c := range cases {
		got := hyperlinksAllowed(func(k string) string { return c.env[k] }, c.tty)
		if got != c.want {
			t.Errorf("%s: hyperlinksAllowed = %v, want %v", c.name, got, c.want)
		}
	}
}

// marked lists the links marked in s: each one's address and the text it
// covers, without styling.
func marked(s string) (links [][2]string) {
	const open, end = "\x1b]8;;", "\x07"
	for {
		i := strings.Index(s, open)
		if i < 0 {
			return links
		}
		s = s[i+len(open):]
		j := strings.Index(s, end)
		url := s[:j]
		s = s[j+len(end):]
		if url == "" {
			continue // a link's end
		}
		k := strings.Index(s, ansi.ResetHyperlink())
		if k < 0 {
			return append(links, [2]string{url, "(never ends)"})
		}
		links = append(links, [2]string{url, ansi.Strip(s[:k])})
		s = s[k:]
	}
}

func TestMarkLinksCoversExactlyTheAddresses(t *testing.T) {
	lines := []string{
		"plain words, no address",
		sLink.Render("http://127.0.0.1:4321/index.html"),
		" ↗ " + sBold.Render("Preview") + "  " + sLink.Render("http://127.0.0.1:4321/index.html") + sFaint.Render("  click to open"),
		"│ see " + sAccent.Render("https://example.com/a") + "b?q=1 and (https://example.org/docs) — 日本語 http://x.test/y",
	}
	for _, line := range lines {
		got := markLinks(line)
		if ansi.Strip(got) != ansi.Strip(line) {
			t.Errorf("marking changed the text:\n got %q\nwant %q", ansi.Strip(got), ansi.Strip(line))
		}
		var want [][2]string
		for _, u := range linkRE.FindAllString(ansi.Strip(line), -1) {
			want = append(want, [2]string{u, u})
		}
		if have := marked(got); len(have) != len(want) || (len(want) > 0 && strings.Join(flat(have), "|") != strings.Join(flat(want), "|")) {
			t.Errorf("in %q the links are %q, want %q", ansi.Strip(line), have, want)
		}
		if len(want) == 0 && got != line {
			t.Errorf("a line without an address changed: %q", got)
		}
	}
}

func flat(links [][2]string) (out []string) {
	for _, l := range links {
		out = append(out, l[0], l[1])
	}
	return out
}

// Where the terminal shows a hand over links, the transcript's addresses are
// marked over exactly the cells a click opens, and the screen keeps its width.
func TestTranscriptLinksAreMarkedWhereAClickOpensThem(t *testing.T) {
	const url = "http://127.0.0.1:4321/index.html"
	for _, on := range []bool{true, false} {
		m := newTestModel(t)
		m.opts.Hyperlinks = on
		m.push(&block{kind: kindPreview, text: url})
		m.refresh()

		screen := m.View()
		links := marked(screen)
		if !on {
			if strings.Contains(screen, "\x1b]8;") {
				t.Fatalf("with links off the screen marks %q", links)
			}
			continue
		}
		if len(links) != 1 || links[0] != [2]string{url, url} {
			t.Fatalf("the screen marks %q, want the Preview address", links)
		}
		for i, line := range strings.Split(screen, "\n") {
			if w := ansi.StringWidth(line); w > m.width {
				t.Errorf("screen line %d is %d wide, more than the %d of the window", i, w, m.width)
			}
			if strings.Count(line, "\x1b]8;;http") != strings.Count(line, ansi.ResetHyperlink()) {
				t.Errorf("screen line %d leaves a link open: %q", i, line)
			}
		}

		// The marked cells are the ones linkAt opens.
		header := lipgloss.Height(m.headerView())
		for i, line := range m.lines {
			plain := ansi.Strip(line)
			at := strings.Index(plain, url)
			if at < 0 {
				continue
			}
			row := header + i - m.vp.YOffset
			first := ansi.StringWidth(plain[:at])
			last := first + ansi.StringWidth(url) - 1
			if m.linkAt(first, row) != url || m.linkAt(last, row) != url {
				t.Errorf("a click on the marked address doesn't open it")
			}
			if m.linkAt(first-1, row) != "" || m.linkAt(last+1, row) != "" {
				t.Errorf("a click beside the marked address opens it")
			}
		}
	}
}
