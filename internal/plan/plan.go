// Package plan reads a SpinUI plan: the markdown in .spinui/plan.md, with its
// diagrams, design direction, mockups, snapshots, phases, risks and checks.
// The terminal and the browser both show a plan from what Parse finds.
package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// Doc is a plan, read.
type Doc struct {
	Title    string
	Sections []Section
	Phases   []Phase  // every group of steps, in order
	Palette  []Swatch // the colours the design direction names
	Fonts    []string // the typefaces it names
	Lines    []string // the markdown, line by line, for edits
}

// Section is one part of the plan under a "## " heading. The part before the
// first heading has no title.
type Section struct {
	Title  string
	Kind   string // overview, design, steps, risks, checks or other
	Blocks []Block
}

// BlockKind says what a block is.
type BlockKind string

const (
	Text     BlockKind = "text"     // markdown
	Diagram  BlockKind = "diagram"  // a mermaid diagram
	Mockup   BlockKind = "mockup"   // an HTML mockup of a screen
	Snapshot BlockKind = "snapshot" // a picture: a reference site or a page
	Steps    BlockKind = "steps"    // the section's steps, in phases
	Code     BlockKind = "code"     // any other fenced code
)

// Block is one piece of a section, in the order the plan has them.
type Block struct {
	Kind  BlockKind
	Text  string // markdown, diagram source, mockup HTML or code
	Lang  string // a diagram's type (flowchart, sequenceDiagram…) or a code fence's language
	Title string // a mockup's or snapshot's caption
	Path  string // a snapshot's file, as the plan names it
	Start int    // the block's first line in Doc.Lines
	End   int    // the line after its last
	// Phases are a Steps block's groups of steps.
	Phases []Phase
}

// Phase is a group of steps: a "### " heading in a steps section, or the
// section itself when it has none.
type Phase struct {
	Title string
	Steps []Step
}

// Done counts the phase's finished steps.
func (p Phase) Done() int {
	n := 0
	for _, s := range p.Steps {
		if s.Done {
			n++
		}
	}
	return n
}

// Step is one checkbox: "- [ ] text" or "- [x] text".
type Step struct {
	Text string
	Done bool
	Line int // in Doc.Lines
}

// Swatch is a colour the plan names, with what it's for.
type Swatch struct {
	Hex  string // #rrggbb
	Name string // e.g. "Ink" or "accent", or "" when the plan gives none
}

var (
	stepRe     = regexp.MustCompile(`^(\s*)[-*+]\s+\[([ xX])\]\s*(.*)$`)
	fenceRe    = regexp.MustCompile("^\\s*(```+|~~~+)\\s*([\\w+-]*)\\s*(.*)$")
	imageRe    = regexp.MustCompile(`^\s*!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)\s*$`)
	hexRe      = regexp.MustCompile(`#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)
	fontLineRe = regexp.MustCompile(`(?i)^\s*(?:[-*+]\s+)?(?:\*\*)?(?:type(?:face)?s?|fonts?|typography)(?:\*\*)?\s*(?:\*\*)?:(?:\*\*)?\s*(.+)$`)
	quotedRe   = regexp.MustCompile("[`\"“]([^`\"”]+)[`\"”]")
)

// diagramTypes are the first words of the mermaid diagrams a plan may draw.
var diagramTypes = []string{
	"flowchart", "graph", "sequenceDiagram", "stateDiagram", "stateDiagram-v2", "classDiagram", "erDiagram",
	"journey", "gantt", "pie", "mindmap", "timeline", "quadrantChart", "gitGraph", "requirementDiagram",
	"C4Context", "sankey-beta", "xychart-beta", "block-beta", "architecture-beta", "kanban", "packet-beta",
}

// DiagramType is the kind of a mermaid diagram, from its first word:
// flowchart, sequenceDiagram, pie and so on, or "" when it isn't one.
func DiagramType(src string) string {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		if strings.HasPrefix(line, "---") { // front matter
			continue
		}
		first := strings.Fields(line)[0]
		for _, t := range diagramTypes {
			if strings.EqualFold(first, t) {
				return t
			}
		}
		return ""
	}
	return ""
}

