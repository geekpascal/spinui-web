package agent

import (
	"path/filepath"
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

	dir := p.SubGoalDirective()
	if dir == "" || !containsStr(dir, "Add failover loop") {
		t.Fatalf("SubGoalDirective = %q", dir)
	}

	msg := p.ResumeMessage(2)
	if msg == "" || !containsStr(msg, "Resume sub-goal 3 of 5: Add failover loop") {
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
	c, err := LoadCheckpoint(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("expected no error for missing file, got %v", err)
	}
	if c.CurrentTodo != 0 && c.CurrentTodo != -1 {
		t.Fatalf("unexpected zero-value: %+v", c)
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
