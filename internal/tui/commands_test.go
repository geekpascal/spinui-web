package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// typeKeys types s into the box a key at a time, as the terminal sends it.
func typeKeys(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func press(m *model, k tea.KeyType) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: k})
	return cmd
}

// menuLines is the menu as it shows above the text box, without colour.
func menuLines(m *model) []string {
	menu := m.menuView()
	if menu == "" {
		return nil
	}
	var out []string
	for _, l := range strings.Split(menu, "\n") {
		out = append(out, strings.TrimRight(ansi.Strip(l), " "))
	}
	return out
}

func matchNames(q string) []string {
	var out []string
	for _, it := range matchCommands(q) {
		out = append(out, it.cmd.name)
	}
	return out
}

func TestMatchCommands(t *testing.T) {
	if got := matchNames("re"); strings.Join(got[:3], " ") != "/remember /restart /resume" {
		t.Errorf("/re lists %v first, want the names that start with it", got)
	}
	if got := matchNames("mo"); got[0] != "/model" || got[1] != "/memory" {
		t.Errorf("/mo = %v, want /model, then /memory (which contains it)", got)
	}
	if got := matchNames("re"); len(got) != 3 {
		t.Errorf("/re = %v, want only the three names: descriptions count only when no name matches", got)
	}
	if got := matchNames("spend"); len(got) != 1 || got[0] != "/cost" {
		t.Errorf("/spend = %v, want /cost, whose description says spend", got)
	}
	if got := matchNames("yo"); len(got) != 1 || got[0] != "/auto" {
		t.Errorf("/yo = %v, want /auto through its alias /yolo", got)
	}
	if got := matchNames("zzz"); len(got) != 0 {
		t.Errorf("/zzz = %v, want nothing", got)
	}
	if n := len(matchCommands("")); n != len(slashCommands) {
		t.Errorf("a bare / lists %d commands, want all %d", n, len(slashCommands))
	}
}

// Typing / opens a menu above the box, like Claude Code's: each command and
// what it does, the chosen one marked ❯.
func TestTypingASlashOpensTheMenu(t *testing.T) {
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(was) })
	m := newTestModel(t)
	before := lipgloss.Height(m.View())
	typeKeys(m, "/h")
	lines := menuLines(m)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], " ❯ /help") || !strings.Contains(lines[0], "commands and keys") {
		t.Fatalf("menu = %q, want /help chosen with its description", lines)
	}
	if !strings.Contains(view(m), "commands and keys") {
		t.Fatal("the menu isn't on screen")
	}
	// The screen still fits the terminal: the transcript gave up the rows.
	if h := lipgloss.Height(m.View()); h != before {
		t.Errorf("view is %d rows with the menu open, %d without", h, before)
	}
	// The typed letter is bold in the name and the description.
	if raw := m.menuView(); !strings.Contains(raw, "\x1b[1") {
		t.Errorf("no bold in the menu: %q", raw)
	}

	// A space ends the name, and the menu with it.
	typeKeys(m, "elp me")
	if lines := menuLines(m); lines != nil {
		t.Errorf("menu still open after a space: %q", lines)
	}
}

func TestMenuKeys(t *testing.T) {
	m := newTestModel(t)
	m.history = []string{"an earlier message"}
	m.historyPos = 1

	typeKeys(m, "/re")
	press(m, tea.KeyDown)
	if lines := menuLines(m); len(lines) < 2 || !strings.HasPrefix(lines[1], " ❯ /restart") {
		t.Fatalf("↓ should choose /restart: %q", lines)
	}
	press(m, tea.KeyUp)
	press(m, tea.KeyUp) // wraps to the last match
	if lines := menuLines(m); !strings.HasPrefix(lines[len(lines)-1], " ❯ ") {
		t.Fatalf("↑ from the top should wrap to the bottom: %q", lines)
	}
	if m.input.Value() != "/re" {
		t.Fatalf("↑ took a history entry while the menu was open: %q", m.input.Value())
	}

	// Tab fills the chosen command in; one that takes text gets a space.
	m.menuSel = 0
	press(m, tea.KeyTab)
	if got := m.input.Value(); got != "/remember " {
		t.Fatalf("Tab filled in %q, want \"/remember \"", got)
	}

	// Enter on a command that needs text fills it in rather than running it.
	m.input.Reset()
	typeKeys(m, "/forg")
	press(m, tea.KeyEnter)
	if got := m.input.Value(); got != "/forget " || strings.Contains(view(m), "Usage") {
		t.Fatalf("Enter on /forget = %q, want it filled in and not run", got)
	}

	// Esc closes the menu until the text changes.
	m.input.Reset()
	typeKeys(m, "/mo")
	press(m, tea.KeyEsc)
	if menuLines(m) != nil {
		t.Fatal("Esc left the menu open")
	}
	typeKeys(m, "d")
	if menuLines(m) == nil {
		t.Fatal("typing after Esc should open the menu again")
	}
}

// Enter runs the chosen command even when only part of its name is typed.
func TestMenuEnterRunsTheChosenCommand(t *testing.T) {
	m := newTestModel(t)
	typeKeys(m, "/mo")
	press(m, tea.KeyEnter)
	if v := view(m); !strings.Contains(v, "Configured providers") {
		t.Fatalf("/mo + Enter should run /model:\n%s", v)
	}
	if m.input.Value() != "" || menuLines(m) != nil {
		t.Fatalf("box %q and menu %q after running, want both empty", m.input.Value(), menuLines(m))
	}
	if got := m.history[len(m.history)-1]; got != "/model" {
		t.Errorf("history has %q, want the command that ran", got)
	}
}

// No menu for paths, while an answer is typed, or with no match.
func TestMenuStaysClosed(t *testing.T) {
	m := newTestModel(t)
	for _, text := range []string{"/Users/me/shot.png", "/zzz", "fix /help"} {
		m.input.Reset()
		typeKeys(m, text)
		if lines := menuLines(m); lines != nil {
			t.Errorf("%q opened the menu: %q", text, lines)
		}
	}
	m.input.Reset()
	m.mode = modeAnswer
	typeKeys(m, "/h")
	if lines := menuLines(m); lines != nil {
		t.Errorf("the menu opened while answering a question: %q", lines)
	}
}

// /help is built from the same table, so every command is in both.
func TestHelpListsEveryCommand(t *testing.T) {
	for _, c := range slashCommands {
		if !strings.Contains(helpText, "`"+c.name) {
			t.Errorf("/help lacks %s", c.name)
		}
	}
}
