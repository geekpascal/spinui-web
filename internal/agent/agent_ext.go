// Package agent: agent_ext.go — extensions to the Agent that add caching,
// error pattern learning, progress tracking, and verification without changing
// the existing Agent struct. Uses sync.Once for lazy initialization.

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// ── Per-session state ───────────────────────────────────────────────────────
//
// The tool cache, error learner and progress tracker used to be process-wide
// singletons. Two sessions running at once then shared one cache keyed only by
// tool name and arguments, so session B could be handed session A's
// read_file("app/index.html"). Everything is now keyed by the session's tool
// registry — one per workspace.

type runState struct {
	cache    *toolCache
	learner  *errorLearner
	progress *progressTracker
}

var (
	runStatesMu sync.Mutex
	runStates   = make(map[*tools.Registry]*runState)
)

func stateFor(reg *tools.Registry) *runState {
	runStatesMu.Lock()
	defer runStatesMu.Unlock()
	st, ok := runStates[reg]
	if !ok {
		st = &runState{cache: newToolCache(), learner: newErrorLearner(), progress: newProgressTracker()}
		runStates[reg] = st
	}
	return st
}

// Forget drops what was kept for a registry: its tool cache, error patterns
// and progress. Each run has a registry of its own, so the server calls this
// when the run ends.
func Forget(reg *tools.Registry) {
	runStatesMu.Lock()
	defer runStatesMu.Unlock()
	delete(runStates, reg)
}

func getCache(reg *tools.Registry) *toolCache { return stateFor(reg).cache }

func getLearner(reg *tools.Registry) *errorLearner { return stateFor(reg).learner }

// resetErrorLearner clears accumulated error patterns at the start of a run.
func resetErrorLearner(reg *tools.Registry) {
	getLearner(reg).reset()
}

// ── Enhanced tool execution ──────────────────────────────────────────────────

// runToolCached executes a tool call with intra-turn caching for read-only tools.
// Returns the result and whether it was served from cache.
func runToolCached(reg *tools.Registry, toolName, args string) (res tools.Result, cached bool) {
	return runToolCachedCtx(context.Background(), reg, toolName, args)
}

// runToolCachedCtx is runToolCached for a call the agent run makes: when ctx
// is done (the user stopped the run), a running command stops too.
func runToolCachedCtx(ctx context.Context, reg *tools.Registry, toolName, args string) (res tools.Result, cached bool) {
	defer func() {
		if rec := recover(); rec != nil {
			res = tools.Result{Error: fmt.Sprintf("internal error in %s: %v", toolName, rec)}
			cached = false
		}
	}()

	cache := getCache(reg)

	// Only cache read-only tools
	if isReadOnlyTool(toolName) {
		if hit, ok := cache.get(toolName, args); ok {
			if cachedRes, ok := hit.(tools.Result); ok {
				cachedRes.Output = fmt.Sprintf("[cached] %s", cachedRes.Output)
				return cachedRes, true
			}
		}
	}

	// A write that lands while this read is running bumps the generation, and
	// the now-stale result is not cached (prefetch runs concurrently).
	gen := cache.generation()
	res = reg.RunContext(ctx, toolName, args)

	// Cache successful read-only results
	if isReadOnlyTool(toolName) && res.Error == "" {
		cache.setAt(gen, toolName, args, res)
	}

	return res, false
}

// invalidateToolCache drops cached reads after anything that may have changed
// files, so a read after a write in the same step sees the new content.
func invalidateToolCache(reg *tools.Registry) {
	getCache(reg).clear()
}

// changesFiles reports whether a tool can change what read-only tools return.
func changesFiles(toolName string) bool {
	if isFileMutationTool(toolName) {
		return true
	}
	switch toolName {
	case "run_command", "rename_project", "undo", "git_rollback", "manage_plan", "remember", "project_brain":
		return true
	}
	return false
}

func isReadOnlyTool(name string) bool {
	switch name {
	case "read_file", "list_dir", "list_projects", "grep_files",
		"diff_files", "lint_code", "fetch_url", "web_search",
		"git_history", "list_images":
		return true
	}
	return false
}

