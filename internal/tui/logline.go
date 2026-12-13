package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The agent's steps read like function calls, each result hanging underneath:
//
//	● List(.)
//	  ⎿ 14 items
//	● Bash(find . -name "*.go")
//	  ⎿ exit 1 · path outside the workspace
//	● Bash(ls -la)
//	  ⎿ exit 0 · 0.2s
//	    -rw-r--r--  1 me  staff  8812 main.go
//	✻ Thought for 2s
//	● Edit(app.go)
//	  ⎿ +3 −1
//
// The terminal UI and `spinui run` both render with CallEntry, so they match.

// callIndent is where lines hung under a step's result start.
const callIndent = 4

// CallName is a tool's name as a call: "Bash", "Read", "Grep".
func CallName(name string) string {
	switch name {
	case "list_dir":
		return "List"
	case "list_projects":
		return "Projects"
	case "list_images":
		return "Images"
	case "read_file", "read_external_file":
		return "Read"
	case "fan_out":
		return "Scan"
	case "explore":
		return "Explore"
	case "grep_files":
		return "Grep"
	case "run_command":
		return "Bash"
	case "edit_file":
		return "Edit"
	case "write_file":
		return "Write"
	case "append_file":
		return "Append"
	case "delete_file", "delete_dir":
		return "Delete"
	case "import_file":
		return "Copy"
	case "view_image":
		return "View"
	case "fetch_url":
		return "Fetch"
	case "web_search":
		return "WebSearch"
	case "diff_files":
		return "Diff"
	case "git_history":
		return "GitLog"
	case "manage_plan":
		return "Plan"
	case "ask_user":
		return "Ask"
	case "use_skill":
		return "Skill"
	case "load_tools":
		return "LoadTools"
	case "project_brain":
		return "Brain"
	case "remember", "recall":
		return "Memory"
	case "lint_code":
		return "Lint"
	case "read_dev_logs":
		return "DevLogs"
	case "check_page":
		return "CheckPage"
	case "look_at_site":
		return "LookAtSite"
	case "clone_site":
		return "CloneSite"
	case "take_design":
		return "TakeDesign"
	case "compare_design":
		return "CompareDesign"
	case "rename_project":
		return "Rename"
	case "undo":
		return "Undo"
	case "design_tool":
		return "Design"
	}
	if server, tool := externalToolName(name); server != "" {
		return server + "." + tool
	}
	return name
}

// StepCall is a step's name and arguments as a call, from how the tool
// describes itself: a batch of reads is Read(a, b, c), a search is
// Grep("TODO", internal/).
func StepCall(name string, w ToolWords) (call, args string) {
	call, args = CallName(name), w.Target
	switch name {
	case "fan_out", "explore":
		if w.Done == "Read" {
			call = "Read"
		}
		if w.Note != "" {
			args = w.Note
		}
	case "grep_files":
		args = strings.Replace(args, `" in `, `", `, 1)
	}
	return call, args
}

// CallEntry is one step.
type CallEntry struct {
	Icon      string         // ●, ✗, ○ or a spinner, already coloured
	Name      string         // "Bash"
	NameStyle lipgloss.Style //
	Args      string         // what it acted on (plain text)
	Result    string         // the ⎿ line, already coloured; "" for none
}

// Render draws the call line, and the result line under it when there is one.
func (e CallEntry) Render(width int) string {
	head := e.Icon + " " + e.NameStyle.Render(e.Name)
	if e.Args != "" {
		room := width - lipgloss.Width(head) - 3
		if room < 8 {
			room = 8
		}
		head += sMuted.Render("(" + ansi.Truncate(e.Args, room, "…") + ")")
	}
	if e.Result == "" {
		return head
	}
	room := width - 5
	if room < 8 {
		room = 8
	}
	return head + "\n" + sFaint.Render("  ⎿ ") + ansi.Truncate(e.Result, room, "…")
}

// HangUnder indents lines under a step's result.
func HangUnder(lines []string, width int, style lipgloss.Style) string {
	pad := strings.Repeat(" ", callIndent)
	room := width - callIndent - 1
	if room < 10 {
		room = 10
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = pad + style.Render(ansi.Truncate(strings.TrimRight(ansi.Strip(l), " "), room, "…"))
	}
	return strings.Join(out, "\n")
}

// joinResult joins a step's result parts with " · ", skipping empty ones.
func joinResult(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, sFaint.Render(" · "))
}

// stepDuration is shown when a step took a second or more: "4.2s", "1m05s".
func stepDuration(d time.Duration) string {
	if d < time.Second {
		return ""
	}
	return sFaint.Render(formatDuration(d))
}

// thoughtLine is a finished thought: "✻ Thought for 3s", or "✻ Thought".
func thoughtLine(d time.Duration) string {
	if d < time.Second {
		return "✻ Thought"
	}
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("✻ Thought for %ds", int(d.Seconds()))
	}
	return fmt.Sprintf("✻ Thought for %dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// LogTagStyle colours a step's name by what it does; a failed step is red.
func LogTagStyle(name string, failed bool) lipgloss.Style {
	if failed {
		return sErr.Bold(true)
	}
	return toolLabelStyle(name)
}
