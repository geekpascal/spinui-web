package tui

import (
	"bytes"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// Following the terminal's background while SpinUI runs.
//
// Run asks the terminal for its background once, at launch. Many terminals
// follow the system's light or dark appearance, though, and that can switch
// while SpinUI is open (some systems switch at set times of day). SpinUI
// notices in two ways:
//
//   - Terminals with colour scheme updates (mode 2031: Ghostty, kitty, and
//     recent xterm.js as in Cursor) send ESC [ ? 997 ; 1 n when they turn
//     dark and ESC [ ? 997 ; 2 n when they turn light, and send the same
//     report when asked with ESC [ ? 996 n. Bubble Tea passes these on as
//     unknown sequences (keys.go).
//   - Others, such as Terminal.app and older xterm.js, tell only when asked
//     for their background colour (OSC 11), so SpinUI asks every
//     backgroundEvery, until a scheme report shows the terminal tells by
//     itself. Bubble Tea v1 can't parse the answer, ESC ] 11 ; rgb:… ended by
//     BEL or ESC \, and would type it into the chat box, so termInput takes
//     answers out of the input before Bubble Tea reads it.
//
// A terminal can leave questions unanswered for a while: the Claude app's
// Terminal panel answers only while it's on screen, so a session left open
// overnight in a hidden panel gets no answers until the panel is shown
// again. SpinUI never stops asking. After unansweredLimit questions in a row
// go unanswered it asks every quietEvery instead of every backgroundEvery,
// and it asks at once when the terminal gets focus back (mode 1004).
//
// Windows keeps the launch check only: its console input doesn't pass these
// sequences on as bytes.
const (
	enableSchemeUpdates = "\x1b[?2031h"
	resetSchemeUpdates  = "\x1b[?2031l"
	askScheme           = "\x1b[?996n"
	askBackground       = "\x1b]11;?\x07"

	backgroundEvery = 2 * time.Second
	// unansweredLimit: once a terminal leaves this many questions in a row
	// unanswered, SpinUI asks only every quietEvery, until it answers again.
	unansweredLimit = 3
	quietEvery      = 10 * time.Second
)

// themeMsg says the terminal's background is dark or light. scheme marks a
// mode 2031 report: a terminal that sends those says when it changes.
type themeMsg struct {
	dark   bool
	scheme bool
}

// themeTickMsg is the time to ask the terminal for its background again.
type themeTickMsg struct{}

var schemeReportRE = regexp.MustCompile(`^\x1b\[\?997;([12])n$`)

// schemeReport reads a mode 2031 report: 1 is dark, 2 is light.
func schemeReport(seq []byte) (dark, ok bool) {
	m := schemeReportRE.FindSubmatch(seq)
	if m == nil {
		return false, false
	}
	return m[1][0] == '1', true
}

// terminal is SpinUI's own hold on the terminal Bubble Tea draws on: its
// input with background answers taken out, and its output, shared with
// Bubble Tea so a question goes out between frames, never inside one.
type terminal struct {
	in         *termInput
	out        *termOutput
	unanswered atomic.Int32 // background questions since the last answer
	asked      atomic.Int64 // when the last one went out, in Unix nanoseconds
}

// newTerminal wraps in and out when both are terminals on a system whose
// terminal input arrives as bytes, and returns nil otherwise.
func newTerminal(in, out *os.File) *terminal {
	if runtime.GOOS == "windows" || !isTerminal(in) || !isTerminal(out) {
		return nil
	}
	return &terminal{in: &termInput{f: in}, out: &termOutput{f: out}}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// write sends seq to the terminal between Bubble Tea's frames.
func (t *terminal) write(seq string) { _, _ = t.out.WriteString(seq) }

// askBackground asks the terminal for its background colour.
func (t *terminal) askBackground() {
	t.unanswered.Add(1)
	t.asked.Store(time.Now().UnixNano())
	t.write(askBackground)
}

// askEvery is how long to wait before the next question: backgroundEvery
// while the terminal answers, quietEvery once it has left the last
// unansweredLimit questions unanswered.
func (t *terminal) askEvery() time.Duration {
	if t.unanswered.Load() >= unansweredLimit {
		return quietEvery
	}
	return backgroundEvery
}

// onAnswer sets what happens with each background answer; call it before
// Bubble Tea starts reading.
func (t *terminal) onAnswer(report func(dark bool)) {
	t.in.answer = func(dark bool) {
		t.unanswered.Store(0)
		report(dark)
	}
}

// nextThemeTick schedules the next background question, after d.
func nextThemeTick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return themeTickMsg{} })
}

