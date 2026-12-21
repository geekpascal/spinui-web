package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// slashCommand is one command the text box accepts. The table feeds both
// /help and the menu that opens as you type "/".
type slashCommand struct {
	name    string   // "/model"
	args    string   // "[provider] [model]": what /help shows after the name
	desc    string   // markdown; `code` shows as plain text in the menu
	aliases []string // also accepted and matched, never listed
	needArg bool     // Enter from the menu fills it in instead of running it
}

var slashCommands = []slashCommand{
	{name: "/help", desc: "commands and keys", aliases: []string{"/?"}},
	{name: "/model", args: "[provider] [model]", desc: "show or switch the model"},
	{name: "/mcp", desc: "MCP servers and their tools"},
	{name: "/skills", desc: "installed skills"},
	{name: "/brain", desc: "this project's .spinui/ brain (design, assets, arch, research, deliverables)"},
	{name: "/memory", desc: "what SpinUI remembers about this project"},
	{name: "/remember", args: "<text>", desc: "add a note the agent follows every run", needArg: true},
	{name: "/forget", args: "<n>", desc: "remove memory number n from /memory", needArg: true},
	{name: "/auto", desc: "toggle running shell commands without asking", aliases: []string{"/yolo"}},
	{name: "/open", desc: "open this folder in the browser IDE, starting it if needed"},
	{name: "/suggestions", desc: "toggle the suggested next message after each turn (one small extra request per turn)", aliases: []string{"/suggest"}},
	{name: "/cost", desc: "tokens and spend so far", aliases: []string{"/usage"}},
	{name: "/files", desc: "files created, edited, or deleted this session", aliases: []string{"/diff"}},
	{name: "/update", desc: "check for a newer SpinUI now (`/update install` installs it; updates also install by themselves)", aliases: []string{"/upgrade"}},
	{name: "/restart", desc: "switch to a newly installed SpinUI, keeping this conversation"},
	{name: "/clear", desc: "start a fresh conversation", aliases: []string{"/new"}},
	{name: "/resume", desc: "restore the last conversation in this folder"},
	{name: "/quit", desc: "leave", aliases: []string{"/exit", "/q"}},
}