// Parse reads a plan's markdown.
func Parse(md string) Doc {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	d := Doc{Lines: strings.Split(md, "\n")}
	cur := &Section{Kind: "overview"}
	var text []string
	textStart := 0
	flushText := func(end int) {
		body := strings.TrimSpace(strings.Join(text, "\n"))
		if body != "" {
			cur.Blocks = append(cur.Blocks, Block{Kind: Text, Text: body, Start: textStart, End: end})
		}
		text = nil
	}
	var steps *Block // the section's steps block, while it grows
	phase := -1      // its current phase
	// A "### " heading before a section's first step names its first phase
	// if steps follow it; until then it's text.
	nextPhase, nextPhaseAt := "", -1
	flushSection := func(end int) {
		flushText(end)
		if steps != nil {
			steps.End = end
			for _, p := range steps.Phases {
				if len(p.Steps) > 0 {
					d.Phases = append(d.Phases, p)
				}
			}
			steps = nil
			phase = -1
		}
		if cur.Title != "" || len(cur.Blocks) > 0 {
			d.Sections = append(d.Sections, *cur)
		}
		nextPhase, nextPhaseAt = "", -1
	}

	lines := d.Lines
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "# ") && d.Title == "" && len(d.Sections) == 0 && cur.Title == "":
			d.Title = strings.TrimSpace(trimmed[2:])
			textStart = i + 1
			continue
		case strings.HasPrefix(trimmed, "## "):
			flushSection(i)
			title := strings.TrimSpace(trimmed[3:])
			cur = &Section{Title: title, Kind: sectionKind(title)}
			textStart = i + 1
			continue
		case strings.HasPrefix(trimmed, "### ") && steps != nil:
			// A new phase of steps.
			flushText(i)
			steps.Phases = append(steps.Phases, Phase{Title: strings.TrimSpace(trimmed[4:])})
			phase = len(steps.Phases) - 1
			textStart = i + 1
			continue
		case strings.HasPrefix(trimmed, "### "):
			flushText(i)
			nextPhase, nextPhaseAt = strings.TrimSpace(trimmed[4:]), i
		}

		if m := fenceRe.FindStringSubmatch(line); m != nil {
			end := closingFence(lines, i, m[1])
			body := strings.Join(lines[i+1:min(end, len(lines))], "\n")
			lang, info := strings.ToLower(m[2]), strings.TrimSpace(m[3])
			flushText(i)
			b := Block{Text: body, Start: i, End: min(end+1, len(lines))}
			switch {
			case lang == "mermaid":
				b.Kind, b.Lang = Diagram, DiagramType(body)
			case lang == "html" || lang == "mockup":
				b.Kind, b.Title = Mockup, mockupTitle(info, body)
			default:
				b.Kind, b.Lang = Code, lang
			}
			cur.Blocks = append(cur.Blocks, b)
			i = b.End - 1
			textStart = b.End
			continue
		}

		if m := imageRe.FindStringSubmatch(line); m != nil {
			flushText(i)
			title := strings.TrimSpace(m[1])
			if title == "" {
				title = strings.TrimSpace(m[3])
			}
			cur.Blocks = append(cur.Blocks, Block{Kind: Snapshot, Title: title, Path: m[2], Start: i, End: i + 1})
			textStart = i + 1
			continue
		}

		if m := stepRe.FindStringSubmatch(line); m != nil {
			if steps == nil {
				first := ""
				if nextPhaseAt >= 0 && len(text) > 0 && text[0] == lines[nextPhaseAt] {
					// The heading is the phase's name, not text.
					first, text = nextPhase, text[1:]
					textStart = nextPhaseAt + 1
				}
				flushText(i)
				start := i
				if first != "" {
					start = nextPhaseAt
				}
				cur.Blocks = append(cur.Blocks, Block{Kind: Steps, Start: start})
				steps = &cur.Blocks[len(cur.Blocks)-1]
				if first != "" {
					steps.Phases = append(steps.Phases, Phase{Title: first})
					phase = 0
				}
				nextPhase, nextPhaseAt = "", -1
			}
			if phase < 0 {
				steps.Phases = append(steps.Phases, Phase{Title: cur.Title})
				phase = len(steps.Phases) - 1
			}
			steps.Phases[phase].Steps = append(steps.Phases[phase].Steps, Step{
				Text: strings.TrimSpace(m[3]),
				Done: m[2] == "x" || m[2] == "X",
				Line: i,
			})
			textStart = i + 1
			continue
		}

		if steps != nil && trimmed != "" {
			// Prose among the steps stays with them, as notes the page shows.
			if phase >= 0 && len(steps.Phases[phase].Steps) > 0 && strings.HasPrefix(line, " ") {
				continue // a step's own indented note
			}
		}
		if len(text) == 0 {
			textStart = i
		}
		text = append(text, line)
	}
	flushSection(len(lines))

	// Pointers into cur.Blocks moved as the slice grew: rebuild the phase
	// list from the sections, which hold the final blocks.
	d.Phases = nil
	for _, s := range d.Sections {
		for _, b := range s.Blocks {
			if b.Kind == Steps {
				for _, p := range b.Phases {
					if len(p.Steps) > 0 {
						d.Phases = append(d.Phases, p)
					}
				}
			}
		}
	}
	d.Palette, d.Fonts = designOf(d)
	return d
}

