package tui

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/termenv"
)

// The intro: the first time the welcome shows (and when the installers
// print the banner), the wordmark builds itself in 3D, then settles into
// the mark drawn in wordmark.go.
//
//	0.00–0.85s  a cloud of points swirls in and condenses into the letters,
//	            which turn solid
//	0.85–2.15s  the solid lettering makes one full turn, tipping forward a
//	            little on the way round, and ends facing you
//	2.15–2.55s  it shrinks and glides to where the mark sits
//	2.55s       it becomes the mark: the speed lines grow out of the S and a
//	            band of light crosses it; the rest of the welcome has wiped
//	            in from the top (2.30–2.80s)
//	3.10s       done: the screen is exactly the still welcome
//
// The lettering is a solid: each pixel of the mark is a column logoDepth
// pixels deep. Every frame is ray cast: one ray per dot of a 2×4 grid in
// each cell, stepped through the voxels, and the face it hits is lit with a
// soft light from the upper left, front, plus a glint. Its colour is the
// mark's own violet→cyan blend, by column. The solid is drawn in
// half-blocks, each half of a cell in its own colour, so at the mark's size
// it is the mark itself, pixel for pixel; the cloud is drawn in braille.
//
// A frame depends only on the time since the intro began and the screen,
// so frames can be skipped, replayed and tested.

const (
	introAssembled = 850 * time.Millisecond  // the points have condensed
	introTurned    = 2150 * time.Millisecond // the turn ends facing front
	introLanded    = 2550 * time.Millisecond // it sits where the mark goes
	introWipeFrom  = 2300 * time.Millisecond // the rest of the welcome wipes in
	introWipeTo    = 2800 * time.Millisecond
	introTrailFor  = 250 * time.Millisecond // the speed lines grow out of the S
	introGlintFor  = 550 * time.Millisecond // the band of light as it lands
	introLength    = 3100 * time.Millisecond

	// Once the intro is over, a faint band of light crosses the mark every
	// glintEvery while the welcome shows.
	glintEvery = 8 * time.Second
	glintFor   = 900 * time.Millisecond

	// introFrame is how often the intro redraws: about 60 times a second.
	introFrame = 16 * time.Millisecond

	logoDepth  = 3 // the lettering's thickness, in pixels
	stageScale = 2 // how much larger than the mark it turns on stage
)

// ── The solid ──────────────────────────────────────────────────────────────

// logo is the mark's lettering as a solid, with each column's colour.
type logo struct {
	w, h int
	on   [][]bool         // [y][x]: the pixel is ink
	ink  []colorful.Color // per column
	tint [][]bool         // [y][x]: the i's dot, drawn in markTittle
	dot  colorful.Color   // markTittle
}

func newLogo(dark bool) *logo {
	rows, tittle, _ := letterPixels()
	l := &logo{w: len(rows[0]), h: markPixels}
	from, to, dot := markFrom.Light, markTo.Light, markTittle.Light
	if dark {
		from, to, dot = markFrom.Dark, markTo.Dark, markTittle.Dark
	}
	l.dot = hexColor(dot)
	l.on = make([][]bool, l.h)
	l.tint = make([][]bool, l.h)
	for y := range l.on {
		l.on[y] = make([]bool, l.w)
		l.tint[y] = make([]bool, l.w)
		for x := 0; x < l.w; x++ {
			l.on[y][x] = rows[y][x] == '#'
		}
	}
	if tittle >= 0 {
		l.on[0][tittle] = true
		l.tint[0][tittle] = true
	}
	l.ink = make([]colorful.Color, l.w)
	for x := range l.ink {
		l.ink[x] = hexColor(blendLab(from, to, float64(x)/float64(l.w-1)))
	}
	return l
}

func (l *logo) colour(x, y int) colorful.Color {
	if l.tint[y][x] {
		return l.dot
	}
	return l.ink[x]
}

type vec struct{ x, y, z float64 }

func (a vec) add(b vec) vec       { return vec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec) scale(k float64) vec { return vec{a.x * k, a.y * k, a.z * k} }
func (a vec) dot(b vec) float64   { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) unit() vec           { return a.scale(1 / math.Sqrt(a.dot(a))) }
func (a vec) axis(i int) float64 {
	switch i {
	case 0:
		return a.x
	case 1:
		return a.y
	}
	return a.z
}

