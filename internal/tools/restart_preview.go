package tools

import (
	"context"
	"fmt"
	"strings"
)

// PreviewRestart is what restarting a project's preview server came to.
type PreviewRestart struct {
	// State is "ready", "failed", or "static" for a static site, which
	// SpinUI serves from its files and so has no server to restart.
	State string
	URL   string
	Error string
	// Log is the server's last lines, when it failed.
	Log []string
}

// PreviewRestartFunc stops a project's preview server and starts it again,
// then waits until it answers or fails.
type PreviewRestartFunc func(ctx context.Context, project string) PreviewRestart

// SetPreviewRestart wires restarting the preview server, which only the
// browser IDE runs: restart_preview is offered once this is set.
func (r *Registry) SetPreviewRestart(fn PreviewRestartFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.previewRestart = fn
}

func (r *Registry) restartPreviewTool() Tool {
	run := func(ctx context.Context) Result {
		r.mu.Lock()
		fn := r.previewRestart
		project := strings.TrimSpace(r.activeProject)
		r.mu.Unlock()
		if fn == nil {
			return Result{Error: "the preview server can only be restarted in the browser IDE"}
		}
		if project == "" {
			return Result{Error: "no active project — open a project to restart its preview"}
		}
		got := fn(ctx, project)
		switch got.State {
		case "static":
			return Result{Output: project + " is a static site: SpinUI serves its files as they are, so there's no server to restart. The Preview shows a change when it reloads."}
		case "ready":
			return Result{Output: fmt.Sprintf("Restarted the preview server for %s: it's running at %s. The Preview reloads on it.", project, got.URL)}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "The preview server for %s didn't start again", project)
		if got.Error != "" {
			fmt.Fprintf(&b, ": %s", got.Error)
		}
		if len(got.Log) > 0 {
			b.WriteString("\nIts last lines:\n")
			b.WriteString(strings.Join(got.Log, "\n"))
		}
		return Result{Error: b.String()}
	}
	return Tool{
		Name: "restart_preview",
		Description: "Stop the open project's preview server (its dev server: Flask, Django, FastAPI, " +
			"Express, Vite, Next.js, and so on) and start it again, then wait until it answers. " +
			"Use it after a change the running server doesn't pick up by itself: the app's server " +
			"code (app.py, server.js, main.go), its config or settings, .env, or packages you " +
			"installed. Don't ask the user to restart the server; restart it with this. Returns " +
			"the new address, or why it didn't start, with the end of its log. Not needed for a " +
			"static site.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(map[string]any) Result { return run(context.Background()) },
		ExecuteContext: func(ctx context.Context, _ map[string]any) Result {
			return run(ctx)
		},
	}
}
