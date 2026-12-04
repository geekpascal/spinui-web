package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// IntroLength is how long the intro plays.
const IntroLength = introLength

// IntroFrame is how often the intro redraws.
const IntroFrame = introFrame

// bannerHeight is the rows the banner's intro draws in: the lettering
// turning at twice the mark's size needs about nine.
const bannerHeight = 11

// Banner is `spinui version --banner`, the mark the installers show once
// SpinUI is installed: a blank line, the mark indented two columns, a blank
// line, then a line of text.
type Banner struct {
	width int
	text  string
	mark  string
	size  markSize
	scene *introScene
}

// NewBanner lays the banner out for a terminal width columns wide, with
// text under the mark.
func NewBanner(width int, text string) *Banner {
	b := &Banner{width: width, text: text, size: pickMarkSize(width - 4)}
	b.mark = Wordmark(width - 4)
	if b.size != markFull {
		return b
	}

	// The frames are a column narrower than the terminal, so a full line
	// never wraps on its own.
	w := width - 1
	profile := lipgloss.ColorProfile()
	pad := func(s string) string {
		s = ansi.Truncate(s, w, "")
		return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
	}
	markLines := strings.Split(b.mark, "\n")
	backdrop := make([]string, bannerHeight)
	final := make([]string, bannerHeight)
	for r := range backdrop {
		backdrop[r] = pad("")
		final[r] = pad("")
	}
	for i, l := range markLines {
		final[1+i] = pad("  " + l)
	}
	textRow := 1 + len(markLines) + 1
	backdrop[textRow] = pad("  " + text)
	final[textRow] = backdrop[textRow]

	b.scene = &introScene{
		width:      w,
		height:     bannerHeight,
		backdrop:   backdrop,
		final:      strings.Join(final, "\n"),
		markRow:    1,
		markCol:    2,
		size:       b.size,
		trueColor:  profile == termenv.TrueColor,
		dark:       lipgloss.HasDarkBackground(),
		revealFrom: textRow,
		revealTo:   textRow + 1,
		profile:    profile,
	}
	if b.scene.trueColor {
		b.scene.lead = trailWidth
	}
	return b
}

// Still is the banner as it prints without motion.
func (b *Banner) Still() string {
	var s strings.Builder
	s.WriteString("\n")
	for _, l := range strings.Split(b.mark, "\n") {
		s.WriteString("  " + l + "\n")
	}
	s.WriteString("\n  " + b.text + "\n")
	return s.String()
}

// Animated is whether the banner has an intro: the lettering, with its
// speed lines, fits.
func (b *Banner) Animated() bool { return b.scene != nil }

// Height is the rows the intro draws in.
func (b *Banner) Height() int { return bannerHeight }

// Frame is the banner at t into its intro: Height lines, each a column
// narrower than the terminal. From IntroLength on it is the still banner's
// lines, padded.
func (b *Banner) Frame(t time.Duration) string {
	if b.scene == nil {
		return ""
	}
	return b.scene.frame(t)
}
