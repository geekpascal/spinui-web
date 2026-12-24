package tui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	kindPreview // text is the address to open what the turn made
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
	words      ToolWords // what the call does, in words: verbs and target
	summary    string    // faint result after the line: "120 lines", or why it failed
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

	// plan blocks: the plan's page, and whether it waits for an OK
	url     string
	waiting bool

	// reasoning blocks: started and duration time the thought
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

// setDark switches the markdown style; the next render builds it anew.
func (r *renderer) setDark(dark bool) {
	r.dark = dark
	r.md = nil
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

// drawUser is the user's turn: the chat box's violet ❯ before its first
// line, the lines after it lined up under the text, all on a faint tint.
func drawUser(text string, width int) string {
	lines := strings.Split(sUser.Width(width-3).Render(strings.TrimSpace(text)), "\n")
	for i, line := range lines {
		mark := "  "
		if i == 0 {
			mark = "❯ "
		}
		lines[i] = sUserMark.Render(mark) + line
	}
	return strings.Join(lines, "\n")
}

func (b *block) draw(r *renderer, width int) string {
	switch b.kind {
	case kindUser:
		return drawUser(b.text, width)
	case kindAssistant:
		return r.markdown(b.text, width)
	case kindReasoning:
		return drawReasoning(b, width)
	case kindTool:
		return drawTool(b, width)
	case kindFilesSummary:
		return drawFilesSummary(b, width)
	case kindPreview:
		return sAccent.Render("↗") + " " + sBold.Render("Preview") + "  " + sLink.Render(b.text) + sFaint.Render("  click to open")
	case kindPlan:
		card := r.drawPlan(b.text, width, b.waiting)
		if link := planLink(b.url, width); link != "" {
			card += "\n" + link
		}
		return card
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

// drawReasoning shows the live tail of the model's thinking while it streams,
// then folds to one faint line saying how long it took.
func drawReasoning(b *block, width int) string {
	if b.done {
		return sThought.Render(thoughtLine(b.duration))
	}
	line := sThought.Render("✻ Thinking…")
	text := strings.TrimSpace(b.text)
	if text == "" {
		return line
	}
	lines := strings.Split(wrap(text, width-callIndent-1), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return line + "\n" + HangUnder(lines, width, sItalic)
}

// finishReasoning marks a reasoning block done and records how long it ran.
func (b *block) finishReasoning() {
	b.done = true
	if !b.started.IsZero() {
		b.duration = time.Since(b.started)
	}
	b.invalidate()
}

// projectName is the open project. The agent's tool paths often start with
// it ("spinui-web/README.md"), which the transcript leaves out.
func (m *model) projectName() string {
	if m.sess == nil {
		return ""
	}
	if m.sess.Registry != nil {
		if p := m.sess.Registry.ActiveProjectName(); p != "" {
			return p
		}
	}
	return m.sess.Project
}

// drawTool renders one tool call as a call with its result underneath, then
// any output:
//
//	● Read(README.md)
//	  ⎿ 120 lines
//	✗ Bash(go test ./...)
//	  ⎿ exit 1 · 4.2s
//	    --- FAIL: TestParse
func drawTool(b *block, width int) string {
	name, args := StepCall(b.tool, b.words)
	e := CallEntry{Name: name, NameStyle: toolLabelStyle(b.tool), Args: args}
	switch b.status {
	case toolRunning:
		e.Icon = sWarn.Render("◐")
	case toolOK:
		e.Icon = sOK.Render("●")
		var what string
		switch {
		case b.change == "created" && (b.added > 0 || b.removed > 0):
			what = sFaint.Render("new file ") + diffStats(b.added, b.removed)
		case b.added > 0 || b.removed > 0:
			what = diffStats(b.added, b.removed)
		case b.summary == "exit 0":
			what = sOK.Render(b.summary)
		case b.summary != "":
			what = sFaint.Render(b.summary)
		case b.tool == "fan_out" || b.tool == "explore":
			what = sFaint.Render(b.words.Target)
		}
		e.Result = joinResult(what, stepDuration(b.duration))
		if e.Result == "" {
			e.Result = sFaint.Render("done")
		}
	case toolFailed:
		e.Icon, e.NameStyle = sErr.Render("✗"), sErr.Bold(true)
		reason := b.summary
		if reason == "" {
			reason = "failed"
		}
		e.Result = joinResult(sErr.Render(reason), stepDuration(b.duration))
	case toolSkipped:
		e.Icon, e.NameStyle = sFaint.Render("○"), sFaint
		e.Result = sFaint.Render("skipped")
	}
	line := e.Render(width)

	// An inline, compact diff for a file the step wrote or edited.
	if b.status == toolOK && isFileMutationToolName(b.tool) && (b.oldContent != "" || b.newContent != "") {
		if preview := renderInlineDiffPreview(b.oldContent, b.newContent, b.change, width-callIndent-1, 8); preview != "" {
			pad := strings.Repeat(" ", callIndent)
			return line + "\n" + pad + strings.ReplaceAll(preview, "\n", "\n"+pad)
		}
	}

	out := strings.TrimRight(b.output, "\n")
	if out == "" || b.status == toolRunning {
		return line
	}
	lines := strings.Split(out, "\n")
	const keep = 6
	more := 0
	if len(lines) > keep {
		more = len(lines) - keep
		lines = lines[len(lines)-keep:]
	}
	style := sFaint
	if b.status == toolFailed {
		style = sErr
	}
	hung := HangUnder(lines, width, style)
	if more > 0 {
		hung = strings.Repeat(" ", callIndent) + sFaint.Render(fmt.Sprintf("… +%d earlier lines", more)) + "\n" + hung
	}
	return line + "\n" + hung
}

// drawFilesSummary renders the files a turn changed the way drawTool renders
// a step, the files hung under the heading, their counts on the right:
//
//	● Files changed (2)  +9 −1
//	  ⎿ M styles.css          +8
//	    A index.html     +1 −1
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
	header := sFilesMark.Render("●") + " " + title
	if len(totalParts) > 0 {
		header += "  " + strings.Join(totalParts, " ")
	}

	// The rows end four columns short of the edge, where the counts sat
	// when a rail ran down the side.
	innerWidth := width - callIndent - 4
	if innerWidth < 24 {
		innerWidth = 24
	}
	rows := make([]string, 0, len(b.files)+1)
	rows = append(rows, header)
	for i, f := range b.files {
		hang := strings.Repeat(" ", callIndent)
		if i == 0 {
			hang = sFaint.Render("  ⎿ ")
		}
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
		rows = append(rows, hang+row)
	}
	return strings.Join(rows, "\n")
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

// diffStats is "+3 −1" for a file change, coloured, or "" when nothing moved.
func diffStats(added, removed int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, sAdd.Render(fmt.Sprintf("+%d", added)))
	}
	if removed > 0 {
		parts = append(parts, sDel.Render(fmt.Sprintf("−%d", removed)))
	}
	return strings.Join(parts, " ")
}

// ToolKind groups the agent's tools by what they do, which picks the colour
// of their verb: "read", "write", "edit", "delete", "run", or "" for the rest
// (MCP tools included). The terminal UI and `spinui run` share it.
func ToolKind(name string) string {
	switch name {
	case "read_file", "read_external_file", "view_image", "list_dir", "list_projects", "grep_files", "fan_out", "explore", "diff_files", "git_history", "web_search", "fetch_url", "list_images", "read_dev_logs", "check_page", "look_at_site", "compare_design":
		return "read"
	case "write_file", "append_file", "import_file", "clone_site", "take_design":
		return "write"
	case "edit_file":
		return "edit"
	case "delete_file", "delete_dir":
		return "delete"
	case "run_command":
		return "run"
	}
	return ""
}

// toolLabelStyle assigns standard semantic colors by tool category so a long
// transcript is instantly scannable.
func toolLabelStyle(name string) lipgloss.Style {
	switch ToolKind(name) {
	case "read":
		return sInfo.Bold(true)
	case "write":
		return sAdd.Bold(true)
	case "edit":
		return sWarn.Bold(true)
	case "delete":
		return sDel.Bold(true)
	case "run":
		return sAccent.Bold(true)
	default:
		return sBold
	}
}

// ToolWords is how one tool call reads to a person: an action, then what it
// acted on. The terminal UI and `spinui run` both build their tool lines from
// it, so the two always describe work the same way.
type ToolWords struct {
	Base    string // a call that failed or was skipped: "Read", "Edit", "Run"
	Running string // a call in flight: "Reading", "Editing", "Running"
	Done    string // a call that finished: "Read", "Edited", "Ran"
	Target  string // what it acted on, relative to the project: "README.md", "go test ./..."
	Note    string // more from the call itself, shown faint: a batch's file names
	tool    string
}

// Finished is the past-tense verb for a call that succeeded, given the file
// change it reported: a write that made a new file reads "Created".
func (w ToolWords) Finished(change string) string {
	switch {
	case change == "created" && (w.tool == "write_file" || w.tool == "append_file"):
		return "Created"
	case change == "deleted":
		return "Deleted"
	}
	return w.Done
}

// toolVerbs gives each built-in tool its three verb forms: base, running, done.
var toolVerbs = map[string][3]string{
	"read_file":          {"Read", "Reading", "Read"},
	"read_external_file": {"Read", "Reading", "Read"},
	"import_file":        {"Copy", "Copying", "Copied"},
	"view_image":         {"Look at", "Looking at", "Looked at"},
	"write_file":         {"Write", "Writing", "Wrote"},
	"append_file":        {"Append to", "Appending to", "Appended to"},
	"edit_file":          {"Edit", "Editing", "Edited"},
	"delete_file":        {"Delete", "Deleting", "Deleted"},
	"delete_dir":         {"Delete", "Deleting", "Deleted"},
	"list_dir":           {"List", "Listing", "Listed"},
	"list_projects":      {"List projects", "Listing projects", "Listed projects"},
	"grep_files":         {"Search", "Searching", "Searched"},
	"fan_out":            {"Inspect", "Inspecting", "Inspected"},
	"explore":            {"Explore", "Exploring", "Explored"},
	"diff_files":         {"Compare", "Comparing", "Compared"},
	"run_command":        {"Run", "Running", "Ran"},
	"web_search":         {"Search the web", "Searching the web", "Searched the web"},
	"fetch_url":          {"Fetch", "Fetching", "Fetched"},
	"git_history":        {"Check git log", "Checking git log", "Checked git log"},
	"lint_code":          {"Lint", "Linting", "Linted"},
	"list_images":        {"List images", "Listing images", "Listed images"},
	"read_dev_logs":      {"Read dev logs", "Reading dev logs", "Read dev logs"},
	"check_page":         {"Check", "Checking", "Checked"},
	"look_at_site":       {"Look at", "Looking at", "Looked at"},
	"clone_site":         {"Copy", "Copying", "Copied"},
	"take_design":        {"Take the design of", "Taking the design of", "Took the design of"},
	"compare_design":     {"Compare with", "Comparing with", "Compared with"},
	"rename_project":     {"Rename", "Renaming", "Renamed"},
	"ask_user":           {"Ask", "Asking", "Asked"},
	"remember":           {"Save to memory", "Saving to memory", "Saved to memory"},
	"recall":             {"Search memory", "Searching memory", "Searched memory"},
	"design_tool":        {"Check design guide", "Checking design guide", "Checked design guide"},
	"use_skill":          {"Load skill", "Loading skill", "Loaded skill"},
	"load_tools":         {"Load tools", "Loading tools", "Loaded tools"},
	"project_brain":      {"Update project brain", "Updating project brain", "Updated project brain"},
	"manage_plan":        {"Update plan", "Updating plan", "Updated plan"},
	"undo":               {"Undo", "Undoing", "Undid"},
}

func verbs(name string, forms [3]string) ToolWords {
	return ToolWords{Base: forms[0], Running: forms[1], Done: forms[2], tool: name}
}

// DescribeTool phrases one tool call from its JSON arguments. project is the
// open project's name: paths that start with it are shown relative to it.
// MCP and other external tools keep their own names.
func DescribeTool(name, args, project string) ToolWords {
	if server, tool := externalToolName(name); server != "" {
		w := ToolWords{Base: tool, Running: tool, Done: tool, Target: "via " + server, tool: name}
		if a := oneLine(args, 60); a != "" && a != "{}" {
			w.Note = a
		}
		return w
	}
	forms, known := toolVerbs[name]
	if !known {
		label := strings.ReplaceAll(name, "_", " ")
		forms = [3]string{label, label, label}
	}
	w := verbs(name, forms)

	var m map[string]any
	_ = json.Unmarshal([]byte(args), &m)
	get := func(k string) string {
		s, _ := m[k].(string)
		return strings.TrimSpace(s)
	}
	switch name {
	case "read_file", "write_file", "append_file", "edit_file", "delete_file", "lint_code":
		if p := get("path"); p != "" {
			w.Target = RelPath(p, project)
		}
	case "list_dir", "delete_dir":
		w.Target = dirPath(get("path"), project)
	case "read_external_file":
		w.Target = get("path") // outside the project: shown as given, "~/Desktop/brief.pdf"
	case "view_image":
		if p := get("path"); strings.HasPrefix(p, "~") || filepath.IsAbs(p) {
			w.Target = p // elsewhere on the computer: shown as given
		} else {
			w.Target = RelPath(p, project)
		}
	case "import_file":
		w.Target = get("source")
		if dest := get("path"); dest != "" {
			w.Target += " → " + RelPath(dest, project)
		}
	case "grep_files":
		q := get("pattern")
		if q == "" {
			q = get("query")
		}
		w.Target = quote(q)
		if in := searchScope(get("path"), project); in != "" {
			w.Target += " in " + in
		}
	case "fan_out":
		return fanOutWords(m["calls"], project)
	case "explore":
		w.Target = get("query")
		if w.Target == "" {
			w.Target = get("goal")
		}
		calls, _ := m["investigations"].([]any)
		if len(calls) == 0 {
			calls, _ = m["calls"].([]any)
		}
		if len(calls) > 0 {
			w.Note = countOf(len(calls), "check", "checks")
		}
	case "diff_files":
		a, b := get("path"), get("other_path")
		if a == "" {
			a, b = get("path_a"), get("path_b")
		}
		switch {
		case a != "" && b != "":
			w.Target = RelPath(a, project) + " ↔ " + RelPath(b, project)
		case a != "":
			w.Target = RelPath(a, project)
		}
	case "run_command":
		w.Target = strings.ReplaceAll(strings.TrimSpace(get("command")), "\n", " ⏎ ")
		if cwd := get("cwd"); cwd != "" && RelPath(cwd, project) != "." {
			w.Note = "in " + dirPath(cwd, project)
		}
	case "web_search", "recall":
		w.Target = quote(get("query"))
	case "fetch_url":
		w.Target = shortURL(get("url"))
	case "clone_site", "take_design":
		w.Target = shortURL(get("url"))
		if into := get("into"); into != "" {
			w.Note = "into " + into
		}
	case "compare_design":
		w.Target = shortURL(get("reference"))
		if u := get("url"); u != "" {
			w.Note = u
		} else if p := get("path"); p != "" {
			w.Note = p
		}
	case "look_at_site":
		w.Target = shortURL(get("url"))
		if t := get("text"); t != "" {
			w.Note = quote(t)
		} else if s := get("selector"); s != "" {
			w.Note = s
		}
	case "git_history":
		if p := get("path"); p != "" {
			w.Target = RelPath(p, project)
		} else if p := get("project"); p != "" && RelPath(p, project) != "." {
			w.Target = p
		}
	case "manage_plan":
		switch strings.ToLower(get("action")) {
		case "view", "get", "read", "show":
			w = verbs(name, [3]string{"Check plan", "Checking plan", "Checked plan"})
		case "clear":
			w = verbs(name, [3]string{"Clear plan", "Clearing plan", "Cleared plan"})
		case "snapshot":
			w = verbs(name, [3]string{"Snapshot for plan", "Taking a snapshot for the plan", "Took a snapshot for the plan"})
			w.Target = get("url")
			if w.Target == "" {
				w.Target = get("page")
			}
			w.Note = get("caption")
		}
	case "load_tools":
		w.Target = get("server")
	case "use_skill":
		w.Target, w.Note = get("name"), get("file")
	case "project_brain":
		act := strings.ToLower(get("action"))
		switch act {
		case "read":
			w = verbs(name, [3]string{"Read brain", "Reading brain", "Read brain"})
		case "status":
			w = verbs(name, [3]string{"Check brain", "Checking brain", "Checked brain"})
		case "template":
			w = verbs(name, [3]string{"Load template", "Loading template", "Loaded template"})
		case "scaffold":
			w = verbs(name, [3]string{"Scaffold brain", "Scaffolding brain", "Scaffolded brain"})
		case "append":
			w = verbs(name, [3]string{"Append to brain", "Appending to brain", "Appended to brain"})
		case "save_skill":
			w = verbs(name, [3]string{"Save project skill", "Saving project skill", "Saved project skill"})
		case "delete_skill":
			w = verbs(name, [3]string{"Delete project skill", "Deleting project skill", "Deleted project skill"})
		}
		if sk := get("skill_name"); sk != "" {
			w.Target = ".spinui/skills/" + sk
			if f := get("skill_file"); f != "" {
				w.Note = f
			}
		} else if doc := get("doc"); doc != "" {
			w.Target = ".spinui/" + doc + ".md"
			if doc == "all" {
				w.Target = ".spinui/*"
			}
		} else if act != "" {
			w.Target = act
		}
	case "rename_project":
		w.Target = get("from") + " → " + get("to")
	case "ask_user":
		if parsed, err := tools.ParseAskUserArgsJSON(args); err == nil && len(parsed.Questions) > 0 {
			w.Target = countOf(len(parsed.Questions), "question", "questions")
		}
	case "remember":
		w.Target = oneLine(get("text"), 60)
	case "design_tool":
		w.Target = get("aspect")
	case "undo":
		if strings.EqualFold(get("action"), "redo") {
			w = verbs(name, [3]string{"Redo", "Redoing", "Redid"})
		}
		w.Target = "the last change"
	case "check_page":
		switch {
		case get("url") != "":
			w.Target = shortURL(get("url"))
		case get("path") != "":
			w.Target = RelPath(get("path"), project)
		default:
			w.Target = "the page"
		}
		var notes []string
		if strings.EqualFold(get("pages"), "all") {
			notes = append(notes, "and the pages it links to")
		}
		if size := get("size"); size == "desktop" || size == "phone" {
			notes = append(notes, "on "+size)
		}
		if dark, _ := m["dark"].(bool); dark || strings.EqualFold(get("dark"), "true") {
			notes = append(notes, "in dark mode")
		}
		if n := checkSteps(m["actions"]); n == 1 {
			notes = append(notes, "after 1 step")
		} else if n > 1 {
			notes = append(notes, fmt.Sprintf("after %d steps", n))
		}
		w.Note = strings.Join(notes, ", ")
		if auto, _ := m["auto"].(bool); auto {
			w.Note = "in a browser before finishing"
		}
	case "list_projects", "list_images", "read_dev_logs":
	default:
		for _, k := range []string{"path", "project", "name", "query", "url"} {
			if v := get(k); v != "" {
				if k == "path" {
					v = RelPath(v, project)
				}
				w.Target = v
				break
			}
		}
	}
	return w
}

// externalToolName splits an MCP tool into its server and the tool's own
// name; server is "" for SpinUI's built-in tools.
func externalToolName(name string) (server, tool string) {
	if s, t := tools.DescribeExternal(name); s != "" && t != name {
		return s, t
	}
	if rest, ok := strings.CutPrefix(name, "mcp__"); ok {
		if s, t, ok := strings.Cut(rest, "__"); ok && s != "" && t != "" {
			return s, t
		}
	}
	return "", name
}

// fanOutWords phrases a parallel batch of read-only calls by what it does:
// "Read 3 files · app.go, index.html, styles.css". A batch of one reads like
// that single call; a mix of kinds is "Inspected 4 items".
func fanOutWords(raw any, project string) ToolWords {
	calls, _ := raw.([]any)
	if len(calls) == 0 {
		w := verbs("fan_out", toolVerbs["fan_out"])
		w.Target = "project files"
		return w
	}
	type sub struct {
		name string
		args map[string]any
	}
	subs := make([]sub, 0, len(calls))
	kind := ""
	for i, item := range calls {
		entry, _ := item.(map[string]any)
		n, _ := entry["name"].(string)
		if n == "" {
			n, _ = entry["tool"].(string)
		}
		var a map[string]any
		switch v := entry["args"].(type) {
		case map[string]any:
			a = v
		case string:
			_ = json.Unmarshal([]byte(v), &a)
		}
		subs = append(subs, sub{n, a})
		if i == 0 {
			kind = n
		} else if n != kind {
			kind = ""
		}
	}
	if len(subs) == 1 {
		args, _ := json.Marshal(subs[0].args)
		w := DescribeTool(subs[0].name, string(args), project)
		w.tool = "fan_out"
		return w
	}

	var names []string
	for _, s := range subs {
		get := func(k string) string {
			v, _ := s.args[k].(string)
			return strings.TrimSpace(v)
		}
		switch s.name {
		case "grep_files":
			if q := get("pattern"); q != "" {
				names = append(names, quote(q))
			}
		case "list_dir":
			names = append(names, dirPath(get("path"), project))
		default:
			for _, k := range []string{"path", "query", "url"} {
				if v := get(k); v != "" {
					if k == "url" {
						v = shortURL(v)
					} else if k == "path" {
						v = filepath.Base(RelPath(v, project))
					}
					names = append(names, v)
					break
				}
			}
		}
	}

	var w ToolWords
	switch kind {
	case "read_file":
		w = verbs("fan_out", toolVerbs["read_file"])
		w.Target = countOf(len(subs), "file", "files")
	case "list_dir":
		w = verbs("fan_out", toolVerbs["list_dir"])
		w.Target = countOf(len(subs), "folder", "folders")
	case "grep_files":
		w = verbs("fan_out", toolVerbs["grep_files"])
		w.Target = countOf(len(subs), "pattern", "patterns")
	default:
		w = verbs("fan_out", toolVerbs["fan_out"])
		w.Target = countOf(len(subs), "item", "items")
	}
	if len(names) > 3 {
		names = append(names[:3], "…")
	}
	w.Note = strings.Join(names, ", ")
	return w
}

// ToolActivity is the short status for the live spinner while a tool runs:
// "Reading README.md…", "Reading 3 files…".
func ToolActivity(name, args, project string) string {
	w := DescribeTool(name, args, project)
	if w.Target == "" {
		return w.Running + "…"
	}
	target := oneLine(w.Target, 42)
	if strings.HasSuffix(target, "…") {
		return w.Running + " " + target
	}
	return w.Running + " " + target + "…"
}

// ToolStepActivity is ToolActivity for a tool that says what it's doing
// (a "tool_step" event): "Taking the design of coursera.org: scrolling
// through it at phone size, 201 files". In less than width columns only the
// step is left, cut short if need be.
func ToolStepActivity(activity, step, count string, width int) string {
	if count != "" {
		step += ", " + count
	}
	first, size := utf8.DecodeRuneInString(step)
	full := strings.TrimSuffix(activity, "…") + ": " + string(unicode.ToLower(first)) + step[size:]
	if lipgloss.Width(full) <= width {
		return full
	}
	return oneLine(step, width)
}

// ToolResultSummary reads a short result from a successful tool's output
// where that is cheap and certain: the lines a read returned, the entries a
// listing found, the matches a search found. It is "" when it can't tell.
func ToolResultSummary(name, output string) string {
	out := strings.TrimPrefix(output, "[cached] ")
	switch name {
	case "read_file":
		if out == "" {
			return "empty"
		}
		n := strings.Count(out, "\n")
		if !strings.HasSuffix(out, "\n") {
			n++
		}
		return countOf(n, "line", "lines")
	case "list_dir":
		if strings.TrimSpace(out) == "" {
			return "empty"
		}
		n := 0
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "[dir] ") || strings.HasPrefix(l, "[file] ") {
				n++
			}
		}
		if n == 0 {
			return ""
		}
		return countOf(n, "item", "items")
	case "grep_files":
		if strings.HasPrefix(out, "No matches for ") {
			return "no matches"
		}
		n := len(grepMatchLine.FindAllString(out, -1))
		if n == 0 {
			return ""
		}
		if strings.Contains(out, "… truncated after ") {
			return fmt.Sprintf("%d+ matches", n)
		}
		return countOf(n, "match", "matches")
	case "read_external_file":
		return externalReadSummary(out)
	case "import_file":
		if m := importedSize.FindStringSubmatch(out); m != nil {
			return m[1]
		}
	case "view_image":
		// "Showing you ~/a.png (PNG, 1600×900, 420 KB)." → "PNG, 1600×900"
		if i, j := strings.LastIndex(out, "("), strings.LastIndex(out, ")"); i >= 0 && j > i {
			parts := strings.Split(out[i+1:j], ", ")
			if len(parts) > 1 {
				parts = parts[:len(parts)-1] // drop the file size
			}
			return strings.Join(parts, ", ")
		}
	case "run_command":
		// A command that exits non-zero comes back as an error ("exit
		// status N"), so a successful result always exited 0.
		return "exit 0"
	case "check_page":
		return checkPageSummary(out)
	}
	return ""
}

