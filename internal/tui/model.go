package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"
	"github.com/rivo/uniseg"

	"spinui/internal/agent"
	"spinui/internal/brain"
	"spinui/internal/llm"
	"spinui/internal/localrun"
	"spinui/internal/mcp"
	"spinui/internal/memory"
	"spinui/internal/planview"
	"spinui/internal/skills"
	"spinui/internal/tools"
)

// Options are hooks the command line provides.
type Options struct {
	Version string
	// OpenInBrowser shows the folder in the browser IDE (/open), starting
	// the IDE when it isn't running. It returns the IDE's address when it
	// started it, "" when one was running already.
	OpenInBrowser func(dir string) (started string, err error)
	// OpenURL opens a web address in the browser, for a link clicked in the
	// transcript (the TUI takes the mouse, so the terminal can't).
	OpenURL func(url string) bool
	// Restart switches to the spinui now on disk (/restart), handing over the
	// conversation saved in conversationFile. The TUI quits right after.
	Restart func(conversationFile string)
	// Resumed is the conversation carried over from before a restart.
	Resumed []llm.Message
	// Motion is whether the terminal takes animation (MotionAllowed): the
	// welcome's intro plays once, and a band of light crosses the mark now
	// and then.
	Motion bool
	// Hyperlinks is whether to mark the transcript's web addresses as links
	// (HyperlinksAllowed), so the terminal shows a hand over them.
	Hyperlinks bool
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

// introTickMsg redraws the intro or a glint (intro.go); seq drops a chain
// that's been replaced.
type introTickMsg struct{ seq int }

// sender is the slice of *tea.Program the agent goroutine needs; tests swap
// in a fake.
type sender interface{ Send(tea.Msg) }

// ── Approvals ───────────────────────────────────────────────────────────────

type approvalKind int

const (
	approveCommand approvalKind = iota
	approvePlan
	approveQuestion
	approveTool     // an MCP tool from a server the user has not trusted
	approveSettings // a call that always asks: SpinUI's own settings, or files outside the project
)

type approvalRequest struct {
	kind      approvalKind
	args      string
	server    string // approveTool
	tool      string // approveTool
	summary   string // approveTool: what the tool does, from its description
	showJSON  bool   // approveTool: the arguments are open (j toggles them)
	title     string // approveSettings: what will change
	detail    string // approveSettings: the details, secrets masked
	label     string // approveSettings: what the call touches (tools.ApprovalLabel)
	command   string
	cwd       string
	note      string // approveCommand: why the checker asks about it
	plan      string
	block     *block // approvePlan: the plan's card, redrawn when the plan is edited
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

	lines    []string                // the transcript as the viewport shows it, for clicks on links
	previews map[string]*previewSite // the pages served for the Preview line, by project
	out      sender
	r        *renderer

	width, height int
	vp            viewport.Model
	input         textarea.Model
	spin          spinner.Model

	blocks    []*block
	streaming *block // assistant text arriving now
	thinking  *block // reasoning arriving now
	sawText   bool   // this run produced assistant text

	running       bool
	stopping      bool // the user asked the current run to stop
	runID         int
	cancel        context.CancelFunc
	runStarted    time.Time
	step          int
	activity      string
	toolStep      string    // what the running tool says it's doing, if it does
	toolCount     string    // and how far that is: "93 files"
	thinkingMode  bool      // true while waiting on model between tools/tokens
	activitySince time.Time // when current thinking phase started
	retryNotice   *block    // the "reconnecting" line while the provider connection is retried
	retryAttempts int       // the latest attempt that line reports
	queue         []string
	frameDue      bool

	turnFiles    []touchedFile
	sessionFiles []touchedFile

	tokens int
	cost   float64

	pending *approvalRequest

	// The header's face (face.go): when its blink cycle started, the current
	// tick chain, and when the last task finished or failed.
	faceEpoch    time.Time
	faceSeq      int
	faceDoneAt   time.Time
	faceErrorAt  time.Time
	mode         inputMode
	answers      []tools.AskUserAnswer
	autoApprove  atomic.Bool
	approvedPlan atomic.Value // string: the plan the user approved

	// The plan's page in the browser, started the first time a plan is
	// shown, and the plan waiting for an OK that it reads.
	planSrv       *planview.Server
	planSrvFailed bool
	plans         planShare
	allowedTools  sync.Map // MCP tool name → true: "always" for this session

	marks map[markSize]string // rendered wordmark per size

	// The terminal, for following its background (termtheme.go): nil when
	// SpinUI can't ask it, and whether it says by itself when it changes.
	term          *terminal
	schemeUpdates bool

	// The intro (intro.go): when it began (zero when it isn't playing),
	// whether it has had its one chance, when the glints count from, and
	// the current tick chain. clock stands in for time.Now in tests.
	introAt    time.Time
	introTried bool
	glintFrom  time.Time
	introSeq   int
	clock      func() time.Time

	history    []string
	historyPos int
	draft      string
	quitting   bool
	quitArmed  time.Time // when Ctrl+C was pressed once on an empty, idle box

	images []attachment // images added this session; [Image #n] is images[n-1]

	inputRows     int  // rows the text box shows: its wrapped text, up to inputMaxRows
	inputOverflow bool // the text outgrew the box, so the textarea scrolled

	notifiedInstalled bool   // told the user a newer spinui was installed
	updateReady       string // the version installed, waiting for /restart
	opening           bool   // /open is starting or reaching the browser IDE

	// The command menu (commands.go): the chosen row, the text after "/" it
	// was chosen for, and the text Esc closed it on.
	menuSel       int
	menuFor       string
	menuClosedFor string

	// The suggested next message (suggest.go): what the turn did, the
	// suggestion the empty box shows, the request still going, and how to
	// ask (the session's model; tests swap it).
	recap         *agent.TurnRecap
	suggestion    string
	suggestCancel context.CancelFunc
	suggest       func(context.Context, *agent.TurnRecap) (string, error)
}

func newModel(sess *localrun.Session, opts Options, dark bool) *model {
	ta := textarea.New()
	ta.Placeholder = promptPlaceholder
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.CharLimit = 0
	// The textarea stays inputMaxRows tall and inputView shows only the rows
	// its text fills, so the box grows as a message wraps. (Resizing the
	// textarea itself would leave its scroll offset behind, hiding the first
	// rows.)
	ta.SetHeight(inputMaxRows)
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
		sess:      sess,
		opts:      opts,
		r:         &renderer{dark: dark},
		vp:        viewport.New(80, 20),
		input:     ta,
		spin:      sp,
		inputRows: 1,
		faceEpoch: time.Now(),
		suggest:   sess.SuggestNext,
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
	return tea.Batch(textarea.Blink, startupUpdateCheck(m.opts.Version), autoUpdateTick(m.opts.Version), watchInstalled(), m.kickFace(), m.watchTheme())
}

// ── Update ──────────────────────────────────────────────────────────────────

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		cmd := m.startIntro()
		m.refresh()
		return m, cmd

	case tea.KeyMsg:
		// Any key ends the intro, and still does what it does.
		if m.introPlaying(m.now()) {
			cmds = append(cmds, m.skipIntro())
		}
		if cmd, handled := m.handleKey(msg); handled {
			m.hideSuggestionOnceTyped()
			return m, tea.Batch(append(cmds, cmd)...)
		}

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && m.opts.OpenURL != nil {
			if link := m.linkAt(msg.X, msg.Y); link != "" {
				m.opts.OpenURL(link)
				return m, nil
			}
		}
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

	case openDoneMsg:
		m.showOpened(msg)
		m.refresh()
		return m, nil

	case installedCheckMsg:
		if m.noticeInstalled() {
			m.refresh()
		}
		return m, watchInstalled()

	case autoUpdateTickMsg:
		if m.updateReady != "" {
			return m, nil // installed; nothing more to look for until /restart
		}
		return m, tea.Batch(autoUpdate(m.opts.Version), autoUpdateTick(m.opts.Version))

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

	case introTickMsg:
		if msg.seq != m.introSeq {
			return m, nil
		}
		var repaint tea.Cmd
		if !m.introAt.IsZero() && !m.introPlaying(m.now()) {
			m.introAt = time.Time{}
			repaint = repaintAll()
		}
		if len(m.blocks) == 0 {
			m.refresh()
		}
		return m, tea.Batch(m.nextIntroTick(), repaint)

	case quitDisarmMsg:
		return m, nil // redraw: the "again to quit" hint has expired

	case faceTickMsg:
		return m, m.onFaceTick(msg)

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

	case planDecisionMsg, planRevisedMsg, planEditedMsg:
		m.handlePlanMsg(msg)
		return m, nil

	case runDoneMsg:
		if msg.run != m.runID {
			return m, nil
		}
		return m, tea.Batch(m.finishRun(msg), m.kickFace())

	case suggestionMsg:
		m.showSuggestion(msg)
		return m, nil

	case newlineMsg:
		m.newline()
		return m, nil

	case themeMsg:
		if msg.scheme {
			m.schemeUpdates = true
		}
		return m, m.setDark(msg.dark)

	case themeTickMsg:
		if m.term == nil || m.schemeUpdates || m.quitting {
			return m, nil
		}
		m.term.askBackground()
		return m, nextThemeTick(m.term.askEvery())

	case tea.FocusMsg:
		// Back in the terminal, perhaps after hours in a hidden panel that
		// answered nothing: ask now, not at the next tick, which may be
		// quietEvery away. The ticks already running go on as they are.
		if m.term != nil && !m.schemeUpdates && !m.quitting {
			m.term.askBackground()
		}
		return m, nil

	case clipboardMsg:
		if msg.err != nil {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Ctrl+V: " + msg.err.Error() + "."})
		} else if len(msg.data) > maxImageBytes {
			m.push(&block{kind: kindError, text: fmt.Sprintf("The clipboard image is %.1f MB; images can be up to 5 MB.", float64(len(msg.data))/(1<<20))})
		} else {
			m.attach(attachment{name: "clipboard.png", mime: "image/png", data: msg.data})
		}
		m.refresh()
		return m, nil
	}

	// A modified key the terminal reported in its extended form (keys.go),
	// or the terminal saying it turned dark or light (termtheme.go).
	if seq := unknownSequence(msg); seq != nil {
		if key, ok := modifiedKey(seq); ok {
			return m.Update(key)
		}
		if dark, ok := schemeReport(seq); ok {
			return m.Update(themeMsg{dark: dark, scheme: true})
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	cmds = append(cmds, cmd)
	m.hideSuggestionOnceTyped()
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
			m.stop()
			return nil, true
		}
		if strings.TrimSpace(m.input.Value()) != "" {
			m.input.Reset()
			m.fitInput()
			return nil, true
		}
		// Twice to quit, so a stray Ctrl+C doesn't end the session.
		if time.Since(m.quitArmed) < quitWindow {
			m.quitting = true
			return m.quit(), true
		}
		m.quitArmed = time.Now()
		return tea.Tick(quitWindow, func(time.Time) tea.Msg { return quitDisarmMsg{} }), true
	case "ctrl+d":
		if !m.running && m.input.Value() == "" {
			m.quitting = true
			return m.quit(), true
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

	if handled, run := m.menuKey(key); handled {
		if run {
			return m.submit(), true
		}
		return nil, true
	}

	// Images: dropping files on the terminal pastes their paths, and Ctrl+V
	// reads an image from the clipboard.
	if msg.Paste && m.mode == modePrompt {
		if paths := droppedImages(string(msg.Runes)); paths != nil {
			for _, p := range paths {
				m.attachFile(p)
			}
			m.refresh()
			return nil, true
		}
	}
	if key == "ctrl+v" && m.mode == modePrompt {
		return readClipboardImage, true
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
		if m.running {
			m.stop()
		} else if m.suggestion != "" {
			m.clearSuggestion()
			m.refresh()
		}
		return nil, true
	case "tab":
		// Tab takes the suggested next message into the empty box.
		if m.suggestionShown() {
			m.acceptSuggestion()
			m.refresh()
			return nil, true
		}
	case "enter":
		// \ then Enter is a new line, in any terminal.
		if m.mode != modeEditCmd && m.backslashBeforeCursor() {
			m.input, _ = m.input.Update(tea.KeyMsg{Type: tea.KeyBackspace})
			m.newline()
			return nil, true
		}
		return m.submit(), true
	case "up":
		// On an empty box, ↑ takes the last queued message back to edit.
		if m.mode == modePrompt && m.input.Value() == "" && len(m.queue) > 0 {
			last := m.queue[len(m.queue)-1]
			m.queue = m.queue[:len(m.queue)-1]
			m.input.SetValue(last)
			m.fitInput()
			m.refresh()
			return nil, true
		}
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

// isCommand reports whether text is a slash command: /model, not a path
// such as /Users/me/shot.png.
func isCommand(text string) bool {
	first, _, _ := strings.Cut(text, " ")
	return strings.HasPrefix(first, "/") && !strings.Contains(first[1:], "/")
}

// attach adds an image to the session and its [Image #n] to the box.
func (m *model) attach(a attachment) {
	m.images = append(m.images, a)
	m.input.InsertString(imageToken(len(m.images)) + " ")
	m.fitInput()
}

func (m *model) attachFile(path string) {
	a, err := readImage(path)
	if err != nil {
		m.push(&block{kind: kindError, text: err.Error()})
		return
	}
	m.attach(a)
}

// typedImagePathRE finds full paths to images in a message: bare, or in
// quotes (as some terminals type a dropped file), which may hold spaces.
var typedImagePathRE = regexp.MustCompile(`(?i)'(?:~/|/|[a-z]:\\)[^']+\.(?:png|jpe?g|gif|webp)'|"(?:~/|/|[a-z]:\\)[^"]+\.(?:png|jpe?g|gif|webp)"|(?:~/|/|[a-z]:\\)[^\s'"]+\.(?:png|jpe?g|gif|webp)`)

// attachTypedPaths turns full paths to images typed into text into
// attachments, replacing each with its [Image #n].
func (m *model) attachTypedPaths(text string) string {
	return typedImagePathRE.ReplaceAllStringFunc(text, func(match string) string {
		path := strings.Trim(match, `'"`)
		if !isImagePath(path) {
			return match
		}
		a, err := readImage(path)
		if err != nil {
			m.push(&block{kind: kindError, text: err.Error()})
			return match
		}
		m.images = append(m.images, a)
		return imageToken(len(m.images))
	})
}

// newline adds a line break at the cursor, when the box takes text.
func (m *model) newline() {
	if !m.input.Focused() || m.mode == modeEditCmd {
		return
	}
	m.input.InsertString("\n")
	m.fitInput()
	m.refresh()
}

// backslashBeforeCursor reports whether the character just before the
// cursor is a backslash.
func (m *model) backslashBeforeCursor() bool {
	lines := strings.Split(m.input.Value(), "\n")
	row := m.input.Line()
	if row >= len(lines) {
		return false
	}
	info := m.input.LineInfo()
	col := info.StartColumn + info.ColumnOffset
	line := []rune(lines[row])
	return col > 0 && col <= len(line) && line[col-1] == '\\'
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
	if !isCommand(text) {
		text = m.attachTypedPaths(text)
		if imgs := storedImages(text, m.images); len(imgs) > 0 && !llm.SupportsVision(m.sess.Config()) {
			m.input.SetValue(text)
			m.fitInput()
			m.push(&block{kind: kindError, text: m.sess.Config().Model + " can't see images. Switch to a model that can with /model (Claude, GPT, Gemini, or a local vision model such as qwen2.5-vl), or delete the [Image #…] to send just the text."})
			m.refresh()
			return nil
		}
	}
	m.input.Reset()
	m.fitInput()
	m.history = append(m.history, text)
	m.historyPos = len(m.history)
	m.draft = ""

	if isCommand(text) {
		return m.command(text)
	}
	if m.running {
		m.queue = append(m.queue, text) // listed above the box until it's sent
		m.refresh()
		return nil
	}
	return m.startRun(text)
}

// ── Running the agent ───────────────────────────────────────────────────────

func (m *model) startRun(task string) tea.Cmd {
	m.clearSuggestion()
	m.recap = agent.NewTurnRecap(task)
	m.push(&block{kind: kindUser, text: task})
	images := storedImages(task, m.images)
	if len(images) > 0 {
		var names []string
		for _, img := range images {
			names = append(names, img.Path)
		}
		m.push(&block{kind: kindNotice, text: "Attached " + strings.Join(names, ", ")})
	}
	m.runID++
	run := m.runID
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running, m.stopping = true, false
	m.plans.setBuilding(true)
	m.runStarted = time.Now()
	m.step = 0
	m.turnFiles = nil
	m.setThinkingActivity()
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
		answer, err := sess.RunWithImages(ctx, task, images, onEvent, approve)
		if out != nil {
			out.Send(runDoneMsg{run: run, answer: answer, err: err})
		}
	}()
	return tea.Batch(m.spin.Tick, m.kickFace())
}

func (m *model) finishRun(msg runDoneMsg) tea.Cmd {
	m.endStreams()
	switch {
	case errors.Is(msg.err, context.Canceled):
	case msg.err != nil:
		m.faceErrorAt, m.faceDoneAt = time.Now(), time.Time{}
	default:
		m.faceDoneAt, m.faceErrorAt = time.Now(), time.Time{}
	}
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
	if len(m.turnFiles) > 0 {
		snapshot := append([]touchedFile(nil), m.turnFiles...)
		m.push(&block{kind: kindFilesSummary, files: snapshot})
	}
	if !errors.Is(msg.err, context.Canceled) && touchesPage(m.turnFiles) {
		if link := m.previewLink(); link != "" {
			m.push(&block{kind: kindPreview, text: link})
		}
	}
	if m.cancel != nil {
		m.cancel()
	}
	stopped := m.stopping
	m.running, m.stopping, m.cancel, m.activity, m.thinkingMode = false, false, nil, "", false
	m.plans.setBuilding(false)
	m.retryNotice = nil

	// After a stop, queued messages aren't sent: they go back in the box, to
	// edit or send. Otherwise the next one runs.
	if stopped && len(m.queue) > 0 {
		text := strings.Join(m.queue, "\n\n")
		if draft := strings.TrimSpace(m.input.Value()); draft != "" {
			text += "\n\n" + draft
		}
		n := len(m.queue)
		m.queue = nil
		m.input.SetValue(text)
		m.fitInput()
		m.push(&block{kind: kindNotice, text: plural(n, "queued message is", "queued messages are") + " back in the box: Enter sends, Ctrl+C clears."})
	}
	m.refresh()

	if len(m.queue) > 0 {
		next := m.queue[0]
		m.queue = m.queue[1:]
		return m.startRun(next)
	}
	// Only a finished turn suggests what to send next.
	if msg.err == nil && !stopped {
		return m.askSuggestion(m.runID)
	}
	return nil
}

// stop asks the running task to stop. Its commands are killed, and queued
// messages wait in the box rather than being sent.
func (m *model) stop() {
	if m.cancel != nil {
		m.cancel()
	}
	m.stopping = true
	m.activity, m.toolStep = "Stopping…", ""
}

// plural is "1 queued message is" or "3 queued messages are".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// applyEvent folds one agent event into the transcript.
func (m *model) applyEvent(e agent.Event) {
	m.recap.Note(e)
	switch e.Type {
	case "step":
		m.step = e.Step
		m.endStreams()
	case "token":
		if m.thinking != nil {
			m.thinking.finishReasoning()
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
		m.thinkingMode = false
		m.activity = "Writing response…"
	case "reasoning":
		if m.thinking == nil {
			m.thinking = m.push(&block{kind: kindReasoning, started: time.Now()})
		}
		m.thinking.text += e.Content
		m.thinking.invalidate()
		if !m.thinkingMode {
			m.setThinkingActivity()
		}
	case "tool_call":
		m.endStreams()
		m.push(&block{kind: kindTool, tool: e.Name, words: DescribeTool(e.Name, e.Args, m.projectName()), started: time.Now()})
		m.thinkingMode = false
		m.activity = ToolActivity(e.Name, e.Args, m.projectName())
		m.toolStep, m.toolCount = "", ""
	case "tool_step":
		// The next one takes its place when it's over.
		if e.Going {
			m.toolStep, m.toolCount = e.Content, e.Output
		}
	case "tool_result":
		project := m.projectName()
		b := m.lastRunningTool(e.Name)
		if b == nil {
			b = m.push(&block{kind: kindTool, tool: e.Name, words: DescribeTool(e.Name, e.Args, project)})
		}
		if !b.started.IsZero() {
			b.duration = time.Since(b.started)
		}
		b.added, b.removed, b.change = e.LinesAdded, e.LinesRemoved, e.Change
		b.filePath, b.oldContent, b.newContent = e.Path, e.OldContent, e.NewContent
		if b.words.Target == "" && e.Path != "" {
			b.words.Target = RelPath(e.Path, project)
		}
		switch {
		case ToolSkipped(e.Error):
			b.status = toolSkipped
		case e.Error != "":
			b.status = toolFailed
			b.summary = ToolFailureReason(e.Error)
			b.output = toolFailureDetail(e.Name, e.Error, e.Output)
		default:
			b.status = toolOK
			b.summary = ToolResultSummary(e.Name, e.Output)
			switch e.Name {
			case "run_command":
				b.output = e.Output
			case "check_page":
				b.output = CheckPageProblems(e.Output)
			}
			if e.Path != "" && e.Change != "" && e.Change != "error" {
				m.recordTouchedFile(RelPath(e.Path, project), e.Change, e.LinesAdded, e.LinesRemoved)
			}
		}
		b.invalidate()
		m.setThinkingActivity()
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
		// One line per outage, updated on each attempt, and the status line
		// says what is happening instead of cycling "Reasoning…".
		if m.retryNotice == nil {
			m.retryNotice = m.push(&block{kind: kindNotice, tone: "warn"})
		}
		m.retryNotice.text = e.Content
		m.retryNotice.invalidate()
		m.retryAttempts = e.Step
		m.thinkingMode = false
		m.activity = reconnectingActivity(e)
	case "retry_ok":
		if m.retryNotice != nil {
			m.retryNotice.tone = "ok"
			m.retryNotice.text = reconnectedText(m.retryAttempts)
			m.retryNotice.invalidate()
			m.retryNotice = nil
		}
		m.setThinkingActivity()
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
		m.retryNotice = nil
		m.push(&block{kind: kindError, text: e.Error})
	case "done":
		if e.Partial {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Reached the step limit — send “continue” to keep going."})
		}
	}
}

// reconnectingActivity is the status line while the provider connection is
// retried: "Reconnecting to anthropic (attempt 3 of 10)…".
func reconnectingActivity(e agent.Event) string {
	if _, rest, ok := strings.Cut(e.Content, "reconnecting"); ok {
		return "Reconnecting" + rest
	}
	if e.Step > 0 {
		return fmt.Sprintf("Reconnecting (attempt %d)…", e.Step)
	}
	return "Reconnecting…"
}

func reconnectedText(attempts int) string {
	if attempts == 1 {
		return "Connection issue — reconnected after 1 attempt"
	}
	return fmt.Sprintf("Connection issue — reconnected after %d attempts", attempts)
}

var thinkingVerbs = []string{
	"Thinking…",
	"Analyzing…",
	"Working through it…",
	"Reasoning…",
	"Mapping it out…",
	"Synthesizing…",
}

func (m *model) setThinkingActivity() {
	m.toolStep, m.toolCount = "", ""
	m.thinkingMode = true
	m.activitySince = time.Now()
	m.activity = thinkingVerbs[0]
}

func (m *model) currentActivity() string {
	if !m.thinkingMode {
		return m.activity
	}
	if m.activitySince.IsZero() {
		return thinkingVerbs[0]
	}
	idx := int(time.Since(m.activitySince)/(4*time.Second)) % len(thinkingVerbs)
	return thinkingVerbs[idx]
}

func (m *model) recordTouchedFile(path, change string, added, removed int) {
	merge := func(list []touchedFile) []touchedFile {
		for i := range list {
			if list[i].Path == path {
				list[i].Added += added
				list[i].Removed += removed
				if change == "deleted" || (list[i].Change != "created" && change != "") {
					list[i].Change = change
				}
				return list
			}
		}
		return append(list, touchedFile{Path: path, Change: change, Added: added, Removed: removed})
	}
	m.turnFiles = merge(m.turnFiles)
	m.sessionFiles = merge(m.sessionFiles)
}

func (m *model) endStreams() {
	if m.thinking != nil {
		m.thinking.finishReasoning()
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
			// /auto runs every command without asking, as YOLO mode does in
			// the IDE. A command the checker blocks still never runs:
			// run_command refuses it.
			if m.autoApprove.Load() {
				return true, args, nil
			}
			check := m.sess.Registry.CheckRunCommand(args)
			command, cwd := localrun.CommandArgs(args)
			req = &approvalRequest{kind: approveCommand, command: command, cwd: cwd}
			if check.Verdict == tools.CommandAsks {
				req.note = check.Reason
			}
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
			// Changes to SpinUI's own settings always ask, even with /auto on:
			// adding an MCP server means running a new program.
			if m.sess.Registry.NeedsApproval(toolName, args) {
				title, detail := m.sess.Registry.Describe(toolName, args)
				req = &approvalRequest{kind: approveSettings, title: title, detail: detail, label: m.sess.Registry.ApprovalLabel(toolName)}
				break
			}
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
			req = &approvalRequest{kind: approveTool, server: server, tool: tool, summary: tools.ExternalSummary(toolName)}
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
	case approveCommand, approveTool, approveSettings:
		m.activity = "Waiting for you"
		m.input.Blur()
	case approvePlan:
		m.plans.set(req.plan)
		req.block = m.push(&block{kind: kindPlan, text: req.plan, url: m.planPageURL(), waiting: true})
		m.notifyPlanPage()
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
	case approveSettings:
		switch key {
		case "y", "enter":
			m.resolve(true, "")
		case "n", "esc":
			m.resolve(false, "")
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
		case "j":
			req.showJSON = !req.showJSON
		}
	case approvePlan:
		switch key {
		case "y", "enter":
			m.resolve(true, localrun.RebuildPlanArgs(req.plan))
		case "e":
			return m.handOver(editPlan(req.plan))
		case "o":
			if url := m.planPageURL(); url != "" && m.opts.OpenURL != nil && m.opts.OpenURL(url) {
				m.push(&block{kind: kindNotice, text: "Opened the plan in your browser. Approve it there or here."})
			} else if url != "" {
				m.push(&block{kind: kindNotice, text: "Open " + url + " in your browser to see the plan."})
			}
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
	if m.pending.kind == approvePlan {
		m.plans.clear()
		if b := m.pending.block; b != nil {
			b.waiting = false
			b.invalidate()
		}
		m.notifyPlanPage()
	}
	m.pending = nil
	m.mode = modePrompt
	m.answers = nil
	m.input.Reset()
	m.input.Placeholder = promptPlaceholder
	m.input.Focus()
	if m.running {
		m.setThinkingActivity()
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
		m.turnFiles, m.sessionFiles = nil, nil
		m.tokens, m.cost = 0, 0
		m.approvedPlan.Store("")
	case "/files", "/diff":
		if len(m.sessionFiles) == 0 {
			m.push(&block{kind: kindNotice, text: "No files modified in this session yet."})
		} else {
			snapshot := append([]touchedFile(nil), m.sessionFiles...)
			m.push(&block{kind: kindFilesSummary, files: snapshot})
		}
	case "/resume":
		if m.running {
			m.push(&block{kind: kindNotice, tone: "warn", text: "Wait for the current task to finish before resuming."})
			break
		}
		if len(m.blocks) > 0 {
			m.push(&block{kind: kindNotice, text: "Conversation already active. Use /clear first to start fresh."})
			break
		}
		msgs, err := m.sess.LoadSaved()
		if err != nil || len(msgs) == 0 {
			m.push(&block{kind: kindNotice, text: "No saved conversation found for this folder."})
			break
		}
		for _, msg := range msgs {
			switch msg.Role {
			case "user":
				m.blocks = append(m.blocks, &block{kind: kindUser, text: llm.MessageString(msg)})
			case "assistant":
				m.blocks = append(m.blocks, &block{kind: kindAssistant, text: llm.MessageString(msg)})
			}
		}
		m.blocks = append(m.blocks, &block{kind: kindNotice, tone: "ok", text: fmt.Sprintf("Resumed previous conversation (%d turns).", len(msgs)/2)})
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
		cmd := m.openCommand()
		m.refresh()
		return cmd
	case "/brain":
		m.push(&block{kind: kindAssistant, text: brainSummary(m.sess.Dir)})
	case "/memory":
		m.push(&block{kind: kindAssistant, text: m.memorySummary()})
	case "/remember":
		m.rememberCommand(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), fields[0])))
	case "/forget":
		m.forgetCommand(args)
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
	case "/suggestions", "/suggest":
		m.suggestionsCommand()
	case "/cost", "/usage":
		m.push(&block{kind: kindNotice, text: fmt.Sprintf("This session: %s tokens · $%.4f", formatTokens(m.tokens), m.cost)})
	case "/quit", "/exit", "/q":
		m.quitting = true
		if m.cancel != nil {
			m.cancel()
		}
		return m.quit()
	default:
		m.push(&block{kind: kindError, text: fmt.Sprintf("Unknown command %s — /help lists them.", name)})
	}
	m.refresh()
	return nil
}

// ── Memory ──────────────────────────────────────────────────────────────────

var memoryRoleLabels = map[string]string{
	"install": "Install", "build": "Build", "test": "Tests", "lint": "Lint",
	"typecheck": "Types", "format": "Format", "run": "Run",
}

// orderedMemory lists the project's memory as /memory numbers it: commands
// by role, then notes (pinned, then the user's, then newest).
func (m *model) orderedMemory() ([]memory.Lesson, error) {
	store, err := m.sess.Registry.MemoryStoreFor(m.sess.Project)
	if err != nil {
		return nil, err
	}
	var commands, notes []memory.Lesson
	for _, l := range store.All() { // newest first
		if l.Kind == memory.KindCommand {
			commands = append(commands, l)
		} else {
			notes = append(notes, l)
		}
	}
	sort.SliceStable(commands, func(i, j int) bool {
		return tools.CommandRoleOrder(memoryRole(commands[i])) < tools.CommandRoleOrder(memoryRole(commands[j]))
	})
	rank := func(l memory.Lesson) int {
		switch {
		case l.Pinned:
			return 0
		case l.Source == memory.SourceYou:
			return 1
		}
		return 2
	}
	sort.SliceStable(notes, func(i, j int) bool { return rank(notes[i]) < rank(notes[j]) })
	return append(commands, notes...), nil
}

func memoryRole(l memory.Lesson) string {
	role := strings.TrimPrefix(l.Key, "command:")
	role, _, _ = strings.Cut(role, "@")
	return role
}

// memoryAgo is "just now", "5 min ago", "3 h ago", "2 days ago" or a date.
func memoryAgo(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	case d < 48*time.Hour:
		return "yesterday"
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	}
	return t.Local().Format("Jan 2")
}

func (m *model) memorySummary() string {
	lessons, err := m.orderedMemory()
	if err != nil {
		return "Memory isn't available here: " + err.Error()
	}
	commands, notes := 0, 0
	for _, l := range lessons {
		if l.Kind == memory.KindCommand {
			commands++
		} else {
			notes++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**Project memory** · %s · %s · the agent sees it every run\n\n",
		plural(commands, "command", "commands"), plural(notes, "note", "notes"))
	if commands == 0 {
		b.WriteString("**Commands** — none yet. The first time the agent runs the tests, build, lint or dev server successfully, the command is saved here.\n\n")
	}
	for i, l := range lessons {
		if i == 0 && l.Kind == memory.KindCommand {
			b.WriteString("**Commands**\n\n")
		}
		if l.Kind != memory.KindCommand && (i == 0 || lessons[i-1].Kind == memory.KindCommand) {
			b.WriteString("\n**Notes**\n\n")
		}
		var meta []string
		line := ""
		if l.Kind == memory.KindCommand {
			label := memoryRoleLabels[memoryRole(l)]
			if label == "" {
				label = "Command"
			}
			line = fmt.Sprintf("%d. %s — `%s`", i+1, label, l.Command)
			if l.Cwd != "" {
				meta = append(meta, "in "+l.Cwd)
			}
			if l.Uses > 1 {
				meta = append(meta, fmt.Sprintf("worked %d×", l.Uses))
			}
			if ago := memoryAgo(firstNonEmptyString(l.LastUsed, l.Created)); ago != "" {
				meta = append(meta, "last "+ago)
			}
		} else {
			line = fmt.Sprintf("%d. %s — %s", i+1, capitalizeFirst(l.Kind), l.Text)
			switch l.Source {
			case memory.SourceYou:
				meta = append(meta, "by you")
			case memory.SourceAgent:
				meta = append(meta, "by the agent")
			}
			if l.Pinned {
				meta = append(meta, "pinned")
			}
		}
		if len(meta) > 0 {
			line += " · " + strings.Join(meta, " · ")
		}
		b.WriteString(line + "\n")
	}
	if notes == 0 {
		b.WriteString("\n**Notes** — none yet. Tell the agent how you like things done and it will remember, or add one yourself.\n")
	}
	b.WriteString("\n`/remember <text>` adds a note the agent follows every run · `/forget <n>` removes one")
	return b.String()
}

func (m *model) rememberCommand(text string) {
	if text == "" {
		m.push(&block{kind: kindNotice, text: "Usage: /remember <note>, e.g. /remember Use pnpm, not npm."})
		return
	}
	if tools.LooksSecret(text) {
		m.push(&block{kind: kindError, text: "That looks like a credential. Memory goes into every prompt, so keep secrets out of it."})
		return
	}
	store, err := m.sess.Registry.MemoryStoreFor(m.sess.Project)
	if err == nil {
		_, err = store.Put(memory.Lesson{Kind: "preference", Text: text, Project: m.sess.Project, Source: memory.SourceYou})
	}
	if err != nil {
		m.push(&block{kind: kindError, text: "Couldn't save that: " + err.Error()})
		return
	}
	m.push(&block{kind: kindNotice, tone: "ok", text: "Remembered. The agent will follow this in every run here."})
}

func (m *model) forgetCommand(args []string) {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.Join(args, ""), "#"))
	if len(args) != 1 || err != nil || n < 1 {
		m.push(&block{kind: kindNotice, text: "Usage: /forget <n>, with n from /memory."})
		return
	}
	lessons, err := m.orderedMemory()
	if err != nil {
		m.push(&block{kind: kindError, text: err.Error()})
		return
	}
	if n > len(lessons) {
		m.push(&block{kind: kindNotice, text: fmt.Sprintf("There's no memory %d; /memory lists %d.", n, len(lessons))})
		return
	}
	l := lessons[n-1]
	store, err := m.sess.Registry.MemoryStoreFor(m.sess.Project)
	if err == nil {
		_, err = store.DeleteID(l.ID)
	}
	if err != nil {
		m.push(&block{kind: kindError, text: "Couldn't forget that: " + err.Error()})
		return
	}
	what := l.Text
	if l.Kind == memory.KindCommand {
		what = l.Command
	}
	m.push(&block{kind: kindNotice, tone: "ok", text: "Forgot: " + what})
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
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

var helpText = "**Commands**\n\n" + commandTable() + `
**Keys** — Enter send · / opens the command menu: ↑/↓ choose, Tab fills in, Enter runs, Esc closes · Shift+Enter, Ctrl+J, or \\ then Enter: new line · ↑/↓ history · Tab takes the suggested next message, Esc dismisses it · PgUp/PgDn or the mouse wheel scroll · Esc or Ctrl+C stop the task · Ctrl+C clear the box, or twice to quit.

Images: drag an image file into the terminal, or copy one and press Ctrl+V; it shows as [Image #1] and goes with the message.

Ask the agent to add an MCP server or install a skill, and it changes SpinUI's settings for you, after you approve.

Messages sent while a task runs wait above the box: ↑ on an empty box takes the last one back to edit, and stopping the task puts them all back in the box instead of sending them.

Edits are committed to git only in a folder that had no git, where SpinUI makes the repository and commits each task when it ends. In your own repository nothing is committed for you: the edits wait in git status for you to review.`

// ── Layout and view ─────────────────────────────────────────────────────────

const (
	headerHeight = 2 // title + rule
	statusHeight = 1
	inputMaxRows = 8 // the text box grows to this many rows, then scrolls
	quitWindow   = 2 * time.Second
)

// quitDisarmMsg clears the "Press Ctrl+C again to quit" hint.
type quitDisarmMsg struct{}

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

// fitInput sizes the text box to its text as the textarea wraps it, up to
// inputMaxRows; past that the textarea scrolls to the cursor.
func (m *model) fitInput() {
	rows := wrappedRows(m.input.Value(), m.input.Width())
	if m.input.Value() == "" && m.suggestion != "" {
		rows = placeholderRows(m.suggestion, m.input.Width())
	}
	if rows > inputMaxRows {
		m.inputOverflow = true
	} else if m.inputOverflow {
		// The textarea may still be scrolled from when the text was longer,
		// which would hide its first rows now that they all fit.
		m.inputOverflow = false
		m.scrollInputToTop()
	}
	m.inputRows = min(rows, inputMaxRows)
	m.layout()
}

// scrollInputToTop resets the textarea's scroll offset, keeping the cursor
// where it was. Setting the value is the only way in: it scrolls to the top.
func (m *model) scrollInputToTop() {
	row, info := m.input.Line(), m.input.LineInfo()
	m.input.SetValue(m.input.Value())
	for m.input.Line() > row {
		m.input.CursorUp()
	}
	m.input.SetCursor(info.StartColumn + info.ColumnOffset)
}

// wrappedRows counts the rows text takes in a textarea width columns wide,
// wrapping words as bubbles' textarea does (its wrap function, counted).
func wrappedRows(text string, width int) int {
	if width < 1 {
		return 1
	}
	rows := 0
	for _, line := range strings.Split(text, "\n") {
		rows += wrapLine([]rune(line), width)
	}
	return max(rows, 1)
}

func wrapLine(runes []rune, width int) int {
	var (
		rows   = 1
		used   = 0     // columns the current row holds
		filled = false // the current row holds something
		word   []rune
		spaces = 0
	)
	for _, r := range runes {
		if unicode.IsSpace(r) {
			spaces++
		} else {
			word = append(word, r)
		}
		w := uniseg.StringWidth(string(word))
		if spaces > 0 {
			// A word and the spaces after it go on this row if they fit.
			if used+w+spaces > width {
				rows++
				used = w + spaces
			} else {
				used += w + spaces
			}
			filled = true
			word, spaces = nil, 0
		} else if w+runewidth.RuneWidth(word[len(word)-1]) > width {
			// A word wider than the box takes a row, or more, to itself.
			if filled {
				rows++
				used = 0
			}
			used += w
			filled = true
			word = nil
		}
	}
	if used+uniseg.StringWidth(string(word))+spaces >= width {
		rows++ // the last word, or the cursor after it, starts a new row
	}
	return rows
}

func (m *model) layout() {
	if m.width == 0 {
		return
	}
	m.input.SetWidth(m.width - 6)
	panel := lipgloss.Height(m.panelView())
	if q := m.queueView(); q != "" {
		panel += lipgloss.Height(q)
	}
	if menu := m.menuView(); menu != "" {
		panel += lipgloss.Height(menu)
	}
	if m.updateLineView() != "" {
		panel++
	}
	inputBox := m.inputRows + 2
	h := m.height - headerHeight - statusHeight - inputBox - panel
	if h < 3 {
		h = 3
	}
	// A view at the bottom stays there when it gets shorter, as when the
	// approval card opens, so the transcript keeps following.
	atBottom := m.vp.AtBottom() || m.vp.TotalLineCount() <= m.vp.Height
	m.vp.Width = m.width
	m.vp.Height = h
	if atBottom {
		m.vp.GotoBottom()
	}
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
	content := b.String()
	m.lines = strings.Split(content, "\n")
	if m.opts.Hyperlinks {
		for i, line := range m.lines {
			m.lines[i] = markLinks(line)
		}
		content = strings.Join(m.lines, "\n")
	}
	m.vp.SetContent(content)
	if atBottom {
		m.vp.GotoBottom()
	}
}

// previewSite is a project's page served for the Preview line.
type previewSite struct {
	url  string
	stop func()
}

// pageFileExts are the files a page is made of: a turn that changed one gets
// a Preview line.
var pageFileExts = map[string]bool{
	".html": true, ".htm": true, ".css": true, ".scss": true, ".js": true, ".mjs": true,
	".jsx": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true,
	".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".ico": true,
}

func touchesPage(files []touchedFile) bool {
	for _, f := range files {
		ext := strings.ToLower(path.Ext(f.Path))
		if f.Change != "deleted" && pageFileExts[ext] {
			return true
		}
	}
	return false
}

// previewLink is the address that opens what the agent made: the project's
// main page, served on a local port for the rest of the session (one server
// per project, so the address stays the same from turn to turn), or its dev
// server. It's "" when there's no page to open, such as a bundled app that
// isn't built yet.
func (m *model) previewLink() string {
	project := m.sess.Project
	if site := m.previews[project]; site != nil {
		return site.url
	}
	link, stop, err := m.sess.Registry.PreviewPage(project)
	if err != nil || link == "" {
		return ""
	}
	if m.previews == nil {
		m.previews = map[string]*previewSite{}
	}
	m.previews[project] = &previewSite{url: link, stop: stop}
	return link
}

// stopPreviews stops the pages served for Preview lines, when the TUI quits.
func (m *model) stopPreviews() {
	for _, site := range m.previews {
		site.stop()
	}
	m.previews = nil
}

var linkRE = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `)\]]+`)

