package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePlanMarkdown(t *testing.T) {
	md := `# Demo Plan
## Overview
Do the thing.
## Approach
- stdlib only
## Todos
- [x] first
- [ ] second
`
	p := parsePlanMarkdown(md)
	if p.Title != "Demo Plan" {
		t.Fatalf("Title = %q", p.Title)
	}
	if p.Overview != "Do the thing." {
		t.Fatalf("Overview = %q", p.Overview)
	}
	if !strings.Contains(p.Approach, "stdlib only") {
		t.Fatalf("Approach = %q", p.Approach)
	}
	if len(p.Todos) != 2 {
		t.Fatalf("todos = %d, want 2", len(p.Todos))
	}
	if !p.Todos[0].Done || p.Todos[1].Done {
		t.Fatalf("todo done flags wrong: %+v", p.Todos)
	}
}

func TestWritePlanJSON(t *testing.T) {
	dir := t.TempDir()
	md := "# P\n## Todos\n- [x] a\n- [ ] b\n"
	writePlanJSON(dir, md)

	raw, err := os.ReadFile(filepath.Join(dir, ".spinui", "plan.json"))
	if err != nil {
		t.Fatalf("plan.json not written: %v", err)
	}
	var doc planJSONDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("plan.json invalid: %v", err)
	}
	if doc.Plan.Title != "P" || len(doc.Plan.Todos) != 2 {
		t.Fatalf("plan.json plan wrong: %+v", doc.Plan)
	}
	if doc.Checkpoint["stepCount"] != float64(1) {
		t.Fatalf("plan.json checkpoint wrong: %+v", doc.Checkpoint)
	}

	// Clear removes both progress.json and plan.json.
	writePlanCheckpoint(dir, md)
	clearPlanCheckpoint(dir)
	if _, err := os.Stat(filepath.Join(dir, ".spinui", "plan.json")); !os.IsNotExist(err) {
		t.Fatal("clearPlanCheckpoint did not remove plan.json")
	}
	if _, err := os.Stat(filepath.Join(dir, ".spinui", "progress.json")); !os.IsNotExist(err) {
		t.Fatal("clearPlanCheckpoint did not remove progress.json")
	}
}
