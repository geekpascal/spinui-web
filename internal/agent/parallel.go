package agent

import (
	"context"
	"encoding/json"
	"sync"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// readOnlyTools are tools with no side effects whose results depend only on the
// current workspace state. When a model batches several of these in one step we
// can run them concurrently and reduce per-step latency significantly (e.g.
// reading five files at once instead of serially).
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
}

// parallelToolWorkers caps how many read-only tool calls run at once so we never
// open an unbounded number of goroutines/HTTP connections.
const parallelToolWorkers = 6

// canParallelize reports whether every tool call in a step is read-only and has
// valid JSON arguments. Only then is it safe to execute the batch concurrently
// without changing observable behavior (no mutations, no approval prompts, no
// loop-guard state to mutate mid-batch).
func canParallelize(calls []llm.ToolCall) bool {
	if len(calls) < 2 {
		return false
	}
	for _, c := range calls {
		if !readOnlyTools[c.Function.Name] {
			return false
		}
		args := c.Function.Arguments
		if args != "" && !json.Valid([]byte(args)) {
			return false
		}
	}
	return true
}

// runToolsParallel executes a batch of read-only tool calls concurrently and
// returns their results in the SAME order as the input, preserving deterministic
// message/event ordering for the conversation history.
func runToolsParallel(reg *tools.Registry, calls []llm.ToolCall) []tools.Result {
	results := make([]tools.Result, len(calls))
	sem := make(chan struct{}, parallelToolWorkers)
	var wg sync.WaitGroup

	for i, c := range calls {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, call llm.ToolCall) {
			defer wg.Done()
			defer func() { <-sem }()
			res, _ := runToolCached(reg, call.Function.Name, call.Function.Arguments)
			results[idx] = res
		}(i, c)
	}
	wg.Wait()
	return results
}

func (a *Agent) runParallelTools(ctx context.Context, step int, calls []llm.ToolCall, guard *loopGuard, emit func(Event) bool, messages []llm.Message) ([]llm.Message, error) {
	for _, call := range calls {
		if !emit(Event{Type: "tool_call", Step: step, Name: call.Function.Name, Args: call.Function.Arguments}) {
			return messages, ctx.Err()
		}
	}
	results := runToolsParallel(a.tools, calls)
	for i, call := range calls {
		toolName := call.Function.Name
		args := call.Function.Arguments
		result := results[i]
		toolMessage := formatToolResult(result)
		if _, note := guard.observe(toolName, args, result); note != "" {
			toolMessage += note
		}
		if result.Error != "" {
			learnFromFailure(toolName, args, result.Error)
		}
		if !emit(toolResultEvent(step, toolName, args, result, FileChange{})) {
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
