package tools

import (
	"os"
	"path/filepath"
)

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

			planDir := filepath.Join(projectAbs, ".agent")
			legacyDir := filepath.Join(projectAbs, ".spinui")
			planFile := filepath.Join(planDir, "plan.md")

			resolvePlanFile := func() string {
				if _, err := os.Stat(planFile); err == nil {
					return planFile
				}
				// Check fallback paths for existing plans
				legacyFile := filepath.Join(legacyDir, "plan.md")
				if _, err := os.Stat(legacyFile); err == nil {
					return legacyFile
				}
				if r.ActiveAgent() != "" {
					uuidFile := filepath.Join(planDir, "plan-"+r.ActiveAgent()+".md")
					if _, err := os.Stat(uuidFile); err == nil {
						return uuidFile
					}
					legacyUuidFile := filepath.Join(legacyDir, "plan-"+r.ActiveAgent()+".md")
					if _, err := os.Stat(legacyUuidFile); err == nil {
						return legacyUuidFile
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
				return Result{Output: string(data)}

			case "clear":
				if err := os.Remove(planFile); err != nil && !os.IsNotExist(err) {
					return Result{Error: err.Error()}
				}
				return Result{Output: "Plan cleared successfully."}

			default:
				return Result{Error: "invalid action. Must be 'view', 'set', 'append', or 'clear'."}
			}
		},
	}
}