// mat is a rotation: x right, y down, z away from the viewer.
type mat [3][3]float64

// turn is a turn of yaw about the vertical axis, then a tip of pitch about
// the horizontal one.
func turn(yaw, pitch float64) mat {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	// Rx(pitch) · Ry(yaw)
	return mat{
		{cy, 0, sy},
		{sp * sy, cp, -sp * cy},
		{-cp * sy, sp, cp * cy},
	}
}

func (m mat) apply(v vec) vec {
	return vec{
		m[0][0]*v.x + m[0][1]*v.y + m[0][2]*v.z,
		m[1][0]*v.x + m[1][1]*v.y + m[1][2]*v.z,
		m[2][0]*v.x + m[2][1]*v.y + m[2][2]*v.z,
	}
}

// undo applies the inverse rotation (the transpose).
func (m mat) undo(v vec) vec {
	return vec{
		m[0][0]*v.x + m[1][0]*v.y + m[2][0]*v.z,
		m[0][1]*v.x + m[1][1]*v.y + m[2][1]*v.z,
		m[0][2]*v.x + m[1][2]*v.y + m[2][2]*v.z,
	}
}

// cast follows a ray (in the solid's own coordinates, its corner at the
// origin, one unit a pixel) through the voxels and returns the first ink
// pixel it meets and the outward normal of the face it came in through.
func (l *logo) cast(o, d vec) (x, y int, n vec, ok bool) {
	size := vec{float64(l.w), float64(l.h), logoDepth}
	tNear, tFar, axis := math.Inf(-1), math.Inf(1), -1
	for i := 0; i < 3; i++ {
		oi, di, hi := o.axis(i), d.axis(i), size.axis(i)
		if math.Abs(di) < 1e-12 {
			if oi < 0 || oi > hi {
				return 0, 0, vec{}, false
			}
			continue
		}
		t1, t2 := (0-oi)/di, (hi-oi)/di
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tNear {
			tNear, axis = t1, i
		}
		tFar = math.Min(tFar, t2)
	}
	if axis < 0 || tNear > tFar || tFar < 0 {
		return 0, 0, vec{}, false
	}
	p := o.add(d.scale(tNear + 1e-9))
	cell := [3]int{}
	step := [3]int{}
	tMax := [3]float64{}
	tDelta := [3]float64{}
	limit := [3]int{l.w, l.h, logoDepth}
	for i := 0; i < 3; i++ {
		c := int(math.Floor(p.axis(i)))
		if c < 0 {
			c = 0
		}
		if c >= limit[i] {
			c = limit[i] - 1
		}
		cell[i] = c
		di := d.axis(i)
		switch {
		case di > 0:
			step[i] = 1
			tMax[i] = tNear + (float64(c+1)-p.axis(i))/di
			tDelta[i] = 1 / di
		case di < 0:
			step[i] = -1
			tMax[i] = tNear + (float64(c)-p.axis(i))/di
			tDelta[i] = -1 / di
		default:
			tMax[i] = math.Inf(1)
			tDelta[i] = math.Inf(1)
		}
	}
	face := axis
	for {
		if l.on[cell[1]][cell[0]] {
			var nv [3]float64
			nv[face] = -float64(sign(d.axis(face)))
			return cell[0], cell[1], vec{nv[0], nv[1], nv[2]}, true
		}
		face = 0
		if tMax[1] < tMax[face] {
			face = 1
		}
		if tMax[2] < tMax[face] {
			face = 2
		}
		cell[face] += step[face]
		if cell[face] < 0 || cell[face] >= limit[face] {
			return 0, 0, vec{}, false
		}
		tMax[face] += tDelta[face]
	}
}

func sign(v float64) int {
	if v < 0 {
		return -1
	}
	return 1
}

// The light: from the upper left, in front; the viewer looks down +z.
var (
	lightDir = vec{-0.45, -0.55, -0.70}.unit()
	viewDir  = vec{0, 0, -1}
	halfway  = lightDir.add(viewDir).unit()
	ambient  = 0.40
	diffuse  = 0.80
	frontLit = ambient + diffuse*math.Max(0, vec{0, 0, -1}.dot(lightDir))
)

