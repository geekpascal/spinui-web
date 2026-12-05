package tui

import (
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

// HyperlinksAllowed is whether out is a terminal that handles marked links
// (OSC 8) well while a program has the mouse. There the TUI marks each web
// address it opens on a click, and the terminal shows a hand over it, as a
// browser does over a link.
func HyperlinksAllowed(out *os.File) bool {
	return hyperlinksAllowed(os.Getenv, out != nil && term.IsTerminal(int(out.Fd())))
}

// hyperlinksAllowed lists the terminals that show a hand over a marked link
// and still leave a plain click on it to the program. FORCE_HYPERLINK=1 or 0,
// the usual switch, overrides the list. Left out on purpose:
//   - Terminal.app, which doesn't know marked links, and lets no program set
//     its pointer;
//   - the Claude app's Terminal panel, which already shows a hand over a plain
//     web address, but asks before it opens a marked one;
//   - tmux and screen, which pass marked links on only when set up to.
func hyperlinksAllowed(getenv func(string) string, terminal bool) bool {
	if v := strings.TrimSpace(getenv("FORCE_HYPERLINK")); v != "" {
		return v != "0" && !strings.EqualFold(v, "false")
	}
	if !terminal || getenv("TMUX") != "" || getenv("STY") != "" {
		return false
	}
	switch getenv("TERM_PROGRAM") {
	case "vscode", "iTerm.app", "WezTerm", "ghostty":
		return true
	case "Apple_Terminal", "claude-desktop", "tmux":
		return false
	}
	switch {
	case getenv("KITTY_WINDOW_ID") != "", getenv("TERM") == "xterm-kitty":
	case getenv("WT_SESSION") != "": // Windows Terminal
	case vteVersion(getenv("VTE_VERSION")) >= 5001: // GNOME Terminal and kin, VTE 0.50.1 on
	default:
		return false
	}
	return true
}

func vteVersion(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0
	}
	return n
}

// markLinks marks each web address in a transcript line as a link (OSC 8),
// over exactly the cells linkAt opens on a click: it matches linkRE on the
// same text ansi.Strip keeps.
func markLinks(line string) string {
	if !strings.Contains(line, "http") {
		return line
	}
	var plain strings.Builder
	var at []int // at[i] is where byte i of the plain text is in line
	var state byte
	for i := 0; i < len(line); {
		seq, _, n, next := ansi.DecodeSequence(line[i:], state, nil)
		if n <= 0 {
			break
		}
		if seq[0] != ansi.ESC {
			for j := range len(seq) {
				at = append(at, i+j)
			}
			plain.WriteString(seq)
		}
		state = next
		i += n
	}
	text := plain.String()
	var b strings.Builder
	last := 0
	for _, loc := range linkRE.FindAllStringIndex(text, -1) {
		start, end := at[loc[0]], at[loc[1]-1]+1
		b.WriteString(line[last:start])
		b.WriteString(ansi.SetHyperlink(text[loc[0]:loc[1]]))
		b.WriteString(line[start:end])
		b.WriteString(ansi.ResetHyperlink())
		last = end
	}
	if last == 0 {
		return line
	}
	b.WriteString(line[last:])
	return b.String()
}
