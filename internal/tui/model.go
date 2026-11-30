package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
	"spinui/internal/llm"
	"spinui/internal/localrun"
	"spinui/internal/mcp"
	"spinui/internal/skills"
	"spinui/internal/tools"
)

// Options are hooks the command line provides.
type Options struct {
	Version string
	// OpenInBrowser shows the folder in the browser IDE (/open).
	OpenInBrowser func(dir string) error
	// Restart switches to the spinui now on disk (/restart), handing over the
	// conversation saved in conversationFile. The TUI quits right after.
	Restart func(conversationFile string)
	// Resumed is the conversation carried over from before a restart.
	Resumed []llm.Message
}

// ── Messages ────────────────────────────────────────────────────────────────

type agentEventMsg struct {
	run int
	ev  agent.Event
}

type runDoneMsg struct {
	run    int
	answer string
	err    error
}

type approvalMsg struct{ req *approvalRequest }

type frameMsg struct{}

// sender is the slice of *tea.Program the agent goroutine needs; tests swap
// in a fake.
type sender interface{ Send(tea.Msg) }

// ── Approvals ───────────────────────────────────────────────────────────────

type approvalKind int

const (
	approveCommand approvalKind = iota
	approvePlan
	approveQuestion
	approveTool // an MCP tool from a server the user has not trusted
)

type approvalRequest struct {
	kind      approvalKind
	args      string
	server    string // approveTool
	tool      string // approveTool
	command   string
	cwd       string
	plan      string
	questions []tools.AskUserQuestion
	resp      chan approvalResponse
}

type approvalResponse struct {
	approved bool
	args     string
}

// inputMode says what the text box is for right now.
type inputMode int

const (
	modePrompt    inputMode = iota // a message to the agent
	modeEditCmd                    // editing a command before running it
	modePlanNotes                  // what should change in the plan
	modeAnswer                     // answering an ask_user question
)

// ── Model ───────────────────────────────────────────────────────────────────

type model struct {
	sess *localrun.Session
	opts Options
	out  sender
	r    *renderer

	width, height int
	vp            viewport.Model
	input         textarea.Model
	spin          spinner.Model

	blocks    []*block
	streaming *block // assistant text arriving now
	thinking  *block // reasoning arriving now
	sawText   bool   // this run produced assistant text

	running    bool
	runID      int
	cancel     context.CancelFunc
	runStarted time.Time
	step       int
	activity   string
	queue      []string
	frameDue   bool

	tokens int
	cost   float64

	pending      *approvalRequest
	mode         inputMode
	answers      []tools.AskUserAnswer
	autoApprove  atomic.Bool
	approvedPlan atomic.Value // string: the plan the user approved
	allowedTools sync.Map     // MCP tool name → true: "always" for this session

	marks map[markSize]string // rendered wordmark per size

	history    []string
	historyPos int
	draft      string
	quitting   bool

	notifiedInstalled bool // told the user a newer spinui was installed
}

func newModel(sess *localrun.Session, opts Options, dark bool) *model {
	ta := textarea.New()
	ta.Placeholder = "Ask SpinUI to build, fix or explain something…"
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.CharLimit = 0
	ta.SetHeight(1)
	ta.KeyMap.InsertNewline.SetKeys("alt+enter", "ctrl+j")
	focused, blurred := textarea.DefaultStyles()
	focused.CursorLine = lipgloss.NewStyle().Foreground(cText)
	focused.Text = lipgloss.NewStyle().Foreground(cText)
	focused.Placeholder = lipgloss.NewStyle().Foreground(cFaint)
	blurred.Placeholder = lipgloss.NewStyle().Foreground(cFaint)
	blurred.Text = lipgloss.NewStyle().Foreground(cMuted)
	ta.FocusedStyle, ta.BlurredStyle = focused, blurred
	ta.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(cAccent)

	m := &model{
		sess:  sess,
		opts:  opts,
		r:     &renderer{dark: dark},
		vp:    viewport.New(80, 20),
		input: ta,
		spin:  sp,
	}
	m.approvedPlan.Store("")
	if len(opts.Resumed) > 0 {
		for _, msg := range opts.Resumed {
			switch msg.Role {
			case "user":
				m.push(&block{kind: kindUser, text: llm.MessageString(msg)})
			case "assistant":
				m.push(&block{kind: kindAssistant, text: llm.MessageString(msg)})
			}
		}
		m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("↻ Restarted on spinui %s. Your conversation continues.", opts.Version)})
	}
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, startupUpdateCheck(m.opts.Version), watchInstalled())
}

