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

func TestLooksLikePrematureStop(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text string
		want bool
	}{
		{"Let me fix it to call the actual window.openQuickPaste.", true},
		{"Let me re-lint the actual template file to confirm everything is clean.", true},
		{"I'll continue with the remaining todos.", true},
		{"Paste is wired up. Preview it and tell me what to change.", false},
		{"", true},
		{"Working on it...", true},
	}
	for _, tc := range cases {
		if got := looksLikePrematureStop(tc.text); got != tc.want {
			t.Errorf("looksLikePrematureStop(%q)=%v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestUserAskedToContinue(t *testing.T) {
	t.Parallel()
	if !userAskedToContinue("are you done?") {
		t.Fatal("expected continue for 'are you done?'")
	}
	if !userAskedToContinue("?") {
		t.Fatal("expected continue for '?'")
	}
	if userAskedToContinue("what color is the header?") {
		t.Fatal("did not expect continue for a normal question")
	}
}

func TestIncompleteResumeAfterNarration(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	p, ok := tr.tryIncompleteResume("Let me fix the paste button.", false, true, false)
	if !ok || p == "" {
		t.Fatal("expected resume after premature narration")
	}
}

func TestIncompleteResumeOpenPlanAfterTools(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	p, ok := tr.tryIncompleteResume("The paste toolbar is in place.", true, true, false)
	if !ok || !strings.Contains(p, "unchecked") {
		t.Fatalf("expected open-plan resume, got %q ok=%v", p, ok)
	}
}

func TestIncompleteResumeSkipsIdleQA(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	if _, ok := tr.tryIncompleteResume("The header uses navy blue.", true, false, false); ok {
		t.Fatal("should not resume a Q&A reply just because an old plan exists")
	}
}

func TestIncompleteResumeFromUserPoke(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	if _, ok := tr.tryIncompleteResume("Yes, that is finished.", true, false, true); !ok {
		t.Fatal("expected resume when the user asked to continue and the plan is open")
	}
}

func TestIncompleteResumeCap(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	for i := 0; i < maxIncompleteResumesPerRun; i++ {
		if _, ok := tr.tryIncompleteResume("Let me fix it.", false, true, false); !ok {
			t.Fatalf("expected resume %d", i+1)
		}
	}
	if _, ok := tr.tryIncompleteResume("Let me fix it.", false, true, false); ok {
		t.Fatal("expected incomplete resume cap")
	}
}

func TestOpenPlanTodoRegex(t *testing.T) {
	t.Parallel()
	if !openPlanTodoRe.MatchString("# Title\n- [ ] first step\n- [x] done") {
		t.Fatal("expected to detect an open todo")
	}
	if openPlanTodoRe.MatchString("# Title\n- [x] first step\n- [X] done") {
		t.Fatal("did not expect open todos when all are checked")
	}
}
