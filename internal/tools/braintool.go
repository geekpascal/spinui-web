package tools

import (
	"fmt"
	"strings"

	"spinui/internal/brain"
	"spinui/internal/skills"
)

// BrainDigest returns the budgeted, task-aware system-prompt section for the
// active project's .spinui/ Project Brain, or "" if no brain docs exist.
func (r *Registry) BrainDigest(task string) string {
	if r == nil {
		return ""
	}
	return brain.Digest(r.activeProjectAbs(), task)
}

func (r *Registry) projectBrainTool() Tool {
	return Tool{
		Name: "project_brain",
		Description: "Manage this project's .spinui/ Project Brain — structured markdown documents that persist research, architecture, design & UI DNA, icon & visual asset catalogs, best practices, deliverables, project context, and working notes across sessions. " +
			"Use action='scaffold' at the start of a new app or major redesign to see the recommended blueprint, 'template' for a doc's gold-standard structure, 'write'/'append' to save locked decisions, 'read' to inspect full docs, and 'status' to check progress.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"enum":        []string{"status", "read", "write", "append", "template", "scaffold"},
					"description": "What to do: 'status' (overview of all .spinui docs), 'read' (read one doc or 'all'), 'write' (create or replace a doc), 'append' (add to the end of a doc), 'template' (get structured drafting template), 'scaffold' (get tailored drafting plan for this project).",
				},
				"doc": map[string]any{
					"type":        "string",
					"description": "Which brain doc (required for read/write/append/template): 'context', 'research', 'design', 'icons', 'arch', 'practices', 'deliverables', 'notes' (or 'all' for read/template).",
				},
				"content": map[string]any{
					"type":        "string",
					"description": "Markdown content to save (required for 'write' and 'append'). Never include API keys, passwords, or secrets.",
				},
				"app": map[string]any{
					"type":        "string",
					"description": "Optional app name & one-line summary (used with action='scaffold').",
				},
				"kind": map[string]any{
					"type":        "string",
					"description": "Optional project kind for 'scaffold': 'web-ui' (default), 'fullstack', 'api', 'cli', 'library'.",
				},
			},
			"required": []string{"action"},
		},
		Execute: func(args map[string]any) Result {
			action := strings.ToLower(strings.TrimSpace(asString(args["action"])))
			docKey := strings.TrimSpace(asString(args["doc"]))
			content := asString(args["content"])

			if action == "template" {
				if docKey == "" {
					docKey = "all"
				}
				tmpl, err := brain.Template(docKey)
				if err != nil {
					return Result{Error: err.Error()}
				}
				return Result{Output: tmpl}
			}

			projectAbs := r.activeProjectAbs()
			if projectAbs == "" {
				return Result{Error: "no active project — open or create a project before using project_brain"}
			}

			switch action {
			case "status":
				var projSkills []string
				for _, sk := range skills.Discover(projectAbs) {
					if sk.Scope == "project" {
						projSkills = append(projSkills, sk.Name)
					}
				}
				return Result{Output: brain.StatusMarkdown(projectAbs, projSkills)}

			case "scaffold":
				app := strings.TrimSpace(asString(args["app"]))
				kind := strings.TrimSpace(asString(args["kind"]))
				return Result{Output: brain.ScaffoldGuide(projectAbs, app, kind)}

			case "read":
				if docKey == "" || strings.EqualFold(docKey, "all") {
					docs := brain.LoadAll(projectAbs)
					var b strings.Builder
					found := 0
					for _, d := range docs {
						if !d.Exists {
							continue
						}
						if found > 0 {
							b.WriteString("\n\n---\n\n")
						}
						fmt.Fprintf(&b, "## .spinui/%s (%s)\n\n%s", d.Spec.Filename, d.Spec.Title, d.Content)
						found++
					}
					if found == 0 {
						return Result{Output: "No Project Brain docs exist yet in .spinui/. Call project_brain(action=\"scaffold\") to bootstrap them."}
					}
					return Result{Output: b.String()}
				}
				doc, err := brain.Read(projectAbs, docKey)
				if err != nil {
					return Result{Error: err.Error()}
				}
				if !doc.Exists {
					return Result{Output: fmt.Sprintf(".spinui/%s does not exist yet. Call project_brain(action=\"template\", doc=%q) for a structured starting point.", doc.Spec.Filename, doc.Spec.Key)}
				}
				return Result{Output: doc.Content}

			case "write":
				if docKey == "" {
					return Result{Error: "doc is required for action='write' (one of: " + strings.Join(brain.ValidKeys(), ", ") + ")"}
				}
				if LooksSecret(content) {
					return Result{Error: "content looks like it contains a credential; .spinui/ docs are injected into prompts, so secrets must never go there"}
				}
				doc, err := brain.Write(projectAbs, docKey, content)
				if err != nil {
					return Result{Error: err.Error()}
				}
				return Result{Output: fmt.Sprintf("Saved .spinui/%s (%d lines, %d bytes).", doc.Spec.Filename, doc.Lines, doc.Bytes)}

			case "append":
				if docKey == "" {
					return Result{Error: "doc is required for action='append' (one of: " + strings.Join(brain.ValidKeys(), ", ") + ")"}
				}
				if LooksSecret(content) {
					return Result{Error: "content looks like it contains a credential; .spinui/ docs are injected into prompts, so secrets must never go there"}
				}
				doc, err := brain.Append(projectAbs, docKey, content)
				if err != nil {
					return Result{Error: err.Error()}
				}
				return Result{Output: fmt.Sprintf("Appended to .spinui/%s (now %d lines, %d bytes).", doc.Spec.Filename, doc.Lines, doc.Bytes)}

			default:
				return Result{Error: "invalid action — use 'status', 'read', 'write', 'append', 'template', or 'scaffold'"}
			}
		},
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