// linkAt is the web address in the transcript under the mouse, at column x
// and row y of the screen, or "".
func (m *model) linkAt(x, y int) string {
	row := y - lipgloss.Height(m.headerView())
	if row < 0 || row >= m.vp.Height {
		return ""
	}
	i := m.vp.YOffset + row
	if i < 0 || i >= len(m.lines) {
		return ""
	}
	line := ansi.Strip(m.lines[i])
	for _, loc := range linkRE.FindAllStringIndex(line, -1) {
		start := ansi.StringWidth(line[:loc[0]])
		end := start + ansi.StringWidth(line[loc[0]:loc[1]])
		if x >= start && x < end {
			return line[loc[0]:loc[1]]
		}
	}
	return ""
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

// Tagline is what SpinUI is, under its name on the welcome and in the help.
const Tagline = "an agentic harness for spinning up great UI"

// welcomeTallHeight is the transcript height the full welcome needs: mark (4),
// tagline row, card (5), suggestions (4), hints and the blank rows between.
const welcomeTallHeight = 19

// welcomeColumn is how wide the welcome's column is in width columns.
func welcomeColumn(width int) int {
	return min(width-8, 60)
}

// welcomeMark is the mark's size on the welcome: the lettering when the
// transcript is tall enough for the full welcome, one line otherwise.
func (m *model) welcomeMark(width int) markSize {
	if m.vp.Height < welcomeTallHeight {
		return markLine
	}
	return pickMarkSize(welcomeColumn(width))
}

func (m *model) welcome(width int) string {
	cfg := m.sess.Config()
	col := welcomeColumn(width)
	tall := m.vp.Height >= welcomeTallHeight

	size := m.welcomeMark(width)
	if m.marks == nil {
		m.marks = make(map[markSize]string)
	}
	if _, ok := m.marks[size]; !ok {
		m.marks[size] = Wordmark(markWidth(size))
	}
	mark := m.marks[size]

	now := m.now()
	playing := size == markFull && m.introPlaying(now)
	if size == markFull && !playing && m.opts.Motion && !m.glintFrom.IsZero() {
		if band := glintAt(now.Sub(m.glintFrom), size); !math.IsNaN(band) {
			mark = renderLitMark(size, lipgloss.ColorProfile() == termenv.TrueColor, markLight{trail: 1, band: band, glow: 0.35})
		}
	}

	// Tagline left, version right, justified to the column.
	tagline := sMuted.Render(Tagline)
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
	// What SpinUI does before running a shell command (an install, a build, a
	// test run): ask first, or, after /auto, just run it.
	commands := sOK.Render("asks before each command") + sFaint.Render(" · /auto to skip")
	if m.autoApprove.Load() {
		commands = sWarn.Render("runs commands without asking") + sFaint.Render(" · /auto to ask")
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
			row("shell", commands),
		}, "\n"))

	layout := func(mark string) string {
		parts := []string{mark, "", tagline, "", card}
		if tall {
			try := []string{sFaint.Render("Try")}
			for _, ex := range []string{"add a dark mode toggle", "why does the build fail?", "write tests for the API"} {
				try = append(try, sAccent.Render("› ")+sText.Render(ex))
			}
			footer := "/help  ·  /model  ·  /open in browser  ·  ctrl+c twice to quit"
			if m.sess != nil && m.sess.HasSaved() {
				footer = "/resume last chat  ·  " + footer
			}
			parts = append(parts, "", strings.Join(try, "\n"), "",
				sFaint.Render(footer))
		}
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}
	content := layout(mark)

	h := m.vp.Height - 1
	if h < lipgloss.Height(content) {
		h = lipgloss.Height(content)
	}
	still := lipgloss.Place(width, h, lipgloss.Center, lipgloss.Center, content)
	if !playing {
		return still
	}

	// The intro plays over the welcome with the mark's place left blank,
	// and lands where Place puts the mark: the content's top left.
	markLines := strings.Split(mark, "\n")
	blank := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", lipgloss.Width(mark))+"\n", len(markLines)), "\n")
	cw, ch := lipgloss.Width(content), lipgloss.Height(content)
	profile := lipgloss.ColorProfile()
	scene := &introScene{
		width:      width,
		height:     h,
		cols:       cw,
		backdrop:   strings.Split(lipgloss.Place(width, h, lipgloss.Center, lipgloss.Center, layout(blank)), "\n"),
		final:      still,
		markRow:    centred(h, ch),
		markCol:    centred(width, cw),
		size:       size,
		trueColor:  profile == termenv.TrueColor,
		dark:       m.r != nil && m.r.dark,
		revealFrom: centred(h, ch),
		revealTo:   centred(h, ch) + ch,
		profile:    profile,
	}
	if scene.trueColor {
		scene.lead = trailWidth
	}
	return scene.frame(now.Sub(m.introAt))
}

