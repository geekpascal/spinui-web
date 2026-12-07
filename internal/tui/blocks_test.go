package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
)

const testProject = "spinui-web"

// toolLineAt80 renders a tool block at width 80 and returns its call line and
// result line (if any) without colour, joined by a space.
func toolLineAt80(b *block) string {
	b.kind = kindTool
	lines := strings.Split(ansi.Strip(drawTool(b, 80)), "\n")
	if len(lines) > 2 {
		lines = lines[:2]
	}
	return strings.Join(lines, " ")
}

// squash collapses runs of spaces, so a test reads a log line's columns
// without depending on their exact widths.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// finished is a successful call as model.go records it.
func finished(name, args, output string) *block {
	return &block{
		tool:    name,
		words:   DescribeTool(name, args, testProject),
		status:  toolOK,
		summary: ToolResultSummary(name, output),
	}
}

func numberedMatches(n int) string {
	var rows []string
	for i := 1; i <= n; i++ {
		rows = append(rows, "internal/app.go:"+strings.Repeat("1", i)+":// TODO")
	}
	return strings.Join(rows, "\n")
}

func TestToolLinesReadAsPastTenseActions(t *testing.T) {
	ran := finished("run_command", `{"command":"go test ./..."}`, "")
	ran.duration = 4200 * time.Millisecond

	edited := finished("edit_file", `{"path":"spinui-web/app.go"}`, "")
	edited.change, edited.added, edited.removed = "modified", 3, 1

	created := finished("write_file", `{"path":"spinui-web/index.html","content":"…"}`, "")
	created.change, created.added = "created", 161

	reading := &block{tool: "read_file", words: DescribeTool("read_file", `{"path":"spinui-web/README.md"}`, testProject)}

	failed := &block{tool: "edit_file", words: DescribeTool("edit_file", `{"path":"spinui-web/app.go"}`, testProject),
		status: toolFailed, summary: ToolFailureReason("old_str not found in app.go")}

	skipped := &block{tool: "run_command", words: DescribeTool("run_command", `{"command":"rm -rf build"}`, testProject), status: toolSkipped}

	for _, tc := range []struct {
		b    *block
		want string
	}{
		{finished("read_file", `{"path":"spinui-web/README.md"}`, strings.Repeat("line\n", 120)), "● Read(README.md) ⎿ 120 lines"},
		{finished("list_dir", `{"path":"spinui-web/internal"}`, "[dir] agent\n[dir] tui\n[file] doc.go"), "● List(internal/) ⎿ 3 items"},
		{finished("list_dir", `{"path":"spinui-web"}`, "[file] go.mod"), "● List(.) ⎿ 1 item"},
		{finished("fan_out", `{"calls":[{"name":"read_file","args":{"path":"spinui-web/app.go"}},{"name":"read_file","args":{"path":"spinui-web/web/index.html"}},{"name":"read_file","args":{"path":"spinui-web/web/styles.css"}}]}`, "…"),
			"● Read(app.go, index.html, styles.css) ⎿ 3 files"},
		{finished("grep_files", `{"pattern":"TODO","path":"spinui-web/internal"}`, numberedMatches(7)), `● Grep("TODO", internal/) ⎿ 7 matches`},
		{ran, "● Bash(go test ./...) ⎿ exit 0 · 4.2s"},
		{edited, "● Edit(app.go) ⎿ +3 −1"},
		{created, "● Write(index.html) ⎿ new file +161"},
		{finished("fetch_url", `{"url":"https://example.com/docs"}`, "<html>"), "● Fetch(example.com/docs) ⎿ done"},
		{finished("web_search", `{"query":"bubble tea viewport"}`, "1. …"), `● WebSearch("bubble tea viewport") ⎿ done`},
		{finished("import_file", `{"source":"~/Downloads/hero.jpg","path":"spinui-web/public/hero.jpg"}`, "Copied ~/Downloads/hero.jpg (2.1 MB) to spinui-web/public/hero.jpg"),
			"● Copy(~/Downloads/hero.jpg → public/hero.jpg) ⎿ 2.1 MB"},
		{finished("read_external_file", `{"path":"~/Desktop/brief.pdf"}`, "~/Desktop/brief.pdf (PDF, 3 pages, 5120 characters)\n\nPage 1…"),
			"● Read(~/Desktop/brief.pdf) ⎿ PDF, 3 pages"},
		{reading, "◐ Read(README.md)"},
		{failed, "✗ Edit(app.go) ⎿ old_str not found in app.go"},
		{skipped, "○ Bash(rm -rf build) ⎿ skipped"},
	} {
		if got := squash(toolLineAt80(tc.b)); got != tc.want {
			t.Errorf("tool line = %q\n          want %q", got, tc.want)
		}
	}
}

