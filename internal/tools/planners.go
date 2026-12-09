package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
		Description: "Create and maintain the plan for a task: .spinui/plan.md, which the user reviews in the terminal and as a page in the browser " +
			"with its diagrams drawn, mockups live at desktop and phone size, snapshots, palette swatches and phases. " +
			"Look before you plan: read what the task touches (and research a new UI or an unfamiliar library) in one parallel step, then write. For a new screen or a redesign, get design_tool(aspect=\"references\") for that kind of screen and open 1–2 with look_at_site, so the plan's research and mockups use real measured values. " +
			"Write it like a developer's design doc for THIS task, shaped by its kind (a bug fix, a feature, a new site, a redesign, a refactor), " +
			"not a fixed template: # Title, a short summary, then only the sections the task needs, such as context, goals, the approach and the alternatives turned down, " +
			"## Design direction (mood, palette as hex codes with names, type), a ```mermaid diagram, ```html mockups of key screens (with the real logos and icons the code will use, from design_tool(aspect=\"assets\"), never drawn ones), " +
			"a table of the files that change, ## Steps with ### phases of - [ ] checkboxes, risks, open questions, and how it'll be verified (plain bullets). " +
			"action='set' pauses for the user's OK the first time in a turn; later sets and appends update progress without asking. " +
			"As you finish steps, tick them with action='check' and steps naming them, instead of resending the whole plan. " +
			"action='snapshot' takes a picture of a reference website (url) or of a page you built (page), saves it in .spinui/plan/ " +
			"and gives you the markdown line that shows it in the plan.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"description": "One of: 'view' (read the current plan), 'set' (replace the entire plan), 'append' (add to the plan), " +
						"'check' (tick the finished steps named in steps), 'snapshot' (save a picture of a website or page for the plan), " +
						"'clear' (delete the plan when fully completed)",
				},
				"content": map[string]any{
					"type": "string",
					"description": "Full markdown plan body (required for 'set' and 'append'). An example, for a feature; shape yours to the task:\n" +
						"# Saved searches\n" +
						"Let people save a search and get back to it from the sidebar. Saved searches live in the existing searches table, not a new store, so they sync like everything else.\n" +
						"## Context\n" +
						"Searches run through `api/search.ts` and are logged in `searches`; the sidebar (`Sidebar.tsx`) lists only projects today.\n" +
						"## Approach\n" +
						"A `saved` flag on `searches` and a sidebar section that lists them. A separate table was turned down: it would need its own sync.\n" +
						"```mermaid\nsequenceDiagram\n  User->>UI: Save search\n  UI->>API: PATCH /searches/:id saved=true\n  API-->>UI: 200\n```\n" +
						"## Design direction\n- Mood: quiet, like the rest of the sidebar\n- Palette: Ink #0F172A · Accent #6366F1\n- Type: Inter\n" +
						"## Mockups\n```html title=\"Sidebar\"\n<aside>…self-contained HTML and CSS…</aside>\n```\n" +
						"## Changes\n| File | Change |\n| --- | --- |\n| `db/searches.sql` | add `saved` |\n| `Sidebar.tsx` | a Saved section |\n" +
						"## Steps\n### Phase 1: Data\n- [ ] Add the saved flag and its migration\n### Phase 2: Sidebar\n- [ ] List saved searches\n" +
						"## Risks\n- …\n## Done when\n- A saved search shows in the sidebar after a reload\n" +
						"A bug fix instead reads: what happens, the cause (file and line), the fix, steps, how it's verified. " +
						"A small change gets a short summary and its steps. Give enough detail that the user can approve it or ask for precise changes.",
				},
				"steps": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "For check: the steps you finished, each as its text in the plan's checklist (or its number, counting from 1)",
				},
				"url": map[string]any{
					"type":        "string",
					"description": "For snapshot: a public website to take a picture of as a reference, e.g. https://linear.app, or a page on this computer (http://localhost:5173/)",
				},
				"page": map[string]any{
					"type":        "string",
					"description": "For snapshot: a page of the project instead, e.g. index.html. Leave out url and page for the main page",
				},
				"caption": map[string]any{
					"type":        "string",
					"description": "For snapshot: what the picture shows, e.g. Linear's pricing cards. Default: the page's title",
				},
				"size": map[string]any{
					"type":        "string",
					"enum":        []string{"desktop", "phone"},
					"description": "For snapshot: the screen size (default desktop)",
				},
			},
			"required": []string{"action"},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return r.managePlan(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return r.managePlan(context.Background(), args)
		},
	}
}

