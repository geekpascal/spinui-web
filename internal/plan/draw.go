package plan

import (
	"sort"
	"strings"

	"github.com/mattn/go-runewidth"
)

// Class is what a cell of a drawing shows, so a terminal can colour it.
type Class uint8

const (
	Blank  Class = iota
	Border       // a box's outline
	Name         // the text in a box
	Line         // an edge
	Head         // an arrowhead or a start or end dot
	Note         // an edge's label
)

// Picture is a diagram drawn in text cells.
type Picture struct {
	rows [][]cell
}

type cell struct {
	r    rune
	c    Class
	cont bool // the right half of a wide rune
}

// Width is the picture's width in cells.
func (p Picture) Width() int {
	w := 0
	for _, row := range p.rows {
		w = max(w, len(row))
	}
	return w
}

// Lines are the picture's rows, each run of cells of one class passed
// through style (which may colour it).
func (p Picture) Lines(style func(Class, string) string) []string {
	out := make([]string, 0, len(p.rows))
	for _, row := range p.rows {
		var b, run strings.Builder
		cur := Blank
		flush := func() {
			if run.Len() > 0 {
				if style != nil {
					b.WriteString(style(cur, run.String()))
				} else {
					b.WriteString(run.String())
				}
				run.Reset()
			}
		}
		for _, c := range row {
			if c.cont {
				continue
			}
			if c.c != cur {
				flush()
				cur = c.c
			}
			run.WriteRune(c.r)
		}
		flush()
		out = append(out, b.String())
	}
	return out
}

// String is the picture as plain text.
func (p Picture) String() string { return strings.Join(p.Lines(nil), "\n") }

// canvas is where a picture is drawn: runes put on cells, and lines kept as
// the directions they run from each cell, turned into box-drawing runes at
// the end so crossings and corners join.
type canvas struct {
	w, h  int
	r     [][]rune
	c     [][]Class
	cont  [][]bool
	mask  [][]uint8
	style [][]uint8
}

const (
	up    uint8 = 1
	right uint8 = 2
	down  uint8 = 4
	left  uint8 = 8
)

const (
	solid uint8 = iota
	dotted
	thick
)

func newCanvas(w, h int) *canvas {
	cv := &canvas{w: w, h: h}
	cv.r = make([][]rune, h)
	cv.c = make([][]Class, h)
	cv.cont = make([][]bool, h)
	cv.mask = make([][]uint8, h)
	cv.style = make([][]uint8, h)
	for y := range h {
		cv.r[y] = make([]rune, w)
		cv.c[y] = make([]Class, w)
		cv.cont[y] = make([]bool, w)
		cv.mask[y] = make([]uint8, w)
		cv.style[y] = make([]uint8, w)
	}
	return cv
}

func (cv *canvas) in(x, y int) bool { return x >= 0 && y >= 0 && x < cv.w && y < cv.h }

func (cv *canvas) put(x, y int, r rune, c Class) {
	if cv.in(x, y) {
		cv.r[y][x], cv.c[y][x] = r, c
	}
}

// text writes s from x, wide runes taking two cells. It returns the width.
func (cv *canvas) text(x, y int, s string, c Class) int {
	n := 0
	for _, r := range s {
		w := runewidth.RuneWidth(r)
		if w == 0 {
			continue
		}
		cv.put(x+n, y, r, c)
		if w == 2 && cv.in(x+n+1, y) {
			cv.cont[y][x+n+1] = true
			cv.r[y][x+n+1], cv.c[y][x+n+1] = 0, c
		}
		n += w
	}
	return n
}

// free is whether the cells from x to x+n-1 on row y are empty.
func (cv *canvas) free(x, y, n int) bool {
	for i := x; i < x+n; i++ {
		if !cv.in(i, y) || cv.r[y][i] != 0 || cv.mask[y][i] != 0 {
			return false
		}
	}
	return true
}

// setStyle keeps the first line's style on a cell lines share, unless a
// thick one comes: a dotted edge doesn't make a shared solid line dotted.
func (cv *canvas) setStyle(x, y int, st uint8) {
	if cv.mask[y][x] == 0 || st == thick {
		cv.style[y][x] = st
	}
}

