package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/termenv"
)

// The SpinUI wordmark.
//
// Terminals draw text in the user's own font, so the name is lettered by hand
// on the terminal grid: square pixels, one column wide and half a row tall,
// with one-pixel strokes and corners rounded with a diagonal step. Each pixel
// is drawn as a 2×2 patch of braille dots (a cell holds 2×4), so the
// lettering reads as a dot-matrix sign: ⣿ for a full cell, ⠛ and ⣤ for its
// top or bottom half. The intro (intro.go) draws the turning lettering in
// the same dots, so it lands on the mark dot for dot.
//
// Colour is a horizontal CIELAB blend from violet to cyan, one colour per
// column so every row lines up; perceptual blending keeps the middle clean.
// Without true colour the blend would band, so it falls back to two solid
// tones. SpinUI's signature: the S's three strokes run out to the left as
// staggered speed lines that fade into the background, and the dot of the i
// is a single bright pixel.

// glyphs are 8 pixel rows: caps on rows 0–6, x-height 2–6, descender row 7.
var glyphs = map[rune][8]string{
	'S': {".#####", "#.....", "#.....", ".####.", ".....#", ".....#", "#####.", "......"},
	'p': {".....", ".....", "####.", "#...#", "#...#", "#...#", "####.", "#...."},
	'i': {".", ".", "#", "#", "#", "#", "#", "."},
	'n': {".....", ".....", "####.", "#...#", "#...#", "#...#", "#...#", "....."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###.", "....."},
	'I': {"###", ".#.", ".#.", ".#.", ".#.", ".#.", "###", "..."},
}

const (
	markWord   = "SpinUI"
	markPixels = 8  // pixel rows → 4 text rows
	trailWidth = 12 // columns of speed lines before the S
)

// trailSpans are the speed lines, one solid run per S stroke — top (row 0),
// middle (row 3) and bottom (row 6) — as [from, to) columns of the trail.
// They end at the S, so each stroke runs straight into its line.
var trailSpans = map[int][2]int{
	0: {2, trailWidth},
	3: {5, trailWidth},
	6: {0, trailWidth},
}

// Gradient stops, and the backgrounds the speed lines fade into. Terminals do
// not report their background reliably; the fade reads correctly on any dark
// (or any light) theme.
var (
	markFrom   = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#C4B5FD"}
	markTo     = lipgloss.AdaptiveColor{Light: "#0E7490", Dark: "#67E8F9"}
	markTittle = lipgloss.AdaptiveColor{Light: "#1F2330", Dark: "#FFFFFF"}
	fadeInto   = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#101220"}
)

type markSize int

const (
	markLine     markSize = iota // one line of bold text
	markLettered                 // the hand-drawn lettering
	markFull                     // lettering with its speed lines
)

// letterPixels lays out the word: pixel rows, the column of the i's dot, and
// which columns belong to "UI" (for the two-tone fallback).
func letterPixels() (rows [markPixels]string, tittle int, ui []bool) {
	tittle = -1
	for k, ch := range markWord {
		g := glyphs[ch]
		if k > 0 {
			for r := range rows {
				rows[r] += "."
			}
			ui = append(ui, false)
		}
		if ch == 'i' {
			tittle = len(rows[0])
		}
		for r := range rows {
			rows[r] += g[r]
		}
		for range g[0] {
			ui = append(ui, ch == 'U' || ch == 'I')
		}
	}
	return rows, tittle, ui
}

func markWidth(size markSize) int {
	rows, _, _ := letterPixels()
	switch size {
	case markFull:
		return trailWidth + len(rows[0])
	case markLettered:
		return len(rows[0])
	}
	return len(markWord)
}

// pickMarkSize chooses the largest mark that fits in width columns.
func pickMarkSize(width int) markSize {
	switch {
	case width >= markWidth(markFull):
		return markFull
	case width >= markWidth(markLettered):
		return markLettered
	}
	return markLine
}

// Wordmark renders the largest mark that fits in width columns.
func Wordmark(width int) string {
	return renderMark(pickMarkSize(width), lipgloss.ColorProfile() == termenv.TrueColor)
}

func renderMark(size markSize, trueColor bool) string {
	return renderLitMark(size, trueColor, markAtRest)
}

// markLight is how the mark is lit while it moves (intro.go): how much of
// its speed lines show, growing out of the S, and where a band of light
// crossing it is. Both need true colour.
type markLight struct {
	trail float64 // 0–1 of the speed lines drawn
	band  float64 // the band's centre, in pixel columns from the mark's left; NaN for none
	glow  float64 // how much the band whitens, 0–1
}

// markAtRest is the mark as it stays.
var markAtRest = markLight{trail: 1, band: math.NaN()}

func renderLitMark(size markSize, trueColor bool, light markLight) string {
	rows, tittle, ui := letterPixels()
	width := len(rows[0])

	ink := make([]lipgloss.TerminalColor, width)
	for x := range ink {
		switch {
		case trueColor:
			t := float64(x) / float64(width-1)
			ink[x] = lipgloss.AdaptiveColor{
				Light: blendLab(markFrom.Light, markTo.Light, t),
				Dark:  blendLab(markFrom.Dark, markTo.Dark, t),
			}
		case ui[x]:
			ink[x] = cAccent
		default:
			ink[x] = cText
		}
	}

	if size == markLine {
		var b strings.Builder
		for i, ch := range markWord {
			color := ink[i*(width-1)/(len(markWord)-1)]
			b.WriteString(lipgloss.NewStyle().Foreground(color).Bold(true).Render(string(ch)))
		}
		return b.String()
	}

	// The speed lines need a smooth fade, so they only appear in true colour.
	lead := 0
	if size == markFull && trueColor {
		lead = trailWidth
	}

	// px[y][x] is the colour of each pixel, nil where empty.
	px := make([][]lipgloss.TerminalColor, markPixels)
	for y := range px {
		px[y] = make([]lipgloss.TerminalColor, lead+width)
		for x := 0; x < width; x++ {
			if rows[y][x] == '#' {
				px[y][lead+x] = ink[x]
			}
		}
	}
	if tittle >= 0 {
		px[0][lead+tittle] = markTittle
	}
	if lead > 0 {
		from := float64(trailWidth) * (1 - light.trail)
		for y, span := range trailSpans {
			for x := span[0]; x < span[1]; x++ {
				if float64(x) < from {
					continue // not grown this far yet
				}
				a := 0.08 + 0.92*math.Pow(float64(x)/float64(trailWidth-1), 2.2)
				px[y][x] = lipgloss.AdaptiveColor{
					Light: blendRGB(fadeInto.Light, markFrom.Light, a),
					Dark:  blendRGB(fadeInto.Dark, markFrom.Dark, a),
				}
			}
		}
	}

	// The band of light: a soft diagonal stripe that whitens what it
	// crosses.
	if trueColor && !math.IsNaN(light.band) && light.glow > 0 {
		for y := range px {
			for x, c := range px[y] {
				ac, ok := c.(lipgloss.AdaptiveColor)
				if !ok {
					continue
				}
				d := (float64(x) + 0.5*float64(y) - light.band) / 2.2
				g := light.glow * math.Exp(-d*d)
				if g < 0.02 {
					continue
				}
				px[y][x] = lipgloss.AdaptiveColor{
					Light: blendRGB(ac.Light, "#FFFFFF", g*0.55),
					Dark:  blendRGB(ac.Dark, "#FFFFFF", g),
				}
			}
		}
	}

	lines := make([]string, 0, markPixels/2)
	for y := 0; y < markPixels; y += 2 {
		var b strings.Builder
		for x := range px[y] {
			b.WriteString(dotCell(px[y][x], px[y+1][x]))
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

// dotCell draws two stacked pixels in one cell of braille: each pixel is the
// cell's top or bottom 2×2 dots. A cell has one colour, so two pixels of
// different colours (where the band of light crosses) share their mix.
func dotCell(top, bottom lipgloss.TerminalColor) string {
	switch {
	case top != nil && bottom != nil:
		return lipgloss.NewStyle().Foreground(mixColor(top, bottom)).Render("⣿")
	case top != nil:
		return lipgloss.NewStyle().Foreground(top).Render("⠛")
	case bottom != nil:
		return lipgloss.NewStyle().Foreground(bottom).Render("⣤")
	}
	return " "
}

// mixColor is halfway between two of the mark's colours.
func mixColor(a, b lipgloss.TerminalColor) lipgloss.TerminalColor {
	ac, okA := a.(lipgloss.AdaptiveColor)
	bc, okB := b.(lipgloss.AdaptiveColor)
	if a == b || !okA || !okB {
		return a
	}
	return lipgloss.AdaptiveColor{
		Light: blendRGB(ac.Light, bc.Light, 0.5),
		Dark:  blendRGB(ac.Dark, bc.Dark, 0.5),
	}
}

// blendLab mixes two hex colours in CIELAB, which keeps a gradient's middle
// from going muddy the way an RGB blend does.
func blendLab(a, b string, t float64) string {
	ca, err1 := colorful.Hex(a)
	cb, err2 := colorful.Hex(b)
	if err1 != nil || err2 != nil {
		return a
	}
	return ca.BlendLab(cb, t).Clamped().Hex()
}

// blendRGB fades between two hex colours (used toward the background).
func blendRGB(a, b string, t float64) string {
	ca, err1 := colorful.Hex(a)
	cb, err2 := colorful.Hex(b)
	if err1 != nil || err2 != nil {
		return b
	}
	return ca.BlendRgb(cb, t).Clamped().Hex()
}
