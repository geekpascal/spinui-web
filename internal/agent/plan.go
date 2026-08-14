package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Todo is a single checkbox item in a plan.
type Todo struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Plan is the parsed form of a .spinui/plan.md file.
type Plan struct {
	Title    string `json:"title"`
	Overview string `json:"overview"`
	Approach string `json:"approach"`
	Todos    []Todo `json:"todos"`
}

// PlanJSON is the canonical structured on-disk form of a plan: the parsed Plan
// plus its Checkpoint, persisted to .spinui/plan.json so the loop and planner
// can operate on the object graph instead of re-parsing markdown every step.
type PlanJSON struct {
	Plan       Plan       `json:"plan"`
	Checkpoint Checkpoint `json:"checkpoint"`
}

// Checkpoint is persisted to .spinui/progress.json so an in-flight sub-goal
// can be resumed deterministically after interruption. plan.md's checkboxes
// remain the source of truth for completion; the checkpoint records the index
// the agent was working on and how many steps finished, for resume messages.
type Checkpoint struct {
	CurrentTodo int      `json:"currentTodo"` // index of first unchecked todo, -1 if none
	Completed   []string `json:"completed"`   // text of completed todos
	StepCount   int      `json:"stepCount"`   // number of completed todos
}

var (
	planTitleRe = regexp.MustCompile(`(?m)^#\s+(.*)$`)
	planTodoRe  = regexp.MustCompile(`(?m)^\s*[-*]\s+\[([ xX])\]\s*(.*)$`)
)

// ParsePlan extracts the title, overview, approach and checkbox todos from a
// markdown plan body. It is tolerant of extra headings, prose, and nested
// "### Phase" group labels (which are ignored).
func ParsePlan(md string) Plan {
	p := Plan{}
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
		case planTodoRe.MatchString(trimmed):
			m := planTodoRe.FindStringSubmatch(trimmed)
			if len(m) == 3 {
				p.Todos = append(p.Todos, Todo{
					Text: strings.TrimSpace(m[2]),
					Done: m[1] == "x" || m[1] == "X",
				})
			}
		default:
			switch section {
			case "overview":
				overview = append(overview, trimmed)
			case "approach":
				approach = append(approach, trimmed)
			}
		}
	}

	p.Overview = strings.TrimSpace(strings.Join(overview, " "))
	p.Approach = strings.TrimSpace(strings.Join(approach, " "))
	return p
}

// CurrentTodo returns the index of the first unchecked todo, or -1 if none.
func (p Plan) CurrentTodo() int {
	for i, t := range p.Todos {
		if !t.Done {
			return i
		}
	}
	return -1
}

// Progress derives a Checkpoint from the plan's checkbox state.
func (p Plan) Progress() Checkpoint {
	c := Checkpoint{CurrentTodo: -1}
	for i, t := range p.Todos {
		if t.Done {
			c.Completed = append(c.Completed, t.Text)
			c.StepCount++
		} else if c.CurrentTodo < 0 {
			c.CurrentTodo = i
		}
	}
	return c
}

// SubGoalDirective returns a focused "current sub-goal" instruction, or "" when
// the plan has no open todos. It keeps the model on one step at a time.
func (p Plan) SubGoalDirective() string {
	idx := p.CurrentTodo()
	if idx < 0 || len(p.Todos) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"Current sub-goal (%d of %d): %s. Complete ONLY this step now, then mark it done with manage_plan action=\"set\" before starting the next step.",
		idx+1, len(p.Todos), p.Todos[idx].Text,
	)
}

// ResumeMessage returns a deterministic resume instruction for a todo index.
func (p Plan) ResumeMessage(idx int) string {
	if idx < 0 || idx >= len(p.Todos) {
		return ""
	}
	return fmt.Sprintf("Resume sub-goal %d of %d: %s", idx+1, len(p.Todos), p.Todos[idx].Text)
}

// LoadCheckpoint reads a progress.json checkpoint. A missing file yields a zero
// Checkpoint (not an error), which is the normal first-run state.
func LoadCheckpoint(path string) (Checkpoint, error) {
	var c Checkpoint
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	return c, nil
}

// SaveCheckpoint persists a Checkpoint to path (creating parent dirs).
func SaveCheckpoint(path string, c Checkpoint) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// SavePlanJSON persists the structured Plan + Checkpoint to path.
func SavePlanJSON(path string, p Plan, c Checkpoint) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(PlanJSON{Plan: p, Checkpoint: c}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadPlanJSON reads a structured Plan + Checkpoint from path.
func LoadPlanJSON(path string) (Plan, Checkpoint, error) {
	var pj PlanJSON
	data, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, Checkpoint{}, err
	}
	if err := json.Unmarshal(data, &pj); err != nil {
		return Plan{}, Checkpoint{}, err
	}
	return pj.Plan, pj.Checkpoint, nil
}

// planPaths resolves the active project's plan.md, progress.json, and the
// canonical structured plan.json paths.
func (a *Agent) planPaths() (planFile, progressFile, jsonFile string, ok bool) {
	if a == nil || a.tools == nil {
		return "", "", "", false
	}
	project := strings.TrimSpace(a.tools.ActiveProjectName())
	if project == "" {
		return "", "", "", false
	}
	abs, err := a.tools.ProjectAbsPath(project)
	if err != nil {
		return "", "", "", false
	}
	dir := filepath.Join(abs, ".spinui")
	return filepath.Join(dir, "plan.md"), filepath.Join(dir, "progress.json"),
		filepath.Join(dir, "plan.json"), true
}

// loadPlanState reads and parses the active project's plan plus its checkpoint.
// ok is false when there is no plan (or no openable project).
//
// It prefers the canonical structured plan.json (first-class plan object),
// falling back to parsing plan.md when plan.json is absent or invalid.
func (a *Agent) loadPlanState() (plan Plan, cp Checkpoint, ok bool) {
	planFile, progressFile, jsonFile, ok := a.planPaths()
	if !ok {
		return Plan{}, Checkpoint{}, false
	}

	// Canonical structured plan first.
	if p, c, err := LoadPlanJSON(jsonFile); err == nil && len(p.Todos) > 0 {
		// Reconcile a checkpoint that lags the structured plan's own todo state.
		if derived := p.Progress(); c.StepCount < derived.StepCount {
			c = derived
		}
		return p, c, true
	}

	// Fallback: parse markdown and load the legacy progress.json checkpoint.
	data, err := os.ReadFile(planFile)
	if err != nil {
		return Plan{}, Checkpoint{}, false
	}
	plan = ParsePlan(string(data))
	if len(plan.Todos) == 0 {
		return plan, Checkpoint{}, false
	}
	cp, err = LoadCheckpoint(progressFile)
	if err != nil {
		cp = Checkpoint{}
	}
	// plan.md checkboxes are authoritative; if the persisted checkpoint is
	// behind (e.g. plan was edited outside manage_plan), fall back to plan state.
	if derived := plan.Progress(); cp.StepCount < derived.StepCount {
		cp = derived
	}
	return plan, cp, true
}

// resumeDirective returns the deterministic "Resume sub-goal N: …" message for a
// continue/resume turn, preferring the plan's first open todo and falling back
// to the checkpoint index.
func (a *Agent) resumeDirective(plan Plan, cp Checkpoint) string {
	idx := plan.CurrentTodo()
	if idx < 0 {
		idx = cp.CurrentTodo
	}
	return plan.ResumeMessage(idx)
}
