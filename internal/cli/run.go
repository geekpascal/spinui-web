package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/lipgloss"

	"spinui/internal/agent"
	"spinui/internal/localrun"
	"spinui/internal/tools"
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
				fmt.Fprintf(os.Stderr, "%s skipped: %s %s\n", warnStyle.Render("!"), title, mutedStyle.Render("(pass --yes to allow settings changes)"))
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

	spin.Start("Thinking…")
	onEvent := func(e agent.Event) bool {
		switch e.Type {
		case "token":
			spin.Pause()
			fmt.Print(e.Content)
			streamed = true
		case "reasoning":
			spin.Set("Reasoning…")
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
			detail := toolSummary(e.Name, e.Args)
			label := cliToolLabelStyled(e.Name)
			if detail != "" {
				fmt.Fprintf(os.Stderr, "%s %s %s\n", mutedStyle.Render("●"), label, mutedStyle.Render(detail))
			} else {
				fmt.Fprintf(os.Stderr, "%s %s\n", mutedStyle.Render("●"), label)
			}
			spin.Start(cliToolVerb(e.Name, detail))
		case "tool_result":
			spin.Pause()
			if e.Error != "" {
				fmt.Fprintf(os.Stderr, "  %s %s\n", errStyle.Render("✗"), errStyle.Render(firstLine(e.Error)))
			} else if e.Path != "" && e.Change != "" && e.Change != "error" {
				recordTouched(e.Path, e.Change, e.LinesAdded, e.LinesRemoved)
				printCLIFileDelta(e.Path, e.Change, e.LinesAdded, e.LinesRemoved)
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

func cliToolLabel(name string) string {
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
	case "grep_files":
		return "Search"
	case "fan_out":
		return "Inspect"
	case "explore":
		return "Explore"
	case "diff_files":
		return "Compare"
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
	case "lint_code":
		return "Lint"
	}
	return strings.ReplaceAll(name, "_", " ")
}

func cliToolLabelStyled(name string) string {
	label := cliToolLabel(name)
	switch name {
	case "read_file", "list_dir", "grep_files", "fan_out", "explore", "diff_files", "git_history", "web_search", "fetch_url":
		return cliInfoStyle.Render(label)
	case "write_file", "append_file":
		return cliAddStyle.Bold(true).Render(label)
	case "edit_file":
		return cliModStyle.Render(label)
	case "delete_file", "delete_dir":
		return cliDelStyle.Bold(true).Render(label)
	case "run_command":
		return cliRunStyle.Render(label)
	default:
		return boldStyle.Render(label)
	}
}

func cliToolVerb(name, detail string) string {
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
	case "grep_files":
		verb = "Searching"
	case "fan_out":
		verb = "Inspecting"
	case "explore":
		verb = "Exploring"
	case "run_command":
		verb = "Running"
	case "web_search":
		verb = "Searching web"
	case "fetch_url":
		verb = "Fetching"
	case "lint_code":
		verb = "Linting"
	default:
		verb = cliToolLabel(name)
	}
	if detail == "" {
		return verb + "…"
	}
	if len(detail) > 48 {
		detail = detail[:47] + "…"
	}
	return verb + " " + detail + "…"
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

func toolSummary(name, args string) string {
	switch name {
	case "run_command":
		c, _ := localrun.CommandArgs(args)
		return "$ " + c
	case "fan_out":
		var payload struct {
			Calls []struct {
				Tool string         `json:"tool"`
				Args map[string]any `json:"args"`
			} `json:"calls"`
		}
		if json.Unmarshal([]byte(args), &payload) == nil && len(payload.Calls) > 0 {
			var names []string
			for _, c := range payload.Calls {
				for _, k := range []string{"path", "pattern", "query"} {
					if v, _ := c.Args[k].(string); strings.TrimSpace(v) != "" {
						names = append(names, filepath.Base(strings.TrimSpace(v)))
						break
					}
				}
			}
			if len(names) > 3 {
				names = append(names[:3], "…")
			}
			if len(names) > 0 {
				return fmt.Sprintf("%d files · %s", len(payload.Calls), strings.Join(names, ", "))
			}
			return fmt.Sprintf("%d parallel checks", len(payload.Calls))
		}
		return "project files"
	case "explore":
		if g := jsonField(args, "goal"); g != "" {
			return g
		}
	case "grep_files":
		if q := jsonField(args, "pattern"); q != "" {
			return fmt.Sprintf("%q", q)
		}
	case "web_search":
		return jsonField(args, "query")
	case "fetch_url":
		return jsonField(args, "url")
	}
	if p := jsonField(args, "path"); p != "" {
		return p
	}
	return ""
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
