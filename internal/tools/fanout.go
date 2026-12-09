package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// fanOutReadOnly is the set of side-effect-free tools that fan_out/explore may
// dispatch concurrently. It is deliberately a closed set: anything with a
// mutation, a process, or approval gating is excluded so a fan-out can never
// race on shared state or block the browser.
var fanOutReadOnly = map[string]bool{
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
}

// readOnlyToolNames is fanOutReadOnly as a sorted list, for the tool
// descriptions, the name enum and the note on a call that was not run.
func readOnlyToolNames() []string {
	names := make([]string, 0, len(fanOutReadOnly))
	for name := range fanOutReadOnly {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// callAlone tells the model what to do with a tool fan_out/explore won't run.
func callAlone() string {
	return "call it on its own. Read-only tools that can run here: " + strings.Join(readOnlyToolNames(), ", ")
}

const (
	// maxFanOutCalls bounds how many sub-calls a single fan_out/explore may run.
	maxFanOutCalls = 12
	// maxExploreCalls is the tighter bound for explore investigations.
	maxExploreCalls = 4
	// fanOutWorkers caps concurrent sub-calls so we never open unbounded
	// goroutines or HTTP connections.
	fanOutWorkers = 6
)

// LLMSynthesizer is the minimal LLM surface explore needs to write a synthesis
// report. *llm.Client satisfies it via QuickComplete.
type LLMSynthesizer interface {
	QuickComplete(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// subCall is a single read-only tool invocation inside a fan_out/explore batch.
type subCall struct {
	Name string `json:"name"`
	Args any    `json:"args"`
	// refused says why the call is not run, when its tool is not read-only.
	refused string
}

// argsJSON normalizes a sub-call's args into a JSON string for Registry.Run.
func (c subCall) argsJSON() string {
	switch v := c.Args.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return "{}"
		}
		return v
	case nil:
		return "{}"
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return "{}"
		}
		return string(b)
	}
}

// parseSubCalls decodes the model-supplied "calls"/"investigations" array into
// a validated, read-only-only list of sub-calls.
func parseSubCalls(raw any, field string) ([]subCall, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array of {name, args} objects", field)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%s must not be empty", field)
	}
	if len(list) > maxFanOutCalls {
		return nil, fmt.Errorf("%s exceeds the maximum of %d calls", field, maxFanOutCalls)
	}
	out := make([]subCall, 0, len(list))
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s[%d] must be an object", field, i)
		}
		name, _ := m["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("%s[%d] is missing a tool name", field, i)
		}
		if !fanOutReadOnly[name] {
			// The other calls still run; this one comes back as an error in
			// its place, so one wrong guess doesn't cost the whole batch.
			out = append(out, subCall{Name: name, Args: m["args"],
				refused: fmt.Sprintf("not run: %q is not a read-only tool, so it can't run alongside other calls; %s", name, callAlone())})
			continue
		}
		out = append(out, subCall{Name: name, Args: m["args"]})
	}
	for _, c := range out {
		if c.refused == "" {
			return out, nil
		}
	}
	return nil, fmt.Errorf("%s[0] uses %q which is not a read-only tool; %s", field, out[0].Name, callAlone())
}

// runSubCalls executes read-only sub-calls concurrently and returns their
// results in the SAME order as the input, preserving determinism.
func (r *Registry) runSubCalls(calls []subCall) []Result {
	results := make([]Result, len(calls))
	sem := make(chan struct{}, fanOutWorkers)
	var wg sync.WaitGroup
	for i, c := range calls {
		if c.refused != "" {
			results[i] = Result{Error: c.refused}
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, call subCall) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = r.Run(call.Name, call.argsJSON())
		}(i, c)
	}
	wg.Wait()
	return results
}

// SetLLMClient wires an optional LLM synthesizer into the registry so the
// explore tool can produce a written synthesis. fan_out does not need it.
func (r *Registry) SetLLMClient(c LLMSynthesizer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.llm = c
}

func (r *Registry) llmClient() LLMSynthesizer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.llm
}