// answerWait is how long an answer gets to arrive before SpinUI quits.
const answerWait = 300 * time.Millisecond

// settle waits until an answer to the last background question has had
// answerWait to arrive, so it reaches termInput and isn't left for the
// shell SpinUI hands the terminal back to, typed at its prompt.
func (t *terminal) settle() {
	if t.unanswered.Load() == 0 {
		return
	}
	if wait := answerWait - time.Since(time.Unix(0, t.asked.Load())); wait > 0 {
		time.Sleep(wait)
	}
}

// watchTheme asks the terminal for its scheme reports (once Bubble Tea has
// it in raw mode, so the first report isn't echoed) and starts asking for
// its background in case it doesn't send them.
func (m *model) watchTheme() tea.Cmd {
	if m.term == nil {
		return nil
	}
	t := m.term
	return tea.Batch(func() tea.Msg {
		t.write(enableSchemeUpdates + askScheme)
		return nil
	}, nextThemeTick(backgroundEvery))
}

// setDark redraws everything for a dark or light background: lipgloss's
// adaptive colours, the markdown style, and every render kept from before.
func (m *model) setDark(dark bool) tea.Cmd {
	if m.r.dark == dark {
		return nil
	}
	lipgloss.SetHasDarkBackground(dark)
	m.r.setDark(dark)
	for _, b := range m.blocks {
		b.invalidate()
	}
	m.marks = nil
	m.refresh()
	return repaintAll()
}

// handOver runs cmd, which gives the terminal to another program (an
// editor), after any background answer still on its way, so the answer
// isn't typed into that program. While it runs Bubble Tea handles no
// messages, so no question goes out.
func (m *model) handOver(cmd tea.Cmd) tea.Cmd {
	if m.term == nil {
		return cmd
	}
	t := m.term
	return tea.Sequence(func() tea.Msg {
		t.settle()
		return nil
	}, cmd)
}

// takeBack turns scheme reports back on when the terminal returns from
// another program: an editor that uses them too (Neovim) turns them off as
// it quits.
func (m *model) takeBack() {
	if m.term != nil {
		m.term.write(enableSchemeUpdates)
	}
}

// quit ends the session, after any background answer still on its way.
func (m *model) quit() tea.Cmd {
	m.quitting = true
	if m.term == nil {
		return tea.Quit
	}
	t := m.term
	return tea.Sequence(func() tea.Msg {
		t.settle()
		return nil
	}, tea.Quit)
}

// backgroundAnswer is how an answer to askBackground starts.
var backgroundAnswer = []byte("\x1b]11;")

// maxAnswer bounds an answer: bytes held back as the start of one are let
// through as input after all once there are more of them than this.
const maxAnswer = 64

// termInput is the terminal's input with the answers to askBackground taken
// out. Its Fd is the terminal's, so Bubble Tea still puts the terminal in
// raw mode and can cancel a read.
type termInput struct {
	f      *os.File
	held   []byte          // the start of an answer whose end hasn't arrived
	answer func(dark bool) // called for each answer
}

func (t *termInput) Fd() uintptr                 { return t.f.Fd() }
func (t *termInput) Name() string                { return t.f.Name() }
func (t *termInput) Write(p []byte) (int, error) { return t.f.Write(p) }
func (t *termInput) Close() error                { return t.f.Close() }