// closingFence is the line that closes the fence opened at open, or
// len(lines) when it never closes.
func closingFence(lines []string, open int, marker string) int {
	for j := open + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if strings.HasPrefix(t, marker) && strings.Trim(t, marker[:1]) == "" {
			return j
		}
	}
	return len(lines)
}

// mockupTitle is a mockup's caption: title="…" or the words after the fence's
// language, else the HTML's own <title> or first heading.
func mockupTitle(info, body string) string {
	if m := regexp.MustCompile(`(?i)title\s*=\s*["']([^"']+)["']`).FindStringSubmatch(info); m != nil {
		return strings.TrimSpace(m[1])
	}
	info = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(info), "mockup"))
	if info != "" && !strings.Contains(info, "=") {
		return info
	}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`(?is)<title>\s*(.*?)\s*</title>`),
		regexp.MustCompile(`(?is)<h[12][^>]*>\s*(.*?)\s*</h[12]>`),
	} {
		if m := re.FindStringSubmatch(body); m != nil {
			t := strings.TrimSpace(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(m[1], ""))
			if t != "" && len(t) <= 60 {
				return t
			}
		}
	}
	return "Mockup"
}

// sectionKind sorts a section by the words in its heading.
func sectionKind(title string) string {
	t := strings.ToLower(title)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("overview", "summary", "tl;dr", "tldr", "abstract"):
		// Only the plan's summary: a Context or Goals section is a part of
		// the plan like any other, not its opening paragraph.
		return "overview"
	case has("design", "look", "visual", "style", "brand", "palette", "typograph"):
		return "design"
	case has("todo", "step", "phase", "task", "milestone", "build order", "checklist", "implementation"):
		return "steps"
	case has("risk", "unknown", "open question", "watch out", "trade"):
		return "risks"
	case has("accept", "done when", "definition of done", "verify", "verification", "check", "test"):
		return "checks"
	}
	return "other"
}

// designOf finds the colours and typefaces a plan names, in its design
// sections first, then anywhere outside code.
func designOf(d Doc) ([]Swatch, []string) {
	var sw []Swatch
	var fonts []string
	seen := map[string]bool{}
	seenFont := map[string]bool{}
	scan := func(text string) {
		for _, line := range strings.Split(text, "\n") {
			for _, s := range SwatchesIn(line) {
				if !seen[s.Hex] {
					seen[s.Hex] = true
					sw = append(sw, s)
				}
			}
			for _, f := range FontsIn(line) {
				if k := strings.ToLower(f); !seenFont[k] {
					seenFont[k] = true
					fonts = append(fonts, f)
				}
			}
		}
	}
	for _, pass := range []bool{true, false} {
		for _, s := range d.Sections {
			if (s.Kind == "design") != pass {
				continue
			}
			for _, b := range s.Blocks {
				if b.Kind == Text {
					scan(b.Text)
				}
			}
		}
		if len(sw) > 0 {
			break
		}
	}
	if len(sw) > 12 {
		sw = sw[:12]
	}
	return sw, fonts
}

// SwatchesIn finds the colours named on one line, each with the words that
// say what it's for: "Ink #0F172A", "#6366F1 (accent)", "- **Primary**: #FF5A1F".
func SwatchesIn(line string) []Swatch {
	locs := hexRe.FindAllStringIndex(line, -1)
	if len(locs) == 0 {
		return nil
	}
	// Names come before their colours ("Ink #0F172A · Paper #F8FAFC") or
	// after them ("#111 text, #fff background"): after, when nothing names
	// the first colour before it.
	after := cleanName(line[:locs[0][0]]) == ""
	var out []Swatch
	for i, loc := range locs {
		var name string
		if after {
			end := len(line)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			text := line[loc[1]:end]
			if j := sentenceEnd.FindStringIndex(text); j != nil {
				text = text[:j[0]] // "#111 ink. Then …": only this sentence names it
			}
			name = cleanName(text)
		} else {
			start := 0
			if i > 0 {
				start = locs[i-1][1]
			}
			text := line[start:loc[0]]
			if all := sentenceEnd.FindAllStringIndex(text, -1); len(all) > 0 {
				text = text[all[len(all)-1][1]:] // "Calm and bright. Ink #0F172A": the name is Ink
			}
			name = cleanName(text)
		}
		out = append(out, Swatch{Hex: normalizeHex(line[loc[0]:loc[1]]), Name: name})
	}
	return out
}