// glintGain is how much the glint whitens: less on a light background,
// where white reads as a hole.
func glintGain(dark bool) float64 {
	if dark {
		return 0.45
	}
	return 0.22
}

// lit is a face's colour under the light: the front face, facing the viewer,
// is the mark's own colour; faces turned away are darker, and a glint
// whitens faces turned toward the light.
func lit(base colorful.Color, n vec, dark bool) colorful.Color {
	shade := (ambient + diffuse*math.Max(0, n.dot(lightDir))) / frontLit
	spec := glintGain(dark) * math.Pow(math.Max(0, n.dot(halfway)), 40)
	return colorful.Color{
		R: base.R*shade + spec,
		G: base.G*shade + spec,
		B: base.B*shade + spec,
	}.Clamped()
}

// ── The canvas ─────────────────────────────────────────────────────────────

// canvas covers the whole screen in two layers. The solid is drawn in
// half-blocks: each cell is a top and a bottom half, each with a colour of
// its own (▀ in one, on a background of the other), so its faces are
// solid and lit; at the mark's size a half is one of the mark's pixels. The
// cloud is drawn in braille, 2×4 fine dots a cell, under the solid.
//
// Both are sampled on the same grid of dots: a half-cell is 2×2 dots, and is
// drawn when the ray through at least half of its dots meets the solid, in
// the average colour of those.
type canvas struct {
	w, h  int // in cells
	bits  []uint8
	dot   []colorful.Color // summed colour of a cell's braille dots
	dots  []int
	half  [2][]colorful.Color // summed colour of the solid in a cell's top and bottom half
	hits  [2][]int
	shown func(cell, half int) bool // the solid appearing half by half; nil for all
}

func newCanvas(w, h int) *canvas {
	n := w * h
	c := &canvas{w: w, h: h, bits: make([]uint8, n), dot: make([]colorful.Color, n), dots: make([]int, n)}
	for i := range c.half {
		c.half[i] = make([]colorful.Color, n)
		c.hits[i] = make([]int, n)
	}
	return c
}

// The braille bit of each dot in a cell, by [row][column].
var brailleBit = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

func addColour(sum *colorful.Color, c colorful.Color) {
	sum.R += c.R
	sum.G += c.G
	sum.B += c.B
}

func meanColour(sum colorful.Color, n int) colorful.Color {
	k := float64(n)
	return colorful.Color{R: sum.R / k, G: sum.G / k, B: sum.B / k}
}

// point puts a braille dot of the cloud at dot (dx, dy).
func (c *canvas) point(dx, dy int, col colorful.Color) {
	if dx < 0 || dy < 0 || dx >= c.w*2 || dy >= c.h*4 {
		return
	}
	i := dy/4*c.w + dx/2
	bit := brailleBit[dy%4][dx%2]
	if c.bits[i]&bit != 0 {
		return
	}
	c.bits[i] |= bit
	addColour(&c.dot[i], col)
	c.dots[i]++
}

// paint records the solid seen through dot (dx, dy).
func (c *canvas) paint(dx, dy int, col colorful.Color) {
	if dx < 0 || dy < 0 || dx >= c.w*2 || dy >= c.h*4 {
		return
	}
	i, h := dy/4*c.w+dx/2, dy%4/2
	addColour(&c.half[h][i], col)
	c.hits[h][i]++
}

// solidAt is the colour of the solid in a half-cell, if it's drawn there.
func (c *canvas) solidAt(i, h int) (colorful.Color, bool) {
	if c.hits[h][i] < 2 || (c.shown != nil && !c.shown(i, h)) {
		return colorful.Color{}, false
	}
	return meanColour(c.half[h][i], c.hits[h][i]), true
}

// empty is whether the canvas leaves cell i to what's under it.
func (c *canvas) empty(i int) bool {
	if c.bits[i] != 0 {
		return false
	}
	for h := range c.hits {
		if _, ok := c.solidAt(i, h); ok {
			return false
		}
	}
	return true
}

