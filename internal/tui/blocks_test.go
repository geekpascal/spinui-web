package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
)

const testProject = "spinui-web"

// toolLineAt80 renders a tool block at width 80 and returns its first line,
// without colour.
func toolLineAt80(b *block) string {
	b.kind = kindTool
	line, _, _ := strings.Cut(ansi.Strip(drawTool(b, 80)), "\n")
	return line
}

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
		{finished("read_file", `{"path":"spinui-web/README.md"}`, strings.Repeat("line\n", 120)), "● Read README.md · 120 lines"},
		{finished("list_dir", `{"path":"spinui-web/internal"}`, "[dir] agent\n[dir] tui\n[file] doc.go"), "● Listed internal/ · 3 items"},
		{finished("list_dir", `{"path":"spinui-web"}`, "[file] go.mod"), "● Listed . · 1 item"},
		{finished("fan_out", `{"calls":[{"name":"read_file","args":{"path":"spinui-web/app.go"}},{"name":"read_file","args":{"path":"spinui-web/web/index.html"}},{"name":"read_file","args":{"path":"spinui-web/web/styles.css"}}]}`, "…"),
			"● Read 3 files · app.go, index.html, styles.css"},
		{finished("grep_files", `{"pattern":"TODO","path":"spinui-web/internal"}`, numberedMatches(7)), `● Searched "TODO" in internal/ · 7 matches`},
		{ran, "● Ran go test ./... · exit 0 · 4.2s"},
		{edited, "● Edited app.go +3 −1"},
		{created, "● Created index.html +161"},
		{finished("fetch_url", `{"url":"https://example.com/docs"}`, "<html>"), "● Fetched example.com/docs"},
		{finished("web_search", `{"query":"bubble tea viewport"}`, "1. …"), `● Searched the web "bubble tea viewport"`},
		{finished("import_file", `{"source":"~/Downloads/hero.jpg","path":"spinui-web/public/hero.jpg"}`, "Copied ~/Downloads/hero.jpg (2.1 MB) to spinui-web/public/hero.jpg"),
			"● Copied ~/Downloads/hero.jpg → public/hero.jpg · 2.1 MB"},
		{finished("read_external_file", `{"path":"~/Desktop/brief.pdf"}`, "~/Desktop/brief.pdf (PDF, 3 pages, 5120 characters)\n\nPage 1…"),
			"● Read ~/Desktop/brief.pdf · PDF, 3 pages"},
		{reading, "◐ Reading README.md…"},
		{failed, "✗ Edit app.go · old_str not found in app.go"},
		{skipped, "○ Run rm -rf build · skipped"},
	} {
		if got := toolLineAt80(tc.b); got != tc.want {
			t.Errorf("tool line = %q\n          want %q", got, tc.want)
		}
	}
}

func TestToolLineKeepsSummaryWhenTargetIsLong(t *testing.T) {
	b := finished("run_command", `{"command":"go test ./internal/tui/ ./internal/cli/ ./internal/agent/ ./internal/tools/ -run TestSomethingVeryLong -count=1"}`, "")
	b.duration = 12 * time.Second
	got := toolLineAt80(b)
	if ansi.StringWidth(got) > 80 || !strings.HasSuffix(got, "· exit 0 · 12.0s") || !strings.Contains(got, "…") {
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
		{0, "∴ Thought"},
		{400 * time.Millisecond, "∴ Thought"},
		{3200 * time.Millisecond, "∴ Thought for 3s"},
		{75 * time.Second, "∴ Thought for 1m 15s"},
	} {
		b := &block{kind: kindReasoning, text: "Check the router.", done: true, duration: tc.d}
		if got := ansi.Strip(drawReasoning(b, 80)); got != tc.want {
			t.Errorf("thought after %s = %q, want %q", tc.d, got, tc.want)
		}
	}
	live := &block{kind: kindReasoning, text: "Check the router first."}
	if got := ansi.Strip(drawReasoning(live, 80)); !strings.HasPrefix(got, "∴ Thinking…\n") || !strings.Contains(got, "Check the router") {
		t.Fatalf("live reasoning = %q, want the Thinking… label over its tail", got)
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
	if v := view(m); !strings.Contains(v, "◐ Reading README.md…") {
		t.Fatalf("running read missing:\n%s", v)
	}
	event(m, agent.Event{Type: "tool_result", Name: "read_file", Args: args, Output: "# SpinUI\n\nA coding agent.\n"})

	v := view(m)
	for _, want := range []string{"∴ Thought for 3s", "● Read README.md · 3 lines"} {
		if !strings.Contains(v, want) {
			t.Errorf("transcript lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, project+"/README.md") {
		t.Errorf("transcript repeats the project name in a path:\n%s", v)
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

	rendered := ansi.Strip(m.View())
	for _, want := range []string{
		"● Edited src/app.go +1 −1",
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