// centred is where lipgloss.Place puts something size long in room, centred.
func centred(room, size int) int {
	gap := room - size
	if gap <= 0 {
		return 0
	}
	return gap - int(math.Round(float64(gap)*0.5))
}

// ── The intro ───────────────────────────────────────────────────────────────

func (m *model) now() time.Time {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now()
}

func (m *model) introPlaying(now time.Time) bool {
	return !m.introAt.IsZero() && !now.Before(m.introAt) && now.Sub(m.introAt) < introLength
}

// startIntro plays the intro the first time the window has a size, when the
// terminal takes motion and the full welcome, with the lettering, shows; and
// starts the glints. It gets one chance per launch.
func (m *model) startIntro() tea.Cmd {
	if !m.opts.Motion || m.introTried {
		return nil
	}
	m.introTried = true
	now := m.now()
	m.glintFrom = now
	if len(m.blocks) == 0 && m.welcomeMark(m.contentWidth()) == markFull {
		m.introAt = now
		m.glintFrom = now.Add(introLength)
	}
	m.introSeq++
	return m.nextIntroTick()
}

// skipIntro ends the intro at once: the still welcome shows.
func (m *model) skipIntro() tea.Cmd {
	m.introAt = time.Time{}
	m.glintFrom = m.now()
	m.refresh()
	return repaintAll()
}