// clearToolCache clears the intra-turn cache (called at start of each turn).
func clearToolCache(reg *tools.Registry) {
	getCache(reg).clear()
}

// ── Error learning integration ───────────────────────────────────────────────

// learnFromFailure records a tool failure pattern for future guidance.
func learnFromFailure(reg *tools.Registry, toolName, args, errMsg string) {
	getLearner(reg).observe(toolName, args, errMsg)
}

// errorGuidance returns corrective guidance based on accumulated error patterns.
func errorGuidance(reg *tools.Registry) string {
	return getLearner(reg).guidance()
}

// ── Progress tracking ────────────────────────────────────────────────────────

// trackStep advances the session's progress tracker and returns guidance if
// near budget. Step 1 starts a fresh run.
func trackStep(reg *tools.Registry, step int) string {
	st := stateFor(reg)
	runStatesMu.Lock()
	defer runStatesMu.Unlock()
	if step <= 1 || st.progress == nil {
		st.progress = newProgressTracker()
	}
	st.progress.step = step
	return st.progress.advance()
}

// ── Verification injection ───────────────────────────────────────────────────

// buildVerificationInjection creates the verification prompt to append
// before the final answer if the agent has been doing file work.
func buildVerificationInjection(task string, history []llm.Message) string {
	hasWrites := false
	for _, msg := range history {
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			for _, tc := range msg.ToolCalls {
				switch tc.Function.Name {
				case "write_file", "append_file", "edit_file", "delete_file", "delete_dir", "rename_project":
					hasWrites = true
				}
			}
			if hasWrites {
				break
			}
		}
	}
	if !hasWrites {
		return ""
	}

	return fmt.Sprintf(`

## Self-Verification (do this NOW)

Before delivering your final answer, quickly:
1. Re-read the user's request: "%s"
2. Verify every requested feature, file, or change was addressed
3. If anything is missing or wrong, fix it with a tool call now
4. If complete, deliver your final answer with the project name

Be honest — flag anything incomplete rather than pretending it's done.`, task)
}

// ── Structured output formatting ─────────────────────────────────────────────

// formatFinalAnswer restructures the raw LLM answer into a clean, scannable format.
func formatFinalAnswer(raw, task, projectName string) string {
	// If well-structured, keep as-is
	if strings.Contains(raw, "## ") || strings.Contains(raw, "### ") {
		return raw
	}

	var b strings.Builder
	b.WriteString("## ✅ Task Complete\n\n")

	summary := extractFirstPara(raw)
	if summary == "" {
		summary = fmt.Sprintf("Completed: %s", task)
	}
	b.WriteString("### Summary\n")
	b.WriteString(summary)
	b.WriteString("\n\n")

	if projectName != "" {
		b.WriteString(fmt.Sprintf("**Project:** `%s`\n\n", projectName))
	}

	body := strings.TrimPrefix(raw, summary)
	body = strings.TrimSpace(body)
	if body != "" {
		b.WriteString("### Details\n")
		b.WriteString(body)
		b.WriteString("\n\n")
	}

	b.WriteString("### Next Steps\n")
	b.WriteString("Preview it live, or ask me for changes.\n")

	return b.String()
}

func extractFirstPara(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	end := strings.Index(text, "\n\n")
	if end < 0 {
		end = strings.Index(text, "\n")
	}
	if end < 0 {
		if len(text) > 300 {
			return text[:297] + "..."
		}
		return text
	}
	result := strings.TrimSpace(text[:end])
	if len(result) > 300 {
		return result[:297] + "..."
	}
	return result
}

// ── Context: ensure unused imports compile ────────────────────────────────────
var (
	_ = context.Background
	_ = (*llm.Client)(nil)
	_ = (*tools.Registry)(nil)
)

// readFileArgs builds read_file arguments. Paths are JSON-encoded properly: a
// quote or backslash (any Windows path) broke the old string concatenation.
func readFileArgs(path string) string {
	raw, _ := json.Marshal(map[string]string{"path": path})
	return string(raw)
}