// checkSteps counts check_page's actions, which some models send as JSON
// text.
func checkSteps(v any) int {
	if s, ok := v.(string); ok {
		_ = json.Unmarshal([]byte(s), &v)
	}
	list, _ := v.([]any)
	return len(list)
}

var (
	checkedSizes   = regexp.MustCompile(`in a browser at (\w+) \(`)
	checkedSecond  = regexp.MustCompile(` and (\w+) \(\d+×\d+\)\.`)
	checkProblems  = regexp.MustCompile(`(?m)^(\d+) problems?:$`)
	checkProblemLn = regexp.MustCompile(`^\d+\. \[`)
	checkPages     = regexp.MustCompile(`^Opened (\d+) pages? of the site`)
	checkPageHead  = regexp.MustCompile(`^.+ — \d+ problems?:$`)
)

// checkPageSummary turns check_page's report into "no problems · desktop +
// phone" or "2 problems · phone".
func checkPageSummary(out string) string {
	first, _, _ := strings.Cut(out, "\n")
	var sizes []string
	if m := checkedSizes.FindStringSubmatch(first); m != nil {
		sizes = append(sizes, m[1])
	}
	if m := checkedSecond.FindStringSubmatch(first); m != nil {
		sizes = append(sizes, m[1])
	}
	found := ""
	switch {
	case strings.Contains(out, "\nNo problems found"):
		found = "no problems"
	case checkProblems.MatchString(out):
		n := checkProblems.FindStringSubmatch(out)[1]
		found = n + " problems"
		if n == "1" {
			found = "1 problem"
		}
	default:
		return ""
	}
	if m := checkPages.FindStringSubmatch(first); m != nil {
		if m[1] == "1" {
			found += " · 1 page"
		} else {
			found += " · " + m[1] + " pages"
		}
	}
	if len(sizes) == 0 {
		return found
	}
	return found + " · " + strings.Join(sizes, " + ")
}

