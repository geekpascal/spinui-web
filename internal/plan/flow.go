package plan

import (
	"regexp"
	"strings"
)

// Graph is a flowchart or state diagram, read from its mermaid source.
type Graph struct {
	Dir   string // TD or LR
	Nodes []*Node
	Edges []Edge
	ids   map[string]*Node
}

// Node is a box in a graph.
type Node struct {
	ID    string
	Label string
	Shape string // rect, round, decision, circle, start or end
}

// Edge joins two nodes.
type Edge struct {
	From, To string
	Label    string
	Style    string // solid, dotted or thick
	Arrow    bool   // whether it points at To
}

func (g *Graph) node(id, label, shape string) *Node {
	if g.ids == nil {
		g.ids = map[string]*Node{}
	}
	n := g.ids[id]
	if n == nil {
		n = &Node{ID: id, Label: id, Shape: "rect"}
		g.ids[id] = n
		g.Nodes = append(g.Nodes, n)
	}
	if label != "" {
		n.Label = label
	}
	if shape != "" {
		n.Shape = shape
	}
	return n
}

// ParseGraph reads a mermaid flowchart (or graph) or state diagram. It's
// false for any other kind of diagram, or one with no nodes.
func ParseGraph(src string) (*Graph, bool) {
	switch DiagramType(src) {
	case "flowchart", "graph":
		g := parseFlowchart(src)
		return g, len(g.Nodes) > 0
	case "stateDiagram", "stateDiagram-v2":
		g := parseState(src)
		return g, len(g.Nodes) > 0
	}
	return nil, false
}