func (r *Registry) managePlan(ctx context.Context, args map[string]any) Result {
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

	case "check":
		path := resolvePlanFile()
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return Result{Error: "No plan exists yet."}
			}
			return Result{Error: err.Error()}
		}
		ticked, err := tickPlanSteps(string(data), stringArgs(args["steps"]))
		if err != nil {
			return Result{Error: err.Error()}
		}
		if err := os.WriteFile(path, []byte(ticked), 0o644); err != nil {
			return Result{Error: err.Error()}
		}
		writePlanCheckpoint(projectAbs, ticked)
		writePlanJSON(projectAbs, ticked)
		return Result{Output: ticked}

	case "clear":
		if err := os.Remove(planFile); err != nil && !os.IsNotExist(err) {
			return Result{Error: err.Error()}
		}
		clearPlanCheckpoint(projectAbs)
		return Result{Output: "Plan cleared successfully."}

	case "snapshot":
		return r.planSnapshot(ctx, projectAbs, args)

	default:
		return Result{Error: "invalid action. Must be 'view', 'set', 'append', 'check', 'snapshot' or 'clear'."}
	}
}

// tickPlanSteps ticks the checklist steps named in steps, each by its text
// (ignoring case, spacing and markdown marks) or its number counting from 1.
// It changes nothing unless every name matches a step, and the error then
// lists the steps still open, as they read, so the next call can name them.
func tickPlanSteps(plan string, steps []string) (string, error) {
	if len(steps) == 0 {
		return "", fmt.Errorf("check needs steps: the finished steps, each as its text in the plan")
	}
	lines := strings.Split(plan, "\n")
	var boxes []int // indexes of the checklist lines
	for i, line := range lines {
		if planCheckRe.MatchString(line) {
			boxes = append(boxes, i)
		}
	}
	text := func(i int) string { return planCheckRe.FindStringSubmatch(lines[i])[2] }
	var missing []string
	var found []int
	for _, step := range steps {
		at := -1
		if n, err := strconv.Atoi(strings.TrimSpace(step)); err == nil && n >= 1 && n <= len(boxes) {
			at = boxes[n-1]
		} else {
			for _, i := range boxes {
				if sameStep(text(i), step) {
					at = i
					break
				}
			}
		}
		if at < 0 {
			missing = append(missing, strings.TrimSpace(step))
			continue
		}
		found = append(found, at)
	}
	if len(missing) > 0 {
		var open []string
		for _, i := range boxes {
			if m := planCheckRe.FindStringSubmatch(lines[i]); m[1] == " " {
				open = append(open, "- "+m[2])
			}
		}
		return "", fmt.Errorf("no step in the plan reads %q. Nothing was ticked. The steps still open:\n%s",
			strings.Join(missing, `", "`), strings.Join(open, "\n"))
	}
	for _, at := range found {
		lines[at] = strings.Replace(lines[at], "[ ]", "[x]", 1)
	}
	return strings.Join(lines, "\n"), nil
}

// sameStep compares a step's text with a name for it, leaving out case,
// spacing, markdown marks and a closing full stop.
func sameStep(a, b string) bool {
	norm := func(s string) string {
		s = strings.NewReplacer("`", "", "*", "", "_", "").Replace(strings.ToLower(s))
		return strings.TrimSuffix(strings.Join(strings.Fields(s), " "), ".")
	}
	return norm(a) == norm(b)
}

// stringArgs reads a list of strings from a tool argument.
func stringArgs(v any) []string {
	var out []string
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = v
	case string:
		if strings.TrimSpace(v) != "" {
			out = []string{v}
		}
	}
	return out
}
