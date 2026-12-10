package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"spinui/internal/tools"
)

// restartLogLines is how much of a server's log a failed restart reports.
const restartLogLines = 20

// restartPreview stops a project's preview server and starts it again, the
// way the Preview starts it, then waits until the new one answers or fails.
// It's the agent's restart_preview, for a change the running server doesn't
// pick up by itself: a Flask app's app.py, say. A static site has no server
// of its own to restart: SpinUI serves its files as they are.
func (s *Server) restartPreview(ctx context.Context, sessionID, project string) tools.PreviewRestart {
	plan := detectPreviewMode(sessionID, project)
	if plan.Mode == PreviewModeStatic || plan.Mode == PreviewModeStaticBuild {
		return tools.PreviewRestart{State: "static"}
	}

	// The new server reports its pages' errors where the old one did: to
	// the IDE whose Preview shows it.
	studio := ""
	if old := s.devServers.get(sessionID, project); old != nil {
		studio = old.getStudioOrigin()
	}
	s.devServers.stop(sessionID, project)
	status, body := s.startPreview(sessionID, project, studio, false)
	if status >= http.StatusBadRequest {
		msg := "it didn't start"
		if m, ok := body.(map[string]string); ok && m["error"] != "" {
			msg = m["error"]
		}
		return tools.PreviewRestart{State: "failed", Error: msg}
	}

	deadline := time.NewTimer(devServerStartTimeout + 5*time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		entry := s.devServers.get(sessionID, project)
		if entry == nil {
			return tools.PreviewRestart{State: "failed", Error: "it was stopped before it was ready"}
		}
		snap := entry.snapshot()
		switch snap["state"] {
		case string(devServerReady):
			url, _ := snap["url"].(string)
			return tools.PreviewRestart{State: "ready", URL: url}
		case string(devServerFailed), string(devServerStopped):
			msg, _ := snap["error"].(string)
			return tools.PreviewRestart{State: "failed", Error: msg, Log: lastLogLines(entry, restartLogLines)}
		}
		select {
		case <-ctx.Done():
			// The run was stopped. The server goes on starting, for the
			// Preview.
			return tools.PreviewRestart{State: "failed", Error: "stopped while the server was starting"}
		case <-deadline.C:
			return tools.PreviewRestart{
				State: "failed",
				Error: fmt.Sprintf("it wasn't ready after %s", devServerStartTimeout),
				Log:   lastLogLines(entry, restartLogLines),
			}
		case <-tick.C:
		}
	}
}

// lastLogLines is the text of a server's last n log lines.
func lastLogLines(entry *devServerEntry, n int) []string {
	lines, _ := entry.logsSince(0)
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = line.Text
	}
	return out
}
