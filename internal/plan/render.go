package plan

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
)

// Render draws a mermaid diagram in at most width cells: flowcharts and
// state diagrams as boxes and arrows, sequence diagrams with lifelines, pie
// charts as bars, and mindmaps, gantt charts, journeys, timelines and ER
// diagrams as outlines. It's false for a kind it can't show in text.
func Render(src string, width int) (Picture, bool) {
	switch DiagramType(src) {
	case "flowchart", "graph", "stateDiagram", "stateDiagram-v2":
		if g, ok := ParseGraph(src); ok {
			return Draw(g, width), true
		}
	case "sequenceDiagram":
		if p, ok := drawSequence(src, width); ok {
			return p, true
		}
	case "pie":
		return drawPie(src, width)
	case "mindmap":
		return drawMindmap(src, width)
	case "gantt", "journey", "timeline":
		return drawSections(src, width)
	case "erDiagram":
		return drawER(src, width)
	}
	return Picture{}, false
}

// textRows makes a picture from rows of classed runs, cut to width.
type run struct {
	s string
	c Class
}

func rowsPicture(rows [][]run, width int) Picture {
	cv := newCanvas(max(width, 1), len(rows))
	for y, row := range rows {
		x := 0
		for _, r := range row {
			room := width - x
			if room <= 0 {
				break
			}
			text := r.s
			if runewidth.StringWidth(text) > room {
				text = runewidth.Truncate(text, room, "…")
			}
			x += cv.text(x, y, text, r.c)
		}
	}
	return cv.picture()
}

// Sequence diagrams.

var (
	participantRe = regexp.MustCompile(`^(?i:participant|actor)\s+(.+?)(?:\s+as\s+(.+))?$`)
	seqArrowRe    = regexp.MustCompile(`^(.+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*[+-]?\s*(.+?)\s*:\s*(.*)$`)
	noteRe        = regexp.MustCompile(`^(?i)note\s+(?:over|left of|right of)\s+([^:]+):\s*(.*)$`)
	blockRe       = regexp.MustCompile(`^(?i)(loop|alt|else|opt|par|and|critical|break|option)\b\s*(.*)$`)
)

type seqEvent struct {
	kind     string // msg, self, note, block
	from, to int
	text     string
	dashed   bool
	over     []int
}

