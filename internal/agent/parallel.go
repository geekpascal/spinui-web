package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// readOnlyTools are tools with no side effects whose results depend only on the
// current workspace state. When a model batches several of these in one step we
// can run them concurrently and reduce per-step latency significantly (e.g.
// reading five files at once instead of serially). readsOnly adds the calls
// that only sometimes qualify.
var readOnlyTools = map[string]bool{
	"read_file":     true,
	"list_dir":      true,
	"list_projects": true,
	"grep_files":    true,
	"diff_files":    true,
	"lint_code":     true,
	"fetch_url":     true,
	"web_search":    true,
	"git_history":   true,
	"list_images":   true,
	"read_dev_logs": true,
	"use_skill":     true,
	"design_tool":   true,
	"recall":        true,
}

// browserTools only look, but each opens a browser of its own, which takes
// seconds and a few hundred megabytes. They run together with other reads, a
// couple at a time, and never with a write: the page they open must already
// have it.
var browserTools = map[string]bool{
	"check_page":     true,
	"look_at_site":   true,
	"compare_design": true,
}

// brainReads are the project_brain actions that change nothing.
var brainReads = map[string]bool{"status": true, "read": true, "template": true, "scaffold": true}

// readsOnly reports whether a call can run at the same time as other reads.
func readsOnly(name, args string) bool {
	if readOnlyTools[name] || browserTools[name] || name == "view_image" {
		return true
	}
	if name == "project_brain" {
		var a struct {
			Action string `json:"action"`
		}
		return json.Unmarshal([]byte(args), &a) == nil && brainReads[strings.ToLower(strings.TrimSpace(a.Action))]
	}
	return tools.ExternalReadOnly(name)
}

// safeMutationTools are file mutations that can safely run concurrently with
// each other (and with read-only tools) as long as they touch DISTINCT paths.
// Broad/global mutations (delete_file, delete_dir, rename_project) and
// approval-gated or stateful tools (run_command, manage_plan, ask_user, undo,
// git mutations) are deliberately excluded and always stay serial.
var safeMutationTools = map[string]bool{
	"write_file":  true,
	"edit_file":   true,
	"append_file": true,
}

// pathReadTools are read-only tools whose scope is a single path (so a write to
// the same path would race). They are only allowed in a mutation batch when
// their path is distinct from every write path in the batch.
var pathReadTools = map[string]bool{
	"read_file":  true,
	"list_dir":   true,
	"grep_files": true,
	"diff_files": true,
	"lint_code":  true,
}

// parallelToolWorkers caps how many tool calls run at once so we never open an
// unbounded number of goroutines/HTTP connections.
const parallelToolWorkers = 6

// parallelBrowsers caps how many of those may be browsers.
const parallelBrowsers = 2

// pathClaim records a claimed path and whether the claim came from a write.
type pathClaim struct {
	path    string
	isWrite bool
}

// pathKey extracts the filesystem path a path-scoped tool call operates on.
// It returns "" when the tool has no path argument or the path is empty.
func pathKey(name, args string) string {
	return extractPathFromArgs(args)
}

// pathsConflict reports whether two paths could race with each other. Equal
// paths conflict, and a directory prefix conflicts with anything inside it
// (e.g. list_dir("proj") vs write_file("proj/a.txt")).
func pathsConflict(a, b string) bool {
	a = strings.TrimRight(a, "/")
	b = strings.TrimRight(b, "/")
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if strings.HasPrefix(a, b) && len(a) > len(b) && a[len(b)] == '/' {
		return true
	}
	if strings.HasPrefix(b, a) && len(b) > len(a) && b[len(a)] == '/' {
		return true
	}
	return false
}

// canParallelize reports whether a tool-call batch is safe to execute
// concurrently. Pure read-only batches keep the original behavior. When a batch
// contains safe mutations (write_file/edit_file/append_file), every path-scoped
// call must touch a distinct, non-empty path and no read may share a path with
// a write; global reads (web_search, fetch_url, list_projects, git_history,
// list_images) remain allowed alongside writes. A call the user has to allow
// first keeps the whole batch serial, where the question is asked.
func canParallelize(reg *tools.Registry, calls []llm.ToolCall) bool {
	if len(calls) < 2 {
		return false
	}

	hasMutation := false
	for _, c := range calls {
		name, args := c.Function.Name, c.Function.Arguments
		if tools.ExternalNeedsApproval(name) || (reg != nil && reg.NeedsApproval(name, args)) {
			return false
		}
		hasMutation = hasMutation || safeMutationTools[name]
	}
	if !hasMutation {
		for _, c := range calls {
			if !readsOnly(c.Function.Name, c.Function.Arguments) {
				return false
			}
			if c.Function.Arguments != "" && !json.Valid([]byte(c.Function.Arguments)) {
				return false
			}
		}
		return true
	}

	// Mixed read/write or write/write batch: enforce distinct-path safety.
	var claims []pathClaim
	for _, c := range calls {
		name := c.Function.Name
		args := c.Function.Arguments
		if args != "" && !json.Valid([]byte(args)) {
			return false
		}

		switch {
		case safeMutationTools[name]:
			p := pathKey(name, args)
			if p == "" {
				return false
			}
			// A write conflicts with ANY prior claim (read or write).
			for _, cl := range claims {
				if pathsConflict(cl.path, p) {
					return false
				}
			}
			claims = append(claims, pathClaim{path: p, isWrite: true})
		case pathReadTools[name]:
			p := pathKey(name, args)
			if p == "" {
				return false
			}
			// A read only conflicts with prior writes.
			for _, cl := range claims {
				if cl.isWrite && pathsConflict(cl.path, p) {
					return false
				}
			}
			claims = append(claims, pathClaim{path: p, isWrite: false})
		case readOnlyTools[name]:
			// Global read with no file path — safe alongside distinct-path writes.
			continue
		default:
			// delete_file, delete_dir, rename_project, run_command, manage_plan,
			// ask_user, undo, any git-mutating tool, and the browser tools
			// (which must see the write first) stay serial.
			return false
		}
	}
	return true
}

