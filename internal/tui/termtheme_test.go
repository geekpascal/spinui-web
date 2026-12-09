package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestSchemeReport(t *testing.T) {
	for seq, want := range map[string]bool{"\x1b[?997;1n": true, "\x1b[?997;2n": false} {
		dark, ok := schemeReport([]byte(seq))
		if !ok || dark != want {
			t.Errorf("schemeReport(%q) = %v, %v; want %v, true", seq, dark, ok, want)
		}
	}
	for _, seq := range []string{"\x1b[?997;3n", "\x1b[?996n", "\x1b[27;2;13~", "\x1b[?997;1nX"} {
		if _, ok := schemeReport([]byte(seq)); ok {
			t.Errorf("schemeReport(%q) read a report", seq)
		}
	}
}

func TestParseBackground(t *testing.T) {
	for colour, want := range map[string]bool{
		"rgb:0000/0000/0000":       true,
		"rgb:1e1e/1e1e/1e1e":       true, // a dark grey, as in VS Code's dark themes
		"rgb:ffff/ffff/ffff":       false,
		"rgb:f5/f5/f5":             false, // two digits each
		"rgb:f/f/f":                false, // one digit each
		"rgb:101/121/202":          true,  // three digits each
		"rgba:ffff/ffff/ffff/ffff": false,
	} {
		dark, ok := parseBackground([]byte(colour))
		if !ok || dark != want {
			t.Errorf("parseBackground(%q) = %v, %v; want %v, true", colour, dark, ok, want)
		}
	}
	for _, colour := range []string{"", "rgb:", "rgb:ff/ff", "rgb:gg/00/00", "rgb:12345/0/0", "#ffffff", "cmy:0/0/0"} {
		if _, ok := parseBackground([]byte(colour)); ok {
			t.Errorf("parseBackground(%q) read a colour", colour)
		}
	}
}

// pipeInput is a termInput reading what the test writes, and the answers it
// reported.
func pipeInput(t *testing.T) (*termInput, *os.File, *[]bool) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	var got []bool
	in := &termInput{f: r, answer: func(dark bool) { got = append(got, dark) }}
	return in, w, &got
}

// readChunk writes chunk to the terminal side and returns what one Read,
// as Bubble Tea's input loop makes it, gives back.
func readChunk(t *testing.T, in *termInput, w *os.File, chunk string) string {
	t.Helper()
	if _, err := w.WriteString(chunk); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	n, err := in.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n])
}

func TestTermInputTakesAnswersOut(t *testing.T) {
	in, w, got := pipeInput(t)
	if s := readChunk(t, in, w, "hi\x1b[A"); s != "hi\x1b[A" {
		t.Errorf("keys came through as %q", s)
	}
	if s := readChunk(t, in, w, "ab\x1b]11;rgb:ffff/ffff/ffff\x07cd"); s != "abcd" {
		t.Errorf("BEL-ended answer: read %q, want %q", s, "abcd")
	}
	if s := readChunk(t, in, w, "\x1b]11;rgb:0000/0000/0000\x1b\\"); s != "" {
		t.Errorf("ST-ended answer: read %q, want nothing", s)
	}
	if len(*got) != 2 || (*got)[0] || !(*got)[1] {
		t.Errorf("answers reported %v, want [light dark]", *got)
	}
}

// An answer split across reads is held back until its end arrives, and
// what came before it isn't.
func TestTermInputHoldsASplitAnswer(t *testing.T) {
	in, w, got := pipeInput(t)
	if s := readChunk(t, in, w, "x\x1b]11;rgb:00"); s != "x" {
		t.Errorf("first part: read %q, want %q", s, "x")
	}
	if s := readChunk(t, in, w, "00/0000/0000\x1b"); s != "" {
		t.Errorf("second part, ending in half an ST: read %q, want nothing", s)
	}
	if s := readChunk(t, in, w, "\\y"); s != "y" {
		t.Errorf("last part: read %q, want %q", s, "y")
	}
	if len(*got) != 1 || !(*got)[0] {
		t.Errorf("answers reported %v, want [dark]", *got)
	}
}

// Esc is never held back waiting for more, and an Alt+] isn't taken for
// an answer.
func TestTermInputLetsEscapeThrough(t *testing.T) {
	in, w, got := pipeInput(t)
	for _, keys := range []string{"\x1b", "\x1b]", "\x1b]1"} {
		if s := readChunk(t, in, w, keys); s != keys {
			t.Errorf("read %q, want %q at once", s, keys)
		}
	}
	if len(*got) != 0 {
		t.Errorf("answers reported %v, want none", *got)
	}
}

func TestTermInputLetsANonAnswerThrough(t *testing.T) {
	in, w, got := pipeInput(t)
	// Something that starts like an answer but runs too long to be one.
	long := "\x1b]11;" + strings.Repeat("a", maxAnswer)
	if s := readChunk(t, in, w, long); s != long {
		t.Errorf("long run: read %q, want it whole", s)
	}
	// A malformed answer ends at the first control byte; what follows is
	// input again.
	if s := readChunk(t, in, w, "\x1b]11;rgb:zz\x1b[Aq"); s != "\x1b[Aq" {
		t.Errorf("malformed answer: read %q, want %q", s, "\x1b[Aq")
	}
	if len(*got) != 0 {
		t.Errorf("answers reported %v, want none", *got)
	}
}

// pipeTerminal is a terminal whose output the test reads.
func pipeTerminal(t *testing.T) (*terminal, *os.File) {
	t.Helper()
	in, _, _ := pipeInput(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	return &terminal{in: in, out: &termOutput{f: w}}, r
}

func readOut(t *testing.T, r *os.File) string {
	t.Helper()
	buf := make([]byte, 256)
	n, err := r.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n])
}

