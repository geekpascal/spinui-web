package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"

	"spinui/internal/agent"
	"spinui/internal/localrun"
	"spinui/internal/tools"
	"spinui/internal/tui"
)

var (
	cliInfoStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0969DA", Dark: "#58A6FF"}).Bold(true)
	cliAddStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#1A7F37", Dark: "#3FB950"})
	cliDelStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#CF222E", Dark: "#F85149"})
	cliModStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#9A6700", Dark: "#E3B341"}).Bold(true)
	cliRunStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"}).Bold(true)
)

// cmdRun runs one task non-interactively and prints the result.
func cmdRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "run shell commands without asking")
	dir := fs.String("dir", ".", "folder to work in")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	task := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if task == "" {
		task = readTaskFromStdin()
	}
	if task == "" {
		fmt.Fprintf(os.Stderr, "%s give the task in quotes: spinui run \"add a health check endpoint\"\n", errStyle.Render("✗"))
		return 2
	}
	return runOnce(*dir, task, *yes)
}

type cliTouchedFile struct {
	Path    string
	Change  string
	Added   int
	Removed int
}

// cliSpinner renders an animated single-line status spinner on stderr when
// stderr is an interactive terminal. It clears its line cleanly before any
// stdout/stderr output or approval prompt.
type cliSpinner struct {
	tty    bool
	mu     sync.Mutex
	active bool
	label  string
	frame  int
	start  time.Time
	stopCh chan struct{}
	doneCh chan struct{}
}

func newCLISpinner(tty bool) *cliSpinner {
	return &cliSpinner{tty: tty, start: time.Now()}
}

func (s *cliSpinner) Start(label string) {
	if !s.tty {
		return
	}
	s.mu.Lock()
	s.label = label
	if s.active {
		s.mu.Unlock()
		return
	}
	s.active = true
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	stopCh, doneCh := s.stopCh, s.doneCh
	s.mu.Unlock()

	go func() {
		defer close(doneCh)
		tick := time.NewTicker(90 * time.Millisecond)
		defer tick.Stop()
		for {
			s.drawFrame()
			select {
			case <-stopCh:
				return
			case <-tick.C:
			}
		}
	}()
}

func (s *cliSpinner) Set(label string) {
	if !s.tty {
		return
	}
	s.mu.Lock()
	s.label = label
	active := s.active
	s.mu.Unlock()
	if !active {
		s.Start(label)
	}
}

func (s *cliSpinner) Pause() {
	if !s.tty {
		return
	}
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	s.active = false
	close(s.stopCh)
	doneCh := s.doneCh
	s.mu.Unlock()
	<-doneCh
	fmt.Fprint(os.Stderr, "\r\033[K")
}

func (s *cliSpinner) drawFrame() {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	f := spinnerFrames[s.frame%len(spinnerFrames)]
	s.frame++
	label := s.label
	elapsed := time.Since(s.start).Truncate(100 * time.Millisecond)
	s.mu.Unlock()
	fmt.Fprintf(os.Stderr, "\r\033[K%s %s %s", brandStyle.Render(f), label, mutedStyle.Render(fmt.Sprintf("%.1fs", elapsed.Seconds())))
}