// repaintAll has every line of the screen drawn afresh once the intro is
// over. Bubble Tea redraws only the lines that changed, trusting the
// terminal to have shown every frame; one that fell behind and lost some
// of the intro's output (a terminal in a web view, say) would keep stray
// cells. Bubble Tea repaints everything after a window size message, and
// tea.WindowSize asks for one.
func repaintAll() tea.Cmd {
	return tea.WindowSize()
}

// nextIntroTick schedules the next redraw: every frame while the intro
// plays or a glint crosses the welcome, otherwise when the next glint is due.
func (m *model) nextIntroTick() tea.Cmd {
	now := m.now()
	wait := introFrame
	switch {
	case m.introPlaying(now):
	case len(m.blocks) > 0:
		wait = glintEvery // no welcome to draw on; look again later
	default:
		if d := untilGlint(now.Sub(m.glintFrom)); d > 0 {
			wait = d
		}
	}
	seq := m.introSeq
	return tea.Tick(wait, func(time.Time) tea.Msg { return introTickMsg{seq: seq} })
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
	if q := m.queueView(); q != "" {
		sections = append(sections, q)
	}
	if menu := m.menuView(); menu != "" {
		sections = append(sections, menu)
	}
	if line := m.updateLineView(); line != "" {
		sections = append(sections, line)
	}
	sections = append(sections, m.inputView(), m.statusView())
	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m *model) headerView() string {
	cfg := m.sess.Config()
	left := " " + m.faceView(time.Now()) + " " + sBrand.Render("SpinUI") + "  " + sBold.Render(m.sess.Project) + "  " + sFaint.Render(tildePath(m.sess.Dir))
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
		if req.note != "" {
			note := "SpinUI asks because " + req.note
			body += sMuted.Render(ansi.Wordwrap(note, max(20, w-6), " ")) + "\n"
		}
		if m.mode == modeEditCmd {
			body += keys("enter", "run edited", "esc", "back")
		} else {
			body += keys("y", "run", "e", "edit", "a", "always (this session)", "n", "skip")
		}
	case approveTool:
		// Three short lines: the tool, what it does, the keys. The arguments
		// stay folded until j opens them.
		title := sWarn.Bold(true).Render("Use " + req.tool + "?")
		body = title + "  " + sFaint.Render(req.server+" MCP") + "\n"
		summary := req.summary
		if summary == "" {
			summary = "Runs a tool from the " + req.server + " MCP server."
		}
		body += sMuted.Render(clampLines(ansi.Wordwrap(summary, max(20, w-6), " "), 2)) + "\n"
		hasJSON := argsJSON(req.args, 1, w) != ""
		if req.showJSON && hasJSON {
			body += argsJSON(req.args, 12, w-6) + "\n"
		}
		pairs := []string{"y", "allow", "a", "always (this session)", "n", "deny"}
		if hasJSON {
			if req.showJSON {
				pairs = append(pairs, "j", "hide JSON")
			} else {
				pairs = append(pairs, "j", "show JSON")
			}
		}
		body += keys(pairs...)
	case approveSettings:
		title := sWarn.Bold(true).Render(req.title + "?")
		note := "changes SpinUI's settings, for every project"
		if req.label == tools.ExternalFilesLabel {
			note = "a file outside this project"
		}
		body = title + "  " + sFaint.Render(note) + "\n"
		if req.detail != "" {
			body += sMuted.Render(req.detail) + "\n"
		}
		body += keys("y", "allow", "n", "deny")
	case approvePlan:
		title := sWarn.Bold(true).Render("Build this plan?")
		if m.mode == modePlanNotes {
			body = title + "\n" + keys("enter", "send changes", "esc", "back")
		} else {
			body = title + "  " + sFaint.Render("the plan is shown above") + "\n" + keys("y", "approve & build", "e", "edit", "o", "open in browser", "n", "request changes", "esc", "reject")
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
			line := sKey.Render(fmt.Sprintf("%d", i+1)) + " " + sText.Render(optionLabel(opt.Label, i+1))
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

// optionNumberRe matches a number the model wrote at the start of an option
// label: "#1 ", "1. ", "1) ", "(1) ", "Option 1: ", "1 - ".
var optionNumberRe = regexp.MustCompile(`^\s*(?i:option\s*)?[#(]?(\d+)(?:[.):]+|\s)\s*(?:[-–—:]\s+)?(.+)$`)

// optionLabel is an option's label as the card shows it. The card numbers
// options itself, so a label that starts with its own number ("#1 Make the
// IDE work offline" as option 1) drops it rather than reading "1 #1 …". A
// label that names another number ("#3 …" as option 1) keeps it.
func optionLabel(label string, n int) string {
	m := optionNumberRe.FindStringSubmatch(label)
	if m == nil || m[1] != strconv.Itoa(n) || strings.TrimSpace(m[2]) == "" {
		return label
	}
	return strings.TrimSpace(m[2])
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
	// The textarea is inputMaxRows tall; show the rows its text fills.
	text := strings.Split(m.input.View(), "\n")
	if len(text) > m.inputRows {
		text = text[:m.inputRows]
	}
	return box.Render(lipgloss.JoinHorizontal(lipgloss.Top, prompt, strings.Join(text, "\n")))
}

// queueView lists the messages waiting for the current task to finish.
func (m *model) queueView() string {
	if len(m.queue) == 0 {
		return ""
	}
	const shown = 3
	w := m.width - 16
	var lines []string
	for i, text := range m.queue {
		if i == shown {
			lines = append(lines, sFaint.Render(fmt.Sprintf("            + %d more", len(m.queue)-shown)))
			break
		}
		label := "          "
		if i == 0 {
			label = "  Queued  "
		}
		lines = append(lines, sFaint.Render(label)+sMuted.Render("› "+oneLine(text, w)))
	}
	hint := "↑ edit the last · esc stop the task and keep them"
	if m.input.Value() != "" {
		hint = "esc stop the task and keep them"
	}
	lines = append(lines, sFaint.Render("          "+hint))
	return strings.Join(lines, "\n")
}

func (m *model) statusView() string {
	var left, after string // after goes behind what's running, once its room is known
	switch {
	case m.pending != nil:
		left = sWarn.Render("◆ ") + sText.Render(m.activity)
	case m.running:
		elapsed := formatDuration(time.Since(m.runStarted).Truncate(100 * time.Millisecond))
		left = m.spin.View() + " "
		if m.step > 0 {
			after += sFaint.Render(fmt.Sprintf("  step %d", m.step))
		}
		if n := len(m.turnFiles); n > 0 {
			after += sInfo.Render("  " + plural(n, "file", "files"))
		}
		after += sFaint.Render("  " + elapsed)
		if n := len(m.queue); n > 0 {
			after += sFaint.Render(fmt.Sprintf("  %d queued", n))
		}
	case time.Since(m.quitArmed) < quitWindow:
		left = sWarn.Render("Press Ctrl+C again to quit")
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
	switch {
	case len(m.menuItems()) > 0:
		hint = "↑↓ choose · tab fill in · enter run · esc close"
	case m.running:
		hint = "esc stop"
	case m.suggestionShown():
		hint = "tab fill in · esc dismiss"
	case m.input.Value() != "":
		hint = "shift+enter or \\ enter: new line"
	}
	right = append(right, sFaint.Render(hint))
	r := strings.Join(right, sFaint.Render(" · ")) + " "
	if m.pending == nil && m.running {
		activity := oneLine(m.currentActivity(), 50)
		if m.toolStep != "" && !m.thinkingMode {
			room := m.width - lipgloss.Width(" "+left+after+" "+r)
			activity = ToolStepActivity(activity, m.toolStep, m.toolCount, max(room, 20))
		}
		left += sText.Render(activity) + after
	}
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
		return "**No skills yet.** Install globally with `spinui skills add <folder | git URL>`, or for this project only with `spinui skills add --project <folder | git URL>` (or ask the agent to create one in `.spinui/skills/`)."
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

// brainSummary lists this project's .spinui/ Project Brain documents.
func brainSummary(dir string) string {
	var projSkills []string
	for _, sk := range skills.Discover(dir) {
		if sk.Scope == "project" {
			projSkills = append(projSkills, sk.Name)
		}
	}
	return brain.StatusMarkdown(dir, projSkills)
}

// argsJSON shows a tool call's arguments as indented JSON in the order the
// model wrote them, keys coloured, at most lines lines of width cells. Empty
// arguments ("", {}) show nothing.
func argsJSON(raw string, lines, width int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return ""
	}
	var buf bytes.Buffer
	text := raw
	if json.Indent(&buf, []byte(raw), "", "  ") == nil {
		text = buf.String()
	}
	rows := strings.Split(text, "\n")
	more := len(rows) > lines
	if more {
		rows = rows[:lines]
	}
	for i, r := range rows {
		r = ansi.Truncate(r, width, "…")
		if k := jsonKeyRe.FindStringSubmatchIndex(r); k != nil {
			rows[i] = r[:k[2]] + sInfo.Render(r[k[2]:k[3]]) + sFaint.Render(":") + sText.Render(r[k[3]+1:])
		} else {
			rows[i] = sText.Render(r)
		}
	}
	if more {
		rows = append(rows, sFaint.Render("…"))
	}
	return strings.Join(rows, "\n")
}

// jsonKeyRe finds the key at the start of an indented JSON line.
var jsonKeyRe = regexp.MustCompile(`^\s*("(?:[^"\\]|\\.)*"):`)

// ArgsLine is a tool call's arguments as one line of compact JSON, cut to
// width, for the one-shot CLI's approval question.
func ArgsLine(raw string, width int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return ""
	}
	var buf bytes.Buffer
	if json.Compact(&buf, []byte(raw)) == nil {
		raw = buf.String()
	}
	return ansi.Truncate(strings.Join(strings.Fields(raw), " "), width, "…")
}

// clampLines keeps the first n lines of s, ending the last kept one with "…"
// when there were more.
func clampLines(s string, n int) string {
	rows := strings.Split(s, "\n")
	if len(rows) <= n {
		return s
	}
	rows = rows[:n]
	rows[n-1] = strings.TrimRight(rows[n-1], " ") + "…"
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
