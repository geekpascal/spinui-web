package agent

import (
	"path/filepath"
	"strings"
	"testing"
)

const samplePlan = `# Tier 1 — Router failover + memory + sub-goals

## Overview
Implement three high-leverage upgrades to the agent.

## Approach
- No new external dependencies.
- Keep everything stdlib-only.

## Todos
### Phase 1 — Router
- [x] Add catalog.go
- [x] Add health.go
- [ ] Add failover loop
- [ ] Emit failover event

### Phase 2 — Memory
- [ ] Add memory package
`

func TestParsePlan(t *testing.T) {
	p := ParsePlan(samplePlan)

	if p.Title != "Tier 1 — Router failover + memory + sub-goals" {
		t.Fatalf("Title = %q", p.Title)
	}
	if len(p.Todos) != 5 {
		t.Fatalf("got %d todos, want 5", len(p.Todos))
	}
	if p.Todos[0].Text != "Add catalog.go" || !p.Todos[0].Done {
		t.Fatalf("todo[0] = %+v, want done Add catalog.go", p.Todos[0])
	}
	if p.Todos[2].Text != "Add failover loop" || p.Todos[2].Done {
		t.Fatalf("todo[2] = %+v, want open Add failover loop", p.Todos[2])
	}
	if p.Overview == "" || p.Approach == "" {
		t.Fatalf("overview/approach not captured: %q / %q", p.Overview, p.Approach)
	}
}

func TestCurrentTodoAndProgress(t *testing.T) {
	p := ParsePlan(samplePlan)

	if got := p.CurrentTodo(); got != 2 {
		t.Fatalf("CurrentTodo = %d, want 2", got)
	}

	cp := p.Progress()
	if cp.CurrentTodo != 2 {
		t.Fatalf("Progress.CurrentTodo = %d, want 2", cp.CurrentTodo)
	}
	if cp.StepCount != 2 || len(cp.Completed) != 2 {
		t.Fatalf("Progress.StepCount = %d, completed = %v, want 2", cp.StepCount, cp.Completed)
	}
}

func TestSubGoalDirectiveAndResume(t *testing.T) {
	p := ParsePlan(samplePlan)

	if dir := p.SubGoalDirective(); dir == "" || !strings.Contains(dir, "Add failover loop") {
		t.Fatalf("SubGoalDirective = %q", dir)
	}

	msg := p.ResumeMessage(2)
	if msg == "" || !strings.Contains(msg, "Resume sub-goal 3 of 5: Add failover loop") {
		t.Fatalf("ResumeMessage = %q", msg)
	}

	if p.ResumeMessage(-1) != "" || p.ResumeMessage(99) != "" {
		t.Fatal("expected empty resume for out-of-range index")
	}
}

func TestAllDone(t *testing.T) {
	p := ParsePlan("# Plan\n## Todos\n- [x] a\n- [x] b\n")
	if got := p.CurrentTodo(); got != -1 {
		t.Fatalf("CurrentTodo = %d, want -1", got)
	}
	if p.SubGoalDirective() != "" {
		t.Fatal("expected empty directive when all todos done")
	}
}

func TestCheckpointRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".spinui", "progress.json")
	cp := Checkpoint{CurrentTodo: 3, Completed: []string{"a", "b", "c"}, StepCount: 3}

	if err := SaveCheckpoint(path, cp); err != nil {
		t.Fatalf("SaveCheckpoint: %v", err)
	}

	got, err := LoadCheckpoint(path)
	if err != nil {
		t.Fatalf("LoadCheckpoint: %v", err)
	}
	if got.CurrentTodo != 3 || got.StepCount != 3 || len(got.Completed) != 3 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
}

func TestLoadCheckpointMissing(t *testing.T) {
	if _, err := LoadCheckpoint(filepath.Join(t.TempDir(), "nope.json")); err != nil {
		t.Fatalf("expected no error for missing file, got %v", err)
	}
}

func TestPlanJSONRoundTrip(t *testing.T) {
	p := ParsePlan(samplePlan)
	cp := p.Progress()
	path := filepath.Join(t.TempDir(), ".spinui", "plan.json")

	if err := SavePlanJSON(path, p, cp); err != nil {
		t.Fatalf("SavePlanJSON: %v", err)
	}

	gotPlan, gotCP, err := LoadPlanJSON(path)
	if err != nil {
		t.Fatalf("LoadPlanJSON: %v", err)
	}
	if gotPlan.Title != p.Title {
		t.Fatalf("title mismatch: %q", gotPlan.Title)
	}
	if len(gotPlan.Todos) != len(p.Todos) {
		t.Fatalf("todos mismatch: got %d want %d", len(gotPlan.Todos), len(p.Todos))
	}
	if gotPlan.Todos[0].Text != p.Todos[0].Text || gotPlan.Todos[0].Done != p.Todos[0].Done {
		t.Fatalf("todo[0] mismatch: %+v", gotPlan.Todos[0])
	}
	if gotCP.CurrentTodo != cp.CurrentTodo || gotCP.StepCount != cp.StepCount {
		t.Fatalf("checkpoint mismatch: got %+v want %+v", gotCP, cp)
	}
}

func TestLoadPlanJSONMissing(t *testing.T) {
	if _, _, err := LoadPlanJSON(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("expected error for missing plan.json")
	}
}