func runOnce(dir, task string, autoApprove bool) int {
	sess, err := localrun.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg := sess.Config()
	fmt.Fprintf(os.Stderr, "%s %s %s\n", brandStyle.Render("◆ SpinUI"), boldStyle.Render(sess.Project),
		mutedStyle.Render(cfg.Provider+" · "+cfg.Model))

	interactive := isTerminal(os.Stdin)
	spin := newCLISpinner(isTerminal(os.Stderr))
	defer spin.Pause()

	approve := func(_ context.Context, toolName, args string) (bool, string, error) {
		spin.Pause()
		switch toolName {
		case "run_command":
			command, _ := localrun.CommandArgs(args)
			if autoApprove {
				return true, args, nil
			}
			if !interactive {
				fmt.Fprintf(os.Stderr, "%s skipped %s %s\n", warnStyle.Render("!"), cmdStyle.Render("$ "+command), mutedStyle.Render("(pass --yes to allow commands)"))
				return false, args, nil
			}
			return askYesNo(fmt.Sprintf("Run %s ?", cmdStyle.Render("$ "+command))), args, nil
		case "manage_plan":
			return true, args, nil
		case "ask_user":
			return false, args, nil
		}
		if sess.Registry.NeedsApproval(toolName, args) {
			title, detail := sess.Registry.Describe(toolName, args)
			if autoApprove {
				return true, args, nil
			}
			if !interactive {
				fmt.Fprintf(os.Stderr, "%s skipped: %s %s\n", warnStyle.Render("!"), title, mutedStyle.Render("(pass --yes to allow it)"))
				return false, args, nil
			}
			if detail != "" {
				fmt.Println(mutedStyle.Render(detail))
			}
			return askYesNo(title + "?"), args, nil
		}
		if tools.ExternalNeedsApproval(toolName) {
			server, tool := tools.DescribeExternal(toolName)
			if autoApprove {
				return true, args, nil
			}
			if !interactive {
				fmt.Fprintf(os.Stderr, "%s skipped %s from %s %s\n", warnStyle.Render("!"), tool, server, mutedStyle.Render("(pass --yes to allow MCP tools)"))
				return false, args, nil
			}
			return askYesNo(fmt.Sprintf("Use %s from the %s MCP server?", cmdStyle.Render(tool), server)), args, nil
		}
		return true, args, nil
	}

	var touched []cliTouchedFile
	recordTouched := func(path, change string, added, removed int) {
		for i := range touched {
			if touched[i].Path == path {
				touched[i].Added += added
				touched[i].Removed += removed
				if change == "deleted" || (touched[i].Change != "created" && change != "") {
					touched[i].Change = change
				}
				return
			}
		}
		touched = append(touched, cliTouchedFile{Path: path, Change: change, Added: added, Removed: removed})
	}

	var totalTokens int
	var totalCost float64
	streamed := false

	// Tool paths are shown relative to the open project, as the TUI shows them.
	project := sess.Registry.ActiveProjectName()
	if project == "" {
		project = sess.Project
	}
	started := map[string][]time.Time{} // per tool: when each call in flight began

	spin.Start("Thinking…")
	onEvent := func(e agent.Event) bool {
		switch e.Type {
		case "token":
			spin.Pause()
			fmt.Print(e.Content)
			streamed = true
		case "reasoning":
			spin.Set("Thinking…")
		case "continue":
			spin.Pause()
			fmt.Fprintf(os.Stderr, "%s %s\n", mutedStyle.Render("↻"), mutedStyle.Render(e.Content))
			spin.Start("Continuing…")
		case "tool_call":
			spin.Pause()
			if streamed {
				fmt.Println()
				streamed = false
			}
			started[e.Name] = append(started[e.Name], time.Now())
			spin.Start(tui.ToolActivity(e.Name, e.Args, project))
		case "tool_result":
			spin.Pause()
			var took time.Duration
			if q := started[e.Name]; len(q) > 0 {
				took, started[e.Name] = time.Since(q[0]), q[1:]
			}
			fmt.Fprintln(os.Stderr, cliToolLine(e, project, took))
			if e.Error == "" && e.Path != "" && e.Change != "" && e.Change != "error" {
				recordTouched(tui.RelPath(e.Path, project), e.Change, e.LinesAdded, e.LinesRemoved)
			}
			spin.Start("Thinking…")
		case "usage":
			totalTokens += e.TotalTokens
			totalCost += e.CostUSD
		case "error":
			spin.Pause()
			fmt.Fprintf(os.Stderr, "%s %s\n", errStyle.Render("✗"), e.Error)
		}
		return ctx.Err() == nil
	}

	answer, err := sess.Run(ctx, task, onEvent, approve)
	spin.Pause()
	if streamed {
		fmt.Println()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	if !streamed && strings.TrimSpace(answer) != "" {
		fmt.Println(answer)
	}
	if len(touched) > 0 {
		printCLIFilesSummary(touched)
	}
	if totalTokens > 0 {
		meta := fmt.Sprintf("%d tokens", totalTokens)
		if totalCost > 0 {
			meta += fmt.Sprintf(" · $%.4f", totalCost)
		}
		fmt.Fprintf(os.Stderr, "%s\n", mutedStyle.Render(meta))
	}
	return 0
}

func printCLIFileDelta(path, change string, added, removed int) {
	var badge string
	switch change {
	case "created":
		badge = cliAddStyle.Bold(true).Render("A")
	case "deleted":
		badge = cliDelStyle.Bold(true).Render("D")
	default:
		badge = cliModStyle.Render("M")
	}
	var parts []string
	if added > 0 {
		parts = append(parts, cliAddStyle.Render(fmt.Sprintf("+%d", added)))
	}
	if removed > 0 {
		parts = append(parts, cliDelStyle.Render(fmt.Sprintf("−%d", removed)))
	}
	if len(parts) > 0 {
		fmt.Fprintf(os.Stderr, "  %s %s  %s\n", badge, path, strings.Join(parts, " "))
	} else {
		fmt.Fprintf(os.Stderr, "  %s %s\n", badge, path)
	}
}

func printCLIFilesSummary(files []cliTouchedFile) {
	totalAdd, totalDel := 0, 0
	for _, f := range files {
		totalAdd += f.Added
		totalDel += f.Removed
	}
	var totals []string
	if totalAdd > 0 {
		totals = append(totals, cliAddStyle.Render(fmt.Sprintf("+%d", totalAdd)))
	}
	if totalDel > 0 {
		totals = append(totals, cliDelStyle.Render(fmt.Sprintf("−%d", totalDel)))
	}
	header := boldStyle.Render(fmt.Sprintf("Files changed (%d)", len(files)))
	if len(totals) > 0 {
		header += "  " + strings.Join(totals, " ")
	}
	fmt.Fprintf(os.Stderr, "\n%s\n", header)
	for _, f := range files {
		printCLIFileDelta(f.Path, f.Change, f.Added, f.Removed)
	}
}

// cliToolLine is one finished tool call, worded as the terminal UI words it:
// "● Read README.md · 120 lines", "● Edited app.go +3 −1", "✗ Run go test · exit 1".
func cliToolLine(e agent.Event, project string, took time.Duration) string {
	w := tui.DescribeTool(e.Name, e.Args, project)
	icon, verb := mutedStyle.Render("●"), w.Finished(e.Change)
	var extras []string
	if w.Note != "" {
		extras = append(extras, mutedStyle.Render(w.Note))
	}
	switch {
	case tui.ToolSkipped(e.Error):
		icon, verb = mutedStyle.Render("○"), w.Base
		extras = append(extras, mutedStyle.Render("skipped"))
	case e.Error != "":
		icon, verb = errStyle.Render("✗"), w.Base
		if reason := tui.ToolFailureReason(e.Error); reason != "" {
			extras = append(extras, errStyle.Render(reason))
		}
	default:
		if s := tui.ToolResultSummary(e.Name, e.Output); s != "" {
			extras = append(extras, mutedStyle.Render(s))
		}
	}
	if took >= time.Second {
		extras = append(extras, mutedStyle.Render(fmt.Sprintf("%.1fs", took.Seconds())))
	}

	line := icon + " " + cliVerbStyle(e.Name).Render(verb)
	if w.Target != "" {
		line += " " + w.Target
	}
	var stats []string
	if e.Error == "" && e.LinesAdded > 0 {
		stats = append(stats, cliAddStyle.Render(fmt.Sprintf("+%d", e.LinesAdded)))
	}
	if e.Error == "" && e.LinesRemoved > 0 {
		stats = append(stats, cliDelStyle.Render(fmt.Sprintf("−%d", e.LinesRemoved)))
	}
	if len(stats) > 0 {
		line += " " + strings.Join(stats, " ")
	}
	if len(extras) > 0 {
		sep := mutedStyle.Render(" · ")
		line += sep + strings.Join(extras, sep)
	}
	return line
}

// cliVerbStyle colours a tool's verb by what the tool does, with the same
// groups as the terminal UI.
func cliVerbStyle(name string) lipgloss.Style {
	switch tui.ToolKind(name) {
	case "read":
		return cliInfoStyle
	case "write":
		return cliAddStyle.Bold(true)
	case "edit":
		return cliModStyle
	case "delete":
		return cliDelStyle.Bold(true)
	case "run":
		return cliRunStyle
	}
	return boldStyle
}

func askYesNo(question string) bool {
	fmt.Fprintf(os.Stderr, "%s %s %s ", warnStyle.Render("?"), question, mutedStyle.Render("[y/N]"))
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}