func normalizeHex(h string) string {
	h = strings.ToLower(h)
	if len(h) == 4 {
		return "#" + string([]byte{h[1], h[1], h[2], h[2], h[3], h[3]})
	}
	return h
}

// sentenceEnd ends a sentence within a line.
var sentenceEnd = regexp.MustCompile(`[.!?]\s+`)

var nameJunk = regexp.MustCompile("[*_`()\\[\\]{}:;,|·•→=—–-]+")

// cleanName keeps the words of a colour's label.
func cleanName(s string) string {
	s = nameJunk.ReplaceAllString(s, " ")
	words := strings.Fields(s)
	// Drop words that only say "colour" or a CSS unit.
	var keep []string
	for _, w := range words {
		lw := strings.ToLower(w)
		if lw == "palette" || lw == "colors" || lw == "colours" || lw == "hex" || lw == "rgb" {
			continue
		}
		keep = append(keep, w)
	}
	if len(keep) > 4 {
		keep = keep[len(keep)-4:]
	}
	return strings.Join(keep, " ")
}

// DesignProse is a design section's text without what its swatches and type
// specimens already show: "Type:" lines go, and a line naming colours keeps
// only the words before them ("Calm and bright. Ink #0F172A" → "Calm and
// bright."). Lines with nothing left go too.
func DesignProse(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if len(FontsIn(line)) > 0 {
			continue
		}
		sw := SwatchesIn(line)
		if len(sw) == 0 {
			out = append(out, line)
			continue
		}
		cut := hexRe.FindStringIndex(line)[0]
		if name := sw[0].Name; name != "" {
			if i := strings.LastIndex(line[:cut], name); i >= 0 {
				cut = i
			}
		}
		rest := strings.TrimRight(line[:cut], " \t*_`:;,|·•→=—–-([")
		if cleanName(strings.TrimLeft(rest, " \t-*+0123456789.")) == "" {
			continue
		}
		out = append(out, rest)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// FontsIn finds the typefaces a "Type:" or "Fonts:" line names.
func FontsIn(line string) []string {
	m := fontLineRe.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	rest := m[1]
	var out []string
	if q := quotedRe.FindAllStringSubmatch(rest, -1); len(q) > 0 {
		for _, x := range q {
			out = append(out, strings.TrimSpace(x[1]))
		}
		return out
	}
	// "Inter for UI, Fraunces for headings" / "Inter + Fraunces"
	for _, part := range regexp.MustCompile(`[,;+/]| and | & `).Split(rest, -1) {
		part = strings.TrimSpace(strings.Trim(part, "*_ ."))
		if i := strings.Index(strings.ToLower(part), " for "); i > 0 {
			part = part[:i]
		}
		if i := strings.IndexAny(part, "(—–:"); i > 0 {
			part = part[:i]
		}
		part = strings.TrimSpace(part)
		if part == "" || len(part) > 32 || strings.ContainsAny(part, "#0123456789") {
			continue
		}
		out = append(out, part)
	}
	return out
}

// Counts sums up what a plan holds, for the line that says it.
type Counts struct {
	Steps     int `json:"steps"`
	Done      int `json:"done"`
	Phases    int `json:"phases"`
	Diagrams  int `json:"diagrams"`
	Mockups   int `json:"mockups"`
	Snapshots int `json:"snapshots"`
}

// Count sums up the plan.
func (d Doc) Count() Counts {
	var c Counts
	for _, p := range d.Phases {
		c.Steps += len(p.Steps)
		c.Done += p.Done()
	}
	c.Phases = len(d.Phases)
	for _, s := range d.Sections {
		for _, b := range s.Blocks {
			switch b.Kind {
			case Diagram:
				c.Diagrams++
			case Mockup:
				c.Mockups++
			case Snapshot:
				c.Snapshots++
			}
		}
	}
	return c
}

// Version is a short fingerprint of a plan's text, to tell when it changed.
func Version(md string) string {
	sum := sha256.Sum256([]byte(md))
	return hex.EncodeToString(sum[:6])
}

// SetStep ticks or unticks the step on line, keeping the rest of the line.
func SetStep(md string, line int, done bool) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	if line < 0 || line >= len(lines) {
		return md, false
	}
	m := stepRe.FindStringSubmatchIndex(lines[line])
	if m == nil {
		return md, false
	}
	mark := " "
	if done {
		mark = "x"
	}
	l := lines[line]
	lines[line] = l[:m[4]] + mark + l[m[5]:]
	return strings.Join(lines, "\n"), true
}