// ── Update ──────────────────────────────────────────────────────────────────

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.refresh()
		return m, nil

	case tea.KeyMsg:
		if cmd, handled := m.handleKey(msg); handled {
			return m, cmd
		}

	case tea.MouseMsg:
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd

	case updateStatusMsg:
		m.showUpdateStatus(msg)
		m.refresh()
		return m, nil

	case updateInstalledMsg:
		m.showUpdateInstalled(msg)
		m.refresh()
		return m, nil

	case installedCheckMsg:
		if m.noticeInstalled() {
			m.refresh()
		}
		return m, watchInstalled()

	case spinner.TickMsg:
		if !m.running {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case frameMsg:
		m.frameDue = false
		m.refresh()
		return m, nil

	case agentEventMsg:
		if msg.run != m.runID {
			return m, nil
		}
		m.applyEvent(msg.ev)
		return m, m.scheduleFrame()

	case approvalMsg:
		m.beginApproval(msg.req)
		m.refresh()
		return m, nil

	case runDoneMsg:
		if msg.run != m.runID {
			return m, nil
		}
		return m, m.finishRun(msg)
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	cmds = append(cmds, cmd)
	m.fitInput()
	return m, tea.Batch(cmds...)
}

// scheduleFrame coalesces streaming updates into ~30 redraws a second, so a
// fast token stream does not re-render markdown on every token.
func (m *model) scheduleFrame() tea.Cmd {
	if m.frameDue {
		return nil
	}
	m.frameDue = true
	return tea.Tick(33*time.Millisecond, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m *model) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	key := msg.String()

	switch key {
	case "ctrl+c":
		if m.pending != nil {
			m.resolve(false, "")
			if m.cancel != nil {
				m.cancel()
			}
			return nil, true
		}
		if m.running {
			if m.cancel != nil {
				m.cancel()
			}
			m.activity = "Stopping…"
			return nil, true
		}
		if strings.TrimSpace(m.input.Value()) != "" {
			m.input.Reset()
			m.fitInput()
			return nil, true
		}
		m.quitting = true
		return tea.Quit, true
	case "ctrl+d":
		if !m.running && m.input.Value() == "" {
			m.quitting = true
			return tea.Quit, true
		}
	case "pgup":
		m.vp.HalfPageUp()
		return nil, true
	case "pgdown":
		m.vp.HalfPageDown()
		return nil, true
	}

	// Approval choices are single keys while the text box is not in use.
	if m.pending != nil && m.mode == modePrompt {
		return m.approvalKey(key), true
	}

	switch key {
	case "esc":
		if m.pending != nil {
			switch m.mode {
			case modeEditCmd, modePlanNotes:
				m.mode = modePrompt
				m.input.Reset()
				m.input.Blur()
				m.refresh()
				return nil, true
			case modeAnswer:
				m.resolve(false, "")
				return nil, true
			}
		}
		return nil, true
	case "enter":
		return m.submit(), true
	case "up":
		if m.mode == modePrompt && !strings.Contains(m.input.Value(), "\n") && len(m.history) > 0 {
			if m.historyPos == len(m.history) {
				m.draft = m.input.Value()
			}
			if m.historyPos > 0 {
				m.historyPos--
			}
			m.input.SetValue(m.history[m.historyPos])
			m.input.CursorEnd()
			return nil, true
		}
	case "down":
		if m.mode == modePrompt && !strings.Contains(m.input.Value(), "\n") && m.historyPos < len(m.history) {
			m.historyPos++
			if m.historyPos == len(m.history) {
				m.input.SetValue(m.draft)
			} else {
				m.input.SetValue(m.history[m.historyPos])
			}
			m.input.CursorEnd()
			return nil, true
		}
	}
	return nil, false
}

// submit acts on Enter according to what the text box is for.
func (m *model) submit() tea.Cmd {
	text := strings.TrimSpace(m.input.Value())

	switch m.mode {
	case modeEditCmd:
		if text == "" {
			return nil
		}
		m.input.Reset()
		m.resolve(true, localrun.RebuildCommandArgs(text, m.pending.cwd))
		return nil
	case modePlanNotes:
		m.input.Reset()
		plan := m.pending.plan
		if text != "" {
			plan += "\n\n## User-requested changes\n" + text
			m.push(&block{kind: kindUser, text: text})
		}
		m.resolve(false, localrun.RebuildPlanArgs(plan))
		return nil
	case modeAnswer:
		m.input.Reset()
		m.answerQuestion(text)
		return nil
	}

	if text == "" {
		return nil
	}
	m.input.Reset()
	m.fitInput()
	m.history = append(m.history, text)
	m.historyPos = len(m.history)
	m.draft = ""

	if strings.HasPrefix(text, "/") {
		return m.command(text)
	}
	if m.running {
		m.queue = append(m.queue, text)
		m.push(&block{kind: kindNotice, text: "Queued — sends when the current task finishes: " + oneLine(text, 80)})
		m.refresh()
		return nil
	}
	return m.startRun(text)
}

// ── Running the agent ───────────────────────────────────────────────────────

func (m *model) startRun(task string) tea.Cmd {
	m.push(&block{kind: kindUser, text: task})
	m.runID++
	run := m.runID
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.runStarted = time.Now()
	m.step = 0
	m.activity = "Thinking…"
	m.streaming, m.thinking, m.sawText = nil, nil, false
	m.refresh()

	out := m.out
	onEvent := func(e agent.Event) bool {
		if out != nil {
			out.Send(agentEventMsg{run: run, ev: e})
		}
		return ctx.Err() == nil
	}
	approve := m.approvalHandler()
	sess := m.sess

	go func() {
		answer, err := sess.Run(ctx, task, onEvent, approve)
		if out != nil {
			out.Send(runDoneMsg{run: run, answer: answer, err: err})
		}
	}()
	return m.spin.Tick
}

