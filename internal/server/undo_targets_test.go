package server

import (
	"reflect"
	"testing"

	"spinui/internal/agent"
	"spinui/internal/tools"
)

// Undoing turns finds, per project, the earliest commit they made (SpinUI's own
// repositories) and each turn's start and end checkpoints (the user's), and a
// turn that stopped before its end still counts from its start.
func TestUndoTargetsReadCommitsAndCheckpoints(t *testing.T) {
	rounds := [][]agent.Event{
		{
			{Type: "git_checkpoint", Name: "site", Content: "start", Output: "s1"},
			{Type: "git_commit", Name: "site", Output: "c1"},
			{Type: "git_checkpoint", Name: "site", Content: "end", Output: "e1"},
			{Type: "git_checkpoint", Name: "project-report", Content: "start", Output: "p1"},
			{Type: "git_checkpoint", Name: "project-report", Content: "end", Output: "q1"},
		},
		{
			{Type: "git_commit", Name: "site", Output: "c2"},
			{Type: "git_checkpoint", Name: "project-report", Content: "start", Output: "p2"},
			// Stopped before its end was recorded.
		},
	}
	commits, turns := undoTargets(rounds)
	if want := map[string]string{"site": "c1"}; !reflect.DeepEqual(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
	want := []tools.TurnSpan{{Start: "p1", End: "q1"}, {Start: "p2"}}
	if got := turns["project-report"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("project-report turns = %+v, want %+v", got, want)
	}
}
