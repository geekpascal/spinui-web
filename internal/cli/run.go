package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"spinui/internal/agent"
	"spinui/internal/localrun"
	"spinui/internal/tools"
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
	approve := func(_ context.Context, toolName, args string) (bool, string, error) {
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
			// Asking for the task on the command line is the go-ahead.
			return true, args, nil
		case "ask_user": // no one to ask: carry on with defaults
			return false, args, nil
		}
		// Changes to SpinUI's own MCP servers and skills: ask, or with no one
		// to ask, skip unless --yes.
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

	streamed := false
	onEvent := func(e agent.Event) bool {
		switch e.Type {
		case "token":
			fmt.Print(e.Content)
			streamed = true
		case "continue":
			fmt.Fprintf(os.Stderr, "%s %s\n", mutedStyle.Render("↻"), mutedStyle.Render(e.Content))
		case "tool_call":
			if streamed {
				fmt.Println()
				streamed = false
			}
			fmt.Fprintf(os.Stderr, "%s %s %s\n", mutedStyle.Render("•"), e.Name, mutedStyle.Render(toolSummary(e.Name, e.Args)))
		case "tool_result":
			if e.Error != "" {
				fmt.Fprintf(os.Stderr, "  %s %s\n", errStyle.Render("✗"), firstLine(e.Error))
			}
		case "error":
			fmt.Fprintf(os.Stderr, "%s %s\n", errStyle.Render("✗"), e.Error)
		}
		return ctx.Err() == nil
	}

	answer, err := sess.Run(ctx, task, onEvent, approve)
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	if !streamed && strings.TrimSpace(answer) != "" {
		fmt.Println(answer)
	}
	return 0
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
	if name == "run_command" {
		c, _ := localrun.CommandArgs(args)
		return "$ " + c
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
