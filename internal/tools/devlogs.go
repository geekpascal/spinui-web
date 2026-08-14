package tools

import (
	"fmt"
	"strings"
)

// PreviewLogLine is one buffered line from a project's preview / dev server.
type PreviewLogLine struct {
	Seq    int64
	Stream string
	Text   string
	Time   string
}

// PreviewLogsSnapshot is the agent's view of the Output panel's dev-server stream.
type PreviewLogsSnapshot struct {
	State   string
	Error   string
	URL     string
	Lines   []PreviewLogLine
	NextSeq int64
}

// PreviewLogsFunc reads buffered preview/dev-server logs for a project.
type PreviewLogsFunc func(project string, since int64) PreviewLogsSnapshot

// SetPreviewLogs wires the live preview log buffer so the agent can read it.
func (r *Registry) SetPreviewLogs(fn PreviewLogsFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.previewLogs = fn
}

func (r *Registry) readDevLogsTool() Tool {
	return Tool{
		Name: "read_dev_logs",
		Description: "Read stdout/stderr from the open project's preview or dev server " +
			"(the same stream as the Output panel). Use this when preview is blank, " +
			"compile/runtime errors appear, login/API calls fail, or you need to see " +
			"why the server crashed. Does not start or stop the server.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tail": map[string]any{
					"type":        "integer",
					"description": "How many of the newest lines to return (default 120, max 500)",
				},
			},
		},
		Execute: func(args map[string]any) Result {
			r.mu.Lock()
			fn := r.previewLogs
			project := r.activeProject
			r.mu.Unlock()
			if fn == nil {
				return Result{Error: "preview logs are not available in this session"}
			}
			project = strings.TrimSpace(project)
			if project == "" {
				return Result{Error: "no active project — open a project to read preview logs"}
			}

			tail := 120
			if n, ok := args["tail"].(float64); ok && n > 0 {
				tail = int(n)
			}
			if tail > 500 {
				tail = 500
			}

			snap := fn(project, 0)
			if snap.State == "" || snap.State == "stopped" {
				msg := "No preview/dev server is running for " + project + ". " +
					"Logs appear here after the Preview tab starts the app."
				if snap.Error != "" {
					msg += "\nLast error: " + snap.Error
				}
				return Result{Output: msg}
			}

			lines := snap.Lines
			if len(lines) > tail {
				lines = lines[len(lines)-tail:]
			}

			var b strings.Builder
			fmt.Fprintf(&b, "Preview %s", snap.State)
			if snap.URL != "" {
				fmt.Fprintf(&b, "  %s", snap.URL)
			}
			fmt.Fprintf(&b, "  (%s)\n", project)
			if snap.Error != "" {
				fmt.Fprintf(&b, "Error: %s\n", snap.Error)
			}
			if len(lines) == 0 {
				b.WriteString("(no log lines yet)\n")
				return Result{Output: b.String()}
			}
			for _, line := range lines {
				stream := line.Stream
				if stream == "" {
					stream = "stdout"
				}
				fmt.Fprintf(&b, "%s | %s\n", stream, line.Text)
			}
			return Result{Output: strings.TrimRight(b.String(), "\n")}
		},
	}
}
