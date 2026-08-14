// Package agent: agent_ext.go — extensions to the Agent that add caching,
// error pattern learning, progress tracking, and verification without changing
// the existing Agent struct. Uses sync.Once for lazy initialization.

package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// ── Lazy-init helpers ────────────────────────────────────────────────────────

var (
	cacheOnce    sync.Once
	sharedCache  *toolCache
	learnerOnce  sync.Once
	sharedLearner *errorLearner
)

func getCache() *toolCache {
	cacheOnce.Do(func() { sharedCache = newToolCache() })
	return sharedCache
}

func getLearner() *errorLearner {
	learnerOnce.Do(func() { sharedLearner = newErrorLearner() })
	return sharedLearner
}

func resetErrorLearner() {
	getLearner().reset()
}

// ── Enhanced tool execution ──────────────────────────────────────────────────

// runToolCached executes a tool call with intra-turn caching for read-only tools.
// Returns the result and whether it was served from cache.
func runToolCached(reg *tools.Registry, toolName, args string) (res tools.Result, cached bool) {
	defer func() {
		if rec := recover(); rec != nil {
			res = tools.Result{Error: fmt.Sprintf("internal error in %s: %v", toolName, rec)}
			cached = false
		}
	}()

	cache := getCache()

	// Only cache read-only tools
	if isReadOnlyTool(toolName) {
		if hit, ok := cache.get(toolName, args); ok {
			if cachedRes, ok := hit.(tools.Result); ok {
				cachedRes.Output = fmt.Sprintf("[cached] %s", cachedRes.Output)
				return cachedRes, true
			}
		}
	}

	res = reg.Run(toolName, args)

	// Cache successful read-only results
	if isReadOnlyTool(toolName) && res.Error == "" {
		cache.set(toolName, args, res)
	}

	return res, false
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
func clearToolCache() {
	getCache().clear()
}

// ── Error learning integration ───────────────────────────────────────────────

// learnFromFailure records a tool failure pattern for future guidance.
func learnFromFailure(toolName, args, errMsg string) {
	getLearner().observe(toolName, args, errMsg)
}

// errorGuidance returns corrective guidance based on accumulated error patterns.
func errorGuidance() string {
	return getLearner().guidance()
}

// ── Progress tracking ────────────────────────────────────────────────────────

var (
	trackerMu sync.Mutex
	trackers  = make(map[string]*progressTracker) // We'll just use a single global tracker for simplicity if only one agent runs, but ideally keyed.
)

// trackStep advances the progress tracker and returns guidance if near budget.
// In practice the agent owns one run at a time, but we'll use a simple singleton to preserve state between steps.
func trackStep(step int) string {
	trackerMu.Lock()
	defer trackerMu.Unlock()
	
	// Reset the tracker if we start a new run (step 1)
	pt, ok := trackers["default"]
	if !ok || step <= 1 {
		pt = newProgressTracker()
		trackers["default"] = pt
	}
	
	pt.step = step
	return pt.advance()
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
