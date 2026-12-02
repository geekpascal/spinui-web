package tui

import (
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// The header's face, where a ◆ used to be: a soft pill — two cells of a pale
// tint with a round eye in each — that reacts to what the agent is doing:
//
//	idle      ◕◕  bright eyes with a highlight; now and then they glance left
//	              (◐◐) and right (◑◑), and blink (--)
//	thinking  ◓◓  looking up, with a slow blink
//	working   ◕◕  eyes dart to the side (◑◑, ◐◐) while the tint flows
//	              violet → blue → cyan
//	approval  ◉◉  wide-eyed, the tint pulsing amber: it needs you
//	done      ^^  for a moment after a task finishes
//	error     ××  in red for a moment after a task fails
//
// Colours are tuned separately for light and dark terminals. NO_COLOR or
// SPINUI_NO_ANIMATION=1 keeps it still (the moods still show).

type faceMood int

const (
	moodIdle faceMood = iota
	moodThinking
	moodWorking
	moodApproval
	moodDone
	moodError
)

const (
	faceDoneFor   = 3 * time.Second
	faceErrorFor  = 5 * time.Second
	faceFastTick  = 120 * time.Millisecond
	idleBlinkGap  = 6 * time.Second
	blinkDuration = 160 * time.Millisecond
)

type faceTickMsg struct{ seq int }

// facePalette is the pill's tint and eye colour for one look.
type facePalette struct{ tint, eye colorful.Color }

func faceHex(s string) colorful.Color {
	c, _ := colorful.Hex(s)
	return c
}

// The brand look, and the three stops the tint flows through while working,
// for light and for dark terminals.
var (
	faceLight = []facePalette{
		{faceHex("#ECE8FD"), faceHex("#5B3FE0")}, // violet
		{faceHex("#E1EAFD"), faceHex("#2F6FE0")}, // blue
		{faceHex("#DDF4F8"), faceHex("#0B8BA3")}, // cyan
	}
	faceDark = []facePalette{
		{faceHex("#2C2752"), faceHex("#C2B5FF")},
		{faceHex("#1E2C52"), faceHex("#9EC0FF")},
		{faceHex("#123A44"), faceHex("#7ADDEC")},
	}
	faceAmber = map[bool]facePalette{
		false: {faceHex("#FDF0D5"), faceHex("#9A6700")},
		true:  {faceHex("#47381A"), faceHex("#F2C35B")},
	}
	faceRed = map[bool]facePalette{
		false: {faceHex("#FDE4E4"), faceHex("#C4202B")},
		true:  {faceHex("#4A1F25"), faceHex("#FF8A8A")},
	}
)

func faceAnimated() bool {
	return os.Getenv("NO_COLOR") == "" && strings.TrimSpace(os.Getenv("SPINUI_NO_ANIMATION")) != "1"
}

// flow blends along the working stops; t is any real and ping-pongs so the
// colour never jumps.
func flow(stops []facePalette, t float64) facePalette {
	t -= float64(int(t))
	if t < 0 {
		t++
	}
	if t < 0.5 {
		t *= 2
	} else {
		t = 2 - t*2
	}
	seg := t * float64(len(stops)-1)
	i := int(seg)
	if i >= len(stops)-1 {
		i = len(stops) - 2
	}
	f := seg - float64(i)
	return facePalette{
		tint: stops[i].tint.BlendLab(stops[i+1].tint, f).Clamped(),
		eye:  stops[i].eye.BlendLab(stops[i+1].eye, f).Clamped(),
	}
}

func (m *model) faceMood(now time.Time) faceMood {
	switch {
	case m.pending != nil:
		return moodApproval
	case m.running && m.thinking != nil:
		return moodThinking
	case m.running:
		return moodWorking
	case !m.faceErrorAt.IsZero() && now.Sub(m.faceErrorAt) < faceErrorFor:
		return moodError
	case !m.faceDoneAt.IsZero() && now.Sub(m.faceDoneAt) < faceDoneFor:
		return moodDone
	}
	return moodIdle
}

// The idle cycle: a glance left, a glance right, then a blink.
var idleEdges = []time.Duration{
	2000 * time.Millisecond, 2700 * time.Millisecond, // ◐◐
	3300 * time.Millisecond, 4000 * time.Millisecond, // ◑◑
	idleBlinkGap - blinkDuration, idleBlinkGap, // --
}

// glance is where the eyes look at this moment: -1 left, 1 right, 0 ahead.
func glance(mood faceMood, since time.Duration) int {
	switch mood {
	case moodIdle:
		p := since % idleBlinkGap
		switch {
		case p >= idleEdges[0] && p < idleEdges[1]:
			return -1
		case p >= idleEdges[2] && p < idleEdges[3]:
			return 1
		}
	case moodWorking: // a quick look to each side every 2.4s
		p := since % (2400 * time.Millisecond)
		switch {
		case p >= 600*time.Millisecond && p < 900*time.Millisecond:
			return 1
		case p >= 1500*time.Millisecond && p < 1800*time.Millisecond:
			return -1
		}
	}
	return 0
}

// blinking reports whether the eyes are shut at this moment of the cycle.
func blinking(mood faceMood, since time.Duration) bool {
	switch mood {
	case moodIdle:
		return since%idleBlinkGap >= idleBlinkGap-blinkDuration
	case moodThinking:
		return since%(4*time.Second) >= 4*time.Second-blinkDuration
	case moodWorking: // a quick blink at the end of each glance cycle
		return since%(2400*time.Millisecond) >= 2400*time.Millisecond-blinkDuration
	}
	return false
}

// faceEye is the glyph for one eye.
func faceEye(mood faceMood, shut bool, look int) string {
	switch {
	case mood == moodDone:
		return "^"
	case mood == moodError:
		return "×"
	case shut:
		return "-" // short, so the two closed eyes stay apart
	case mood == moodApproval:
		return "◉"
	case mood == moodThinking:
		return "◓"
	case look < 0:
		return "◐"
	case look > 0:
		return "◑"
	}
	return "◕"
}

// StaticFace is the face at rest, ◕◕ on the brand tint, for the one-line
// headers outside the terminal UI: spinui open, setup, run and help.
func StaticFace() string { return staticFace(lipgloss.HasDarkBackground()) }

func staticFace(dark bool) string {
	if os.Getenv("NO_COLOR") != "" {
		return sBold.Render("◕◕")
	}
	pal := faceLight[0]
	if dark {
		pal = faceDark[0]
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(pal.tint.Hex())).
		Foreground(lipgloss.Color(pal.eye.Hex())).
		Bold(true).
		Render("◕◕")
}

// faceView draws the pill: two cells, an eye centred in each.
func (m *model) faceView(now time.Time) string {
	mood := m.faceMood(now)
	since := now.Sub(m.faceEpoch)
	animated := faceAnimated()
	look := 0
	if animated {
		look = glance(mood, since)
	}
	eye := faceEye(mood, animated && blinking(mood, since), look)

	if os.Getenv("NO_COLOR") != "" {
		return sBold.Render(eye + eye)
	}

	dark := m.r != nil && m.r.dark
	stops := faceLight
	if dark {
		stops = faceDark
	}
	pal := stops[0]
	switch mood {
	case moodWorking:
		if animated {
			pal = flow(stops, since.Seconds()*0.45)
		}
	case moodThinking:
		if animated {
			pal = flow(stops, since.Seconds()*0.15)
		}
	case moodApproval: // a soft pulse between the brand look and amber
		if !animated || int(since.Seconds()*1.6)%2 == 0 {
			pal = faceAmber[dark]
		}
	case moodError:
		pal = faceRed[dark]
	}
	style := lipgloss.NewStyle().
		Background(lipgloss.Color(pal.tint.Hex())).
		Foreground(lipgloss.Color(pal.eye.Hex())).
		Bold(true)
	return style.Render(eye) + style.Render(eye)
}

// nextFaceTick is how long until the face next changes: often while the agent
// works or waits, otherwise at the next blink edge or when a mood expires, so
// an idle session wakes only a couple of times every few seconds.
func (m *model) nextFaceTick(now time.Time) time.Duration {
	switch m.faceMood(now) {
	case moodWorking, moodThinking, moodApproval:
		return faceFastTick
	case moodDone:
		return faceDoneFor - now.Sub(m.faceDoneAt) + time.Millisecond
	case moodError:
		return faceErrorFor - now.Sub(m.faceErrorAt) + time.Millisecond
	}
	p := now.Sub(m.faceEpoch) % idleBlinkGap
	for _, edge := range idleEdges {
		if p < edge {
			return edge - p
		}
	}
	return idleBlinkGap - p
}

// kickFace starts a fresh tick chain (dropping the old one) so the face
// reacts at once when the agent's state changes.
func (m *model) kickFace() tea.Cmd {
	if !faceAnimated() {
		return nil
	}
	m.faceSeq++
	seq := m.faceSeq
	return tea.Tick(m.nextFaceTick(time.Now()), func(time.Time) tea.Msg { return faceTickMsg{seq: seq} })
}

// onFaceTick redraws (Bubble Tea calls View after every message) and schedules
// the next tick of the current chain.
func (m *model) onFaceTick(msg faceTickMsg) tea.Cmd {
	if msg.seq != m.faceSeq || !faceAnimated() {
		return nil
	}
	seq := m.faceSeq
	return tea.Tick(m.nextFaceTick(time.Now()), func(time.Time) tea.Msg { return faceTickMsg{seq: seq} })
}