// CheckPageProblems is the list check_page found, for under its line: the
// first five, then how many more.
func CheckPageProblems(out string) string {
	var lines []string
	shown, more := 0, 0
	for _, l := range strings.Split(out, "\n") {
		switch {
		case checkProblemLn.MatchString(l):
			if shown == 5 {
				more++
				continue
			}
			shown++
			lines = append(lines, l)
		case checkPageHead.MatchString(l) && shown < 5:
			// A check of the whole site lists problems under each page.
			lines = append(lines, l)
		}
	}
	if more > 0 {
		lines = append(lines, fmt.Sprintf("… and %d more", more))
	}
	return strings.Join(lines, "\n")
}

var (
	grepMatchLine  = regexp.MustCompile(`(?m)^[^\n]+?:\d+:`)
	exitStatusLine = regexp.MustCompile(`^exit status (-?\d+)$`)
	importedSize   = regexp.MustCompile(`^Copied .+ \(([^()]+)\) to `)
)

// externalReadSummary reads the header read_external_file starts its output
// with, "~/Desktop/brief.pdf (PDF, 3 pages, 5120 characters)", and keeps the
// kind and size: "PDF, 3 pages". A bare character count stays when that is
// all there is.
func externalReadSummary(out string) string {
	header, _, _ := strings.Cut(out, "\n")
	header = strings.TrimSpace(header)
	open := strings.LastIndex(header, " (")
	if open < 0 || !strings.HasSuffix(header, ")") {
		return ""
	}
	parts := strings.Split(header[open+2:len(header)-1], ", ")
	var keep []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && !strings.HasSuffix(p, " characters") {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return strings.Join(parts, ", ")
	}
	return strings.Join(keep, ", ")
}

