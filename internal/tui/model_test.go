package tui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
	"spinui/internal/localrun"
	"spinui/internal/memory"
	"spinui/internal/tools"
)

type fakeSender struct{ msgs chan tea.Msg }

func (f *fakeSender) Send(m tea.Msg) { f.msgs <- m }

func newTestModel(t *testing.T) *model {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_PROVIDER", "")
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-not-real")
	sess, err := localrun.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(sess, Options{Version: "test"}, true)
	m.out = &fakeSender{msgs: make(chan tea.Msg, 16)}
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 34})
	return m
}

func view(m *model) string { return ansi.Strip(m.View()) }

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func event(m *model, e agent.Event) {
	m.Update(agentEventMsg{run: m.runID, ev: e})
	m.Update(frameMsg{})
}

func TestWelcomeShowsFolderAndModel(t *testing.T) {
	m := newTestModel(t)
	v := view(m)
	for _, want := range []string{"SpinUI", m.sess.Project, "deepseek", "agentic harness for building things", "shell", "asks before each command · /auto to skip"} {
		if !strings.Contains(v, want) {
			t.Errorf("welcome view lacks %q:\n%s", want, v)
		}
	}
}

func TestStreamingAndToolCards(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true

	event(m, agent.Event{Type: "step", Step: 1})
	event(m, agent.Event{Type: "token", Content: "I'll add the **health** endpoint."})
	event(m, agent.Event{Type: "tool_call", Name: "write_file", Args: `{"path":"app/health.go","content":"x"}`})
	event(m, agent.Event{Type: "tool_result", Name: "write_file", Change: "modified", LinesAdded: 12, LinesRemoved: 3})
	event(m, agent.Event{Type: "tool_call", Name: "run_command", Args: `{"command":"go test ./..."}`})
	event(m, agent.Event{Type: "tool_result", Name: "run_command", Error: "exit status 1", Output: "--- FAIL: TestHealth"})
	event(m, agent.Event{Type: "usage", TotalTokens: 1530, CostUSD: 0.0021})

	v := squash(view(m))
	for _, want := range []string{"health endpoint", "● Write(app/health.go) ⎿ +12 −3", "✗ Bash(go test ./...) ⎿ exit 1", "--- FAIL: TestHealth", "1.5k tok", "$0.0021", "step 1"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
}

func TestReasoningCollapsesWhenTextArrives(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true
	event(m, agent.Event{Type: "reasoning", Content: "Consider the router first."})
	if v := view(m); !strings.Contains(v, "✻ Thinking…") || !strings.Contains(v, "Consider the router") {
		t.Fatal("reasoning not shown while it streams")
	}
	event(m, agent.Event{Type: "token", Content: "Done."})
	v := squash(view(m))
	if strings.Contains(v, "Consider the router") || !strings.Contains(v, "✻ Thought") || strings.Contains(v, "Thinking…") {
		t.Fatalf("reasoning should collapse once the answer starts:\n%s", v)
	}
}

func TestCommandApproval(t *testing.T) {
	m := newTestModel(t)
	req := &approvalRequest{kind: approveCommand, command: "npm install", cwd: "app", resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	v := view(m)
	if !strings.Contains(v, "Run this command?") || !strings.Contains(v, "$ npm install") {
		t.Fatalf("approval card missing:\n%s", v)
	}
	m.Update(key("y"))
	if r := <-req.resp; !r.approved {
		t.Fatal("y should approve")
	}
	if m.pending != nil {
		t.Fatal("approval card still showing")
	}
}

// fillTranscript runs enough steps that the transcript is taller than the view.
func fillTranscript(m *model) {
	m.runID, m.running = 1, true
	event(m, agent.Event{Type: "step", Step: 1})
	for i := 0; i < 30; i++ {
		path := fmt.Sprintf("app/part%02d.js", i)
		event(m, agent.Event{Type: "tool_call", Name: "read_file", Args: fmt.Sprintf(`{"path":%q}`, path)})
		event(m, agent.Event{Type: "tool_result", Name: "read_file", Output: "12 lines"})
	}
}

// approveCheck asks to run a command, as the agent does, and answers y. The
// approval and the agent's events come on separate channels, so the command's
// own line can arrive while the card is up: the transcript grows under it.
func approveCheck(t *testing.T, m *model) {
	t.Helper()
	req := &approvalRequest{kind: approveCommand, command: "node --check app.js", cwd: "app", resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	event(m, agent.Event{Type: "tool_call", Name: "run_command", Args: `{"command":"node --check app.js"}`})
	m.Update(key("y"))
	if r := <-req.resp; !r.approved {
		t.Fatal("y should approve")
	}
}

func TestTranscriptFollowsThroughAnApproval(t *testing.T) {
	m := newTestModel(t)
	fillTranscript(m)
	if !m.vp.AtBottom() {
		t.Fatal("the transcript should follow the steps before the approval")
	}
	approveCheck(t, m)
	event(m, agent.Event{Type: "tool_result", Name: "run_command", Output: "app.js: no syntax errors"})
	event(m, agent.Event{Type: "token", Content: "Done. Kitebird now has a light theme."})

	if !m.vp.AtBottom() {
		t.Fatalf("after the approval the view stopped following: offset %d of %d lines, %d tall", m.vp.YOffset, m.vp.TotalLineCount(), m.vp.Height)
	}
	if v := view(m); !strings.Contains(v, "Done. Kitebird now has a light theme.") {
		t.Fatalf("the summary is out of view:\n%s", v)
	}
}

func TestScrolledUpTranscriptStaysPutThroughAnApproval(t *testing.T) {
	m := newTestModel(t)
	fillTranscript(m)
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if m.vp.AtBottom() {
		t.Fatal("pgup should leave the bottom")
	}
	top := m.vp.YOffset
	approveCheck(t, m)
	event(m, agent.Event{Type: "token", Content: "Done."})
	if m.vp.AtBottom() || m.vp.YOffset != top {
		t.Fatalf("a view the user scrolled up should stay where it is: offset %d, was %d", m.vp.YOffset, top)
	}
}

func TestCommandApprovalEdit(t *testing.T) {
	m := newTestModel(t)
	req := &approvalRequest{kind: approveCommand, command: "npm install", cwd: "app", resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	m.Update(key("e"))
	if m.input.Value() != "npm install" {
		t.Fatalf("edit box = %q", m.input.Value())
	}
	m.input.SetValue("npm ci")
	m.Update(key("enter"))
	r := <-req.resp
	if !r.approved || r.args != localrun.RebuildCommandArgs("npm ci", "app") {
		t.Fatalf("edited command not sent: %+v", r)
	}
}

func TestPlanApprovalAndChangeRequest(t *testing.T) {
	m := newTestModel(t)
	plan := "# Add auth\n\n## Todos\n- [ ] Add login route\n- [ ] Add session store"

	req := &approvalRequest{kind: approvePlan, plan: plan, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	if v := view(m); !strings.Contains(v, "Proposed plan") || !strings.Contains(v, "Build this plan?") {
		t.Fatalf("plan not shown:\n%s", v)
	}
	m.Update(key("n"))
	m.input.SetValue("use sqlite for sessions")
	m.Update(key("enter"))
	r := <-req.resp
	if r.approved || !strings.Contains(localrun.PlanContent(r.args), "User-requested changes\nuse sqlite for sessions") {
		t.Fatalf("change request not sent back: %+v", r)
	}

	req2 := &approvalRequest{kind: approvePlan, plan: plan, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req2})
	m.Update(key("y"))
	if r := <-req2.resp; !r.approved {
		t.Fatal("y should approve the plan")
	}
}

func TestQuestionAnswers(t *testing.T) {
	m := newTestModel(t)
	questions := []tools.AskUserQuestion{
		{ID: "db", Prompt: "Which database?", Options: []tools.AskUserOption{{ID: "pg", Label: "Postgres"}, {ID: "sqlite", Label: "SQLite"}}},
		{ID: "name", Prompt: "App name?"},
	}
	req := &approvalRequest{kind: approveQuestion, questions: questions, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	if v := view(m); !strings.Contains(v, "Which database?") || !strings.Contains(v, "2 SQLite") {
		t.Fatalf("question not shown:\n%s", v)
	}
	m.input.SetValue("2")
	m.Update(key("enter"))
	if v := view(m); !strings.Contains(v, "App name?") {
		t.Fatalf("second question not shown:\n%s", v)
	}
	m.input.SetValue("orbit")
	m.Update(key("enter"))
	r := <-req.resp
	if !r.approved || !strings.Contains(r.args, "sqlite") || !strings.Contains(r.args, "orbit") {
		t.Fatalf("answers not sent: %+v", r)
	}
}

// The card numbers options itself, so a label the model already numbered
// isn't shown as "1 #1 …"; the answer still carries the label as written.
func TestQuestionOptionsAreNumberedOnce(t *testing.T) {
	m := newTestModel(t)
	questions := []tools.AskUserQuestion{{ID: "which", Prompt: "Which improvement should I implement?", Options: []tools.AskUserOption{
		{ID: "offline", Label: "#1 Make the IDE work offline", Description: "Vendor marked and highlight.js"},
		{ID: "etag", Label: "2. Add ETag to static serving"},
		{ID: "split", Label: "(3) Start splitting app.js"},
		{ID: "other", Label: "#7 Raise test coverage"},
	}}}
	req := &approvalRequest{kind: approveQuestion, questions: questions, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	v := strings.Join(strings.Fields(view(m)), " ")
	for _, want := range []string{"1 Make the IDE work offline — Vendor marked", "2 Add ETag to static serving", "3 Start splitting app.js", "4 #7 Raise test coverage"} {
		if !strings.Contains(v, want) {
			t.Errorf("card lacks %q:\n%s", want, v)
		}
	}
	for _, twice := range []string{"1 #1", "2 2.", "3 (3)"} {
		if strings.Contains(v, twice) {
			t.Errorf("card numbers an option twice: %q", twice)
		}
	}
	m.input.SetValue("1")
	m.Update(key("enter"))
	if r := <-req.resp; !r.approved || !strings.Contains(r.args, "#1 Make the IDE work offline") {
		t.Fatalf("the answer should carry the label as written: %+v", r)
	}

	for label, want := range map[string]string{
		"Option 1: Postgres": "Postgres",
		"1) Postgres":        "Postgres",
		"1 - Postgres":       "Postgres",
		"1password vault":    "1password vault", // not a list number
		"#1":                 "#1",              // nothing would be left
		"2024 roadmap":       "2024 roadmap",
	} {
		if got := optionLabel(label, 1); got != want {
			t.Errorf("optionLabel(%q, 1) = %q, want %q", label, got, want)
		}
	}
}

// The handler on the agent goroutine must block until the UI answers, then
// hand back what the user chose.
func TestApprovalHandlerRoundTrip(t *testing.T) {
	m := newTestModel(t)
	out := m.out.(*fakeSender)
	handler := m.approvalHandler()

	type result struct {
		ok   bool
		args string
	}
	done := make(chan result, 1)
	go func() {
		ok, args, _ := handler(context.Background(), "run_command", `{"command":"make build"}`)
		done <- result{ok, args}
	}()

	select {
	case msg := <-out.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("handler never asked the UI")
	}
	m.Update(key("n"))
	select {
	case r := <-done:
		if r.ok {
			t.Fatal("n should skip the command")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler never returned")
	}

	// With auto-approve on, nothing is asked.
	m.autoApprove.Store(true)
	ok, _, _ := handler(context.Background(), "run_command", `{"command":"make build"}`)
	if !ok {
		t.Fatal("auto-approve should run the command")
	}
}

func TestPlanProgressSkipsReview(t *testing.T) {
	approved := "## Todos\n- [ ] Add route\n- [ ] Add tests"
	if !isProgressUpdate(approved, "## Todos\n- [x] Add route\n- [ ] Add tests") {
		t.Fatal("ticking a box is progress")
	}
	if isProgressUpdate(approved, "## Todos\n- [x] Add route\n- [ ] Add tests\n- [ ] Deploy") {
		t.Fatal("a new step needs review")
	}
	if isProgressUpdate(approved, "## Todos\n- [ ] Add a different route\n- [ ] Add tests") {
		t.Fatal("reworded steps need review")
	}
}

func TestSlashCommandsAndQueue(t *testing.T) {
	m := newTestModel(t)
	for _, tc := range []struct{ cmd, want string }{
		{"/help", "Edits are committed to git"}, // the end of the help, which stays on screen
		{"/model", "Configured providers"},
		{"/cost", "tokens"},
		{"/bogus", "Unknown command /bogus"},
	} {
		m.input.SetValue(tc.cmd)
		m.Update(key("enter"))
		if v := view(m); !strings.Contains(v, tc.want) {
			t.Errorf("%s: view lacks %q:\n%s", tc.cmd, tc.want, v)
		}
	}

	m.input.SetValue("/clear")
	m.Update(key("enter"))
	if len(m.blocks) != 0 || !strings.Contains(view(m), "agentic harness for building things") {
		t.Fatal("/clear should return to the welcome screen")
	}

	m.running = true
	m.input.SetValue("also add a README")
	m.Update(key("enter"))
	if len(m.queue) != 1 || !strings.Contains(view(m), "1 queued") || !strings.Contains(view(m), "Queued  › also add a README") {
		t.Fatalf("message not queued: %v", m.queue)
	}
}

func TestWordmarkGlyphs(t *testing.T) {
	for ch, g := range glyphs {
		w := len(g[0])
		for r, row := range g {
			if len(row) != w {
				t.Errorf("glyph %q row %d is %d pixels wide, want %d", ch, r, len(row), w)
			}
		}
	}
	for _, trueColor := range []bool{false, true} {
		for _, size := range []markSize{markLettered, markFull} {
			lines := strings.Split(ansi.Strip(renderMark(size, trueColor)), "\n")
			if len(lines) != markPixels/2 {
				t.Fatalf("size %d truecolor=%v: %d rows, want %d", size, trueColor, len(lines), markPixels/2)
			}
			want := markWidth(size)
			if size == markFull && !trueColor {
				want = markWidth(markLettered) // no speed lines without true colour
			}
			for i, l := range lines {
				if w := len([]rune(l)); w != want {
					t.Errorf("size %d truecolor=%v row %d is %d columns, want %d", size, trueColor, i, w, want)
				}
			}
		}
	}
	if got := ansi.Strip(renderMark(markLine, true)); got != "SpinUI" {
		t.Fatalf("one-line mark = %q", got)
	}
}

// Each speed line must run straight into the S stroke on the same pixel row.
func TestSpeedLinesMeetTheS(t *testing.T) {
	rows, _, _ := letterPixels()
	for y, span := range trailSpans {
		if span[1] != trailWidth {
			t.Errorf("line on row %d stops at %d, short of the S", y, span[1])
		}
		if !strings.Contains(rows[y][:6], "#") {
			t.Errorf("line on row %d has no S stroke to meet", y)
		}
	}
}

func TestPickMarkSize(t *testing.T) {
	cases := map[int]markSize{
		80:                          markFull,
		markWidth(markFull):         markFull,
		markWidth(markFull) - 1:     markLettered,
		markWidth(markLettered):     markLettered,
		markWidth(markLettered) - 1: markLine,
		10:                          markLine,
	}
	for width, want := range cases {
		if got := pickMarkSize(width); got != want {
			t.Errorf("pickMarkSize(%d) = %d, want %d", width, got, want)
		}
	}
}

func TestBlendLabEndpoints(t *testing.T) {
	if got := blendLab(markFrom.Dark, markTo.Dark, 0); !strings.EqualFold(got, markFrom.Dark) {
		t.Errorf("t=0 gave %s, want %s", got, markFrom.Dark)
	}
	if got := blendLab(markFrom.Dark, markTo.Dark, 1); !strings.EqualFold(got, markTo.Dark) {
		t.Errorf("t=1 gave %s, want %s", got, markTo.Dark)
	}
}

func TestWelcomeUsesWordmarkWhenItFits(t *testing.T) {
	m := newTestModel(t) // 110×34
	signature := strings.TrimSpace(strings.Split(ansi.Strip(renderMark(markLettered, false)), "\n")[1])
	if !strings.Contains(view(m), signature) {
		t.Fatalf("roomy terminal should show the lettered wordmark:\n%s", view(m))
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	v := view(m)
	if strings.Contains(v, signature) || !strings.Contains(v, "SpinUI") {
		t.Fatalf("short terminal should fall back to the one-line mark:\n%s", v)
	}
}

func TestMCPToolApproval(t *testing.T) {
	m := newTestModel(t)
	req := &approvalRequest{kind: approveTool, server: "github", tool: "create_issue", summary: "Create a new issue in a GitHub repository.",
		args: `{"title":"Bug in login","labels":["bug","p1"],"max_results":8}`, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	v := view(m)
	// Short: the tool, what it does and the keys. The JSON stays folded.
	for _, want := range []string{"Use create_issue?", "github MCP", "Create a new issue in a GitHub repository.",
		"a always (this session)", "j show JSON"} {
		if !strings.Contains(v, want) {
			t.Fatalf("tool approval lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, `"title"`) {
		t.Fatalf("tool approval shows the JSON before j:\n%s", v)
	}
	// j opens the arguments as JSON, in the order the model wrote them.
	m.Update(key("j"))
	v = view(m)
	title, labels := strings.Index(v, `"title": "Bug in login"`), strings.Index(v, `"labels": [`)
	if title < 0 || labels < 0 || labels < title || !strings.Contains(v, "j hide JSON") {
		t.Fatalf("j should show the JSON in order:\n%s", v)
	}
	m.Update(key("j"))
	if v = view(m); strings.Contains(v, `"title"`) {
		t.Fatalf("j again should fold the JSON:\n%s", v)
	}
	m.Update(key("a"))
	if r := <-req.resp; !r.approved || r.args != "always" {
		t.Fatalf("a should allow for the session: %+v", r)
	}

	req2 := &approvalRequest{kind: approveTool, server: "github", tool: "delete_repo", args: `{}`, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req2})
	m.Update(key("n"))
	if r := <-req2.resp; r.approved {
		t.Fatal("n should deny")
	}
}

// The box's height comes from wrappedRows, so it must agree with how the
// textarea itself wraps, or rows would be cut off or left blank.
func TestWrappedRowsMatchTheTextarea(t *testing.T) {
	texts := []string{
		"",
		"short",
		"exactly twenty chars",
		"Please make the explorer panel resizable and remember its width between visits",
		"averyveryverylongwordwithoutanyspacesatallthatkeepsgoingpasttheedge",
		"two\nlines and then a third that wraps around because it is long enough\nend",
		"trailing spaces    ",
		"wide 漢字漢字漢字漢字漢字漢字 characters mixed in",
		strings.Repeat("word ", 40),
	}
	for _, width := range []int{9, 20, 33, 104} {
		for _, text := range texts {
			ta := textarea.New()
			ta.Prompt, ta.ShowLineNumbers, ta.CharLimit = "", false, 0
			ta.EndOfBufferCharacter = '~'
			ta.SetWidth(width)
			ta.SetHeight(60)
			ta.Focus()
			ta.SetValue(text)
			rendered := 0
			for _, line := range strings.Split(ansi.Strip(ta.View()), "\n") {
				if strings.HasPrefix(line, "~") {
					break
				}
				rendered++
			}
			if got := wrappedRows(text, width); got != rendered {
				t.Errorf("width %d, %q: wrappedRows = %d, the textarea draws %d", width, text, got, rendered)
			}
		}
	}
}

func typeText(m *model, text string) {
	for _, word := range strings.SplitAfter(text, " ") {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(word)})
	}
}

// inputLines is the text box as drawn: the rows between its borders.
func inputLines(m *model) []string {
	box := ansi.Strip(m.inputView())
	lines := strings.Split(box, "\n")
	return lines[1 : len(lines)-1]
}

func TestTheInputBoxGrowsAsTheMessageWraps(t *testing.T) {
	m := newTestModel(t)
	height := lipgloss.Height(m.View())
	msg := "Please make the explorer panel resizable and remember its width between visits, " +
		"then collapse every folder by default so a big repository opens tidy, and add a " +
		"button to collapse them all again. Elx30f"
	typeText(m, msg)
	rows := inputLines(m)
	if len(rows) < 2 || !strings.Contains(rows[0], "Please make the explorer") ||
		!strings.Contains(rows[len(rows)-1], "Elx30f") {
		t.Fatalf("the box should show the whole message from its first word:\n%s", strings.Join(rows, "\n"))
	}
	if v := view(m); !strings.Contains(v, "Please make the explorer") || lipgloss.Height(m.View()) != height {
		t.Fatalf("the screen should keep its height (%d) with a taller box:\n%s", height, v)
	}

	// Past inputMaxRows the box stops growing and scrolls; once the text is
	// short again, its start shows again.
	typeText(m, strings.Repeat("more text to overflow the box ", 40))
	if n := len(inputLines(m)); n != inputMaxRows {
		t.Fatalf("an overflowing box has %d rows, want %d", n, inputMaxRows)
	}
	for len([]rune(m.input.Value())) > 60 {
		m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	if rows := inputLines(m); !strings.Contains(rows[0], "Please make the explorer") {
		t.Fatalf("after deleting, the box should show the start again:\n%s", strings.Join(rows, "\n"))
	}
}

func runningModel(t *testing.T) (*model, *bool) {
	m := newTestModel(t)
	cancelled := false
	m.running, m.runStarted = true, time.Now()
	m.cancel = func() { cancelled = true }
	return m, &cancelled
}

func TestQueuedMessagesShowAboveTheBox(t *testing.T) {
	m, _ := runningModel(t)
	for _, text := range []string{"also add a README", "and a licence"} {
		m.input.SetValue(text)
		m.Update(key("enter"))
	}
	v := view(m)
	for _, want := range []string{"Queued  › also add a README", "› and a licence", "2 queued", "esc stop"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}

	// ↑ on the empty box takes the last one back to edit.
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.input.Value() != "and a licence" || len(m.queue) != 1 {
		t.Fatalf("↑ should edit the last queued message: box %q, queue %v", m.input.Value(), m.queue)
	}
}

func TestEscStopsTheTaskAndKeepsTheQueue(t *testing.T) {
	m, cancelled := runningModel(t)
	m.queue = []string{"first follow-up", "second follow-up"}

	m.Update(key("esc"))
	if !*cancelled || !m.stopping || !strings.Contains(view(m), "Stopping…") {
		t.Fatalf("esc should stop the task (cancelled %v, stopping %v)", *cancelled, m.stopping)
	}
	m.Update(runDoneMsg{run: m.runID, err: context.Canceled})
	if m.running || len(m.queue) != 0 {
		t.Fatalf("a stopped task must not send the queue: running %v, queue %v", m.running, m.queue)
	}
	if got := m.input.Value(); got != "first follow-up\n\nsecond follow-up" {
		t.Fatalf("the queued messages should be back in the box, got %q", got)
	}
	if v := view(m); !strings.Contains(v, "Stopped.") || !strings.Contains(v, "2 queued messages are back in the box") {
		t.Fatalf("view:\n%s", v)
	}
}

func TestCtrlCStopsThenNeedsTwoPressesToQuit(t *testing.T) {
	m, cancelled := runningModel(t)
	ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}
	m.Update(ctrlC)
	if !*cancelled || m.quitting {
		t.Fatal("ctrl+c during a task should stop it, not quit")
	}
	m.Update(runDoneMsg{run: m.runID, err: context.Canceled})

	if _, cmd := m.Update(ctrlC); m.quitting || cmd == nil || !strings.Contains(view(m), "Press Ctrl+C again to quit") {
		t.Fatalf("one ctrl+c on an idle, empty box should only warn (quitting %v)", m.quitting)
	}
	m.Update(ctrlC)
	if !m.quitting {
		t.Fatal("a second ctrl+c should quit")
	}
}

func TestModifiedEnterKeysMakeNewLines(t *testing.T) {
	for _, c := range []struct {
		seq  string
		want tea.Msg
	}{
		{"\x1b[27;2;13~", newlineMsg{}}, // Shift+Enter, modifyOtherKeys
		{"\x1b[27;5;13~", newlineMsg{}}, // Ctrl+Enter
		{"\x1b[13;2u", newlineMsg{}},    // Shift+Enter, CSI u
		{"\x1b[13;1u", tea.KeyMsg{Type: tea.KeyEnter}},
		{"\x1b[27;2;32~", tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}}, // Shift+Space still types a space
		{"\x1b[27;2;9~", tea.KeyMsg{Type: tea.KeyShiftTab}},
		{"\x1b[27;6;65~", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}}},
	} {
		got, ok := modifiedKey([]byte(c.seq))
		if !ok || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%q: got %#v (%v), want %#v", c.seq, got, ok, c.want)
		}
	}
	if _, ok := modifiedKey([]byte("\x1b[1;5A")); ok {
		t.Error("an ordinary key sequence should be left alone")
	}

	m := newTestModel(t)
	typeText(m, "first line")
	m.Update(newlineMsg{})
	typeText(m, "second line")
	if got := m.input.Value(); got != "first line\nsecond line" || len(m.blocks) != 0 {
		t.Fatalf("Shift+Enter should add a line, not send: box %q, %d blocks", got, len(m.blocks))
	}
	if rows := inputLines(m); len(rows) != 2 {
		t.Fatalf("the box should show both lines:\n%s", strings.Join(rows, "\n"))
	}
}

func TestBackslashEnterMakesANewLine(t *testing.T) {
	m := newTestModel(t)
	typeText(m, `one\`)
	m.Update(key("enter"))
	typeText(m, "two")
	if got := m.input.Value(); got != "one\ntwo" || len(m.blocks) != 0 {
		t.Fatalf(`\ then Enter should add a line: box %q, %d blocks`, got, len(m.blocks))
	}
	if !strings.Contains(view(m), `shift+enter or \ enter: new line`) {
		t.Errorf("the status bar should say how to add a line:\n%s", view(m))
	}
	// A backslash elsewhere in the line doesn't stop Enter sending (queued
	// here, behind a running task, so no model is called).
	m.running = true
	m.input.SetValue(`C:\path ok`)
	m.Update(key("enter"))
	if m.input.Value() != "" || len(m.queue) != 1 || m.queue[0] != `C:\path ok` {
		t.Fatalf("Enter after ordinary text should send: box %q, queue %q", m.input.Value(), m.queue)
	}
}

func TestSettingsChangesAlwaysAsk(t *testing.T) {
	m := newTestModel(t)
	m.autoApprove.Store(true) // even with /auto on
	out := m.out.(*fakeSender)
	handler := m.approvalHandler()
	args := `{"action":"add","name":"github","command":"npx","args":["-y","@modelcontextprotocol/server-github"],"env":{"GITHUB_PERSONAL_ACCESS_TOKEN":"ghp_abcdefghijklmnop1234"}}`

	done := make(chan bool, 1)
	go func() {
		ok, _, _ := handler(context.Background(), "spinui_mcp", args)
		done <- ok
	}()
	select {
	case msg := <-out.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("a settings change should ask, even with auto-approve on")
	}
	v := view(m)
	for _, want := range []string{"Add MCP server github?", "changes SpinUI's settings", "runs npx -y @modelcontextprotocol/server-github", "GITHUB_PERSONAL_ACCESS_TOKEN=ghp_…34", "y allow", "n deny"} {
		if !strings.Contains(v, want) {
			t.Errorf("the card lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "abcdefghijklmnop") {
		t.Error("the token must be masked")
	}
	m.Update(key("y"))
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("y should allow it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler never returned")
	}

	// Listing doesn't ask.
	if ok, _, _ := handler(context.Background(), "spinui_mcp", `{"action":"list"}`); !ok {
		t.Fatal("listing should not need approval")
	}
}

// /auto skips the approval card, except for a command SpinUI's checker can't
// vouch for: that one still asks, and the card says why.
func TestAutoStillAsksAboutUncheckedCommands(t *testing.T) {
	m := newTestModel(t)
	m.autoApprove.Store(true)
	out := m.out.(*fakeSender)
	handler := m.approvalHandler()

	if ok, _, _ := handler(context.Background(), "run_command", `{"command":"go build ./..."}`); !ok {
		t.Fatal("/auto should run a command the checker understands")
	}

	done := make(chan bool, 1)
	go func() {
		ok, _, _ := handler(context.Background(), "run_command", `{"command":"brew install jq"}`)
		done <- ok
	}()
	select {
	case msg := <-out.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("an unchecked command should ask, even with /auto on")
	}
	v := view(m)
	for _, want := range []string{"Run this command?", "brew install jq", "SpinUI asks because it uses brew, which SpinUI can't check", "(even with /auto on)"} {
		if !strings.Contains(strings.Join(strings.Fields(v), " "), want) {
			t.Errorf("the card lacks %q:\n%s", want, v)
		}
	}
	m.Update(key("y"))
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("y should run it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler never returned")
	}
}

// A command the checker flags asks even with /auto on, so its card doesn't
// offer "a, always (this session)": a turns /auto on, which is on already and
// doesn't cover it, so the next one like it would ask again. With /auto off,
// a still turns it on.
func TestFlaggedCommandCardOffersAlwaysOnlyWhenItHelps(t *testing.T) {
	m := newTestModel(t)
	m.autoApprove.Store(true)
	out := m.out.(*fakeSender)
	handler := m.approvalHandler()

	done := make(chan bool, 1)
	go func() {
		ok, _, _ := handler(context.Background(), "run_command", `{"command":"brew install jq"}`)
		done <- ok
	}()
	select {
	case msg := <-out.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("a flagged command should ask, even with /auto on")
	}
	if v := squash(view(m)); strings.Contains(v, "always (this session)") || !strings.Contains(v, "(even with /auto on)") {
		t.Fatalf("with /auto on, the flagged command's card should not offer always:\n%s", v)
	}
	m.Update(key("a"))
	select {
	case ok := <-done:
		t.Fatalf("a answered the card (%v) though it isn't offered", ok)
	case <-time.After(100 * time.Millisecond):
	}
	m.Update(key("y"))
	if ok := <-done; !ok {
		t.Fatal("y should run it")
	}

	m.autoApprove.Store(false)
	go func() {
		ok, _, _ := handler(context.Background(), "run_command", `{"command":"brew install jq"}`)
		done <- ok
	}()
	select {
	case msg := <-out.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("a flagged command should ask")
	}
	if v := squash(view(m)); !strings.Contains(v, "always (this session)") {
		t.Fatalf("with /auto off, the card should offer always:\n%s", v)
	}
	m.Update(key("a"))
	if ok := <-done; !ok || !m.autoApprove.Load() {
		t.Fatalf("a should run it and turn /auto on (ran %v, auto %v)", ok, m.autoApprove.Load())
	}
}

// /memory lists commands and notes with numbers, /remember adds the user's
// own note, and /forget removes one by its number.
func TestMemoryCommands(t *testing.T) {
	m := newTestModel(t)
	store, err := m.sess.Registry.MemoryStoreFor(m.sess.Project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordCommand(memory.Lesson{Key: "command:test", Command: "go test ./...", Text: "Run the tests: `go test ./...`", Tags: []string{"test"}}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordCommand(memory.Lesson{Key: "command:test", Command: "go test ./...", Text: "Run the tests: `go test ./...`", Tags: []string{"test"}}, true); err != nil {
		t.Fatal(err)
	}
	_ = store.Add(memory.Lesson{Kind: "gotcha", Text: "Port 5173 is taken by the docs site; use 5174.", Source: memory.SourceAgent})

	m.input.SetValue("/remember Use pnpm, not npm.")
	m.Update(key("enter"))
	m.input.SetValue("/remember key ghp_abcdefghijklmnopqrstuvwxyz0123")
	m.Update(key("enter"))
	m.input.SetValue("/memory")
	m.Update(key("enter"))

	v := strings.Join(strings.Fields(view(m)), " ")
	for _, want := range []string{
		"Remembered. The agent will follow this in every run here.",
		"That looks like a credential",
		"Project memory · 1 command · 2 notes",
		"1. Tests — go test ./... · worked 2×",
		"2. Preference — Use pnpm, not npm. · by you",
		"3. Gotcha — Port 5173 is taken by the docs site; use 5174. · by the agent",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}

	m.input.SetValue("/forget 3")
	m.Update(key("enter"))
	if v := strings.Join(strings.Fields(view(m)), " "); !strings.Contains(v, "Forgot: Port 5173") {
		t.Fatalf("forget not confirmed:\n%s", v)
	}
	again, _ := m.sess.Registry.MemoryStoreFor(m.sess.Project)
	for _, l := range again.All() {
		if strings.Contains(l.Text, "5173") {
			t.Fatal("the note is still saved")
		}
	}
}

// A turn that changed a page ends with a Preview line: the project's page on
// a local port, the same address turn after turn, and a click on it opens the
// browser. There was no way to open what the agent made from the CLI.
func TestTurnThatChangedAPageEndsWithAPreviewLink(t *testing.T) {
	m := newTestModel(t)
	t.Cleanup(m.stopPreviews)
	var opened []string
	m.opts.OpenURL = func(u string) bool { opened = append(opened, u); return true }
	if err := os.WriteFile(filepath.Join(m.sess.Dir, "index.html"), []byte("<h1>Victor's CV</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	turn := func(path string) {
		t.Helper()
		m.runID++
		m.running = true
		m.turnFiles = nil
		event(m, agent.Event{Type: "tool_call", Name: "edit_file", Args: `{"path":"` + path + `"}`})
		event(m, agent.Event{Type: "tool_result", Name: "edit_file", Path: path, Change: "modified", LinesAdded: 1, LinesRemoved: 1})
		m.Update(runDoneMsg{run: m.runID, answer: "Restyled it."})
	}
	turn("css/skin.css")

	v := squash(view(m))
	link := regexp.MustCompile(`Preview (http://127\.0\.0\.1:\d+/index\.html) click to open`).FindStringSubmatch(v)
	if link == nil {
		t.Fatalf("the turn doesn't end with a Preview link:\n%s", v)
	}
	res, err := http.Get(link[1])
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "Victor's CV") {
		t.Fatalf("the link serves %d %q, want the page", res.StatusCode, body)
	}

	// Click the address where the screen shows it.
	header := lipgloss.Height(m.headerView())
	clicked := false
	for i, line := range m.lines {
		plain := ansi.Strip(line)
		at := strings.Index(plain, link[1])
		if at < 0 || i < m.vp.YOffset || i >= m.vp.YOffset+m.vp.Height {
			continue
		}
		x := ansi.StringWidth(plain[:at]) + 3
		m.Update(tea.MouseMsg{X: x, Y: header + i - m.vp.YOffset, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		clicked = true
		break
	}
	if !clicked {
		t.Fatal("the Preview line isn't on screen")
	}
	if len(opened) != 1 || opened[0] != link[1] {
		t.Fatalf("clicking the link opened %v, want %s", opened, link[1])
	}

	// The next turn shows the same address.
	turn("index.html")
	if n := strings.Count(squash(view(m)), link[1]); n != 2 {
		t.Fatalf("the second turn's link differs from the first (%d of %s on screen)", n, link[1])
	}
}

// A turn that changed no page file, in a folder with no page, has no
// Preview line.
func TestTurnWithoutAPageHasNoPreviewLink(t *testing.T) {
	m := newTestModel(t)
	t.Cleanup(m.stopPreviews)
	m.runID, m.running = 1, true
	event(m, agent.Event{Type: "tool_call", Name: "edit_file", Args: `{"path":"main.go"}`})
	event(m, agent.Event{Type: "tool_result", Name: "edit_file", Path: "main.go", Change: "modified", LinesAdded: 1})
	m.Update(runDoneMsg{run: m.runID, answer: "Fixed it."})
	// The header shows the test's folder, whose name says Preview: look for the line.
	if v := squash(view(m)); strings.Contains(v, "↗ Preview") || strings.Contains(v, "click to open") {
		t.Fatalf("a Go change shouldn't get a Preview line:\n%s", v)
	}
}