// glyph is cell (x, y) drawn, or false where the canvas leaves it empty.
func (c *canvas) glyph(x, y int, profile termenv.Profile) (string, bool) {
	i := y*c.w + x
	fg := func(col colorful.Color) string {
		if seq := profile.Color(col.Hex()).Sequence(false); seq != "" {
			return "\x1b[" + seq + "m"
		}
		return ""
	}
	bg := func(col colorful.Color) string {
		if seq := profile.Color(col.Hex()).Sequence(true); seq != "" {
			return "\x1b[" + seq + "m"
		}
		return ""
	}
	top, hasTop := c.solidAt(i, 0)
	bottom, hasBottom := c.solidAt(i, 1)
	switch {
	case hasTop && hasBottom && top.Hex() == bottom.Hex():
		return fg(top) + "█" + sgrReset, true
	case hasTop && hasBottom:
		return fg(top) + bg(bottom) + "▀" + sgrReset, true
	case hasTop:
		return fg(top) + "▀" + sgrReset, true
	case hasBottom:
		return fg(bottom) + "▄" + sgrReset, true
	case c.bits[i] != 0:
		return fg(meanColour(c.dot[i], c.dots[i])) + string(rune(0x2800+int(c.bits[i]))) + sgrReset, true
	}
	return "", false
}

// pose is where the solid is at a moment: its turn, its size (screen columns
// per pixel of the mark) and its centre, in dots.
type pose struct {
	rot    mat
	scale  float64
	cx, cy float64
}

// solid ray casts the lettering into the canvas, one ray per dot.
func (l *logo) solid(c *canvas, p pose, dark bool) {
	// The screen area the solid can cover: its corners, turned.
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, cx := range []float64{-1, 1} {
		for _, cy := range []float64{-1, 1} {
			for _, cz := range []float64{-1, 1} {
				v := p.rot.apply(vec{cx * float64(l.w) / 2, cy * float64(l.h) / 2, cz * logoDepth / 2})
				minX, maxX = math.Min(minX, v.x), math.Max(maxX, v.x)
				minY, maxY = math.Min(minY, v.y), math.Max(maxY, v.y)
			}
		}
	}
	px := 2 * p.scale // dots per pixel
	x0 := int(math.Floor(p.cx+minX*px)) - 1
	x1 := int(math.Ceil(p.cx+maxX*px)) + 1
	y0 := int(math.Floor(p.cy+minY*px)) - 1
	y1 := int(math.Ceil(p.cy+maxY*px)) + 1
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, c.w*2), min(y1, c.h*4)

	dir := p.rot.undo(vec{0, 0, 1})
	centre := vec{float64(l.w) / 2, float64(l.h) / 2, logoDepth / 2.0}
	for dy := y0; dy < y1; dy++ {
		for dx := x0; dx < x1; dx++ {
			sx := (float64(dx) + 0.5 - p.cx) / px
			sy := (float64(dy) + 0.5 - p.cy) / px
			o := p.rot.undo(vec{sx, sy, -4 * float64(l.w)}).add(centre)
			x, y, n, ok := l.cast(o, dir)
			if !ok {
				continue
			}
			c.paint(dx, dy, lit(l.colour(x, y), p.rot.apply(n), dark))
		}
	}
}

// ── The points ─────────────────────────────────────────────────────────────

// hash01 is a fixed pseudo-random number in [0, 1) for (i, salt), so the
// cloud is the same on every run and every frame.
func hash01(i, salt int) float64 {
	z := uint64(i)*0x9E3779B97F4A7C15 + uint64(salt)*0xBF58476D1CE4E5B9
	z ^= z >> 30
	z *= 0xBF58476D1CE4E5B9
	z ^= z >> 27
	z *= 0x94D049BB133111EB
	z ^= z >> 31
	return float64(z>>11) / float64(1<<53)
}

