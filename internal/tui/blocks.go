package tui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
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
	kindFilesSummary
)

type toolStatus int

const (
	toolRunning toolStatus = iota
	toolOK
	toolFailed
	toolSkipped
)

// touchedFile tracks one file created, modified, or deleted during a turn/session.
type touchedFile struct {
	Path    string
	Change  string // "created", "modified", "deleted"
	Added   int
	Removed int
}

// block is one item in the transcript.
type block struct {
	kind blockKind
	text string // markdown for assistant/plan, plain otherwise
	tone string // notice tone: "", "ok", "warn"

	// tool blocks
	tool       string
	detail     string
	status     toolStatus
	output     string
	filePath   string
	oldContent string
	newContent string
	added      int
	removed    int
	change     string
	started    time.Time
	duration   time.Duration

	// files-changed summary block
	files []touchedFile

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
	case kindFilesSummary:
		return drawFilesSummary(b, width)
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
		icon = sWarn.Render("◐")
	case toolOK:
		icon = sOK.Render("●")
	case toolFailed:
		icon = sErr.Render("✗")
	case toolSkipped:
		icon = sFaint.Render("○")
	}

	label := toolLabelStyle(b.tool).Render(toolLabel(b.tool))
	var right []string
	if b.change == "created" {
		if b.added > 0 {
			right = append(right, sBadgeAdd.Render("new")+" "+sAdd.Render(fmt.Sprintf("+%d", b.added)))
		} else {
			right = append(right, sBadgeAdd.Render("new"))
		}
	} else if b.change == "deleted" {
		if b.removed > 0 {
			right = append(right, sBadgeDel.Render("deleted")+" "+sDel.Render(fmt.Sprintf("−%d", b.removed)))
		} else {
			right = append(right, sBadgeDel.Render("deleted"))
		}
	} else if b.added > 0 || b.removed > 0 {
		var parts []string
		if b.added > 0 {
			parts = append(parts, sAdd.Render(fmt.Sprintf("+%d", b.added)))
		}
		if b.removed > 0 {
			parts = append(parts, sDel.Render(fmt.Sprintf("−%d", b.removed)))
		}
		right = append(right, strings.Join(parts, " "))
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

	// Render inline compact diff preview for successful file edits/creations.
	if b.status == toolOK && isFileMutationToolName(b.tool) && (b.oldContent != "" || b.newContent != "") {
		if diffPreview := renderInlineDiffPreview(b.oldContent, b.newContent, b.change, width-6, 8); diffPreview != "" {
			return line + "\n" + sOutput.Render(diffPreview)
		}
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

func drawFilesSummary(b *block, width int) string {
	if len(b.files) == 0 {
		return ""
	}
	totalAdd, totalDel := 0, 0
	for _, f := range b.files {
		totalAdd += f.Added
		totalDel += f.Removed
	}

	title := sBold.Render(fmt.Sprintf("Files changed (%d)", len(b.files)))
	var totalParts []string
	if totalAdd > 0 {
		totalParts = append(totalParts, sAdd.Render(fmt.Sprintf("+%d", totalAdd)))
	}
	if totalDel > 0 {
		totalParts = append(totalParts, sDel.Render(fmt.Sprintf("−%d", totalDel)))
	}
	header := title
	if len(totalParts) > 0 {
		header += "  " + strings.Join(totalParts, " ")
	}

	innerWidth := width - 6
	if innerWidth < 24 {
		innerWidth = 24
	}
	rows := make([]string, 0, len(b.files)+1)
	rows = append(rows, header)
	for _, f := range b.files {
		var badge string
		switch f.Change {
		case "created":
			badge = sBadgeAdd.Render("A")
		case "deleted":
			badge = sBadgeDel.Render("D")
		default:
			badge = sBadgeMod.Render("M")
		}
		var stats []string
		if f.Added > 0 {
			stats = append(stats, sAdd.Render(fmt.Sprintf("+%d", f.Added)))
		}
		if f.Removed > 0 {
			stats = append(stats, sDel.Render(fmt.Sprintf("−%d", f.Removed)))
		}
		statStr := strings.Join(stats, " ")
		maxPath := innerWidth - lipgloss.Width(statStr) - 5
		if maxPath < 12 {
			maxPath = 12
		}
		p := ansi.Truncate(f.Path, maxPath, "…")
		row := badge + " " + sText.Render(p)
		if statStr != "" {
			gap := innerWidth - lipgloss.Width(row) - lipgloss.Width(statStr)
			if gap < 2 {
				gap = 2
			}
			row += strings.Repeat(" ", gap) + statStr
		}
		rows = append(rows, row)
	}
	return sFilesBox.Render(strings.Join(rows, "\n"))
}

func isFileMutationToolName(name string) bool {
	switch name {
	case "write_file", "edit_file", "append_file", "delete_file":
		return true
	}
	return false
}

type diffPreviewLine struct {
	kind byte // '+', '-', ' '
	text string
}

// renderInlineDiffPreview formats a compact, color-coded unified diff snippet
// for an edited or created file inside the terminal transcript.
func renderInlineDiffPreview(oldText, newText, change string, maxWidth, maxLines int) string {
	if maxWidth < 20 {
		maxWidth = 20
	}
	var changed []diffPreviewLine
	switch change {
	case "created":
		for _, l := range strings.Split(strings.TrimRight(newText, "\n"), "\n") {
			changed = append(changed, diffPreviewLine{kind: '+', text: l})
		}
	case "deleted":
		for _, l := range strings.Split(strings.TrimRight(oldText, "\n"), "\n") {
			changed = append(changed, diffPreviewLine{kind: '-', text: l})
		}
	default:
		oldLines := strings.Split(strings.TrimRight(oldText, "\n"), "\n")
		newLines := strings.Split(strings.TrimRight(newText, "\n"), "\n")
		changed = compactDiffChanges(oldLines, newLines)
	}
	if len(changed) == 0 {
		return ""
	}
	overflow := 0
	if len(changed) > maxLines {
		overflow = len(changed) - maxLines
		changed = changed[:maxLines]
	}

	out := make([]string, 0, len(changed)+1)
	for _, row := range changed {
		clean := strings.ReplaceAll(row.text, "\t", "  ")
		body := ansi.Truncate(ansi.Strip(clean), maxWidth-3, "…")
		switch row.kind {
		case '+':
			out = append(out, sAddLine.Render("+ "+body))
		case '-':
			out = append(out, sDelLine.Render("− "+body))
		default:
			out = append(out, sFaint.Render("  "+body))
		}
	}
	if overflow > 0 {
		out = append(out, sFaint.Render(fmt.Sprintf("… %d more changed lines", overflow)))
	}
	return strings.Join(out, "\n")
}

// compactDiffChanges extracts only the added/removed lines between oldLines
// and newLines using common-prefix/suffix trimming + bounded LCS.
func compactDiffChanges(oldLines, newLines []string) []diffPreviewLine {
	// Trim identical leading and trailing lines first (fast path for surgical edits).
	pre := 0
	for pre < len(oldLines) && pre < len(newLines) && oldLines[pre] == newLines[pre] {
		pre++
	}
	oldEnd := len(oldLines)
	newEnd := len(newLines)
	for oldEnd > pre && newEnd > pre && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}
	a := oldLines[pre:oldEnd]
	b := newLines[pre:newEnd]
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	// Guard huge slices against O(m*n) memory.
	if len(a)*len(b) > 250_000 {
		var rows []diffPreviewLine
		for _, l := range a {
			rows = append(rows, diffPreviewLine{kind: '-', text: l})
		}
		for _, l := range b {
			rows = append(rows, diffPreviewLine{kind: '+', text: l})
		}
		return rows
	}

	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var rows []diffPreviewLine
	i, j := 0, 0
	for i < m && j < n {
		switch {
		case a[i] == b[j]:
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			rows = append(rows, diffPreviewLine{kind: '-', text: a[i]})
			i++
		default:
			rows = append(rows, diffPreviewLine{kind: '+', text: b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		rows = append(rows, diffPreviewLine{kind: '-', text: a[i]})
	}
	for ; j < n; j++ {
		rows = append(rows, diffPreviewLine{kind: '+', text: b[j]})
	}
	return rows
}

// toolLabelStyle assigns standard semantic colors by tool category so a long
// transcript is instantly scannable.
func toolLabelStyle(name string) lipgloss.Style {
	switch name {
	case "read_file", "list_dir", "list_projects", "grep_files", "fan_out", "explore", "diff_files", "git_history", "web_search", "fetch_url", "list_images", "read_dev_logs":
		return sInfo.Bold(true)
	case "write_file", "append_file":
		return sAdd.Bold(true)
	case "edit_file":
		return sWarn.Bold(true)
	case "delete_file", "delete_dir":
		return sDel.Bold(true)
	case "run_command":
		return sAccent.Bold(true)
	default:
		return sBold
	}
}

// toolLabel gives the agent's tools short, plain-English names (never raw
// internal jargon like "fan out").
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
	case "fan_out":
		return "Inspect"
	case "explore":
		return "Explore"
	case "diff_files":
		return "Compare"
	case "list_images":
		return "Images"
	case "read_dev_logs":
		return "Dev logs"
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

// toolActivityVerb returns a natural present-participle status string for the
// live spinner while a tool is running (e.g. "Editing app.go", "Inspecting 3 files").
func toolActivityVerb(name, args string) string {
	detail := oneLine(toolDetail(name, args), 42)
	var verb string
	switch name {
	case "read_file":
		verb = "Reading"
	case "edit_file":
		verb = "Editing"
	case "write_file":
		verb = "Writing"
	case "append_file":
		verb = "Appending to"
	case "delete_file", "delete_dir":
		verb = "Deleting"
	case "list_dir":
		verb = "Listing"
	case "list_projects":
		verb = "Listing projects"
	case "grep_files":
		verb = "Searching"
	case "fan_out":
		verb = "Inspecting"
	case "explore":
		verb = "Exploring"
	case "diff_files":
		verb = "Comparing"
	case "run_command":
		verb = "Running"
	case "manage_plan":
		verb = "Planning"
	case "web_search":
		verb = "Searching web"
	case "fetch_url":
		verb = "Fetching"
	case "git_history":
		verb = "Checking git log"
	case "lint_code":
		verb = "Linting"
	case "use_skill":
		verb = "Loading skill"
	case "remember", "recall":
		verb = "Checking memory"
	default:
		verb = toolLabel(name)
	}
	if detail == "" {
		return verb + "…"
	}
	return verb + " " + detail + "…"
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
	case "fan_out":
		return summarizeFanOut(m)
	case "explore":
		if g := get("goal"); g != "" {
			return g
		}
		return summarizeFanOut(m)
	case "diff_files":
		if a, b := get("path_a"), get("path_b"); a != "" && b != "" {
			return a + " ↔ " + b
		}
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

// summarizeFanOut turns a parallel read-only batch into plain English
// (e.g. "3 files · app.go, index.html, styles.css") instead of showing "fan out".
func summarizeFanOut(m map[string]any) string {
	raw, _ := m["calls"].([]any)
	if len(raw) == 0 {
		return "project files"
	}
	var targets []string
	allReads := true
	for _, item := range raw {
		entry, _ := item.(map[string]any)
		tName, _ := entry["tool"].(string)
		if tName == "" {
			tName, _ = entry["name"].(string)
		}
		if tName != "read_file" {
			allReads = false
		}
		subArgs, _ := entry["args"].(map[string]any)
		for _, k := range []string{"path", "pattern", "query", "url"} {
			if v, _ := subArgs[k].(string); strings.TrimSpace(v) != "" {
				targets = append(targets, filepath.Base(strings.TrimSpace(v)))
				break
			}
		}
	}
	noun := "checks"
	if allReads {
		noun = "files"
	}
	if len(raw) == 1 {
		noun = strings.TrimSuffix(noun, "s")
	}
	head := fmt.Sprintf("%d %s", len(raw), noun)
	if len(targets) == 0 {
		return head
	}
	if len(targets) > 3 {
		targets = append(targets[:3], "…")
	}
	return head + " · " + strings.Join(targets, ", ")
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