// The model asks for the background on each tick. After unansweredLimit
// questions go unanswered it keeps asking, every quietEvery: a terminal may
// answer nothing while it's hidden (the Claude app's Terminal panel) and
// answer again once it's back. An answer brings back backgroundEvery.
func TestThemeTicksKeepAskingWhenUnanswered(t *testing.T) {
	m := newTestModel(t)
	term, out := pipeTerminal(t)
	m.term = term
	reported := 0
	term.onAnswer(func(bool) { reported++ })
	for i := 1; i <= unansweredLimit+2; i++ {
		if _, cmd := m.Update(themeTickMsg{}); cmd == nil {
			t.Fatalf("tick %d scheduled no next tick", i)
		}
		if s := readOut(t, out); s != askBackground {
			t.Fatalf("tick %d wrote %q, want the background question", i, s)
		}
		want := backgroundEvery
		if i >= unansweredLimit {
			want = quietEvery
		}
		if got := term.askEvery(); got != want {
			t.Fatalf("after %d unanswered questions the next is in %v, want %v", i, got, want)
		}
	}
	term.in.filter([]byte("\x1b]11;rgb:ffff/ffff/ffff\x07"))
	if reported != 1 || term.unanswered.Load() != 0 {
		t.Fatalf("answer: reported %d, unanswered %d; want 1, 0", reported, term.unanswered.Load())
	}
	if got := term.askEvery(); got != backgroundEvery {
		t.Fatalf("after an answer the next question is in %v, want %v", got, backgroundEvery)
	}
}

// Getting focus back asks at once, and starts no second run of ticks. With
// scheme reports there's nothing to ask.
func TestFocusAsksForTheBackground(t *testing.T) {
	m := newTestModel(t)
	term, out := pipeTerminal(t)
	m.term = term
	if _, cmd := m.Update(tea.FocusMsg{}); cmd != nil {
		t.Fatal("focus scheduled a tick; the ticks already running go on")
	}
	if s := readOut(t, out); s != askBackground {
		t.Fatalf("focus wrote %q, want the background question", s)
	}
	m.Update(themeMsg{dark: true, scheme: true})
	m.Update(tea.FocusMsg{})
	if n := term.unanswered.Load(); n != 1 {
		t.Fatalf("%d questions out after a scheme report and focus, want 1 (the first)", n)
	}
}

// A scheme report means the terminal says when it changes, so the asking
// stops.
func TestSchemeReportStopsTheAsking(t *testing.T) {
	m := newTestModel(t)
	term, _ := pipeTerminal(t)
	m.term = term
	m.Update(themeMsg{dark: true, scheme: true})
	if _, cmd := m.Update(themeTickMsg{}); cmd != nil {
		t.Fatal("still asking after a scheme report")
	}
	if term.unanswered.Load() != 0 {
		t.Fatal("asked after a scheme report")
	}
}

// Quitting waits for an answer still on its way, and only then.
func TestQuitWaitsForAnAnswerOnItsWay(t *testing.T) {
	term, _ := pipeTerminal(t)
	start := time.Now()
	term.settle()
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("waited %v with no question out", d)
	}
	term.unanswered.Store(1)
	term.asked.Store(time.Now().UnixNano())
	start = time.Now()
	term.settle()
	if d := time.Since(start); d < answerWait-50*time.Millisecond {
		t.Errorf("waited %v for an answer on its way, want about %v", d, answerWait)
	}
}

// Switching to light redraws what was drawn for dark: the markdown's code
// spans and the user's turn.
func TestSetDarkRedrawsForTheNewBackground(t *testing.T) {
	was, wasDark := lipgloss.ColorProfile(), lipgloss.HasDarkBackground()
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(was)
		lipgloss.SetHasDarkBackground(wasDark)
	})
	m := newTestModel(t)
	m.push(&block{kind: kindUser, text: "what changed?"})
	m.push(&block{kind: kindAssistant, text: "Run `go test` to check."})
	m.refresh()

	const (
		darkCode  = "48;5;236"
		lightCode = "48;5;254"
		darkUser  = "48;2;29;26;51"    // cUserBg's dark #1D1A33
		lightUser = "48;2;241;239;255" // cUserBg's light #F1EFFF
	)
	v := m.View()
	if !strings.Contains(v, darkCode) || !strings.Contains(v, darkUser) {
		t.Fatal("the dark view lacks the dark code span or user tint")
	}

	m.Update(themeMsg{dark: false})
	v = m.View()
	if strings.Contains(v, darkCode) || strings.Contains(v, darkUser) {
		t.Error("dark colours are still drawn after switching to light")
	}
	if !strings.Contains(v, lightCode) || !strings.Contains(v, lightUser) {
		t.Error("the light code span or user tint isn't drawn after switching")
	}
	if lipgloss.HasDarkBackground() {
		t.Error("lipgloss still resolves adaptive colours for dark")
	}

	m.Update(themeMsg{dark: true})
	if v = m.View(); !strings.Contains(v, darkCode) || !strings.Contains(v, darkUser) {
		t.Error("switching back to dark didn't redraw for dark")
	}
}

// Back from the plan editor, the terminal is asked for scheme reports again:
// an editor that uses them too turns them off as it quits.
func TestBackFromTheEditorTurnsSchemeReportsOn(t *testing.T) {
	m := newTestModel(t)
	term, out := pipeTerminal(t)
	m.term = term
	m.Update(planEditedMsg{err: os.ErrNotExist})
	if s := readOut(t, out); s != enableSchemeUpdates {
		t.Fatalf("wrote %q, want scheme reports turned on", s)
	}
}