// ToolFailureReason is the short reason shown after a failed tool:
// "exit 1", "no such file or directory", or the error's first line.
func ToolFailureReason(errText string) string {
	line := strings.TrimSpace(errText)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if m := exitStatusLine.FindStringSubmatch(line); m != nil {
		return "exit " + m[1]
	}
	for _, op := range []string{"open ", "stat ", "lstat ", "read ", "readdir "} {
		if strings.HasPrefix(line, op) {
			if i := strings.LastIndex(line, ": "); i > 0 {
				line = line[i+2:]
			}
			break
		}
	}
	return line
}

// toolFailureDetail is what a failed tool shows under its line: a failed
// command's output, or an error too long for the line. It is "" when the
// short reason already says it all.
func toolFailureDetail(name, errText, output string) string {
	if name == "run_command" && strings.TrimSpace(output) != "" {
		return output
	}
	errText = strings.TrimSpace(errText)
	if strings.Contains(errText, "\n") || len(errText) > 72 {
		return errText
	}
	return ""
}

// ToolSkipped reports whether a tool error means the user turned the call
// down rather than the tool failing.
func ToolSkipped(errText string) bool {
	return strings.Contains(errText, "cancelled by user") ||
		strings.Contains(errText, "dismissed") ||
		strings.Contains(errText, "declined")
}