// Read reads from the terminal and returns what it read with any answers
// taken out. Only Bubble Tea's input loop reads, so held needs no lock.
func (t *termInput) Read(p []byte) (int, error) {
	room := len(p) - len(t.held)
	if room <= 0 { // not with Bubble Tea's 256-byte reads
		n := copy(p, t.held)
		t.held = t.held[n:]
		return n, nil
	}
	n, err := t.f.Read(p[:room])
	data := p[:n]
	if len(t.held) > 0 {
		data = append(t.held, data...)
		t.held = nil
	}
	return copy(p, t.filter(data)), err
}

// filter returns data without the complete answers in it, holding back an
// answer that data ends partway through.
func (t *termInput) filter(data []byte) []byte {
	var out []byte
	for {
		i := bytes.Index(data, backgroundAnswer)
		if i < 0 {
			if out == nil {
				return data
			}
			return append(out, data...)
		}
		out = append(out, data[:i]...)
		rest := data[i:]
		end, next := answerEnd(rest)
		if end < 0 {
			if len(rest) <= maxAnswer {
				t.held = append([]byte(nil), rest...)
				return out
			}
			// Too long to be an answer: let its start through as input.
			out = append(out, rest[:len(backgroundAnswer)]...)
			data = rest[len(backgroundAnswer):]
			continue
		}
		if dark, ok := parseBackground(rest[len(backgroundAnswer):end]); ok && t.answer != nil {
			t.answer(dark)
		}
		data = rest[next:]
	}
}

// answerEnd finds the end of the answer that answer starts with: where its
// colour ends and where what follows it starts. end is -1 when answer stops
// before its end. A control byte other than its terminator ends a malformed
// answer there.
func answerEnd(answer []byte) (end, next int) {
	for j := len(backgroundAnswer); j < len(answer); j++ {
		switch b := answer[j]; {
		case b == 0x07: // BEL
			return j, j + 1
		case b == 0x1b && j+1 == len(answer):
			return -1, -1
		case b == 0x1b && answer[j+1] == '\\': // ST
			return j, j + 2
		case b < 0x20 || b == 0x7f:
			return j, j
		}
	}
	return -1, -1
}

// parseBackground reads an answer's colour, rgb:R/G/B with one to four hex
// digits each (rgba: has a fourth, ignored), and whether it is dark: the
// same test lipgloss makes at launch, lightness below a half.
func parseBackground(colour []byte) (dark, ok bool) {
	s := string(colour)
	switch {
	case strings.HasPrefix(s, "rgb:"):
		s = s[len("rgb:"):]
	case strings.HasPrefix(s, "rgba:"):
		s = s[len("rgba:"):]
	default:
		return false, false
	}
	parts := strings.Split(s, "/")
	if len(parts) < 3 {
		return false, false
	}
	var c [3]float64
	for i := range c {
		p := parts[i]
		if p == "" || len(p) > 4 {
			return false, false
		}
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return false, false
		}
		c[i] = float64(v) / float64(uint64(1)<<(4*len(p))-1)
	}
	_, _, l := colorful.Color{R: c[0], G: c[1], B: c[2]}.Hsl()
	return l < 0.5, true
}

// termOutput is the terminal's output with every write made whole before the
// next starts, so a question never lands inside one of Bubble Tea's frames.
type termOutput struct {
	f  *os.File
	mu sync.Mutex
}

func (t *termOutput) Fd() uintptr                { return t.f.Fd() }
func (t *termOutput) Name() string               { return t.f.Name() }
func (t *termOutput) Read(p []byte) (int, error) { return t.f.Read(p) }
func (t *termOutput) Close() error               { return t.f.Close() }

func (t *termOutput) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.f.Write(p)
}

func (t *termOutput) WriteString(s string) (int, error) { return t.Write([]byte(s)) }
