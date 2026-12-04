package tui

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"

	"spinui/internal/localrun"
)

// trueColour draws in true colour for the rest of the test.
func trueColour(t *testing.T) {
	t.Helper()
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(was) })
}

// introModel is a model in a terminal that takes motion, on a clock the
// test moves; its window is sized at the clock's start.
func introModel(t *testing.T, width, height int) (*model, *time.Time) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_PROVIDER", "")
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-not-real")
	sess, err := localrun.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(sess, Options{Version: "test", Motion: true}, true)
	m.out = &fakeSender{msgs: make(chan tea.Msg, 16)}
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	m.clock = func() time.Time { return now }
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m, &now
}

// at is the welcome at d into the intro.
func at(m *model, clock *time.Time, d time.Duration) string {
	*clock = m.introAt.Add(d)
	return m.welcome(m.contentWidth())
}

func hasBraille(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= 0x2800 && r <= 0x28FF })
}

// showsTheMark is whether the view has the resting mark in it, row for row.
func showsTheMark(view string, m *model) bool {
	v := ansi.Strip(view)
	for _, l := range strings.Split(ansi.Strip(m.marks[markFull]), "\n") {
		if !strings.Contains(v, l) {
			return false
		}
	}
	return true
}

// Every frame is the welcome's size, line for line, and only uses
// single-width characters, so it never pushes the screen around.
func TestIntroFramesKeepTheirShape(t *testing.T) {
	for _, profile := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.Ascii} {
		was := lipgloss.ColorProfile()
		lipgloss.SetColorProfile(profile)
		for _, size := range [][2]int{{110, 34}, {64, 28}, {52, 30}} {
			m, clock := introModel(t, size[0], size[1])
			if m.introAt.IsZero() {
				t.Fatalf("%dx%d: the intro didn't start", size[0], size[1])
			}
			// Each line is as wide as the still welcome's: the screen, or its
			// widest line when the footer runs past a narrow one.
			still := strings.Split(at(m, clock, introLength), "\n")
			for d := time.Duration(0); d <= introLength; d += 10 * time.Millisecond {
				lines := strings.Split(at(m, clock, d), "\n")
				if len(lines) != len(still) {
					t.Fatalf("%dx%d at %v: %d lines, the welcome has %d", size[0], size[1], d, len(lines), len(still))
				}
				for i, l := range lines {
					if w, want := ansi.StringWidth(l), ansi.StringWidth(still[i]); w != want || w < m.contentWidth() {
						t.Fatalf("%dx%d at %v: line %d is %d wide, want %d:\n%q", size[0], size[1], d, i, w, want, ansi.Strip(l))
					}
					for _, r := range ansi.Strip(l) {
						if runewidth.RuneWidth(r) != 1 {
							t.Fatalf("%dx%d at %v: line %d has %q, %d wide", size[0], size[1], d, i, r, runewidth.RuneWidth(r))
						}
					}
				}
			}
		}
		lipgloss.SetColorProfile(was)
	}
}

// The intro shows a cloud of points, then the lettering turning as a solid
// on its own stage away from where the mark sits, all in braille dots.
func TestIntroDrawsACloudThenTheSolid(t *testing.T) {
	trueColour(t)
	m, clock := introModel(t, 110, 34)
	still := at(m, clock, introLength)
	turn := introTurned - introAssembled
	moments := []time.Duration{
		introAssembled / 3,              // the cloud
		introAssembled + turn/3,         // turning
		introAssembled + 2*turn/3,       // turning
		(introTurned + introLanded) / 2, // gliding home
	}
	for _, d := range moments {
		f := at(m, clock, d)
		if f == still || showsTheMark(f, m) || !hasBraille(ansi.Strip(f)) || strings.ContainsAny(ansi.Strip(f), "▀▄█") {
			t.Errorf("at %v the lettering isn't drawn in dots on its own:\n%s", d, ansi.Strip(f))
		}
	}
}