func TestToolLineKeepsSummaryWhenTargetIsLong(t *testing.T) {
	b := finished("run_command", `{"command":"go test ./internal/tui/ ./internal/cli/ ./internal/agent/ ./internal/tools/ -run TestSomethingVeryLong -count=1"}`, "")
	b.duration = 12 * time.Second
	got := toolLineAt80(b)
	call, result, _ := strings.Cut(ansi.Strip(drawTool(b, 80)), "\n")
	if ansi.StringWidth(call) > 80 || !strings.Contains(call, "…") || squash(result) != "⎿ exit 0 · 12.0s" {
		t.Fatalf("long command line = %q (width %d), want it shortened to 80 with its summary kept", got, ansi.StringWidth(got))
	}
}

func TestToolPathsAreRelativeToTheProject(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"spinui-web/internal/tui/blocks.go", "internal/tui/blocks.go"},
		{"spinui-web", "."},
		{"spinui-web/", "."},
		{"./README.md", "README.md"},
		{"internal/", "internal"},
		{"", "."},
		{"other-app/main.go", "other-app/main.go"},
		{"~/Desktop/brief.pdf", "~/Desktop/brief.pdf"},
	} {
		if got := RelPath(tc.in, testProject); got != tc.want {
			t.Errorf("RelPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := DescribeTool("grep_files", `{"pattern":"TODO","path":"spinui-web"}`, testProject).Target; got != `"TODO"` {
		t.Errorf("search of the whole project = %q, want just the pattern", got)
	}
	if got := DescribeTool("run_command", `{"command":"npm test","cwd":"spinui-web/web"}`, testProject).Note; got != "in web/" {
		t.Errorf("command note = %q, want in web/", got)
	}
}

func TestToolResultSummaries(t *testing.T) {
	for _, tc := range []struct{ name, output, want string }{
		{"read_file", "a\nb\nc\n", "3 lines"},
		{"read_file", "[cached] a\nb", "2 lines"},
		{"read_file", "", "empty"},
		{"list_dir", "[dir] web\n[file] go.mod", "2 items"},
		{"list_dir", "", "empty"},
		{"grep_files", `No matches for "TODO"`, "no matches"},
		{"grep_files", "a.go:1:x", "1 match"},
		{"grep_files", numberedMatches(3) + "\n… truncated after 3 matches", "3+ matches"},
		{"run_command", "", "exit 0"},
		{"run_command", "ok  spinui/internal/tui", "exit 0"}, // a non-zero exit arrives as an error instead
		{"fetch_url", "<html>", ""},
		{"read_external_file", "~/notes.txt (text, 812 characters)\n…", "text"},
		{"read_external_file", "no header here", ""},
		{"import_file", "Copied ~/a.png (14 KB) to app/a.png", "14 KB"},
	} {
		if got := ToolResultSummary(tc.name, tc.output); got != tc.want {
			t.Errorf("ToolResultSummary(%s, %q) = %q, want %q", tc.name, tc.output, got, tc.want)
		}
	}
	for _, tc := range []struct{ err, want string }{
		{"exit status 2", "exit 2"},
		{"open /Users/me/.spinui/workspace/app/main.go: no such file or directory", "no such file or directory"},
		{"old_str not found\nnearest match: …", "old_str not found"},
	} {
		if got := ToolFailureReason(tc.err); got != tc.want {
			t.Errorf("ToolFailureReason(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestFanOutReadsAsWhatItDoes(t *testing.T) {
	reads := `{"calls":[{"name":"read_file","args":{"path":"internal/app.go"}},{"name":"read_file","args":{"path":"web/index.html"}}]}`
	if w := DescribeTool("fan_out", reads, testProject); w.Done != "Read" || w.Target != "2 files" || w.Note != "app.go, index.html" {
		t.Fatalf("fan_out of reads = %+v, want Read 2 files · app.go, index.html", w)
	}
	if got := ToolActivity("fan_out", reads, testProject); got != "Reading 2 files…" {
		t.Fatalf("ToolActivity(fan_out) = %q, want Reading 2 files…", got)
	}
	mixed := `{"calls":[{"name":"read_file","args":{"path":"go.mod"}},{"name":"grep_files","args":{"pattern":"TODO"}},{"name":"list_dir","args":{"path":"spinui-web/web"}}]}`
	if w := DescribeTool("fan_out", mixed, testProject); w.Done != "Inspected" || w.Target != "3 items" || w.Note != `go.mod, "TODO", web/` {
		t.Fatalf("mixed fan_out = %+v, want Inspected 3 items · go.mod, \"TODO\", web/", w)
	}
	one := `{"calls":[{"name":"read_file","args":{"path":"spinui-web/go.mod"}}]}`
	if w := DescribeTool("fan_out", one, testProject); w.Done != "Read" || w.Target != "go.mod" {
		t.Fatalf("fan_out of one read = %+v, want Read go.mod", w)
	}
}

func TestMCPToolsKeepTheirOwnNames(t *testing.T) {
	w := DescribeTool("mcp__github__create_issue", `{"title":"Broken link"}`, testProject)
	if w.Done != "create_issue" || w.Running != "create_issue" || w.Target != "via github" {
		t.Fatalf("MCP tool words = %+v, want its own name via its server", w)
	}
}

func TestThoughtLineShowsHowLongItTook(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "✻ Thought"},
		{400 * time.Millisecond, "✻ Thought"},
		{3200 * time.Millisecond, "✻ Thought for 3s"},
		{75 * time.Second, "✻ Thought for 1m15s"},
	} {
		b := &block{kind: kindReasoning, text: "Check the router.", done: true, duration: tc.d}
		if got := squash(ansi.Strip(drawReasoning(b, 80))); got != tc.want {
			t.Errorf("thought after %s = %q, want %q", tc.d, got, tc.want)
		}
	}
	live := &block{kind: kindReasoning, text: "Check the router first."}
	got := ansi.Strip(drawReasoning(live, 80))
	if first, _, _ := strings.Cut(got, "\n"); first != "✻ Thinking…" || !strings.Contains(got, "Check the router") {
		t.Fatalf("live reasoning = %q, want a running think line over its tail", got)
	}
}

func TestTranscriptShowsRelativePathsSummariesAndThoughtTime(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true
	project := m.projectName()
	if project == "" {
		t.Fatal("test session has no project name")
	}

	event(m, agent.Event{Type: "reasoning", Content: "Start with the readme."})
	m.thinking.started = time.Now().Add(-3 * time.Second)
	args := `{"path":"` + project + `/README.md"}`
	event(m, agent.Event{Type: "tool_call", Name: "read_file", Args: args})
	if got := m.currentActivity(); got != "Reading README.md…" {
		t.Fatalf("activity = %q, want Reading README.md…", got)
	}
	if v := view(m); !strings.Contains(v, "◐ Read(README.md)") {
		t.Fatalf("running read missing:\n%s", v)
	}
	event(m, agent.Event{Type: "tool_result", Name: "read_file", Args: args, Output: "# SpinUI\n\nA coding agent.\n"})

	v := squash(view(m))
	for _, want := range []string{"✻ Thought for 3s", "● Read(README.md) ⎿ 3 lines"} {
		if !strings.Contains(v, want) {
			t.Errorf("transcript lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, project+"/README.md") {
		t.Errorf("transcript repeats the project name in a path:\n%s", v)
	}
}

func TestStatusLineSaysReconnectingWhileTheProviderIsRetried(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true

	event(m, agent.Event{Type: "reasoning", Content: "Plan the change."})
	for attempt := 1; attempt <= 3; attempt++ {
		event(m, agent.Event{
			Type:    "retry",
			Step:    attempt,
			Content: "Connection issue — reconnecting to anthropic (attempt " + string(rune('0'+attempt)) + " of 10)…",
		})
	}
	if got := m.currentActivity(); got != "Reconnecting to anthropic (attempt 3 of 10)…" {
		t.Fatalf("activity while retrying = %q, want the reconnect attempt", got)
	}
	v := squash(view(m))
	if n := strings.Count(v, "reconnecting to anthropic"); n != 1 {
		t.Fatalf("transcript shows %d reconnecting lines, want one updated line:\n%s", n, v)
	}
	if !strings.Contains(v, "attempt 3 of 10") || !strings.Contains(v, "Reconnecting to anthropic (attempt 3 of 10)") {
		t.Fatalf("transcript or status line lacks the latest attempt:\n%s", v)
	}

	event(m, agent.Event{Type: "retry_ok"})
	if got := m.currentActivity(); got != thinkingVerbs[0] {
		t.Fatalf("activity after reconnecting = %q, want %q", got, thinkingVerbs[0])
	}
	v = squash(view(m))
	if !strings.Contains(v, "reconnected after 3 attempts") || strings.Contains(v, "reconnecting to anthropic") {
		t.Fatalf("the reconnect line should say it recovered:\n%s", v)
	}

	// A later outage gets a line of its own.
	event(m, agent.Event{Type: "retry", Step: 1, Content: "Connection issue — reconnecting to anthropic (attempt 1 of 10)…"})
	if v := squash(view(m)); !strings.Contains(v, "reconnected after 3 attempts") || !strings.Contains(v, "attempt 1 of 10") {
		t.Fatalf("a second outage should add a new line:\n%s", v)
	}
}

func TestInlineDiffPreviewAndFilesSummaryRenderInTUI(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true

	event(m, agent.Event{Type: "step", Step: 1})
	event(m, agent.Event{Type: "tool_call", Name: "edit_file", Args: `{"path":"src/app.go"}`})
	if !strings.Contains(m.currentActivity(), "Editing src/app.go") {
		t.Fatalf("activity = %q, want Editing src/app.go…", m.currentActivity())
	}
	event(m, agent.Event{
		Type:         "tool_result",
		Name:         "edit_file",
		Path:         "src/app.go",
		Change:       "modified",
		OldContent:   "func main() {\n\tprintln(\"old\")\n}\n",
		NewContent:   "func main() {\n\tprintln(\"new\")\n}\n",
		LinesAdded:   1,
		LinesRemoved: 1,
	})
	m.Update(runDoneMsg{run: m.runID, answer: "Updated main."})

	raw := ansi.Strip(m.View())
	rendered := raw + "\n" + squash(raw)
	for _, want := range []string{
		"● Edit(src/app.go) ⎿ +1 −1",
		`−   println("old")`,
		`+   println("new")`,
		"Files changed (1)",
		"M src/app.go",
		"+1",
		"−1",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered TUI missing %q:\n%s", want, rendered)
		}
	}
}

func TestCheckPageLine(t *testing.T) {
	report := "Opened index.html in a browser at desktop (1280×800) and phone (390×844).\n" +
		"What's on the page: title \"Blood-Tracker\"\n\n2 problems:\n" +
		"1. [icon] Lucide icon \"moon\" was never drawn — at button \"Toggle dark mode\"\n" +
		"2. [overflow] The page is 640px wide on a 390px screen, so it scrolls sideways (phone only)\n\n" +
		"Fix each problem at its cause (not by hiding the element), then run check_page again to confirm."
	if got := ToolResultSummary("check_page", report); got != "2 problems · desktop + phone" {
		t.Errorf("summary = %q", got)
	}
	if got := CheckPageProblems(report); !strings.HasPrefix(got, "1. [icon]") || strings.Count(got, "\n") != 1 {
		t.Errorf("problems = %q", got)
	}
	clean := "Opened about.html in a browser at phone (390×844).\n\nNo problems found: no script errors."
	if got := ToolResultSummary("check_page", clean); got != "no problems · phone" {
		t.Errorf("clean summary = %q", got)
	}
	w := DescribeTool("check_page", `{"path":"site/index.html","auto":true}`, "site")
	if w.Done != "Checked" || w.Target != "index.html" || w.Note != "in a browser before finishing" {
		t.Errorf("words = %+v", w)
	}
}

func TestCheckSiteLine(t *testing.T) {
	report := "Opened 3 pages of the site in a browser at desktop (1280×800).\n" +
		"Started at index.html and followed its links to about.html, contact.html.\n\n" +
		"What's on each page:\n- index.html: title \"Kitebird\"\n\n2 problems:\n\n" +
		"index.html — 1 problem:\n1. [broken-link] Link \"Blog\" leads nowhere: /blog.html returns 404 Not Found\n\n" +
		"about.html — 1 problem:\n2. [broken-image] Image didn't load: images/team.jpg\n\n" +
		"Nothing wrong on contact.html."
	if got := ToolResultSummary("check_page", report); got != "2 problems · 3 pages · desktop" {
		t.Errorf("summary = %q", got)
	}
	want := "index.html — 1 problem:\n1. [broken-link] Link \"Blog\" leads nowhere: /blog.html returns 404 Not Found\n" +
		"about.html — 1 problem:\n2. [broken-image] Image didn't load: images/team.jpg"
	if got := CheckPageProblems(report); got != want {
		t.Errorf("problems =\n%s\nwant\n%s", got, want)
	}
	w := DescribeTool("check_page", `{"path":"site/index.html","pages":"all","size":"desktop"}`, "site")
	if w.Target != "index.html" || w.Note != "and the pages it links to, on desktop" {
		t.Errorf("words = %+v", w)
	}
}

func TestCheckPageStateLine(t *testing.T) {
	for args, want := range map[string]string{
		`{"path":"site/index.html","size":"phone","dark":true,"actions":[{"do":"click","selector":".menu-toggle"}]}`: "on phone, in dark mode, after 1 step",
		`{"path":"site/index.html","actions":"[{\"do\":\"type\"},{\"do\":\"press\"}]"}`:                              "after 2 steps",
		`{"path":"site/index.html","pages":"all","dark":"true"}`:                                                     "and the pages it links to, in dark mode",
		`{"path":"site/index.html"}`: "",
	} {
		if w := DescribeTool("check_page", args, "site"); w.Note != want {
			t.Errorf("%s: note = %q, want %q", args, w.Note, want)
		}
	}
}

// The user's turn starts with the chat box's ❯, not a rail: its other lines,
// and the lines its text wraps onto, line up under the text, as wide as the
// turn always was.
// The files a turn changed read like the steps above them: a ● heading and
// the files hung under a ⎿, their counts lined up on the right. A violet
// rail down the side made it the one block drawn differently.
func TestFilesSummaryHangsLikeTheSteps(t *testing.T) {
	const width = 60
	b := &block{kind: kindFilesSummary, files: []touchedFile{
		{Path: "styles.css", Change: "modified", Added: 8},
		{Path: "index.html", Change: "created", Added: 1},
		{Path: "app.js", Change: "modified", Added: 10, Removed: 2},
	}}
	lines := strings.Split(ansi.Strip(b.draw(nil, width)), "\n")
	want := []string{"● Files changed (3)  +19 −2", "  ⎿ M styles.css", "    A index.html", "    M app.js"}
	if len(lines) != len(want) {
		t.Fatalf("the summary is %q, want %d lines", lines, len(want))
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, want[i]) {
			t.Errorf("line %d is %q, want it to start with %q", i, line, want[i])
		}
		if strings.ContainsAny(line, "┃│▍") {
			t.Errorf("line %d still has a rail: %q", i, line)
		}
		if w := ansi.StringWidth(line); w > width-1 {
			t.Errorf("line %d is %d wide, past %d", i, w, width-1)
		}
	}
	// Each file's count ends in the same column.
	end := ansi.StringWidth(lines[1])
	for i, line := range lines[2:] {
		if w := ansi.StringWidth(line); w != end {
			t.Errorf("file row %d ends at %d, the first at %d: %q", i+2, w, end, line)
		}
	}
}

func TestUserTurnStartsWithAnArrow(t *testing.T) {
	const width = 32
	out := (&block{kind: kindUser, text: "  hi\nmake the navbar sticky and add a footer with the address  "}).draw(nil, width)
	lines := strings.Split(ansi.Strip(out), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "❯ hi") {
		t.Fatalf("the turn is %q, want it to start with ❯ hi and wrap", lines)
	}
	for i, line := range lines {
		if i > 0 && (!strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ")) {
			t.Errorf("line %d is %q, want it lined up under the text", i, line)
		}
		if strings.ContainsAny(line, "┃│▍") {
			t.Errorf("line %d still has a rail: %q", i, line)
		}
		if w := ansi.StringWidth(line); w != width-1 {
			t.Errorf("line %d is %d wide, want %d", i, w, width-1)
		}
	}
}