// cloud draws the points condensing onto the letters' front face: four to a
// pixel, each from its own place in a wide ring, spiralling in, brightening
// as it arrives.
func (l *logo) cloud(c *canvas, p pose, sec float64, bg colorful.Color) {
	px := 2 * p.scale
	i := 0
	for y := 0; y < l.h; y++ {
		for x := 0; x < l.w; x++ {
			if !l.on[y][x] {
				continue
			}
			for k := 0; k < 4; k++ {
				i++
				to := vec{
					float64(x) + 0.25 + 0.5*float64(k%2) - float64(l.w)/2,
					float64(y) + 0.25 + 0.5*float64(k/2) - float64(l.h)/2,
					-logoDepth / 2.0,
				}
				angle := 2 * math.Pi * hash01(i, 1)
				reach := 14 + 30*hash01(i, 2)
				from := vec{reach * math.Cos(angle), 0.45 * reach * math.Sin(angle), 24 * (hash01(i, 3) - 0.5)}
				start := 0.32 * hash01(i, 4)
				e := easeOutCubic(clamp01((sec - start) / 0.5))
				// The way left to go, turned back along a spiral.
				left := 1 - e
				a := left * 2.4
				off := vec{from.x*math.Cos(a) - from.y*math.Sin(a), from.x*math.Sin(a) + from.y*math.Cos(a), from.z}.scale(left)
				v := p.rot.apply(to.add(off))
				ink := l.colour(x, y)
				col := bg.BlendRgb(ink, 0.5+0.5*e).Clamped()
				c.point(int(math.Floor(p.cx+v.x*px)), int(math.Floor(p.cy+v.y*px)), col)
			}
		}
	}
}

// ── The timeline ───────────────────────────────────────────────────────────

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func easeOutCubic(t float64) float64 { return 1 - math.Pow(1-t, 3) }

func easeInOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

func easeInOutSine(t float64) float64 { return -(math.Cos(math.Pi*t) - 1) / 2 }

func smoothstep(a, b, v float64) float64 {
	t := clamp01((v - a) / (b - a))
	return t * t * (3 - 2*t)
}

func secs(d time.Duration) float64 { return d.Seconds() }

// introScene is what the intro plays over: the screen as it ends, with the
// mark's place left blank, and where the mark sits in it.
type introScene struct {
	width, height int      // the screen the lettering turns in the middle of
	cols          int      // the widest line, when the welcome is wider than width
	backdrop      []string // height lines: the end, without the mark
	final         string   // the end, exactly as it is drawn without the intro
	markRow       int      // the mark's top row in backdrop
	markCol       int      // the mark's left column (its speed lines included)
	lead          int      // columns of speed lines before the letters
	size          markSize
	trueColor     bool
	dark          bool
	revealFrom    int // the rows the wipe uncovers: [revealFrom, revealTo)
	revealTo      int
	profile       termenv.Profile
}

// stage is where the lettering turns: the middle of the screen, as large
// as fits, up to stageScale.
func (s *introScene) stage(l *logo) (cx, cy, scale float64) {
	// At scale k a pixel is k columns wide and k/2 rows tall; leave room for
	// the turn's widest and the tip's tallest.
	scale = math.Min(stageScale, float64(s.width-4)/(float64(l.w)+1))
	scale = math.Min(scale, 2*float64(s.height-2)/(float64(l.h)+1))
	return float64(s.width), float64(s.height) * 2, math.Max(1, scale)
}

// home is the centre, in dots, of the letters where the mark draws them.
func (s *introScene) home(l *logo) (cx, cy float64) {
	return float64((s.markCol+s.lead)*2 + l.w), float64(s.markRow*4 + l.h)
}

// poseAt is where the lettering is at sec, before it lands.
func (s *introScene) poseAt(l *logo, sec float64) pose {
	sx, sy, scale := s.stage(l)
	var yaw, pitch float64
	switch {
	case sec < secs(introAssembled):
		// A gentle swing to face front while it condenses.
		e := easeOutCubic(sec / secs(introAssembled))
		yaw, pitch = -0.55*(1-e), 0.18*(1-e)
	case sec < secs(introTurned):
		p := (sec - secs(introAssembled)) / secs(introTurned-introAssembled)
		yaw = 2 * math.Pi * easeInOutSine(p)
		pitch = 0.22 * math.Sin(math.Pi*p)
	}
	p := pose{rot: turn(yaw, pitch), scale: scale, cx: sx, cy: sy}
	if sec > secs(introTurned) {
		e := easeInOutCubic(clamp01((sec - secs(introTurned)) / secs(introLanded-introTurned)))
		hx, hy := s.home(l)
		p.scale = scale + (1-scale)*e
		p.cx = sx + (hx-sx)*e
		p.cy = sy + (hy-sy)*e
	}
	return p
}