// Its last frame is the still welcome, exactly.
func TestIntroEndsOnTheStillWelcome(t *testing.T) {
	trueColour(t)
	m, clock := introModel(t, 110, 34)
	end := at(m, clock, introLength)
	m.introAt = time.Time{}
	if still := m.welcome(m.contentWidth()); end != still {
		t.Fatalf("the intro ends on\n%s\nnot the welcome\n%s", ansi.Strip(end), ansi.Strip(still))
	}
	if !showsTheMark(end, m) || strings.ContainsAny(ansi.Strip(end), "▀▄█") {
		t.Fatalf("the still welcome doesn't show the mark in dots:\n%s", ansi.Strip(end))
	}
}

// A frame depends only on the moment: drawn twice, or by another model,
// it's the same.
func TestIntroIsTheSameForTheSameMoment(t *testing.T) {
	trueColour(t)
	m, clock := introModel(t, 110, 34)
	other, otherClock := introModel(t, 110, 34)
	other.sess = m.sess // the same folder, so the card matches
	for _, d := range []time.Duration{0, 300 * time.Millisecond, 1234 * time.Millisecond, 2200 * time.Millisecond, 2700 * time.Millisecond} {
		a, b, c := at(m, clock, d), at(m, clock, d), at(other, otherClock, d)
		if a != b || a != c {
			t.Errorf("at %v the frame differs between draws", d)
		}
	}
	if at(m, clock, 500*time.Millisecond) == at(m, clock, 1500*time.Millisecond) {
		t.Error("the intro doesn't move")
	}
}

// The lettering lands where the mark is drawn: just before it becomes the
// mark, its dots are the mark's letters, dot for dot.
func TestIntroLandsOnTheMark(t *testing.T) {
	trueColour(t)
	m, clock := introModel(t, 110, 34)
	landing := strings.Split(ansi.Strip(at(m, clock, introLanded-time.Nanosecond)), "\n")
	still := strings.Split(ansi.Strip(at(m, clock, introLength)), "\n")
	mark := strings.Split(ansi.Strip(m.marks[markFull]), "\n")
	row, col := -1, -1
	for i, l := range still {
		if k := strings.Index(l, mark[0]); k >= 0 {
			row, col = i, len([]rune(l[:k]))
			break
		}
	}
	if row < 0 {
		t.Fatal("no mark on the still welcome")
	}
	// The speed lines grow in after it lands; only the letters count.
	letters := col + trailWidth
	compared := 0
	for r := row; r < row+len(mark); r++ {
		got, want := []rune(landing[r]), []rune(still[r])
		for x := letters; x < letters+markWidth(markLettered); x++ {
			if got[x] != want[x] {
				t.Fatalf("row %d column %d: the mark has %q, the landing %q\nlanding: %q\nmark:    %q", r, x, want[x], got[x], landing[r], still[r])
			}
			compared++
		}
	}
	if compared < 4*markWidth(markLettered) {
		t.Fatalf("only %d of the mark's cells compared", compared)
	}
}

// Without motion there's no intro and no glint: the welcome is still.
func TestNoIntroWithoutMotion(t *testing.T) {
	trueColour(t)
	m := newTestModel(t)
	if !m.introAt.IsZero() || m.introTried {
		t.Fatal("the intro started without motion")
	}
	if cmd := m.startIntro(); cmd != nil {
		t.Fatal("ticks scheduled without motion")
	}
	if v := view(m); !showsTheMark(v, m) {
		t.Fatalf("the welcome doesn't show the mark:\n%s", v)
	}
}

