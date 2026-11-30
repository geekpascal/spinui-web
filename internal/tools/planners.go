package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// planCheckRe matches a markdown checkbox todo: "- [ ] text" or "- [x] text".
// Kept in sync with the agent package's Plan parser; the JSON contract is the
// same shape so both sides can read/write progress.json and plan.json without a
// shared import (tools cannot import agent — that would be a cycle).
var planCheckRe = regexp.MustCompile(`(?m)^\s*[-*]\s+\[([ xX])\]\s*(.*)$`)

// planJSONTodo is the JSON form of a todo item, mirroring agent.Todo.
type planJSONTodo struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// planJSONPlan mirrors agent.Plan for on-disk persistence.
type planJSONPlan struct {
	Title    string         `json:"title"`
	Overview string         `json:"overview"`
	Approach string         `json:"approach"`
	Todos    []planJSONTodo `json:"todos"`
}

// planJSONDoc is the canonical .spinui/plan.json document.
type planJSONDoc struct {
	Plan       planJSONPlan   `json:"plan"`
	Checkpoint map[string]any `json:"checkpoint"`
}

// deriveCheckpoint extracts (currentTodo, completed) from plan markdown.
func deriveCheckpoint(planContent string) (currentTodo int, completed []string) {
	currentTodo = -1
	idx := 0
	for _, m := range planCheckRe.FindAllStringSubmatch(planContent, -1) {
		done := strings.TrimSpace(m[1]) == "x" || strings.TrimSpace(m[1]) == "X"
		if done {
			completed = append(completed, strings.TrimSpace(m[2]))
		} else if currentTodo < 0 {
			currentTodo = idx
		}
		idx++
	}
	return currentTodo, completed
}

// parsePlanMarkdown extracts the structured plan fields from markdown, mirroring
// agent.ParsePlan without importing agent (which would create a cycle).
func parsePlanMarkdown(md string) planJSONPlan {
	p := planJSONPlan{}
	section := ""
	var overview, approach []string
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "## "):
			section = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")))
		case strings.HasPrefix(trimmed, "# "):
			if p.Title == "" {
				p.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			}
		default:
			if m := planCheckRe.FindStringSubmatch(trimmed); len(m) == 3 {
				p.Todos = append(p.Todos, planJSONTodo{
					Text: strings.TrimSpace(m[2]),
					Done: m[1] == "x" || m[1] == "X",
				})
			} else {
				switch section {
				case "overview":
					overview = append(overview, trimmed)
				case "approach":
					approach = append(approach, trimmed)
				}
			}
		}
	}
	p.Overview = strings.TrimSpace(strings.Join(overview, " "))
	p.Approach = strings.TrimSpace(strings.Join(approach, " "))
	return p
}

// writePlanCheckpoint derives a progress.json checkpoint from plan markdown and
// persists it next to plan.md.
func writePlanCheckpoint(projectAbs, planContent string) {
	_ = os.MkdirAll(filepath.Join(projectAbs, ".spinui"), 0o755)
	currentTodo, completed := deriveCheckpoint(planContent)
	checkpoint := map[string]any{
		"currentTodo": currentTodo,
		"completed":   completed,
		"stepCount":   len(completed),
	}
	data, err := json.MarshalIndent(checkpoint, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(projectAbs, ".spinui", "progress.json"), data, 0o644)
}

// writePlanJSON persists the canonical structured plan.json next to plan.md.
func writePlanJSON(projectAbs, planContent string) {
	_ = os.MkdirAll(filepath.Join(projectAbs, ".spinui"), 0o755)
	p := parsePlanMarkdown(planContent)
	currentTodo, completed := deriveCheckpoint(planContent)
	doc := planJSONDoc{
		Plan: p,
		Checkpoint: map[string]any{
			"currentTodo": currentTodo,
			"completed":   completed,
			"stepCount":   len(completed),
		},
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(projectAbs, ".spinui", "plan.json"), data, 0o644)
}