func (m *model) finishRun(msg runDoneMsg) tea.Cmd {
	m.endStreams()
	if m.pending != nil {
		m.resolve(false, "")
	}
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.push(&block{kind: kindNotice, tone: "warn", text: "Stopped."})
	case msg.err != nil:
		m.push(&block{kind: kindError, text: msg.err.Error()})
	case !m.sawText && strings.TrimSpace(msg.answer) != "":
		m.push(&block{kind: kindAssistant, text: msg.answer})
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.running, m.cancel, m.activity = false, nil, ""
	m.refresh()

	if len(m.queue) > 0 {
		next := m.queue[0]
		m.queue = m.queue[1:]
		return m.startRun(next)
	}
	return nil
}

// applyEvent folds one agent event into the transcript.
func (m *model) applyEvent(e agent.Event) {
	switch e.Type {
	case "step":
		m.step = e.Step
		m.endStreams()
	case "token":
		if m.thinking != nil {
			m.thinking.done = true
			m.thinking.invalidate()
			m.thinking = nil
		}
		if m.streaming == nil {
			if strings.TrimSpace(e.Content) == "" {
				return
			}
			m.streaming = m.push(&block{kind: kindAssistant})
		}
		m.streaming.text += e.Content
		m.streaming.invalidate()
		m.sawText = true
		m.activity = "Writing…"
	case "reasoning":
		if m.thinking == nil {
			m.thinking = m.push(&block{kind: kindReasoning})
		}
		m.thinking.text += e.Content
		m.thinking.invalidate()
		m.activity = "Thinking…"
	case "tool_call":
		m.endStreams()
		m.push(&block{kind: kindTool, tool: e.Name, detail: toolDetail(e.Name, e.Args), started: time.Now()})
		m.activity = toolLabel(e.Name) + " " + oneLine(toolDetail(e.Name, e.Args), 40)
	case "tool_result":
		b := m.lastRunningTool(e.Name)
		if b == nil {
			b = m.push(&block{kind: kindTool, tool: e.Name, detail: toolDetail(e.Name, e.Args)})
		}
		b.duration = time.Since(b.started)
		b.added, b.removed, b.change = e.LinesAdded, e.LinesRemoved, e.Change
		switch {
		case strings.Contains(e.Error, "cancelled by user"), strings.Contains(e.Error, "dismissed"), strings.Contains(e.Error, "declined"):
			b.status = toolSkipped
		case e.Error != "":
			b.status = toolFailed
			b.output = e.Error
		default:
			b.status = toolOK
			if e.Name == "run_command" {
				b.output = e.Output
			}
		}
		b.invalidate()
		m.activity = "Thinking…"
	case "git_commit":
		m.push(&block{kind: kindNotice, text: "Committed " + shortHash(e.Output) + " in " + e.Name})
	case "test":
		m.push(&block{kind: kindNotice, tone: "ok", text: "Tests passed — " + e.Content})
	case "test_failure":
		text := "Tests failed — " + e.Content
		if e.RolledBack {
			text += " (changes rolled back)"
		}
		m.push(&block{kind: kindNotice, tone: "warn", text: text})
	case "retry":
		m.push(&block{kind: kindNotice, tone: "warn", text: e.Content})
	case "failover":
		m.push(&block{kind: kindNotice, tone: "warn", text: fmt.Sprintf("Switched from %s to %s", e.Content, e.Args)})
	case "budget", "notice":
		m.push(&block{kind: kindNotice, tone: "warn", text: e.Content})
	case "continue":
		m.endStreams()
		m.push(&block{kind: kindNotice, text: "↻ " + e.Content})
	case "usage":
		m.tokens += e.TotalTokens
		m.cost += e.CostUSD
	case "error":
		m.push(&block{kind: kindError, text: e.Error})
	case "done":
		if e.Partial {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Reached the step limit — send “continue” to keep going."})
		}
	}
}

func (m *model) endStreams() {
	if m.thinking != nil {
		m.thinking.done = true
		m.thinking.invalidate()
		m.thinking = nil
	}
	m.streaming = nil
}

func (m *model) lastRunningTool(name string) *block {
	for i := len(m.blocks) - 1; i >= 0; i-- {
		b := m.blocks[i]
		if b.kind == kindTool && b.tool == name && b.status == toolRunning {
			return b
		}
	}
	return nil
}

func (m *model) push(b *block) *block {
	b.dirty = true
	m.blocks = append(m.blocks, b)
	return b
}

// ── Approvals ───────────────────────────────────────────────────────────────