// Any key ends the intro, and still types.
func TestAKeySkipsTheIntro(t *testing.T) {
	trueColour(t)
	m, clock := introModel(t, 110, 34)
	stillView := func() string {
		at := m.introAt
		m.introAt = time.Time{}
		m.refresh()
		v := view(m)
		m.introAt = at
		return v
	}()
	*clock = m.introAt.Add(time.Second)
	m.refresh()
	if view(m) == stillView {
		t.Fatalf("no intro a second in:\n%s", view(m))
	}
	m.Update(key("a"))
	if m.introPlaying(*clock) {
		t.Fatal("the intro still plays after a key")
	}
	v := view(m)
	if !showsTheMark(v, m) {
		t.Fatalf("after a key the welcome isn't still:\n%s", v)
	}
	if got := m.input.Value(); got != "a" {
		t.Fatalf("the key that skipped typed %q, want %q", got, "a")
	}
}

// asksForRepaint is whether cmd, or a command it batches, asks Bubble Tea
// for the window size, which repaints every line. Ticks sleep when run, so
// each command gets a moment and no more.
func asksForRepaint(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	want := fmt.Sprintf("%T", tea.WindowSize()())
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if asksForRepaint(c) {
					return true
				}
			}
			return false
		}
		return fmt.Sprintf("%T", msg) == want
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

// When the intro ends, or a key ends it, every line is drawn afresh once, so
// a terminal that lost some frames ends on the exact welcome.
func TestIntroEndsWithAFullRepaint(t *testing.T) {
	m, clock := introModel(t, 110, 34)
	*clock = m.introAt.Add(introLength / 2)
	_, cmd := m.Update(introTickMsg{seq: m.introSeq})
	if asksForRepaint(cmd) {
		t.Fatal("a full repaint in the middle of the intro")
	}
	*clock = m.introAt.Add(introLength + time.Millisecond)
	_, cmd = m.Update(introTickMsg{seq: m.introSeq})
	if !m.introAt.IsZero() || !asksForRepaint(cmd) {
		t.Fatal("the intro's end doesn't repaint the screen")
	}

	skipped, skipClock := introModel(t, 110, 34)
	*skipClock = skipped.introAt.Add(time.Second)
	if _, cmd := skipped.Update(key("a")); !asksForRepaint(cmd) {
		t.Fatal("skipping the intro doesn't repaint the screen")
	}
}

// The intro gets one chance: not when the full welcome doesn't show at the
// first size, and not on a later resize either.
func TestIntroOnlyOnTheFullWelcome(t *testing.T) {
	m, _ := introModel(t, 110, 16)
	if !m.introAt.IsZero() {
		t.Fatal("the intro started on the short welcome")
	}
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	if !m.introAt.IsZero() {
		t.Fatal("a resize started the intro late")
	}
	narrow, _ := introModel(t, 44, 34)
	if !narrow.introAt.IsZero() {
		t.Fatal("the intro started where the lettering doesn't fit")
	}
}

// Every glintEvery after the intro a faint band of light crosses the mark,
// for glintFor; between, the mark is still and the ticks sleep.
func TestGlintCrossesTheMarkNowAndThen(t *testing.T) {
	for _, c := range []struct {
		elapsed time.Duration
		on      bool
		wait    time.Duration
	}{
		{0, false, glintEvery},
		{7 * time.Second, false, time.Second},
		{glintEvery, true, 0},
		{glintEvery + glintFor/2, true, 0},
		{glintEvery + glintFor, false, glintEvery - glintFor},
		{2*glintEvery + 100*time.Millisecond, true, 0},
	} {
		if on := !math.IsNaN(glintAt(c.elapsed, markFull)); on != c.on {
			t.Errorf("%v after the intro: glint %v, want %v", c.elapsed, on, c.on)
		}
		if got := untilGlint(c.elapsed); got != c.wait {
			t.Errorf("%v after the intro: next glint in %v, want %v", c.elapsed, got, c.wait)
		}
	}

	trueColour(t)
	m, clock := introModel(t, 110, 34)
	still := at(m, clock, introLength)
	*clock = m.glintFrom.Add(glintEvery + glintFor/2)
	if m.welcome(m.contentWidth()) == still {
		t.Error("no glint on the mark")
	}
	*clock = m.glintFrom.Add(glintEvery + glintFor + time.Millisecond)
	if m.welcome(m.contentWidth()) != still {
		t.Error("the mark isn't still after the glint")
	}
}