// statements splits mermaid source into statements: lines, and parts of a
// line between semicolons, without comments or front matter.
func statements(src string) []string {
	var out []string
	inFront := false
	for i, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if i == 0 && t == "---" {
			inFront = true
			continue
		}
		if inFront {
			if t == "---" {
				inFront = false
			}
			continue
		}
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		for _, part := range splitOutsideQuotes(t, ';') {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func splitOutsideQuotes(s string, sep byte) []string {
	var parts []string
	inQuote := false
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			inQuote = !inQuote
		case inQuote:
		case c == '[' || c == '(' || c == '{':
			depth++
		case c == ']' || c == ')' || c == '}':
			if depth > 0 {
				depth--
			}
		case c == sep && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

var (
	headerRe = regexp.MustCompile(`(?i)^(?:flowchart|graph)\b\s*(\w+)?`)
	idRe     = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_\-.]*`)
	// Edge operators, longest first, and their styles. An operator may carry
	// a label inside it: "-- yes -->", "-. maybe .->", "== go ==>".
	edgeOpRe = regexp.MustCompile(`^(?:<)?(?:` +
		`--\s*[^->|][^>|]*?\s*--[->ox]|` + // -- label -->  (also --- label ---)
		`-\.\s*[^.>|][^>|]*?\s*\.-[->]?|` + // -. label .->
		`==\s*[^=>|][^>|]*?\s*==[=>]|` + // == label ==>
		`-{2,}[>ox]?|` + // -->, ---, --o, --x
		`-\.+-[>]?|` + // -.->, -.-
		`={2,}[>]?|` + // ==>, ===
		`~~~)`)
	pipeLabelRe = regexp.MustCompile(`^\|([^|]*)\|`)
)

func parseFlowchart(src string) *Graph {
	g := &Graph{Dir: "TD"}
	for i, st := range statements(src) {
		if i == 0 {
			if m := headerRe.FindStringSubmatch(st); m != nil {
				switch strings.ToUpper(m[1]) {
				case "LR", "RL":
					g.Dir = "LR"
				}
				continue
			}
		}
		lower := strings.ToLower(st)
		switch {
		case strings.HasPrefix(lower, "subgraph"), lower == "end", strings.HasPrefix(lower, "classdef "),
			strings.HasPrefix(lower, "class "), strings.HasPrefix(lower, "style "), strings.HasPrefix(lower, "linkstyle "),
			strings.HasPrefix(lower, "click "), strings.HasPrefix(lower, "direction "), strings.HasPrefix(lower, "accTitle"),
			strings.HasPrefix(lower, "acctitle"), strings.HasPrefix(lower, "accdescr"):
			continue
		}
		parseChain(g, st)
	}
	return g
}

// parseChain reads "A[x] --> B & C -- label --> D".
func parseChain(g *Graph, s string) {
	var prev []string
	pendingLabel, pendingStyle, pendingArrow := "", "", false
	haveEdge := false
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		ids, rest, ok := parseNodeGroup(g, s)
		if !ok {
			return
		}
		if haveEdge {
			for _, from := range prev {
				for _, to := range ids {
					g.Edges = append(g.Edges, Edge{From: from, To: to, Label: pendingLabel, Style: pendingStyle, Arrow: pendingArrow})
				}
			}
		}
		prev = ids
		s = strings.TrimSpace(rest)
		if s == "" {
			return
		}
		op := edgeOpRe.FindString(s)
		if op == "" {
			return
		}
		s = s[len(op):]
		pendingLabel, pendingStyle, pendingArrow = edgeParts(op)
		if m := pipeLabelRe.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
			pendingLabel = cleanLabel(m[1])
			s = strings.TrimSpace(s)[len(m[0]):]
		}
		haveEdge = true
	}
}

// edgeParts reads an edge operator: its label, style and whether it has an
// arrowhead.
func edgeParts(op string) (label, style string, arrow bool) {
	style = "solid"
	switch {
	case strings.Contains(op, "."):
		style = "dotted"
	case strings.Contains(op, "=="):
		style = "thick"
	}
	arrow = strings.HasSuffix(op, ">")
	core := strings.TrimPrefix(op, "<")
	// Drop the line itself from both ends: what's left is the label. Only
	// an end marker (>, o, x) right after the line counts, so a label like
	// "box" keeps its letters.
	if n := len(core); n >= 2 && strings.ContainsRune(">ox", rune(core[n-1])) && strings.ContainsRune("-.=", rune(core[n-2])) {
		core = core[:n-1]
	}
	core = strings.Trim(core, "-.=~")
	return cleanLabel(core), style, arrow
}

// parseNodeGroup reads "A", "A[label]" or "A & B" and returns their ids.
func parseNodeGroup(g *Graph, s string) ([]string, string, bool) {
	var ids []string
	for {
		id, rest, ok := parseNode(g, s)
		if !ok {
			return ids, s, len(ids) > 0
		}
		ids = append(ids, id)
		r := strings.TrimSpace(rest)
		if strings.HasPrefix(r, "&") {
			s = strings.TrimSpace(r[1:])
			continue
		}
		return ids, rest, true
	}
}

// shapes are mermaid's node brackets, longest first.
var shapes = []struct{ open, close, shape string }{
	{"(((", ")))", "circle"},
	{"([", "])", "round"},
	{"[[", "]]", "rect"},
	{"[(", ")]", "rect"},
	{"((", "))", "circle"},
	{"{{", "}}", "decision"},
	{"[/", "/]", "rect"},
	{"[\\", "\\]", "rect"},
	{"[/", "\\]", "rect"},
	{"[\\", "/]", "rect"},
	{"[", "]", "rect"},
	{"(", ")", "round"},
	{"{", "}", "decision"},
	{">", "]", "rect"},
}

func parseNode(g *Graph, s string) (string, string, bool) {
	id := idRe.FindString(s)
	if id == "" {
		return "", s, false
	}
	// "A-->B": the id stops before an edge.
	if i := strings.Index(id, "--"); i > 0 {
		id = id[:i]
	} else if i := strings.Index(id, "-."); i > 0 {
		id = id[:i]
	}
	id = strings.TrimRight(id, "-.")
	rest := s[len(id):]
	label, shape := "", ""
	for _, sh := range shapes {
		if !strings.HasPrefix(rest, sh.open) {
			continue
		}
		body := rest[len(sh.open):]
		end := closingBracket(body, sh.close)
		if end < 0 {
			continue
		}
		label, shape = cleanLabel(body[:end]), sh.shape
		rest = body[end+len(sh.close):]
		break
	}
	if strings.HasPrefix(rest, ":::") { // a class
		cls := idRe.FindString(rest[3:])
		rest = rest[3+len(cls):]
	}
	g.node(id, label, shape)
	return id, rest, true
}

// closingBracket finds close in s, outside quotes.
func closingBracket(s, close string) int {
	inQuote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && strings.HasPrefix(s[i:], close) {
			return i
		}
	}
	return -1
}

var (
	tagRe    = regexp.MustCompile(`<[^>]+>`)
	brRe     = regexp.MustCompile(`(?i)<br\s*/?>`)
	entityRe = regexp.MustCompile(`#(\w+);`)
	mdMarkRe = regexp.MustCompile("[*_`]{1,2}")
)

// cleanLabel makes a mermaid label plain text: no quotes, tags or markdown,
// and "\n" for each line break.
func cleanLabel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' { // markdown string
		s = s[1 : len(s)-1]
	}
	s = brRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = entityRe.ReplaceAllStringFunc(s, func(e string) string {
		switch strings.ToLower(e) {
		case "#quot;":
			return `"`
		case "#amp;":
			return "&"
		case "#lt;":
			return "<"
		case "#gt;":
			return ">"
		}
		return e
	})
	s = mdMarkRe.ReplaceAllString(s, "")
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

var (
	stateEdgeRe = regexp.MustCompile(`^(\[\*\]|[\p{L}\p{N}_.-]+)\s*-->\s*(\[\*\]|[\p{L}\p{N}_.-]+)\s*(?::\s*(.*))?$`)
	stateDescRe = regexp.MustCompile(`^([\p{L}\p{N}_.-]+)\s*:\s*(.+)$`)
	stateAsRe   = regexp.MustCompile(`^state\s+"([^"]+)"\s+as\s+([\p{L}\p{N}_.-]+)`)
)

func parseState(src string) *Graph {
	g := &Graph{Dir: "TD"}
	starts, ends := 0, 0
	endpoint := func(id string, from bool) string {
		if id != "[*]" {
			g.node(id, "", "round")
			return id
		}
		// Each [*] is the start where an edge leaves it, the end where one
		// arrives. One start and one end serve the whole diagram.
		if from {
			if starts == 0 {
				g.node("[*]start", "", "start")
			}
			starts++
			return "[*]start"
		}
		if ends == 0 {
			g.node("[*]end", "", "end")
		}
		ends++
		return "[*]end"
	}
	for i, st := range statements(src) {
		if i == 0 {
			continue // stateDiagram-v2
		}
		lower := strings.ToLower(st)
		switch {
		case strings.HasPrefix(lower, "direction "):
			if f := strings.Fields(st); len(f) > 1 && (strings.EqualFold(f[1], "LR") || strings.EqualFold(f[1], "RL")) {
				g.Dir = "LR"
			}
			continue
		case strings.HasPrefix(lower, "note "), lower == "end note", strings.HasPrefix(lower, "classdef "),
			strings.HasPrefix(lower, "class "), st == "}", lower == "--":
			continue
		}
		if m := stateAsRe.FindStringSubmatch(st); m != nil {
			g.node(m[2], cleanLabel(m[1]), "round")
			continue
		}
		if strings.HasPrefix(lower, "state ") {
			// "state Name {" opens a composite state; "state x <<choice>>".
			f := strings.Fields(st)
			if len(f) > 1 {
				shape := "round"
				if strings.Contains(lower, "<<choice>>") {
					shape = "decision"
				}
				g.node(strings.Trim(f[1], "{"), "", shape)
			}
			continue
		}
		if m := stateEdgeRe.FindStringSubmatch(st); m != nil {
			from := endpoint(m[1], true)
			to := endpoint(m[2], false)
			g.Edges = append(g.Edges, Edge{From: from, To: to, Label: cleanLabel(m[3]), Style: "solid", Arrow: true})
			continue
		}
		if m := stateDescRe.FindStringSubmatch(st); m != nil {
			g.node(m[1], cleanLabel(m[2]), "round")
		}
	}
	return g
}