// approvalHandler runs on the agent's goroutine: it hands each request to the
// UI and blocks until the user answers or the run is cancelled.
func (m *model) approvalHandler() agent.ApprovalHandler {
	return func(ctx context.Context, toolName, args string) (bool, string, error) {
		var req *approvalRequest
		switch toolName {
		case "run_command":
			if m.autoApprove.Load() {
				return true, args, nil
			}
			command, cwd := localrun.CommandArgs(args)
			req = &approvalRequest{kind: approveCommand, command: command, cwd: cwd}
		case "manage_plan":
			if !localrun.IsPlanSet(args) {
				return true, args, nil
			}
			plan := localrun.PlanContent(args)
			if approved, _ := m.approvedPlan.Load().(string); approved != "" && isProgressUpdate(approved, plan) {
				m.approvedPlan.Store(plan)
				return true, args, nil
			}
			req = &approvalRequest{kind: approvePlan, plan: plan}
		case "ask_user":
			payload, err := tools.ParseAskUserArgsJSON(args)
			if err != nil || len(payload.Questions) == 0 {
				return false, args, nil
			}
			req = &approvalRequest{kind: approveQuestion, questions: payload.Questions}
		default:
			if !tools.ExternalNeedsApproval(toolName) {
				return true, args, nil
			}
			if m.autoApprove.Load() {
				return true, args, nil
			}
			if _, ok := m.allowedTools.Load(toolName); ok {
				return true, args, nil
			}
			server, tool := tools.DescribeExternal(toolName)
			req = &approvalRequest{kind: approveTool, server: server, tool: tool}
			req.args = args
			req.resp = make(chan approvalResponse, 1)
			if m.out == nil {
				return false, args, nil
			}
			m.out.Send(approvalMsg{req: req})
			select {
			case r := <-req.resp:
				if r.approved && r.args == "always" {
					m.allowedTools.Store(toolName, true)
				}
				return r.approved, args, nil
			case <-ctx.Done():
				return false, args, ctx.Err()
			}
		}

		req.args = args
		req.resp = make(chan approvalResponse, 1)
		if m.out == nil {
			return false, args, nil
		}
		m.out.Send(approvalMsg{req: req})
		select {
		case r := <-req.resp:
			if r.args == "" {
				r.args = args
			}
			if req.kind == approvePlan && r.approved {
				m.approvedPlan.Store(localrun.PlanContent(r.args))
			}
			return r.approved, r.args, nil
		case <-ctx.Done():
			return false, args, ctx.Err()
		}
	}
}

func (m *model) beginApproval(req *approvalRequest) {
	m.endStreams()
	m.pending = req
	m.mode = modePrompt
	m.answers = nil
	switch req.kind {
	case approveCommand, approveTool:
		m.activity = "Waiting for you"
		m.input.Blur()
	case approvePlan:
		m.push(&block{kind: kindPlan, text: req.plan})
		m.activity = "Waiting for you"
		m.input.Blur()
	case approveQuestion:
		m.mode = modeAnswer
		m.activity = "Waiting for your answer"
		m.input.Focus()
		m.input.Placeholder = "Type an answer, or the number of an option…"
	}
	m.fitInput()
}

func (m *model) approvalKey(key string) tea.Cmd {
	req := m.pending
	switch req.kind {
	case approveCommand:
		switch key {
		case "y", "enter":
			m.resolve(true, "")
		case "n", "esc":
			m.resolve(false, "")
		case "a":
			m.autoApprove.Store(true)
			m.push(&block{kind: kindNotice, tone: "warn", text: "Auto-approve is on for this session: commands run without asking. /auto turns it off."})
			m.resolve(true, "")
		case "e":
			m.mode = modeEditCmd
			m.input.SetValue(req.command)
			m.input.CursorEnd()
			m.input.Placeholder = "Edit the command, Enter to run it"
			m.fitInput()
			return m.input.Focus()
		}
	case approveTool:
		switch key {
		case "y", "enter":
			m.resolve(true, "")
		case "a":
			m.push(&block{kind: kindNotice, tone: "warn", text: fmt.Sprintf("%s from %s will run without asking for the rest of this session.", req.tool, req.server)})
			m.resolve(true, "always")
		case "n", "esc":
			m.resolve(false, "")
		}
	case approvePlan:
		switch key {
		case "y", "enter":
			m.resolve(true, localrun.RebuildPlanArgs(req.plan))
		case "n", "c":
			m.mode = modePlanNotes
			m.input.Placeholder = "What should change? Enter sends it back to the agent"
			m.fitInput()
			return m.input.Focus()
		case "esc":
			m.resolve(false, localrun.RebuildPlanArgs(req.plan))
		}
	}
	m.refresh()
	return nil
}

// answerQuestion records one ask_user answer and moves to the next question.
func (m *model) answerQuestion(text string) {
	req := m.pending
	q := req.questions[len(m.answers)]
	ans := tools.AskUserAnswer{QuestionID: q.ID}
	switch {
	case text == "":
		ans.Skipped = true
	default:
		if n := parseChoice(text, len(q.Options)); n > 0 {
			opt := q.Options[n-1]
			ans.OptionIDs = []string{opt.ID}
			ans.Labels = []string{opt.Label}
		} else {
			ans.OtherText = text
		}
	}
	m.answers = append(m.answers, ans)
	label := text
	if label == "" {
		label = "(skipped)"
	} else if len(ans.Labels) > 0 {
		label = ans.Labels[0]
	}
	m.push(&block{kind: kindUser, text: label})
	if len(m.answers) < len(req.questions) {
		m.refresh()
		return
	}
	m.resolve(true, tools.RebuildAskUserArgsJSON(req.questions, m.answers))
}