// The lit mark at rest is the mark: same bytes.
func TestMarkAtRestIsTheMark(t *testing.T) {
	trueColour(t)
	for _, size := range []markSize{markLine, markLettered, markFull} {
		for _, tc := range []bool{true, false} {
			if renderLitMark(size, tc, markLight{trail: 1, band: math.NaN()}) != renderMark(size, tc) {
				t.Errorf("size %d, true colour %v: the lit mark at rest differs", size, tc)
			}
		}
	}
}

func TestMotionAllowed(t *testing.T) {
	for _, c := range []struct {
		env      map[string]string
		terminal bool
		want     bool
	}{
		{map[string]string{"TERM": "xterm-256color"}, true, true},
		{map[string]string{"TERM": "xterm-256color"}, false, false},
		{map[string]string{"TERM": "dumb"}, true, false},
		{map[string]string{"NO_COLOR": "1"}, true, false},
		{map[string]string{"SPINUI_NO_ANIMATION": "1"}, true, false},
		{map[string]string{"SPINUI_NO_ANIMATION": "0"}, true, true},
		{map[string]string{"CI": "true"}, true, false},
		{map[string]string{"CI": "false"}, true, true},
		{map[string]string{"GITHUB_ACTIONS": "true"}, true, false},
		{map[string]string{"SSH_CONNECTION": "10.0.0.1 22 10.0.0.2 22"}, true, false},
		{map[string]string{"SSH_TTY": "/dev/ttys003"}, true, false},
	} {
		if got := motionAllowed(func(k string) string { return c.env[k] }, c.terminal); got != c.want {
			t.Errorf("%v, terminal %v: motion %v, want %v", c.env, c.terminal, got, c.want)
		}
	}
}

// The banner's frames fill its region, a column narrower than the
// terminal, and the last is the still banner.
func TestBannerIntro(t *testing.T) {
	trueColour(t)
	b := NewBanner(80, "v0.2.21 · the open-source coding agent for your terminal and your browser")
	if !b.Animated() {
		t.Fatal("no intro on an 80-column terminal")
	}
	for d := time.Duration(0); d <= IntroLength; d += 10 * time.Millisecond {
		lines := strings.Split(b.Frame(d), "\n")
		if len(lines) != b.Height() {
			t.Fatalf("at %v: %d lines, want %d", d, len(lines), b.Height())
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 79 {
				t.Fatalf("at %v: line %d is %d wide, want 79", d, i, w)
			}
		}
	}
	end := strings.Split(ansi.Strip(b.Frame(IntroLength)), "\n")
	still := strings.Split(strings.TrimSuffix(ansi.Strip(b.Still()), "\n"), "\n")
	for i, l := range still {
		if strings.TrimRight(end[i], " ") != strings.TrimRight(ansi.Truncate(l, 79, ""), " ") {
			t.Errorf("line %d ends as %q, the still banner has %q", i, end[i], l)
		}
	}
	for _, l := range end[len(still):] {
		if strings.TrimSpace(l) != "" {
			t.Errorf("a line below the banner isn't blank at the end: %q", l)
		}
	}
	if NewBanner(40, "v").Animated() {
		t.Error("an intro where the lettering doesn't fit")
	}
}

// The still banner is what `spinui version --banner` has always printed.
func TestBannerStill(t *testing.T) {
	b := NewBanner(80, "TEXT")
	var want strings.Builder
	want.WriteString("\n")
	for _, l := range strings.Split(Wordmark(76), "\n") {
		want.WriteString("  " + l + "\n")
	}
	want.WriteString("\n  TEXT\n")
	if b.Still() != want.String() {
		t.Fatalf("the still banner is\n%q\nwant\n%q", b.Still(), want.String())
	}
}