// commandTable is the markdown table /help shows.
func commandTable() string {
	var b strings.Builder
	b.WriteString("| | |\n|---|---|\n")
	for _, c := range slashCommands {
		usage := c.name
		if c.args != "" {
			usage += " " + c.args
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", usage, c.desc)
	}
	return b.String()
}

// menuMatch is a command the menu lists, and where the typed text matched
// its name (-1: it matched an alias or the description).
type menuMatch struct {
	cmd *slashCommand
	at  int
}

// matchCommands lists the commands for what follows the "/": names that
// start with it, then names and aliases that contain it. Only when no name
// matches does it look in what the commands do: no name contains "spend",
// so "/spend" lists /cost, whose description does.
func matchCommands(query string) []menuMatch {
	q := strings.ToLower(query)
	var starts, contains, described []menuMatch
	for i := range slashCommands {
		c := &slashCommands[i]
		name := strings.TrimPrefix(c.name, "/")
		switch at := strings.Index(name, q); {
		case at == 0:
			starts = append(starts, menuMatch{c, 1})
		case at > 0:
			contains = append(contains, menuMatch{c, at + 1})
		case aliasMatches(c, q):
			contains = append(contains, menuMatch{c, -1})
		case strings.Contains(strings.ToLower(plainDesc(c)), q):
			described = append(described, menuMatch{c, -1})
		}
	}
	if len(starts)+len(contains) == 0 {
		return described
	}
	return append(starts, contains...)
}

func aliasMatches(c *slashCommand, q string) bool {
	for _, a := range c.aliases {
		if strings.Contains(strings.TrimPrefix(a, "/"), q) {
			return true
		}
	}
	return false
}

func plainDesc(c *slashCommand) string { return strings.ReplaceAll(c.desc, "`", "") }

// menuQuery is what follows the "/" while the box holds one command name
// and nothing else, and whether the menu applies at all.
func (m *model) menuQuery() (string, bool) {
	if m.mode != modePrompt || m.pending != nil {
		return "", false
	}
	v := m.input.Value()
	if !strings.HasPrefix(v, "/") || strings.ContainsAny(v, " \t\n") || strings.Contains(v[1:], "/") {
		return "", false
	}
	if v == m.menuClosedFor {
		return "", false
	}
	return v[1:], true
}

// menuItems is what the menu lists now; nil while it is closed.
func (m *model) menuItems() []menuMatch {
	q, ok := m.menuQuery()
	if !ok {
		return nil
	}
	if q != m.menuFor {
		m.menuFor, m.menuSel = q, 0
	}
	items := matchCommands(q)
	if m.menuSel >= len(items) {
		m.menuSel = 0
	}
	return items
}

// menuKey handles the keys the menu takes while it is open: ↑/↓ choose,
// Tab fills the command in, Enter runs it (or fills in one that needs
// text), Esc closes the menu until the text changes.
func (m *model) menuKey(key string) (bool, bool) {
	items := m.menuItems()
	if len(items) == 0 {
		return false, false
	}
	switch key {
	case "up", "ctrl+p":
		m.menuSel = (m.menuSel - 1 + len(items)) % len(items)
	case "down", "ctrl+n":
		m.menuSel = (m.menuSel + 1) % len(items)
	case "tab":
		m.fillCommand(items[m.menuSel].cmd)
	case "enter":
		c := items[m.menuSel].cmd
		if c.needArg {
			m.fillCommand(c)
			return true, false
		}
		m.input.SetValue(c.name)
		return true, true
	case "esc":
		m.menuClosedFor = m.input.Value()
	default:
		return false, false
	}
	m.layout() // the menu's height may have changed
	return true, false
}

// fillCommand puts c in the box, with a space after it when it takes text.
func (m *model) fillCommand(c *slashCommand) {
	v := c.name
	if c.args != "" {
		v += " "
	}
	m.input.SetValue(v)
	m.input.CursorEnd()
	m.fitInput()
}

const (
	menuMaxRows  = 8
	menuNameCols = 18
)

// menuView lists the matching commands above the text box, the chosen one
// marked ❯ in the accent colour, with the typed letters in bold.
func (m *model) menuView() string {
	items := m.menuItems()
	if len(items) == 0 {
		return ""
	}
	first := 0
	if m.menuSel >= menuMaxRows {
		first = m.menuSel - menuMaxRows + 1
	}
	last := min(first+menuMaxRows, len(items))
	descCol := 3 + menuNameCols
	descWidth := max(m.width-descCol-1, 10)
	q := m.menuFor
	var lines []string
	for i := first; i < last; i++ {
		it := items[i]
		chosen := i == m.menuSel
		base, strong := sMuted, sBold
		marker := "   "
		if chosen {
			base, strong = sAccent, sAccent.Bold(true)
			marker = sAccent.Render(" ❯ ")
		}
		name := emphasize(it.cmd.name, it.at, len(q), base, strong)
		name += strings.Repeat(" ", max(menuNameCols-lipgloss.Width(it.cmd.name), 1))
		desc := plainDesc(it.cmd)
		at := -1
		if q != "" {
			at = strings.Index(strings.ToLower(desc), strings.ToLower(q))
		}
		wrapped := strings.Split(ansi.Wordwrap(emphasize(desc, at, len(q), base, strong), descWidth, ""), "\n")
		for j, row := range wrapped {
			if j == 0 {
				lines = append(lines, marker+name+row)
			} else {
				lines = append(lines, strings.Repeat(" ", descCol)+row)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// emphasize renders s in base with n bytes from at in strong (none when at
// is -1).
func emphasize(s string, at, n int, base, strong lipgloss.Style) string {
	if at < 0 || n == 0 || at+n > len(s) {
		return base.Render(s)
	}
	return base.Render(s[:at]) + strong.Render(s[at:at+n]) + base.Render(s[at+n:])
}