func parseChoice(text string, n int) int {
	var i int
	if _, err := fmt.Sscanf(strings.TrimSpace(text), "%d", &i); err == nil && i >= 1 && i <= n && fmt.Sprint(i) == strings.TrimSpace(text) {
		return i
	}
	return 0
}

// resolve answers the pending approval and returns the box to normal.
func (m *model) resolve(approved bool, args string) {
	if m.pending == nil {
		return
	}
	select {
	case m.pending.resp <- approvalResponse{approved: approved, args: args}:
	default:
	}
	m.pending = nil
	m.mode = modePrompt
	m.answers = nil
	m.input.Reset()
	m.input.Placeholder = "Ask SpinUI to build, fix or explain something…"
	m.input.Focus()
	if m.running {
		m.activity = "Thinking…"
	}
	m.fitInput()
	m.refresh()
}

var checkboxRE = regexp.MustCompile(`^\s*[-*]\s*\[[ xX]\]\s*(.+?)\s*$`)

// isProgressUpdate reports whether next only ticks checkboxes of approved:
// same steps, same wording. Anything else is a new plan and needs review.
func isProgressUpdate(approved, next string) bool {
	steps := func(s string) []string {
		var out []string
		for _, line := range strings.Split(s, "\n") {
			if m := checkboxRE.FindStringSubmatch(line); m != nil {
				out = append(out, strings.ToLower(m[1]))
			}
		}
		return out
	}
	a, b := steps(approved), steps(next)
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ── Slash commands ──────────────────────────────────────────────────────────

func (m *model) command(line string) tea.Cmd {
	fields := strings.Fields(line)
	name := strings.ToLower(fields[0])
	args := fields[1:]

	switch name {
	case "/help", "/?":
		m.push(&block{kind: kindAssistant, text: helpText})
	case "/clear", "/new":
		if m.running {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Wait for the current task to finish (or Ctrl+C) before clearing."})
			break
		}
		m.sess.Reset()
		m.blocks = nil
		m.tokens, m.cost = 0, 0
		m.approvedPlan.Store("")
	case "/model":
		m.modelCommand(args)
	case "/auto", "/yolo":
		on := !m.autoApprove.Load()
		m.autoApprove.Store(on)
		if on {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Auto-approve ON: shell commands run without asking. Use /auto again to turn it off."})
		} else {
			m.push(&block{kind: kindNotice, tone: "ok", text: "Auto-approve off: you will be asked before each command."})
		}
	case "/open":
		if m.opts.OpenInBrowser == nil {
			m.push(&block{kind: kindError, text: "Opening the browser IDE is not available here."})
		} else if err := m.opts.OpenInBrowser(m.sess.Dir); err != nil {
			m.push(&block{kind: kindError, text: err.Error()})
		} else {
			m.push(&block{kind: kindNotice, tone: "ok", text: "Opened this folder in the browser IDE."})
		}
	case "/mcp":
		m.push(&block{kind: kindAssistant, text: mcpSummary()})
	case "/skills":
		m.push(&block{kind: kindAssistant, text: skillsSummary(m.sess.Dir)})
	case "/update", "/upgrade":
		cmd := m.updateCommand(args)
		m.refresh()
		return cmd
	case "/restart":
		cmd := m.restartCommand()
		m.refresh()
		return cmd
	case "/cost", "/usage":
		m.push(&block{kind: kindNotice, text: fmt.Sprintf("This session: %s tokens · $%.4f", formatTokens(m.tokens), m.cost)})
	case "/quit", "/exit", "/q":
		m.quitting = true
		if m.cancel != nil {
			m.cancel()
		}
		return tea.Quit
	default:
		m.push(&block{kind: kindError, text: fmt.Sprintf("Unknown command %s — /help lists them.", name)})
	}
	m.refresh()
	return nil
}

func (m *model) modelCommand(args []string) {
	if len(args) == 0 {
		cfg := m.sess.Config()
		var b strings.Builder
		fmt.Fprintf(&b, "**Model:** `%s` · `%s`\n\n", cfg.Provider, cfg.Model)
		b.WriteString("Configured providers:\n\n")
		for _, p := range localrun.ConfiguredProviders() {
			if p.ID == llm.LocalProviderID {
				continue
			}
			fmt.Fprintf(&b, "- `%s` — %s (default `%s`)\n", p.ID, p.Name, p.DefaultModel)
		}
		if local := llm.LocalModels(context.Background()); len(local) > 0 {
			b.WriteString("\nLocal models (no key needed):\n\n")
			for _, lm := range local {
				note := ""
				if !lm.CanUseTools() {
					note = " — can't use tools"
				}
				fmt.Fprintf(&b, "- `local/%s` (%s)%s\n", lm.ID, lm.Server, note)
			}
		} else {
			b.WriteString("\nNo local models found. Start Ollama or LM Studio with a model, or set `LOCAL_BASE_URL`.\n")
		}
		b.WriteString("\nSwitch with `/model <provider> [model]`, e.g. `/model anthropic claude-opus-5-5` or `/model local/<model>`.")
		m.push(&block{kind: kindAssistant, text: b.String()})
		return
	}
	provider, model := args[0], ""
	if i := strings.Index(provider, "/"); i > 0 && len(args) == 1 {
		provider, model = provider[:i], provider[i+1:]
	}
	if len(args) > 1 {
		model = args[1]
	}
	if m.running {
		m.push(&block{kind: kindNotice, tone: "warn", text: "The model switches after the current task."})
	}
	if err := m.sess.SetModel(provider, model); err != nil {
		m.push(&block{kind: kindError, text: err.Error()})
		return
	}
	cfg := m.sess.Config()
	m.push(&block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("Now using %s · %s", cfg.Provider, cfg.Model)})
}