func (cv *canvas) vline(x, y0, y1 int, st uint8) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		if !cv.in(x, y) {
			continue
		}
		cv.setStyle(x, y, st)
		if y > y0 {
			cv.mask[y][x] |= up
		}
		if y < y1 {
			cv.mask[y][x] |= down
		}
	}
}

func (cv *canvas) hline(y, x0, x1 int, st uint8) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	for x := x0; x <= x1; x++ {
		if !cv.in(x, y) {
			continue
		}
		cv.setStyle(x, y, st)
		if x > x0 {
			cv.mask[y][x] |= left
		}
		if x < x1 {
			cv.mask[y][x] |= right
		}
	}
}

// lineRune is the box-drawing rune for the directions a line runs from a cell.
func lineRune(m, st uint8) rune {
	switch m {
	case up, down, up | down:
		return [...]rune{'│', '┊', '┃'}[st]
	case left, right, left | right:
		return [...]rune{'─', '┄', '━'}[st]
	case down | right:
		return '┌'
	case down | left:
		return '┐'
	case up | right:
		return '└'
	case up | left:
		return '┘'
	case up | down | right:
		return '├'
	case up | down | left:
		return '┤'
	case down | left | right:
		return '┬'
	case up | left | right:
		return '┴'
	}
	return '┼'
}

func (cv *canvas) picture() Picture {
	var p Picture
	for y := range cv.h {
		row := make([]cell, cv.w)
		for x := range cv.w {
			switch {
			case cv.cont[y][x]:
				row[x] = cell{c: cv.c[y][x], cont: true}
			case cv.r[y][x] != 0:
				row[x] = cell{r: cv.r[y][x], c: cv.c[y][x]}
			case cv.mask[y][x] != 0:
				row[x] = cell{r: lineRune(cv.mask[y][x], cv.style[y][x]), c: Line}
			default:
				row[x] = cell{r: ' '}
			}
		}
		// Trim the blank end of the row.
		end := len(row)
		for end > 0 && row[end-1].r == ' ' && !row[end-1].cont {
			end--
		}
		p.rows = append(p.rows, row[:end])
	}
	// Drop blank rows at the top and bottom.
	for len(p.rows) > 0 && len(p.rows[0]) == 0 {
		p.rows = p.rows[1:]
	}
	for len(p.rows) > 0 && len(p.rows[len(p.rows)-1]) == 0 {
		p.rows = p.rows[:len(p.rows)-1]
	}
	return p
}

// The layout: nodes in ranks (rows top to bottom, or columns left to
// right), long edges broken by dummy nodes so each edge joins neighbouring
// ranks, the order in each rank chosen to cross fewer edges.

type lnode struct {
	label []string
	shape string
	dummy bool
	rank  int
	order int
	w, h  int
	x, y  int // top left
}

type ledge struct {
	from, to int
	label    string
	style    uint8
	arrow    bool // an arrowhead where the edge ends (its last part)
	back     bool // drawn upward: the arrowhead goes where it starts
	first    bool // the first part of an edge broken by dummies
	last     bool // its last part
}

type layout struct {
	dir   string
	nodes []*lnode
	edges []ledge
	ranks [][]int
}

const (
	maxLabelWide   = 22
	maxLabelNarrow = 14
)

// Draw draws a graph to fit width cells: in the direction the diagram asks
// for if it fits, else the other way, else as an outline of who leads where.
func Draw(g *Graph, width int) Picture {
	dirs := []string{g.Dir, "TD"}
	if g.Dir == "TD" {
		dirs[1] = "LR"
	}
	for _, d := range dirs {
		for _, wrapAt := range []int{maxLabelWide, maxLabelNarrow} {
			l := newLayout(g, d, wrapAt)
			if l == nil {
				break
			}
			p := l.draw()
			if p.Width() <= width {
				return p
			}
		}
	}
	return Outline(g, width)
}