// runToolsParallel executes a batch of tool calls concurrently and returns their
// results in the SAME order as the input, preserving deterministic message/event
// ordering for the conversation history. listen, when set, gives each call the
// context its steps are heard through, and is told when it returns.
func runToolsParallel(ctx context.Context, reg *tools.Registry, calls []llm.ToolCall, listen func(context.Context, llm.ToolCall) (context.Context, func())) []tools.Result {
	results := make([]tools.Result, len(calls))
	sem := make(chan struct{}, parallelToolWorkers)
	browsers := make(chan struct{}, parallelBrowsers)
	var wg sync.WaitGroup

	for i, c := range calls {
		wg.Add(1)
		go func(idx int, call llm.ToolCall) {
			defer wg.Done()
			// A browser waits for its own turn first, so the ones waiting
			// don't hold a worker that a quick read could use.
			if browserTools[call.Function.Name] {
				browsers <- struct{}{}
				defer func() { <-browsers }()
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			callCtx := ctx
			if listen != nil {
				var end func()
				callCtx, end = listen(ctx, call)
				defer end()
			}
			res, _ := runToolCachedCtx(callCtx, reg, call.Function.Name, call.Function.Arguments)
			results[idx] = res
		}(i, c)
	}
	wg.Wait()
	return results
}

func (a *Agent) runParallelTools(ctx context.Context, step int, calls []llm.ToolCall, guard *loopGuard, emit func(Event) bool, messages []llm.Message, notes *runNotes, mutatedProjects map[string]bool, scriptCleanup *scriptCleanupTracker) ([]llm.Message, error) {
	for _, call := range calls {
		if !emit(Event{Type: "tool_call", Step: step, Name: call.Function.Name, Args: call.Function.Arguments}) {
			return messages, ctx.Err()
		}
	}

	// Capture pre-mutation file changes BEFORE executing so the diff previews
	// show the correct "old" content. Mutations touch distinct paths, so this is
	// safe and avoids reading already-mutated files afterwards.
	changes := make([]FileChange, len(calls))
	for i, call := range calls {
		if isFileMutationTool(call.Function.Name) {
			changes[i] = captureFileChange(a.tools, call.Function.Name, call.Function.Arguments)
		}
	}

	// The calls run at the same time; what they say goes out one at a time.
	var emitting sync.Mutex
	results := runToolsParallel(ctx, a.tools, calls, func(ctx context.Context, call llm.ToolCall) (context.Context, func()) {
		return withSteps(ctx, step, call.Function.Name, call.Function.Arguments, func(e Event) bool {
			emitting.Lock()
			defer emitting.Unlock()
			return emit(e)
		})
	})
	for _, call := range calls {
		if changesFiles(call.Function.Name) {
			invalidateToolCache(a.tools)
			break
		}
	}
	for i, call := range calls {
		toolName := call.Function.Name
		args := call.Function.Arguments
		result := results[i]
		fileChange := changes[i]
		notes.note(a, toolName, args, fileChange.Path, &result, emit)
		toolMessage := formatToolResult(result)
		if fileChange.Path != "" {
			a.healer.Tracker().RecordMutation(fileChange.Path)
			a.trackProject(mutatedProjects, fileChange.Path)
			switch toolName {
			case "write_file", "append_file":
				scriptCleanup.recordWrite(fileChange.Path, fileChange.Change)
			case "delete_file", "delete_dir":
				scriptCleanup.recordDelete(fileChange.Path)
			}
		}

		// Auto-heal: when edit_file fails, read the target file and inject a
		// bounded snippet around the nearest match to old_str so the model can
		// construct a correct old_str without another round-trip.
		if result.Error != "" && toolName == "edit_file" {
			if path, oldStr := editArgsFromJSON(args); path != "" {
				readResult, _ := runToolCached(a.tools, "read_file", readFileArgs(path))
				if readResult.Error == "" {
					toolMessage += "\n\n[Edit retry anchor:\n\n" +
						suggestEditAnchor(path, readResult.Output, oldStr) +
						"\nEdit your old_str to match the EXACT text above (including whitespace and indentation).]"
				}
			}
		}

		if _, note := guard.observe(toolName, args, result); note != "" {
			toolMessage += note
		}
		if result.Error != "" {
			learnFromFailure(a.tools, toolName, args, result.Error)
		}
		if !emit(toolResultEvent(step, toolName, args, result, fileChange)) {
			return messages, ctx.Err()
		}
		messages = append(messages, llm.Message{
			Role:       "tool",
			ToolCallID: call.ID,
			Name:       toolName,
			Content:    toolMessage,
		})
	}
	return messages, nil
}
