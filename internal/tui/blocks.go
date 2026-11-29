package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/tools"
)

type blockKind int

const (
	kindUser blockKind = iota
	kindAssistant
	kindReasoning
	kindTool
	kindNotice
	kindError
	kindPlan
)

type toolStatus int

const (
	toolRunning toolStatus = iota
	toolOK
	toolFailed
	toolSkipped
)

// block is one item in the transcript.
type block struct {
	kind blockKind
	text string // markdown for assistant/plan, plain otherwise
	tone string // notice tone: "", "ok", "warn"

	// tool blocks
	tool     string
	detail   string
	status   toolStatus
	output   string
	added    int
	removed  int
	change   string
	started  time.Time
	duration time.Duration

	// reasoning blocks
	done bool

	// render cache
	cache      string
	cacheWidth int
	dirty      bool
}

func (b *block) invalidate() { b.dirty = true }

// renderer renders markdown with a glamour style matched to the terminal.
type renderer struct {
	dark  bool
	width int
	md    *glamour.TermRenderer
}

func (r *renderer) markdown(text string, width int) string {
	if width < 20 {
		width = 20
	}
	if r.md == nil || r.width != width {
		style := "light"
		if r.dark {
			style = "dark"
		}
		md, err := glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(width))
		if err != nil {
			return wrap(text, width)
		}
		r.md, r.width = md, width
	}
	out, err := r.md.Render(text)
	if err != nil {
		return wrap(text, width)
	}
	return strings.Trim(out, "\n")
}

func wrap(text string, width int) string {
	return lipgloss.NewStyle().Width(width).Render(text)
}

// render returns the block's view at width, using the cache when it can.
func (b *block) render(r *renderer, width int) string {
	if !b.dirty && b.cache != "" && b.cacheWidth == width {
		return b.cache
	}
	b.cache = b.draw(r, width)
	b.cacheWidth = width
	b.dirty = false
	return b.cache
}

func (b *block) draw(r *renderer, width int) string {
	switch b.kind {
	case kindUser:
		return sUser.Width(width - 2).Render(strings.TrimSpace(b.text))
	case kindAssistant:
		return r.markdown(b.text, width)
	case kindReasoning:
		return drawReasoning(b, width)
	case kindTool:
		return drawTool(b, width)
	case kindPlan:
		title := sBrand.Render("Proposed plan")
		body := r.markdown(b.text, width-6)
		return sPlanBox.Width(width - 2).Render(title + "\n" + body)
	case kindError:
		return sErr.Render("✗ ") + wrap(sErr.Render(strings.TrimSpace(b.text)), width-2)
	default: // notice
		mark, style := "·", sMuted
		switch b.tone {
		case "ok":
			mark, style = "✓", sOK
		case "warn":
			mark, style = "!", sWarn
		}
		return style.Render(mark) + " " + sMuted.Render(wrap(strings.TrimSpace(b.text), width-2))
	}
}