func drawSequence(src string, width int) (Picture, bool) {
	var names, labels []string
	index := map[string]int{}
	add := func(id, label string) int {
		id = strings.TrimSpace(id)
		if i, ok := index[id]; ok {
			if label != "" {
				labels[i] = label
			}
			return i
		}
		index[id] = len(names)
		names = append(names, id)
		if label == "" {
			label = id
		}
		labels = append(labels, cleanLabel(label))
		return len(names) - 1
	}
	var events []seqEvent
	for i, st := range statements(src) {
		if i == 0 {
			continue
		}
		lower := strings.ToLower(st)
		switch {
		case lower == "end", strings.HasPrefix(lower, "autonumber"), strings.HasPrefix(lower, "activate "),
			strings.HasPrefix(lower, "deactivate "), strings.HasPrefix(lower, "title"), strings.HasPrefix(lower, "box"),
			strings.HasPrefix(lower, "rect"), strings.HasPrefix(lower, "create "), strings.HasPrefix(lower, "destroy "):
			continue
		}
		if m := participantRe.FindStringSubmatch(st); m != nil {
			add(m[1], m[2])
			continue
		}
		if m := noteRe.FindStringSubmatch(st); m != nil {
			var over []int
			for _, p := range strings.Split(m[1], ",") {
				over = append(over, add(p, ""))
			}
			events = append(events, seqEvent{kind: "note", over: over, text: cleanLabel(m[2])})
			continue
		}
		if m := blockRe.FindStringSubmatch(st); m != nil {
			events = append(events, seqEvent{kind: "block", text: strings.TrimSpace(strings.ToLower(m[1]) + " " + cleanLabel(m[2]))})
			continue
		}
		if m := seqArrowRe.FindStringSubmatch(st); m != nil {
			from, to := add(m[1], ""), add(strings.TrimLeft(m[3], "+-"), "")
			ev := seqEvent{kind: "msg", from: from, to: to, text: cleanLabel(m[4]), dashed: strings.HasPrefix(m[2], "--")}
			if from == to {
				ev.kind = "self"
			}
			events = append(events, ev)
		}
	}
	if len(names) == 0 || len(events) == 0 {
		return Picture{}, false
	}

	// Columns: each participant's lifeline, far enough from the next for its
	// box and the messages between them.
	boxW := make([]int, len(names))
	for i, l := range labels {
		boxW[i] = runewidth.StringWidth(strings.ReplaceAll(l, "\n", " ")) + 4
	}
	need := make([]int, len(names)) // need[i]: room from column i to i+1
	for i := range names {
		if i+1 < len(names) {
			need[i] = (boxW[i]+1)/2 + (boxW[i+1]+1)/2 + 2
		}
	}
	selfRoom := 0
	for _, ev := range events {
		w := runewidth.StringWidth(strings.ReplaceAll(ev.text, "\n", " ")) + 4
		switch ev.kind {
		case "msg":
			lo, hi := min(ev.from, ev.to), max(ev.from, ev.to)
			have := 0
			for k := lo; k < hi; k++ {
				have += need[k]
			}
			if have < w {
				need[hi-1] += w - have
			}
		case "self":
			if ev.from+1 < len(names) {
				need[ev.from] = max(need[ev.from], w+4)
			} else {
				selfRoom = max(selfRoom, w+4)
			}
		}
	}
	col := make([]int, len(names))
	col[0] = (boxW[0] - 1) / 2
	for i := 1; i < len(names); i++ {
		col[i] = col[i-1] + need[i-1]
	}
	total := col[len(col)-1] + max((boxW[len(boxW)-1]+1)/2, selfRoom) + 1
	if total > width {
		return Picture{}, false
	}

	rows := 3
	for _, ev := range events {
		switch ev.kind {
		case "msg", "self":
			rows += 2
		default:
			rows++
		}
	}
	cv := newCanvas(total+2, rows+1)
	for i := range names {
		x0 := col[i] - (boxW[i]-1)/2
		x1 := x0 + boxW[i] - 1
		cv.hline(0, x0, x1, solid)
		cv.hline(2, x0, x1, solid)
		cv.put(x0, 0, '┌', Border)
		cv.put(x1, 0, '┐', Border)
		cv.put(x0, 2, '└', Border)
		cv.put(x1, 2, '┘', Border)
		for x := x0 + 1; x < x1; x++ {
			cv.put(x, 0, '─', Border)
			cv.put(x, 2, '─', Border)
		}
		cv.put(col[i], 2, '┬', Border)
		cv.put(x0, 1, '│', Border)
		cv.put(x1, 1, '│', Border)
		cv.text(x0+2, 1, strings.ReplaceAll(labels[i], "\n", " "), Name)
		cv.vline(col[i], 2, rows, solid)
	}
	y := 3
	for _, ev := range events {
		switch ev.kind {
		case "msg":
			a, b := col[ev.from], col[ev.to]
			st := solid
			if ev.dashed {
				st = dotted
			}
			lo, hi := min(a, b), max(a, b)
			cv.text(lo+2, y, runewidth.Truncate(ev.text, hi-lo-3, "…"), Note)
			for x := lo + 1; x < hi; x++ {
				cv.put(x, y+1, [...]rune{'─', '┄', '━'}[st], Line)
			}
			if b > a {
				cv.put(b-1, y+1, '►', Head)
			} else {
				cv.put(b+1, y+1, '◄', Head)
			}
			y += 2
		case "self":
			c := col[ev.from]
			cv.put(c+1, y, '─', Line)
			cv.put(c+2, y, '─', Line)
			cv.put(c+3, y, '┐', Line)
			cv.text(c+5, y, ev.text, Note)
			cv.put(c+1, y+1, '◄', Head)
			cv.put(c+2, y+1, '─', Line)
			cv.put(c+3, y+1, '┘', Line)
			y += 2
		case "note":
			lo, hi := col[ev.over[0]], col[ev.over[0]]
			for _, o := range ev.over {
				lo, hi = min(lo, col[o]), max(hi, col[o])
			}
			text := "▌" + ev.text
			w := runewidth.StringWidth(text)
			x := (lo+hi)/2 - w/2
			cv.text(max(x, 0), y, text, Note)
			y++
		case "block":
			text := "┄ " + ev.text + " ┄"
			cv.text(0, y, text, Note)
			y++
		}
	}
	return cv.picture(), true
}