// RelPath shows a tool path relative to the open project: the agent often
// writes "spinui-web/internal/app.go", and the project root reads ".".
func RelPath(p, project string) string {
	p = strings.TrimSpace(filepath.ToSlash(p))
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	if project != "" {
		if p == project || p == project+"/" || p == project+"/." {
			return "."
		}
		p = strings.TrimPrefix(p, project+"/")
	}
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	if p == "" {
		return "."
	}
	return p
}

// dirPath is a folder for display: "internal/", or "." for the project root.
func dirPath(p, project string) string {
	r := RelPath(p, project)
	if r == "." || strings.HasSuffix(r, "/") {
		return r
	}
	return r + "/"
}

// searchScope is where a search looked, or "" for the whole project. A path
// without an extension is taken to be a folder.
func searchScope(p, project string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	r := RelPath(p, project)
	if r == "." {
		return ""
	}
	if filepath.Ext(r) == "" {
		return r + "/"
	}
	return r
}

// shortURL drops the scheme and "www." from a link: "example.com/docs".
func shortURL(u string) string {
	u = strings.TrimSpace(u)
	for _, p := range []string{"https://", "http://"} {
		u = strings.TrimPrefix(u, p)
	}
	u = strings.TrimPrefix(u, "www.")
	if strings.Count(u, "/") == 1 {
		u = strings.TrimSuffix(u, "/")
	}
	return u
}

func quote(s string) string {
	if s == "" {
		return ""
	}
	return `"` + s + `"`
}

// countOf is "1 file" or "3 files".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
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