const helpText = `**Commands**

| | |
|---|---|
| ` + "`/model [provider] [model]`" + ` | show or switch the model |
| ` + "`/mcp`" + ` | MCP servers and their tools |
| ` + "`/skills`" + ` | installed skills |
| ` + "`/auto`" + ` | toggle running shell commands without asking |
| ` + "`/open`" + ` | open this folder in the browser IDE |
| ` + "`/cost`" + ` | tokens and spend so far |
| ` + "`/update`" + ` | check for a newer SpinUI (` + "`/update install`" + ` installs it) |
| ` + "`/restart`" + ` | switch to a newly installed SpinUI, keeping this conversation |
| ` + "`/clear`" + ` | start a fresh conversation |
| ` + "`/quit`" + ` | leave |

**Keys** — Enter send · Alt+Enter newline · ↑/↓ history · PgUp/PgDn or the mouse wheel scroll · Ctrl+C stop the task, clear the box, or quit.

Edits are committed to git in this folder as the agent works, so you can always inspect or undo them with git.`

// ── Layout and view ─────────────────────────────────────────────────────────

const (
	headerHeight = 2 // title + rule
	statusHeight = 1
)

func (m *model) contentWidth() int {
	w := m.width - 2
	if w > 120 {
		w = 120
	}
	if w < 30 {
		w = 30
	}
	return w
}

func (m *model) fitInput() {
	lines := m.input.LineCount()
	if lines < 1 {
		lines = 1
	}
	if lines > 8 {
		lines = 8
	}
	m.input.SetHeight(lines)
	m.layout()
}

func (m *model) layout() {
	if m.width == 0 {
		return
	}
	m.input.SetWidth(m.width - 6)
	panel := lipgloss.Height(m.panelView())
	inputBox := m.input.Height() + 2
	h := m.height - headerHeight - statusHeight - inputBox - panel
	if h < 3 {
		h = 3
	}
	m.vp.Width = m.width
	m.vp.Height = h
}

// refresh rebuilds the transcript from the block render caches and keeps the
// view pinned to the bottom when the user had not scrolled up.
func (m *model) refresh() {
	if m.width == 0 {
		return
	}
	atBottom := m.vp.AtBottom() || m.vp.TotalLineCount() <= m.vp.Height
	m.layout()

	width := m.contentWidth()
	var b strings.Builder
	if len(m.blocks) == 0 {
		b.WriteString(m.welcome(width))
	}
	var prev *block
	for _, blk := range m.blocks {
		if prev != nil {
			b.WriteString("\n")
			if !(isCompact(prev) && isCompact(blk)) {
				b.WriteString("\n")
			}
		}
		b.WriteString(indent(blk.render(m.r, width), 1))
		prev = blk
	}
	b.WriteString("\n")
	m.vp.SetContent(b.String())
	if atBottom {
		m.vp.GotoBottom()
	}
}

func isCompact(b *block) bool {
	return b.kind == kindTool || b.kind == kindNotice || b.kind == kindReasoning
}

func indent(s string, n int) string {
	pad := strings.Repeat(" ", n)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = pad + l
	}
	return strings.Join(lines, "\n")
}

// welcomeTallHeight is the transcript height the full welcome needs: mark (4),
// tagline row, card (5), suggestions (4), hints and the blank rows between.
const welcomeTallHeight = 19