// frame is the screen at t into the intro.
func (s *introScene) frame(t time.Duration) string {
	if t >= introLength || t < 0 {
		return s.final
	}
	sec := secs(t)
	cols := max(s.width, s.cols)
	lines := make([]string, s.height)
	blank := strings.Repeat(" ", cols)

	// The rest of the screen wipes in from the top.
	shown := s.revealFrom + int(math.Floor(float64(s.revealTo-s.revealFrom)*
		easeOutCubic(clamp01((sec-secs(introWipeFrom))/secs(introWipeTo-introWipeFrom)))))
	for r := range lines {
		lines[r] = s.backdrop[r]
		if r >= shown && r >= s.revealFrom && r < s.revealTo {
			lines[r] = blank
		}
	}

	if t >= introLanded {
		// The mark itself: its speed lines grow out of the S, a band of
		// light crosses it.
		since := sec - secs(introLanded)
		light := markLight{
			trail: easeOutCubic(clamp01(since / secs(introTrailFor))),
			band:  -6 + (float64(markWidth(s.size))+12)*easeInOutSine(clamp01(since/secs(introGlintFor))),
			glow:  0.65,
		}
		if since >= secs(introGlintFor) {
			light.band = math.NaN()
		}
		mark := strings.Split(renderLitMark(s.size, s.trueColor, light), "\n")
		for i, ml := range mark {
			r := s.markRow + i
			if r < 0 || r >= len(lines) {
				continue
			}
			w := ansi.StringWidth(ml)
			lines[r] = ansi.Cut(lines[r], 0, s.markCol) + sgrReset + ml + sgrReset + ansi.Cut(lines[r], s.markCol+w, cols)
		}
		return strings.Join(lines, "\n")
	}

	l := newLogo(s.dark)
	c := newCanvas(cols, s.height)
	p := s.poseAt(l, sec)
	if sec < secs(introAssembled) {
		bg := hexColor(fadeInto.Light)
		if s.dark {
			bg = hexColor(fadeInto.Dark)
		}
		l.cloud(c, p, sec, bg)
		// The solid appears half-cell by half-cell as the points arrive.
		show := smoothstep(0.55, secs(introAssembled), sec)
		if show > 0 {
			c.shown = func(i, h int) bool { return hash01(2*i+h, 7) < show }
			l.solid(c, p, s.dark)
		}
	} else {
		l.solid(c, p, s.dark)
	}
	for r := range lines {
		lines[r] = s.overlay(lines[r], c, r)
	}
	return strings.Join(lines, "\n")
}

const sgrReset = "\x1b[0m"

// overlay draws row r of the canvas over line: cells the canvas draws
// replace the line's, the rest of the line shows through.
func (s *introScene) overlay(line string, c *canvas, r int) string {
	var b strings.Builder
	drawn := false
	for x := 0; x < c.w; {
		g, ok := c.glyph(x, r, s.profile)
		if !ok {
			end := x + 1
			for end < c.w && c.empty(r*c.w+end) {
				end++
			}
			b.WriteString(ansi.Cut(line, x, end))
			b.WriteString(sgrReset)
			x = end
			continue
		}
		drawn = true
		b.WriteString(g)
		x++
	}
	if !drawn {
		return line
	}
	return b.String()
}

func hexColor(s string) colorful.Color {
	c, _ := colorful.Hex(s)
	return c
}

// glintAt is where the faint band of light is, elapsed after the intro
// ended: its centre in pixel columns of the mark, or NaN between glints.
func glintAt(elapsed time.Duration, size markSize) float64 {
	if elapsed < glintEvery {
		return math.NaN()
	}
	phase := elapsed % glintEvery
	if phase >= glintFor {
		return math.NaN()
	}
	return -6 + (float64(markWidth(size))+12)*easeInOutSine(secs(phase)/secs(glintFor))
}

// untilGlint is how long until the next band of light starts, elapsed after
// the intro ended; zero while one is crossing.
func untilGlint(elapsed time.Duration) time.Duration {
	if elapsed < glintEvery {
		return glintEvery - elapsed
	}
	phase := elapsed % glintEvery
	if phase < glintFor {
		return 0
	}
	return glintEvery - phase
}
