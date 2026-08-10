package agent

import (
	"strings"
	"testing"
)

func TestLengthContinuePromptEscalates(t *testing.T) {
	t.Parallel()

	first := lengthContinuePrompt(1)
	second := lengthContinuePrompt(2)
	if first == "" || second == "" {
		t.Fatal("expected non-empty prompts")
	}
	if first == second {
		t.Fatal("expected escalated prompt after repeated length hits")
	}
	if !strings.Contains(second, "repeatedly") || !strings.Contains(second, "edit_file") {
		t.Fatalf("escalated prompt missing guidance: %q", second)
	}
}

func TestTruncRecoverySoftResumeCap(t *testing.T) {
	t.Parallel()

	var tr truncRecovery
	tr.noteLength()
	if p, ok := tr.trySoftResume(); !ok || p == "" {
		t.Fatal("expected first soft resume")
	}
	tr.noteLength()
	if p, ok := tr.trySoftResume(); !ok || p == "" {
		t.Fatal("expected second soft resume")
	}
	tr.noteLength()
	if _, ok := tr.trySoftResume(); ok {
		t.Fatal("expected soft resume cap")
	}
}

func TestTruncRecoveryClearsOnToolProgress(t *testing.T) {
	t.Parallel()

	var tr truncRecovery
	tr.noteLength()
	tr.noteToolProgress()
	if _, ok := tr.trySoftResume(); ok {
		t.Fatal("soft resume should not fire after tool progress cleared the flag")
	}
}

func TestTruncRecoverySalvageSetsAwaiting(t *testing.T) {
	t.Parallel()

	var tr truncRecovery
	tr.noteSalvageOrIncompleteTool()
	if p, ok := tr.trySoftResume(); !ok || p == "" {
		t.Fatal("expected soft resume after salvage/incomplete tool")
	}
}

func TestToolLengthContinuePrompt(t *testing.T) {
	t.Parallel()
	p := toolLengthContinuePrompt()
	if !strings.Contains(p, "append_file") {
		t.Fatalf("expected append_file guidance: %q", p)
	}
}