func (m *model) welcome(width int) string {
	cfg := m.sess.Config()
	col := width - 8
	if col > 60 {
		col = 60
	}
	tall := m.vp.Height >= welcomeTallHeight

	size := pickMarkSize(col)
	if !tall {
		size = markLine
	}
	if m.marks == nil {
		m.marks = make(map[markSize]string)
	}
	if _, ok := m.marks[size]; !ok {
		m.marks[size] = Wordmark(markWidth(size))
	}
	mark := m.marks[size]

	// Tagline left, version right, justified to the column.
	tagline := sMuted.Render("an agentic harness for building things")
	if v := m.opts.Version; v != "" && v != "dev" {
		gap := col - lipgloss.Width(tagline) - lipgloss.Width(v)
		if gap < 2 {
			gap = 2
		}
		tagline += strings.Repeat(" ", gap) + sFaint.Render(v)
	}

	row := func(label, value string) string {
		return sFaint.Render(fmt.Sprintf("%-10s", label)) + value
	}
	commands := sOK.Render("ask before each one")
	if m.autoApprove.Load() {
		commands = sWarn.Render("run without asking")
	}
	folder := sBold.Render(m.sess.Project) + "  " + sFaint.Render(shortenPath(tildePath(m.sess.Dir), col-len(m.sess.Project)-18))
	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cBorder).
		Padding(0, 2).
		Width(col).
		Render(strings.Join([]string{
			row("folder", folder),
			row("model", sText.Render(cfg.Provider+" · "+cfg.Model)),
			row("commands", commands),
		}, "\n"))

	parts := []string{mark, "", tagline, "", card}
	if tall {
		try := []string{sFaint.Render("Try")}
		for _, ex := range []string{"add a dark mode toggle", "why does the build fail?", "write tests for the API"} {
			try = append(try, sAccent.Render("› ")+sText.Render(ex))
		}
		parts = append(parts, "", strings.Join(try, "\n"), "",
			sFaint.Render("/help  ·  /model  ·  /open in browser  ·  ctrl+c quit"))
	}
	content := lipgloss.JoinVertical(lipgloss.Left, parts...)

	h := m.vp.Height - 1
	if h < lipgloss.Height(content) {
		h = lipgloss.Height(content)
	}
	return lipgloss.Place(width, h, lipgloss.Center, lipgloss.Center, content)
}

// shortenPath keeps the end of a long path: …/projects/app.
func shortenPath(p string, max int) string {
	if max < 12 || lipgloss.Width(p) <= max {
		return p
	}
	parts := strings.Split(p, "/")
	out := parts[len(parts)-1]
	for i := len(parts) - 2; i >= 0; i-- {
		next := parts[i] + "/" + out
		if lipgloss.Width(next)+2 > max {
			break
		}
		out = next
	}
	return "…/" + out
}

func (m *model) View() string {
	if m.quitting {
		return ""
	}
	if m.width == 0 {
		return "Loading SpinUI…"
	}
	sections := []string{m.headerView(), m.vp.View()}
	if p := m.panelView(); p != "" {
		sections = append(sections, p)
	}
	sections = append(sections, m.inputView(), m.statusView())
	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m *model) headerView() string {
	cfg := m.sess.Config()
	left := " " + sBrand.Render("◆ SpinUI") + "  " + sBold.Render(m.sess.Project) + "  " + sFaint.Render(tildePath(m.sess.Dir))
	right := sMuted.Render(cfg.Provider+" · "+cfg.Model) + " "
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		left = ansi.Truncate(left, m.width-lipgloss.Width(right)-2, "…")
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right + "\n" + sDivider.Render(strings.Repeat("─", m.width))
}

// panelView is the approval card shown above the input while the agent waits.
func (m *model) panelView() string {
	req := m.pending
	if req == nil {
		return ""
	}
	w := m.width - 2
	keys := func(pairs ...string) string {
		var parts []string
		for i := 0; i+1 < len(pairs); i += 2 {
			parts = append(parts, sKey.Render(pairs[i])+" "+sKeyHint.Render(pairs[i+1]))
		}
		return strings.Join(parts, "   ")
	}
	var body string
	switch req.kind {
	case approveCommand:
		where := req.cwd
		if where == "" {
			where = m.sess.Project
		}
		title := sWarn.Bold(true).Render("Run this command?")
		cmd := sBold.Render("$ ") + sText.Render(req.command)
		body = title + "  " + sFaint.Render("in "+where) + "\n" + cmd + "\n"
		if m.mode == modeEditCmd {
			body += keys("enter", "run edited", "esc", "back")
		} else {
			body += keys("y", "run", "e", "edit", "a", "always (this session)", "n", "skip")
		}
	case approveTool:
		title := sWarn.Bold(true).Render("Use this tool?")
		args := prettyArgs(req.args, 6, w-6)
		body = title + "  " + sFaint.Render("from the "+req.server+" MCP server") + "\n" +
			sBold.Render(req.tool) + "\n" + sMuted.Render(args) + "\n" +
			keys("y", "allow", "a", "always (this session)", "n", "deny")
	case approvePlan:
		title := sWarn.Bold(true).Render("Build this plan?")
		if m.mode == modePlanNotes {
			body = title + "\n" + keys("enter", "send changes", "esc", "back")
		} else {
			body = title + "  " + sFaint.Render("the plan is shown above") + "\n" + keys("y", "approve & build", "n", "request changes", "esc", "reject")
		}
	case approveQuestion:
		idx := len(m.answers)
		if idx >= len(req.questions) {
			return ""
		}
		q := req.questions[idx]
		head := sWarn.Bold(true).Render("Question")
		if len(req.questions) > 1 {
			head += sFaint.Render(fmt.Sprintf("  %d of %d", idx+1, len(req.questions)))
		}
		lines := []string{head, sText.Render(q.Prompt)}
		for i, opt := range q.Options {
			line := sKey.Render(fmt.Sprintf("%d", i+1)) + " " + sText.Render(opt.Label)
			if opt.Description != "" {
				line += sFaint.Render(" — " + opt.Description)
			}
			lines = append(lines, line)
		}
		lines = append(lines, keys("enter", "answer (empty skips)", "esc", "dismiss"))
		body = strings.Join(lines, "\n")
	}
	return sPanel.Width(w).Render(body)
}