// Pie charts become bars.

var pieSliceRe = regexp.MustCompile(`^"([^"]+)"\s*:\s*([0-9.]+)\s*$`)

func drawPie(src string, width int) (Picture, bool) {
	var title string
	var names []string
	var values []float64
	for i, st := range statements(src) {
		if i == 0 {
			if f := strings.Fields(st); len(f) > 1 && strings.EqualFold(f[1], "title") {
				title = strings.Join(f[2:], " ")
			} else if len(f) > 2 && strings.EqualFold(f[1], "showData") && strings.EqualFold(f[2], "title") {
				title = strings.Join(f[3:], " ")
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(st), "title ") {
			title = strings.TrimSpace(st[6:])
			continue
		}
		if m := pieSliceRe.FindStringSubmatch(st); m != nil {
			v, err := strconv.ParseFloat(m[2], 64)
			if err == nil && v >= 0 {
				names, values = append(names, m[1]), append(values, v)
			}
		}
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	if len(names) == 0 || sum == 0 {
		return Picture{}, false
	}
	nameW := 0
	for _, n := range names {
		nameW = max(nameW, runewidth.StringWidth(n))
	}
	nameW = min(nameW, 24)
	barW := max(min(width-nameW-10, 40), 8)
	var rows [][]run
	if title != "" {
		rows = append(rows, []run{{title, Name}})
	}
	for i, n := range names {
		share := values[i] / sum
		full := share * float64(barW)
		bar := strings.Repeat("█", int(full))
		if frac := full - math.Floor(full); frac >= 0.5 {
			bar += "▌"
		}
		label := runewidth.FillRight(runewidth.Truncate(n, nameW, "…"), nameW)
		rows = append(rows, []run{{label + "  ", Name}, {bar, Head}, {fmt.Sprintf(" %.0f%%", share*100), Note}})
	}
	return rowsPicture(rows, width), true
}

// Mindmaps become trees.

var mindShapeRe = regexp.MustCompile(`^[\w-]*(?:\(\((.*)\)\)|\(\[(.*)\]\)|\[(.*)\]|\((.*)\)|\)\)(.*)\(\(|\)(.*)\(|\{\{(.*)\}\})$`)

func drawMindmap(src string, width int) (Picture, bool) {
	type item struct {
		depth int
		text  string
	}
	var items []item
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	started := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		if !started {
			started = strings.EqualFold(t, "mindmap")
			continue
		}
		if strings.HasPrefix(t, "::") {
			continue // an icon or class for the node above
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		text := t
		if m := mindShapeRe.FindStringSubmatch(t); m != nil {
			for _, g := range m[1:] {
				if g != "" {
					text = g
					break
				}
			}
		}
		items = append(items, item{indent, cleanLabel(text)})
	}
	if len(items) == 0 {
		return Picture{}, false
	}
	// Indents become depths.
	var levels []int
	depth := make([]int, len(items))
	for i, it := range items {
		for len(levels) > 0 && levels[len(levels)-1] >= it.depth {
			levels = levels[:len(levels)-1]
		}
		depth[i] = len(levels)
		levels = append(levels, it.depth)
	}
	var rows [][]run
	for i, it := range items {
		if depth[i] == 0 {
			rows = append(rows, []run{{it.text, Name}})
			continue
		}
		var prefix strings.Builder
		for d := 1; d < depth[i]; d++ {
			if moreAt(depth, i, d) {
				prefix.WriteString("│   ")
			} else {
				prefix.WriteString("    ")
			}
		}
		branch := "└── "
		if moreAt(depth, i, depth[i]) {
			branch = "├── "
		}
		rows = append(rows, []run{{prefix.String() + branch, Line}, {it.text, Name}})
	}
	return rowsPicture(rows, width), true
}

// moreAt is whether another item at depth d follows item i before the tree
// climbs above d.
func moreAt(depth []int, i, d int) bool {
	for j := i + 1; j < len(depth); j++ {
		if depth[j] < d {
			return false
		}
		if depth[j] == d {
			return true
		}
	}
	return false
}

// Gantt charts, journeys and timelines become their sections and items.

func drawSections(src string, width int) (Picture, bool) {
	kind := DiagramType(src)
	var rows [][]run
	var pending []run // an item, held to see if it's the section's last
	items := 0
	flush := func(last bool) {
		if pending == nil {
			return
		}
		if last {
			pending[0].s = strings.Replace(pending[0].s, "├", "└", 1)
		}
		rows = append(rows, pending)
		pending = nil
	}
	for i, st := range statements(src) {
		if i == 0 {
			continue
		}
		lower := strings.ToLower(st)
		switch {
		case strings.HasPrefix(lower, "title "):
			flush(true)
			rows = append(rows, []run{{strings.TrimSpace(st[6:]), Name}})
		case strings.HasPrefix(lower, "section "):
			flush(true)
			rows = append(rows, []run{{"▸ ", Head}, {strings.TrimSpace(st[8:]), Name}})
		case strings.HasPrefix(lower, "dateformat"), strings.HasPrefix(lower, "axisformat"), strings.HasPrefix(lower, "excludes"),
			strings.HasPrefix(lower, "todaymarker"), strings.HasPrefix(lower, "tickinterval"), strings.HasPrefix(lower, "weekday"),
			strings.HasPrefix(lower, "inclusiveenddates"), strings.HasPrefix(lower, "topaxis"), strings.HasPrefix(lower, "displaymode"):
		default:
			flush(false)
			parts := strings.Split(st, ":")
			name := strings.TrimSpace(parts[0])
			detail := ""
			switch kind {
			case "journey":
				if len(parts) > 1 {
					if n, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && n >= 0 && n <= 5 {
						detail = strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
					}
				}
			case "timeline":
				var evs []string
				for _, p := range parts[1:] {
					if p = strings.TrimSpace(p); p != "" {
						evs = append(evs, p)
					}
				}
				detail = strings.Join(evs, " · ")
			case "gantt":
				if len(parts) > 1 {
					var keep []string
					for _, f := range strings.Split(parts[1], ",") {
						f = strings.TrimSpace(f)
						switch {
						case f == "done", f == "active", f == "crit", f == "milestone":
							keep = append(keep, f)
						case strings.HasSuffix(f, "d") || strings.HasSuffix(f, "w") || strings.HasSuffix(f, "h"):
							if _, err := strconv.Atoi(strings.TrimRight(f, "dwh")); err == nil {
								keep = append(keep, f)
							}
						}
					}
					detail = strings.Join(keep, " · ")
				}
			}
			pending = []run{{"  ├─ ", Line}, {name, Name}}
			if detail != "" {
				pending = append(pending, run{"  " + detail, Note})
			}
			items++
		}
	}
	flush(true)
	if items == 0 {
		return Picture{}, false
	}
	return rowsPicture(rows, width), true
}

// ER diagrams become their relationships.

var erRelRe = regexp.MustCompile(`^([\w-]+)\s+([|}o][|o])(--|\.\.)([|o][|{o])\s+([\w-]+)\s*:\s*(.*)$`)

func erCard(s string) string {
	switch s {
	case "||":
		return "1"
	case "|o", "o|":
		return "0..1"
	case "}|", "|{":
		return "1..*"
	case "}o", "o{":
		return "0..*"
	}
	return ""
}

func drawER(src string, width int) (Picture, bool) {
	var rows [][]run
	for _, st := range statements(src) {
		m := erRelRe.FindStringSubmatch(st)
		if m == nil {
			continue
		}
		label := strings.Trim(strings.TrimSpace(m[6]), `"`)
		line := "──"
		if m[3] == ".." {
			line = "┄┄"
		}
		rows = append(rows, []run{
			{m[1], Name}, {" " + erCard(m[2]) + " " + line, Line}, {" " + label + " ", Note},
			{line + " " + erCard(m[4]) + " ", Line}, {m[5], Name},
		})
	}
	if len(rows) == 0 {
		return Picture{}, false
	}
	return rowsPicture(rows, width), true
}