// clearPlanCheckpoint removes progress.json and plan.json when a plan is cleared.
func clearPlanCheckpoint(projectAbs string) {
	_ = os.Remove(filepath.Join(projectAbs, ".spinui", "progress.json"))
	_ = os.Remove(filepath.Join(projectAbs, ".spinui", "plan.json"))
}

// managePlanTool returns a tool for maintaining a markdown-based action plan.
func (r *Registry) managePlanTool() Tool {
	return Tool{
		Name: "manage_plan",
		Description: "Create and maintain a detailed implementation plan for complex tasks. " +
			"The plan is stored in internal agent memory and presented in a dedicated Plan review tab. " +
			"Write a thorough plan like Cursor / Claude Code plan mode: overview, approach, and a checklist of todos — not a vague one-line list. " +
			"action='set' pauses for approval the first time in a turn. " +
			"After approval, use action='set' or 'append' to update progress — those updates do not require re-approval.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"description": "One of: 'view' (read the current plan), 'set' (replace the entire plan), 'append' (add to the plan), 'clear' (delete the plan when fully completed)",
				},
				"content": map[string]any{
					"type": "string",
					"description": "Full markdown plan body (required for 'set' and 'append'). Preferred structure:\n" +
						"# Title\n## Overview\n(2-4 sentences on the goal)\n## Approach\n(key decisions / tradeoffs)\n## Todos\n- [ ] concrete step\n- [ ] ...\n" +
						"Include enough detail that a human can approve or request precise revisions before implementation.",
				},
			},
			"required": []string{"action"},
		},
		Execute: func(args map[string]any) Result {
			action, _ := args["action"].(string)
			content, _ := args["content"].(string)

			active := r.ActiveProjectName()
			if active == "" {
				return Result{Error: "no active project. A project must be open to use manage_plan."}
			}

			projectAbs, err := r.ProjectAbsPath(active)
			if err != nil {
				return Result{Error: err.Error()}
			}

			planDir := filepath.Join(projectAbs, ".spinui")
			planFile := filepath.Join(planDir, "plan.md")

			resolvePlanFile := func() string {
				if _, err := os.Stat(planFile); err == nil {
					return planFile
				}
				if r.ActiveAgent() != "" {
					uuidFile := filepath.Join(planDir, "plan-"+r.ActiveAgent()+".md")
					if _, err := os.Stat(uuidFile); err == nil {
						return uuidFile
					}
				}
				return planFile
			}

			switch action {
			case "view":
				data, err := os.ReadFile(resolvePlanFile())
				if err != nil {
					if os.IsNotExist(err) {
						return Result{Output: "No plan exists yet."}
					}
					return Result{Error: err.Error()}
				}
				return Result{Output: string(data)}

			case "set":
				if err := os.MkdirAll(planDir, 0o755); err != nil {
					return Result{Error: err.Error()}
				}
				if err := os.WriteFile(planFile, []byte(content), 0o644); err != nil {
					return Result{Error: err.Error()}
				}
				writePlanCheckpoint(projectAbs, content)
				writePlanJSON(projectAbs, content)
				return Result{Output: content}

			case "append":
				if err := os.MkdirAll(planDir, 0o755); err != nil {
					return Result{Error: err.Error()}
				}
				f, err := os.OpenFile(planFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					return Result{Error: err.Error()}
				}
				if _, err := f.WriteString("\n" + content); err != nil {
					f.Close()
					return Result{Error: err.Error()}
				}
				f.Close()
				data, _ := os.ReadFile(planFile)
				writePlanCheckpoint(projectAbs, string(data))
				writePlanJSON(projectAbs, string(data))
				return Result{Output: string(data)}

			case "clear":
				if err := os.Remove(planFile); err != nil && !os.IsNotExist(err) {
					return Result{Error: err.Error()}
				}
				clearPlanCheckpoint(projectAbs)
				return Result{Output: "Plan cleared successfully."}

			default:
				return Result{Error: "invalid action. Must be 'view', 'set', 'append', or 'clear'."}
			}
		},
	}
}