func (m *model) inputView() string {
	border := cAccent
	if !m.input.Focused() {
		border = cBorder
	}
	prompt := sAccent.Render("❯ ")
	switch m.mode {
	case modeEditCmd:
		prompt = sWarn.Render("$ ")
	case modePlanNotes, modeAnswer:
		prompt = sWarn.Render("› ")
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Width(m.width - 2)
	return box.Render(lipgloss.JoinHorizontal(lipgloss.Top, prompt, m.input.View()))
}

func (m *model) statusView() string {
	var left string
	switch {
	case m.pending != nil:
		left = sWarn.Render("◆ ") + sText.Render(m.activity)
	case m.running:
		elapsed := formatDuration(time.Since(m.runStarted).Truncate(100 * time.Millisecond))
		left = m.spin.View() + " " + sText.Render(oneLine(m.activity, 50))
		if m.step > 0 {
			left += sFaint.Render(fmt.Sprintf("  step %d", m.step))
		}
		left += sFaint.Render("  " + elapsed)
		if n := len(m.queue); n > 0 {
			left += sFaint.Render(fmt.Sprintf("  %d queued", n))
		}
	default:
		left = sOK.Render("●") + " " + sMuted.Render("Ready")
	}

	var right []string
	if m.autoApprove.Load() {
		right = append(right, sWarn.Render("auto-approve"))
	}
	if m.tokens > 0 {
		right = append(right, sMuted.Render(formatTokens(m.tokens)+" tok"))
	}
	if m.cost > 0 {
		right = append(right, sMuted.Render(fmt.Sprintf("$%.4f", m.cost)))
	}
	hint := "/help"
	if m.running {
		hint = "ctrl+c stop"
	}
	right = append(right, sFaint.Render(hint))
	r := strings.Join(right, sFaint.Render(" · ")) + " "
	l := " " + left
	gap := m.width - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		gap = 1
	}
	return l + strings.Repeat(" ", gap) + r
}

// ── Small helpers ───────────────────────────────────────────────────────────

// mcpSummary describes the configured MCP servers as markdown.
func mcpSummary() string {
	servers := mcp.Default().Status()
	if len(servers) == 0 {
		return "**No MCP servers yet.** Add one with `spinui mcp add <name> -- <command>` or in the browser IDE's Settings, then restart `spinui`."
	}
	var b strings.Builder
	b.WriteString("**MCP servers**\n\n")
	for _, st := range servers {
		line := fmt.Sprintf("- **%s** — %s", st.Name, st.State)
		if st.State == mcp.StateReady {
			line = fmt.Sprintf("- **%s** — %d tools", st.Name, len(st.Tools))
		}
		if st.Trusted {
			line += " · trusted"
		}
		if st.Error != "" {
			line += " · " + st.Error
		}
		b.WriteString(line + "\n")
		if len(st.Tools) > 0 {
			b.WriteString("  `" + strings.Join(st.Tools, "`, `") + "`\n")
		}
	}
	b.WriteString("\nUntrusted servers ask before each tool call. Manage them with `spinui mcp`.")
	return b.String()
}

// skillsSummary lists the skills available in this folder as markdown.
func skillsSummary(dir string) string {
	list := skills.Discover(dir)
	if len(list) == 0 {
		return "**No skills yet.** Install one with `spinui skills add <folder | git URL>`, or put a folder with a `SKILL.md` in `.spinui/skills/` here."
	}
	var b strings.Builder
	b.WriteString("**Skills** — the agent loads one when a task matches its description.\n\n")
	for _, sk := range list {
		scope := ""
		if sk.Scope == "project" {
			scope = " · this project"
		}
		fmt.Fprintf(&b, "- **%s**%s — %s\n", sk.Name, scope, sk.Description)
	}
	return b.String()
}

// prettyArgs shows a tool call's JSON arguments compactly: indented, at most
// lines lines, each cut to width.
func prettyArgs(raw string, lines, width int) string {
	var v any
	text := strings.TrimSpace(raw)
	if json.Unmarshal([]byte(text), &v) == nil {
		if b, err := json.MarshalIndent(v, "", "  "); err == nil {
			text = string(b)
		}
	}
	rows := strings.Split(text, "\n")
	if len(rows) > lines {
		rows = append(rows[:lines], "…")
	}
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, width, "…")
	}
	return strings.Join(rows, "\n")
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return ansi.Truncate(s, max, "…")
}

func shortHash(h string) string {
	h = strings.TrimSpace(h)
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func tildePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}
	return p
}