// fanOutTool runs N independent read-only tool calls concurrently and merges
// their labeled outputs into a single deterministic result. No extra LLM call.
func (r *Registry) fanOutTool() Tool {
	return Tool{
		Name: "fan_out",
		Description: "Run several independent READ-ONLY tool calls concurrently and return their labeled results in order. Use to explore/audit a codebase in one step. " +
			"Only these tools can run here: " + strings.Join(readOnlyToolNames(), ", ") + ". " +
			"Anything else (writes, commands, project_brain, plans) must be called on its own; a call to one is not run and is reported, and the rest still run.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"calls": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name": map[string]any{"type": "string", "enum": readOnlyToolNames(), "description": "Read-only tool name"},
							"args": map[string]any{"type": "object", "description": "Tool arguments"},
						},
						"required": []string{"name"},
					},
					"description": "Independent read-only tool invocations to run in parallel",
				},
			},
			"required": []string{"calls"},
		},
		Execute: func(args map[string]any) Result {
			calls, err := parseSubCalls(args["calls"], "calls")
			if err != nil {
				return Result{Error: err.Error()}
			}
			results := r.runSubCalls(calls)
			ran := 0
			for _, c := range calls {
				if c.refused == "" {
					ran++
				}
			}
			var b strings.Builder
			if ran == len(calls) {
				fmt.Fprintf(&b, "fan_out ran %d sub-calls:\n", len(calls))
			} else {
				fmt.Fprintf(&b, "fan_out ran %d of %d sub-calls; the others are not read-only:\n", ran, len(calls))
			}
			for i, c := range calls {
				fmt.Fprintf(&b, "\n[%d] %s %s\n", i+1, c.Name, c.argsJSON())
				res := results[i]
				if res.Error != "" {
					fmt.Fprintf(&b, "error: %s\n", res.Error)
					continue
				}
				fmt.Fprintf(&b, "%s\n", res.Output)
			}
			return Result{Output: b.String()}
		},
	}
}

// exploreTool performs a bounded, opt-in "real LLM sub-agent" fan-out: it runs
// up to 4 read-only investigations concurrently, then writes one synthesis
// report via QuickComplete. It fails gracefully (suggesting fan_out) when no
// LLM client is wired.
func (r *Registry) exploreTool() Tool {
	return Tool{
		Name:        "explore",
		Description: "Run a bounded parallel read-only investigation of the codebase and synthesize one audit report. Provide a goal and up to 4 read-only tool calls (" + strings.Join(readOnlyToolNames(), ", ") + "). Falls back to fan_out (no synthesis) if no LLM client is wired.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "The question or audit goal the investigations should answer",
				},
				"investigations": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name": map[string]any{"type": "string", "enum": readOnlyToolNames(), "description": "Read-only tool name"},
							"args": map[string]any{"type": "object", "description": "Tool arguments"},
						},
						"required": []string{"name"},
					},
					"description": "Up to 4 independent read-only tool invocations to run in parallel",
				},
			},
			"required": []string{"query", "investigations"},
		},
		Execute: func(args map[string]any) Result {
			query, _ := args["query"].(string)
			query = strings.TrimSpace(query)
			if query == "" {
				return Result{Error: "query is required"}
			}
			calls, err := parseSubCalls(args["investigations"], "investigations")
			if err != nil {
				return Result{Error: err.Error()}
			}
			if len(calls) > maxExploreCalls {
				return Result{Error: fmt.Sprintf("explore supports at most %d investigations", maxExploreCalls)}
			}

			results := r.runSubCalls(calls)
			evidence := buildEvidence(calls, results)

			synth := r.llmClient()
			if synth == nil {
				return Result{
					Output: "explore ran the read-only investigations but no LLM client is wired for synthesis. Use fan_out for deterministic parallel reads instead.\n\n" + evidence,
				}
			}

			system := "You are a codebase audit sub-agent. Synthesize the provided investigation evidence into a concise, factual report. Do not invent facts that are not in the evidence. Structure it as: findings, gaps/risks, and next steps."
			user := fmt.Sprintf("Goal: %s\n\nInvestigation evidence:\n%s", query, evidence)
			report, err := synth.QuickComplete(context.Background(), system, user, 900)
			if err != nil {
				return Result{
					Output: "explore completed the investigations but synthesis failed: " + err.Error() + "\n\nRaw evidence:\n" + evidence,
				}
			}
			return Result{Output: "explore synthesis for: " + query + "\n\n" + report + "\n\n--- raw evidence ---\n" + evidence}
		},
	}
}

// buildEvidence formats fan-out results into a compact labeled block.
func buildEvidence(calls []subCall, results []Result) string {
	var b strings.Builder
	for i, c := range calls {
		fmt.Fprintf(&b, "\n[%d] %s %s\n", i+1, c.Name, c.argsJSON())
		res := results[i]
		if res.Error != "" {
			fmt.Fprintf(&b, "error: %s\n", res.Error)
			continue
		}
		fmt.Fprintf(&b, "%s\n", res.Output)
	}
	return b.String()
}