func newLayout(g *Graph, dir string, wrapAt int) *layout {
	if len(g.Nodes) == 0 {
		return nil
	}
	l := &layout{dir: dir}
	index := map[string]int{}
	for i, n := range g.Nodes {
		index[n.ID] = i
		ln := &lnode{label: wrapLabel(n.Label, wrapAt), shape: n.Shape}
		ln.w, ln.h = boxSize(ln)
		l.nodes = append(l.nodes, ln)
	}
	// Edges, without loops back to the same node and without repeats.
	type key struct{ a, b int }
	seen := map[key]int{}
	var edges []ledge
	for _, e := range g.Edges {
		a, okA := index[e.From]
		b, okB := index[e.To]
		if !okA || !okB || a == b {
			continue
		}
		if i, dup := seen[key{a, b}]; dup {
			if e.Label != "" && !strings.Contains(edges[i].label, e.Label) {
				edges[i].label = strings.TrimPrefix(edges[i].label+" / "+e.Label, " / ")
			}
			continue
		}
		st := solid
		switch e.Style {
		case "dotted":
			st = dotted
		case "thick":
			st = thick
		}
		seen[key{a, b}] = len(edges)
		edges = append(edges, ledge{from: a, to: b, label: strings.ReplaceAll(e.Label, "\n", " "), style: st, arrow: e.Arrow})
	}

	// Break cycles: an edge back to a node on the path that reached it is
	// turned around for ranking, and drawn pointing up.
	out := make([][]int, len(l.nodes))
	for i, e := range edges {
		out[e.from] = append(out[e.from], i)
	}
	state := make([]int, len(l.nodes)) // 0 new, 1 on the path, 2 done
	var visit func(int)
	visit = func(v int) {
		state[v] = 1
		for _, ei := range out[v] {
			w := edges[ei].to
			switch state[w] {
			case 0:
				visit(w)
			case 1:
				edges[ei].back = true
			}
		}
		state[v] = 2
	}
	for v := range l.nodes {
		if state[v] == 0 {
			visit(v)
		}
	}
	for i := range edges {
		if edges[i].back {
			edges[i].from, edges[i].to = edges[i].to, edges[i].from
		}
	}

	// Rank by the longest path from a source.
	indeg := make([]int, len(l.nodes))
	succ := make([][]int, len(l.nodes))
	for _, e := range edges {
		indeg[e.to]++
		succ[e.from] = append(succ[e.from], e.to)
	}
	var queue []int
	for v := range l.nodes {
		if indeg[v] == 0 {
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, w := range succ[v] {
			l.nodes[w].rank = max(l.nodes[w].rank, l.nodes[v].rank+1)
			if indeg[w]--; indeg[w] == 0 {
				queue = append(queue, w)
			}
		}
	}

	// Long edges become chains through dummy nodes.
	for _, e := range edges {
		span := l.nodes[e.to].rank - l.nodes[e.from].rank
		if span <= 1 {
			e.first, e.last = true, true
			l.edges = append(l.edges, e)
			continue
		}
		prev := e.from
		for r := l.nodes[e.from].rank + 1; r < l.nodes[e.to].rank; r++ {
			d := &lnode{dummy: true, rank: r, w: 1, h: 1}
			l.nodes = append(l.nodes, d)
			part := ledge{from: prev, to: len(l.nodes) - 1, style: e.style, arrow: e.arrow, back: e.back, first: prev == e.from}
			l.edges = append(l.edges, part)
			prev = len(l.nodes) - 1
		}
		l.edges = append(l.edges, ledge{from: prev, to: e.to, label: e.label, style: e.style, arrow: e.arrow, back: e.back, last: true})
	}

	// Ranks, first in the order nodes appear, then sorted by where their
	// neighbours are, a few times each way.
	maxRank := 0
	for _, n := range l.nodes {
		maxRank = max(maxRank, n.rank)
	}
	l.ranks = make([][]int, maxRank+1)
	for i, n := range l.nodes {
		l.ranks[n.rank] = append(l.ranks[n.rank], i)
	}
	l.renumber()
	preds := make([][]int, len(l.nodes))
	succs := make([][]int, len(l.nodes))
	for _, e := range l.edges {
		preds[e.to] = append(preds[e.to], e.from)
		succs[e.from] = append(succs[e.from], e.to)
	}
	for range 4 {
		for r := 1; r < len(l.ranks); r++ {
			l.sortRank(r, preds)
		}
		for r := len(l.ranks) - 2; r >= 0; r-- {
			l.sortRank(r, succs)
		}
	}
	for r := 1; r < len(l.ranks); r++ {
		l.sortRank(r, preds)
	}
	return l
}

func (l *layout) renumber() {
	for _, rank := range l.ranks {
		for i, v := range rank {
			l.nodes[v].order = i
		}
	}
}

// sortRank orders a rank by the mean place of each node's neighbours.
func (l *layout) sortRank(r int, nb [][]int) {
	rank := l.ranks[r]
	bary := make(map[int]float64, len(rank))
	for _, v := range rank {
		if len(nb[v]) == 0 {
			bary[v] = float64(l.nodes[v].order)
			continue
		}
		sum := 0.0
		for _, u := range nb[v] {
			sum += float64(l.nodes[u].order)
		}
		bary[v] = sum / float64(len(nb[v]))
	}
	sort.SliceStable(rank, func(i, j int) bool { return bary[rank[i]] < bary[rank[j]] })
	for i, v := range rank {
		l.nodes[v].order = i
	}
}

// wrapLabel breaks a label into lines at most n cells wide.
func wrapLabel(s string, n int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		var line string
		for _, word := range strings.Fields(para) {
			for runewidth.StringWidth(word) > n {
				cut := runewidth.Truncate(word, n-1, "")
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, cut+"-")
				word = word[len(cut):]
			}
			switch {
			case line == "":
				line = word
			case runewidth.StringWidth(line)+1+runewidth.StringWidth(word) <= n:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func boxSize(n *lnode) (int, int) {
	switch n.shape {
	case "start", "end":
		return 1, 1
	}
	w := 0
	for _, l := range n.label {
		w = max(w, runewidth.StringWidth(l))
	}
	return w + 4, len(n.label) + 2
}

// place spreads one rank's nodes along the cross axis (x across rows when
// the chart runs down, y down columns when it runs across): each as near as
// it can be to the middle of its neighbours in the rank before, in order,
// with gap cells between them.
func (l *layout) place(r int, nb [][]int, gap int, across bool) {
	size := func(n *lnode) int {
		if across {
			return n.h
		}
		return n.w
	}
	pos := func(n *lnode) *int {
		if across {
			return &n.y
		}
		return &n.x
	}
	rank := l.ranks[r]
	want := make([]int, len(rank))
	for i, v := range rank {
		n := l.nodes[v]
		if len(nb[v]) == 0 {
			want[i] = *pos(n)
			continue
		}
		sum := 0
		for _, u := range nb[v] {
			m := l.nodes[u]
			sum += *pos(m) + size(m)/2
		}
		want[i] = sum/len(nb[v]) - size(n)/2
	}
	// Each node where it wants to be, unless that's too close to the one
	// before: then the two (and any others pressed together) move as one
	// block to where they want to be on average, so a fan of children sits
	// centred under its parent.
	type block struct {
		at      float64
		members []int // indexes into rank
		offset  []int // each member's place in the block
		size    int
	}
	var stack []block
	for i, v := range rank {
		stack = append(stack, block{at: float64(want[i]), members: []int{i}, offset: []int{0}, size: size(l.nodes[v])})
		for len(stack) > 1 {
			a, b := stack[len(stack)-2], stack[len(stack)-1]
			if a.at+float64(a.size+gap) <= b.at {
				break
			}
			m := block{size: a.size + gap + b.size}
			m.members = append(append(m.members, a.members...), b.members...)
			m.offset = append(m.offset, a.offset...)
			for _, o := range b.offset {
				m.offset = append(m.offset, o+a.size+gap)
			}
			sum := 0.0
			for k, mi := range m.members {
				sum += float64(want[mi] - m.offset[k])
			}
			m.at = sum / float64(len(m.members))
			stack = append(stack[:len(stack)-2], m)
		}
	}
	for _, b := range stack {
		base := int(b.at + 0.5)
		if b.at < 0 {
			base = int(b.at - 0.5)
		}
		for k, mi := range b.members {
			*pos(l.nodes[rank[mi]]) = base + b.offset[k]
		}
	}
}

// crossPositions sets every node's place along the cross axis.
func (l *layout) crossPositions(across bool, gap int) {
	preds := make([][]int, len(l.nodes))
	succs := make([][]int, len(l.nodes))
	for _, e := range l.edges {
		preds[e.to] = append(preds[e.to], e.from)
		succs[e.from] = append(succs[e.from], e.to)
	}
	// Start packed in order.
	for _, rank := range l.ranks {
		at := 0
		for _, v := range rank {
			n := l.nodes[v]
			if across {
				n.y = at
				at += n.h + gap
			} else {
				n.x = at
				at += n.w + gap
			}
		}
	}
	for range 3 {
		for r := 1; r < len(l.ranks); r++ {
			l.place(r, preds, gap, across)
		}
		for r := len(l.ranks) - 2; r >= 0; r-- {
			l.place(r, succs, gap, across)
		}
	}
	for r := 1; r < len(l.ranks); r++ {
		l.place(r, preds, gap, across)
	}
	// The first cell is 0.
	least := 1 << 30
	for _, n := range l.nodes {
		if across {
			least = min(least, n.y)
		} else {
			least = min(least, n.x)
		}
	}
	for _, n := range l.nodes {
		if across {
			n.y -= least
		} else {
			n.x -= least
		}
	}
}

func (l *layout) draw() Picture {
	if l.dir == "LR" {
		return l.drawAcross()
	}
	return l.drawDown()
}

// group is edges between one rank and the next that share a track, the row
// (or column) where they turn toward their targets: the edges leaving one
// node, or single edges from several nodes into one.
type group struct {
	edges  []int
	lo, hi int // the span of the track
	track  int // -1 when every edge runs straight
}

// ports is where an edge leaves its source and reaches its target along
// the cross axis. An edge drawn upward keeps two cells to the side of the
// middle in a wide enough box, so its line and arrowhead stand apart from
// the edges going down.
func (l *layout) ports(e ledge, base func(*lnode) int, across bool) (int, int) {
	sp, tp := base(l.nodes[e.from]), base(l.nodes[e.to])
	if e.back && !across {
		if n := l.nodes[e.from]; !n.dummy && n.w >= 7 {
			sp += 2
		}
		if n := l.nodes[e.to]; !n.dummy && n.w >= 7 {
			tp += 2
		}
	}
	return sp, tp
}

// tracks sorts the edges between rank r and the next into groups and gives
// each group that has to turn its own track, so tracks that overlap don't
// share a row.
func (l *layout) tracks(r int, base func(*lnode) int, across bool) ([]*group, int) {
	type key struct {
		from int
		back bool
	}
	byFrom := map[key]*group{}
	var groups []*group
	for i, e := range l.edges {
		if l.nodes[e.from].rank != r {
			continue
		}
		k := key{e.from, e.back}
		g := byFrom[k]
		if g == nil {
			g = &group{}
			byFrom[k] = g
			groups = append(groups, g)
		}
		g.edges = append(g.edges, i)
	}
	// Lone edges into the same target share one track.
	type into struct{ to, port int }
	fanIn := map[into]*group{}
	var merged []*group
	for _, g := range groups {
		if len(g.edges) == 1 {
			e := l.edges[g.edges[0]]
			_, tp := l.ports(e, base, across)
			k := into{e.to, tp}
			if f := fanIn[k]; f != nil {
				f.edges = append(f.edges, g.edges...)
				continue
			}
			fanIn[k] = g
		}
		merged = append(merged, g)
	}
	groups = merged
	for _, g := range groups {
		g.lo, g.hi = 1<<30, -1<<30
		for _, ei := range g.edges {
			sp, tp := l.ports(l.edges[ei], base, across)
			g.lo, g.hi = min(g.lo, sp, tp), max(g.hi, sp, tp)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].lo < groups[j].lo })
	var ends []int // each track's last end
	for _, g := range groups {
		g.track = -1
		if g.lo == g.hi {
			continue
		}
		for t := range ends {
			if ends[t] < g.lo-1 {
				g.track = t
				break
			}
		}
		if g.track < 0 {
			g.track = len(ends)
			ends = append(ends, 0)
		}
		ends[g.track] = g.hi
	}
	return groups, len(ends)
}

func (l *layout) hasLabels(r int) bool {
	for _, e := range l.edges {
		if l.nodes[e.from].rank == r && e.label != "" {
			return true
		}
	}
	return false
}

// joint is a border cell an edge meets, drawn over the box.
type joint struct {
	x, y int
	r    rune
}

type labelAt struct {
	x, y int
	text string
}

func (l *layout) drawDown() Picture {
	l.crossPositions(false, 3)
	centre := func(n *lnode) int { return n.x + n.w/2 }

	// Rows: each rank's band, then the gap to the next: a row under the
	// boxes, the tracks, a row for labels, and a row for the arrowheads.
	type gapRows struct {
		groups      []*group
		first       int // the row under the band
		tracks      int // the first track's row
		labels      int // -1 without labels
		arrows      int
		bandTop     int
		bandBottom  int
		nextBandTop int
	}
	gaps := make([]gapRows, len(l.ranks))
	y := 0
	width := 0
	for r, rank := range l.ranks {
		bandH := 1
		for _, v := range rank {
			bandH = max(bandH, l.nodes[v].h)
			width = max(width, l.nodes[v].x+l.nodes[v].w)
		}
		g := &gaps[r]
		g.bandTop = y
		for _, v := range rank {
			l.nodes[v].y = y
		}
		y += bandH
		g.bandBottom = y - 1
		if r == len(l.ranks)-1 {
			break
		}
		groups, n := l.tracks(r, centre, false)
		g.groups = groups
		g.first = y
		g.tracks = y + 1
		y = g.tracks + n
		g.labels = -1
		if l.hasLabels(r) {
			g.labels = y
			y++
		}
		g.arrows = y
		y++
		g.nextBandTop = y
	}
	cv := newCanvas(width+24, y)
	l.dummyLines(cv, func(n *lnode, r int) {
		cv.vline(n.x, gaps[r].bandTop, gaps[r].bandBottom, l.styleInto(n))
	})

	var joints []joint
	var labels []labelAt
	for r := range len(l.ranks) - 1 {
		g := gaps[r]
		for _, gr := range g.groups {
			turn := g.first
			if gr.track >= 0 {
				turn = g.tracks + gr.track
			}
			for _, ei := range gr.edges {
				e := l.edges[ei]
				src, dst := l.nodes[e.from], l.nodes[e.to]
				xs, xt := l.ports(e, centre, false)
				ys := src.y + src.h - 1 // the source's bottom row
				if src.dummy {
					ys = g.bandBottom
				}
				yt := g.nextBandTop // the target's top row
				cv.vline(xs, ys, turn, e.style)
				cv.hline(turn, xs, xt, e.style)
				cv.vline(xt, turn, yt, e.style)
				if !src.dummy && !isDot(src) {
					joints = append(joints, joint{xs, ys, '┬'})
				}
				if !dst.dummy {
					switch {
					case e.arrow && e.last && !e.back:
						cv.put(xt, g.arrows, '▼', Head)
					case !isDot(dst):
						joints = append(joints, joint{xt, yt, '┴'})
					}
				}
				if e.back && e.first && e.arrow && !src.dummy {
					cv.put(xs, g.first, '▲', Head)
				}
				if e.label != "" && g.labels >= 0 {
					labels = append(labels, labelAt{xt, g.labels, e.label})
				}
			}
		}
	}
	l.boxes(cv, joints)
	for _, lb := range labels {
		placeLabel(cv, lb.x, lb.y, lb.text, false)
	}
	return cv.picture()
}

func (l *layout) drawAcross() Picture {
	l.crossPositions(true, 1)
	middle := func(n *lnode) int { return n.y + n.h/2 }

	type gapCols struct {
		groups      []*group
		first       int
		tracks      int
		labelFrom   int
		arrows      int
		colLeft     int
		colRight    int
		nextColLeft int
	}
	gaps := make([]gapCols, len(l.ranks))
	x := 0
	height := 0
	for r, rank := range l.ranks {
		colW := 1
		for _, v := range rank {
			colW = max(colW, l.nodes[v].w)
			height = max(height, l.nodes[v].y+l.nodes[v].h)
		}
		g := &gaps[r]
		g.colLeft = x
		for _, v := range rank {
			n := l.nodes[v]
			n.x = x
			if n.dummy {
				n.w = colW
			}
		}
		x += colW
		g.colRight = x - 1
		if r == len(l.ranks)-1 {
			break
		}
		groups, n := l.tracks(r, middle, true)
		g.groups = groups
		g.first = x
		g.tracks = x + 1
		x = g.tracks + n
		g.labelFrom = x
		labelW := 0
		for _, e := range l.edges {
			if l.nodes[e.from].rank == r && e.label != "" {
				labelW = max(labelW, runewidth.StringWidth(e.label)+2)
			}
		}
		x += max(labelW, 1)
		g.arrows = x
		x++
		g.nextColLeft = x
	}
	cv := newCanvas(x+2, height+1)
	l.dummyLines(cv, func(n *lnode, r int) {
		cv.hline(n.y, gaps[r].colLeft, gaps[r].colRight, l.styleInto(n))
	})

	var joints []joint
	var labels []labelAt
	for r := range len(l.ranks) - 1 {
		g := gaps[r]
		for _, gr := range g.groups {
			turn := g.first
			if gr.track >= 0 {
				turn = g.tracks + gr.track
			}
			for _, ei := range gr.edges {
				e := l.edges[ei]
				src, dst := l.nodes[e.from], l.nodes[e.to]
				ys, yt := l.ports(e, middle, true)
				xs := src.x + src.w - 1
				if src.dummy {
					xs = g.colRight
				}
				xt := g.nextColLeft
				cv.hline(ys, xs, turn, e.style)
				cv.vline(turn, ys, yt, e.style)
				cv.hline(yt, turn, xt, e.style)
				if !src.dummy && !isDot(src) && src.shape != "decision" {
					joints = append(joints, joint{xs, ys, '├'})
				}
				if !dst.dummy {
					switch {
					case e.arrow && e.last && !e.back:
						cv.put(g.arrows, yt, '►', Head)
					case !isDot(dst) && dst.shape != "decision":
						joints = append(joints, joint{xt, yt, '┤'})
					}
				}
				if e.back && e.first && e.arrow && !src.dummy {
					cv.put(g.first, ys, '◄', Head)
				}
				if e.label != "" {
					labels = append(labels, labelAt{g.labelFrom + 1, yt, e.label})
				}
			}
		}
	}
	l.boxes(cv, joints)
	for _, lb := range labels {
		placeLabel(cv, lb.x, lb.y, lb.text, true)
	}
	return cv.picture()
}

func isDot(n *lnode) bool { return n.shape == "start" || n.shape == "end" }

// dummyLines draws each dummy node as a line through its rank.
func (l *layout) dummyLines(cv *canvas, draw func(n *lnode, r int)) {
	for r, rank := range l.ranks {
		for _, v := range rank {
			if n := l.nodes[v]; n.dummy {
				draw(n, r)
			}
		}
	}
}

// styleInto is the line style of the edge into a dummy node.
func (l *layout) styleInto(n *lnode) uint8 {
	for _, e := range l.edges {
		if l.nodes[e.to] == n {
			return e.style
		}
	}
	return solid
}

// boxes draws every node over the ends of its lines, then the joints where
// lines meet the borders.
func (l *layout) boxes(cv *canvas, joints []joint) {
	for _, n := range l.nodes {
		if !n.dummy {
			drawBox(cv, n)
		}
	}
	for _, j := range joints {
		if cv.in(j.x, j.y) && cv.c[j.y][j.x] == Border {
			switch r := cv.r[j.y][j.x]; {
			case r == '─' || r == '│':
				cv.put(j.x, j.y, j.r, Border)
			case r == '┬' && j.r == '┴', r == '┴' && j.r == '┬':
				cv.put(j.x, j.y, '┼', Border)
			}
		}
	}
}

// placeLabel writes an edge's label: beside the line going down at x (to
// its right, else its left), or above the line going across at row y.
func placeLabel(cv *canvas, x, y int, text string, across bool) {
	w := runewidth.StringWidth(text)
	if across {
		for _, row := range []int{y - 1, y + 1} {
			if cv.free(x, row, w) {
				cv.text(x, row, text, Note)
				return
			}
		}
		return
	}
	switch {
	case cv.free(x+1, y, w+1):
		cv.text(x+2, y, text, Note)
	case x-w-1 >= 0 && cv.free(x-w-1, y, w+1):
		cv.text(x-w-1, y, text, Note)
	default:
		// As much as fits on the right.
		n := 0
		for cv.free(x+1, y, n+2) && n < w {
			n++
		}
		if n >= 3 {
			cv.text(x+2, y, runewidth.Truncate(text, n, "…"), Note)
		}
	}
}

// drawBox draws a node: a box of its shape with its label inside.
func drawBox(cv *canvas, n *lnode) {
	switch n.shape {
	case "start":
		cv.put(n.x, n.y, '●', Head)
		return
	case "end":
		cv.put(n.x, n.y, '◉', Head)
		return
	}
	x0, y0, x1, y1 := n.x, n.y, n.x+n.w-1, n.y+n.h-1
	tl, tr, bl, br, hz, vt := '┌', '┐', '└', '┘', '─', '│'
	if n.shape == "round" || n.shape == "circle" {
		tl, tr, bl, br = '╭', '╮', '╰', '╯'
	}
	if n.shape == "decision" {
		tl, tr, bl, br = '╱', '╲', '╲', '╱'
	}
	for x := x0 + 1; x < x1; x++ {
		cv.put(x, y0, hz, Border)
		cv.put(x, y1, hz, Border)
	}
	cv.put(x0, y0, tl, Border)
	cv.put(x1, y0, tr, Border)
	cv.put(x0, y1, bl, Border)
	cv.put(x1, y1, br, Border)
	mid := y0 + n.h/2
	for y := y0 + 1; y < y1; y++ {
		l, r := vt, vt
		if n.shape == "decision" && y == mid {
			l, r = '<', '>'
		}
		cv.put(x0, y, l, Border)
		cv.put(x1, y, r, Border)
		for x := x0 + 1; x < x1; x++ {
			cv.put(x, y, ' ', Name)
		}
	}
	for i, line := range n.label {
		lw := runewidth.StringWidth(line)
		cv.text(x0+(n.w-lw)/2, y0+1+i, line, Name)
	}
}

// Outline is a graph as a tree of who leads where, for a terminal too
// narrow for the drawing:
//
//	Landing
//	└─▶ Signed in?
//	    ├─ yes ─▶ Dashboard
//	    └─ no ─▶ Sign up
func Outline(g *Graph, width int) Picture {
	label := map[string]string{}
	for _, n := range g.Nodes {
		switch n.Shape {
		case "start":
			label[n.ID] = "Start"
		case "end":
			label[n.ID] = "End"
		default:
			label[n.ID] = strings.ReplaceAll(n.Label, "\n", " ")
		}
	}
	out := map[string][]Edge{}
	hasIn := map[string]bool{}
	for _, e := range g.Edges {
		if e.From == e.To {
			continue
		}
		out[e.From] = append(out[e.From], e)
		hasIn[e.To] = true
	}
	type seg struct {
		s string
		c Class
	}
	var rows [][]seg
	done := map[string]bool{}
	var walk func(id, prefix string)
	walk = func(id, prefix string) {
		done[id] = true
		kids := out[id]
		for i, e := range kids {
			lastKid := i == len(kids)-1
			branch, more := "├─", "│   "
			if lastKid {
				branch, more = "└─", "    "
			}
			row := []seg{{prefix + branch, Line}}
			if e.Label != "" {
				row = append(row, seg{" " + strings.ReplaceAll(e.Label, "\n", " ") + " ", Note})
			}
			row = append(row, seg{"─▶ ", Head})
			if done[e.To] {
				row = append(row, seg{label[e.To], Name}, seg{" ↑", Line})
				rows = append(rows, row)
				continue
			}
			row = append(row, seg{label[e.To], Name})
			rows = append(rows, row)
			walk(e.To, prefix+more)
		}
	}
	for _, n := range g.Nodes {
		if hasIn[n.ID] || done[n.ID] {
			continue
		}
		rows = append(rows, []seg{{label[n.ID], Name}})
		walk(n.ID, "")
	}
	for _, n := range g.Nodes { // what's only reachable round a cycle
		if !done[n.ID] {
			rows = append(rows, []seg{{label[n.ID], Name}})
			walk(n.ID, "")
		}
	}

	cv := newCanvas(max(width, 1), len(rows))
	for y, row := range rows {
		x := 0
		for _, s := range row {
			room := width - x
			if room <= 0 {
				break
			}
			text := s.s
			if runewidth.StringWidth(text) > room {
				text = runewidth.Truncate(text, room, "…")
			}
			x += cv.text(x, y, text, s.c)
		}
	}
	return cv.picture()
}