func drawReasoning(b *block, width int) string {
	text := strings.TrimSpace(b.text)
	if b.done || text == "" {
		return sItalic.Render("∴ Thought it through")
	}
	lines := strings.Split(wrap(text, width-4), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return sItalic.Render("∴ Thinking…") + "\n" + sFaint.Render(strings.Join(lines, "\n"))
}

func drawTool(b *block, width int) string {
	var icon string
	switch b.status {
	case toolRunning:
		icon = sWarn.Render("●")
	case toolOK:
		icon = sOK.Render("●")
	case toolFailed:
		icon = sErr.Render("●")
	case toolSkipped:
		icon = sFaint.Render("○")
	}

	label := sBold.Render(toolLabel(b.tool))
	var right []string
	if b.added > 0 || b.removed > 0 {
		right = append(right, sAdd.Render(fmt.Sprintf("+%d", b.added))+" "+sDel.Render(fmt.Sprintf("−%d", b.removed)))
	} else if b.change == "created" {
		right = append(right, sAdd.Render("new"))
	} else if b.change == "deleted" {
		right = append(right, sDel.Render("deleted"))
	}
	if b.status == toolSkipped {
		right = append(right, sFaint.Render("skipped"))
	}
	if b.duration >= time.Second {
		right = append(right, sFaint.Render(formatDuration(b.duration)))
	}
	rightText := strings.Join(right, sFaint.Render(" · "))

	room := width - lipgloss.Width(icon) - lipgloss.Width(label) - lipgloss.Width(rightText) - 4
	detail := ""
	if b.detail != "" && room > 4 {
		detail = sMuted.Render(ansi.Truncate(b.detail, room, "…"))
	}
	line := icon + " " + label
	if detail != "" {
		line += " " + detail
	}
	if rightText != "" {
		gap := width - lipgloss.Width(line) - lipgloss.Width(rightText)
		if gap < 1 {
			gap = 1
		}
		line += strings.Repeat(" ", gap) + rightText
	}

	out := strings.TrimRight(b.output, "\n")
	if out == "" {
		return line
	}
	lines := strings.Split(out, "\n")
	const keep = 6
	if len(lines) > keep {
		lines = append([]string{fmt.Sprintf("… %d more lines", len(lines)-keep)}, lines[len(lines)-keep:]...)
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(ansi.Strip(l), width-6, "…")
	}
	style := sOutput
	if b.status == toolFailed {
		style = style.Foreground(cErr)
	}
	return line + "\n" + style.Render(strings.Join(lines, "\n"))
}

// toolLabel gives the agent's tools short, human names.
func toolLabel(name string) string {
	if tools.IsExternalTool(name) || strings.HasPrefix(name, "mcp__") {
		if _, tool := tools.DescribeExternal(name); tool != "" && tool != name {
			return tool
		}
	}
	switch name {
	case "write_file":
		return "Write"
	case "append_file":
		return "Append"
	case "edit_file":
		return "Edit"
	case "read_file":
		return "Read"
	case "delete_file", "delete_dir":
		return "Delete"
	case "list_dir":
		return "List"
	case "list_projects":
		return "Projects"
	case "grep_files":
		return "Search"
	case "run_command":
		return "Run"
	case "manage_plan":
		return "Plan"
	case "web_search":
		return "Web search"
	case "fetch_url":
		return "Fetch"
	case "git_history":
		return "Git log"
	case "rename_project":
		return "Rename"
	case "ask_user":
		return "Question"
	case "remember", "recall":
		return "Memory"
	case "design_tool":
		return "Design"
	case "use_skill":
		return "Skill"
	case "lint_code":
		return "Lint"
	case "undo":
		return "Undo"
	}
	return strings.ReplaceAll(name, "_", " ")
}

// toolDetail picks the most useful argument to show next to a tool name.
func toolDetail(name, args string) string {
	if server, tool := tools.DescribeExternal(name); server != "" && tool != name {
		return "via " + server + " · " + oneLine(args, 60)
	}
	var m map[string]any
	if json.Unmarshal([]byte(args), &m) != nil {
		return ""
	}
	get := func(k string) string {
		s, _ := m[k].(string)
		return strings.TrimSpace(s)
	}
	switch name {
	case "run_command":
		if c := get("command"); c != "" {
			return "$ " + strings.ReplaceAll(c, "\n", " ⏎ ")
		}
	case "grep_files":
		q := get("pattern")
		if q == "" {
			q = get("query")
		}
		if p := get("path"); p != "" {
			return fmt.Sprintf("%q in %s", q, p)
		}
		return fmt.Sprintf("%q", q)
	case "web_search":
		return get("query")
	case "fetch_url":
		return get("url")
	case "manage_plan":
		return get("action")
	case "use_skill":
		if f := get("file"); f != "" {
			return get("name") + " · " + f
		}
		return get("name")
	case "rename_project":
		return get("from") + " → " + get("to")
	}
	for _, k := range []string{"path", "project", "name", "query", "url"} {
		if v := get(k); v != "" {
			return v
		}
	}
	return ""
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func formatTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}
