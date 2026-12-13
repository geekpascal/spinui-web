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
	// Often the work is done and only the boxes aren't: the nudge asks for
	// the finished steps to be ticked before anything else.
	if !ok || !strings.Contains(p, `tick every step you have already finished, with manage_plan action="check"`) {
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

// A finished conversational answer must not be pushed into another round just
// because it says "I'll" or "let me know" somewhere.
func TestConversationalAnswerIsNotAStall(t *testing.T) {
	t.Parallel()
	answer := "I can help with that in a few ways:\n\n" +
		"- **Build a feature** — I'll plan it, edit the files and run the tests.\n" +
		"- **Fix a bug** — point me at the behavior and I'll trace it.\n" +
		"- **Explain the code** — I can map how the agent loop works.\n\n" +
		"Just describe what you want in your own words, and let me know if you'd like a walkthrough."
	for _, text := range []string{
		answer,
		"Which database should I use — Postgres or SQLite?",
		"Done. Let me know if you want the tests too.",
	} {
		if looksLikePrematureStop(text) {
			t.Errorf("finished answer treated as a stall: %q", text)
		}
	}
	var tr truncRecovery
	if _, ok := tr.tryIncompleteResume(answer, false, false, false); ok {
		t.Fatal("a long chat answer with no tool work was auto-continued")
	}

	// Still caught: an answer that ends by announcing the next step.
	for _, text := range []string{
		"The header is fixed.\n\nNow let me update the footer.",
		"Here is the plan:",
	} {
		if !looksLikePrematureStop(text) {
			t.Errorf("stall not detected: %q", text)
		}
	}
	if _, ok := tr.tryIncompleteResume("Let me look at the files first.", false, false, false); !ok {
		t.Fatal("a bare announcement with no tool call should still be nudged on")
	}
}

// The reply to "hi" in an empty project ended with "…and I'll go from there.
// 🚀". The "I'll" and the emoji made it look like a stall, the agent was told
// to resume with a tool call, and it started building an app nobody asked for.
func TestReplyThatAsksTheUserIsNotAStall(t *testing.T) {
	t.Parallel()
	greeting := "Hey! 👋 You've got an empty project open (`uuu` — just a `.git` folder so far), so we're starting from a clean slate.\n\n" +
		"What would you like to build? A few directions I can take it:\n\n" +
		"- **A product/app UI** — dashboard, kanban, chat, tracker, landing page\n" +
		"- **Something else** — a portfolio, a game, a data visualizer, a docs site\n" +
		"- **Or just describe the idea loosely** — I'll sketch the plan and start building immediately\n\n" +
		"Tell me what it does and who it's for, and I'll go from there. 🚀"
	for _, text := range []string{
		greeting,
		"Which framework do you prefer? Once you pick, I'll scaffold it.",
		"All set. Would you like me to add tests as well 🙂",
		// An offer is the user's to take up: pushed on, the agent made the
		// change it had just said it would leave to them.
		"I kept the site's faint grey for the years. #7c7a6f would pass: say the word and I'll switch it.",
		"If you'd prefer the readable shade, I'll change it.",
		"The years stay in the site's own grey. If you'd rather have them darker, I'll use #7c7a6f.",
	} {
		if looksLikePrematureStop(text) {
			t.Errorf("a reply waiting on the user was treated as a stall: %q", text)
		}
	}
	var tr truncRecovery
	if _, ok := tr.tryIncompleteResume(greeting, false, true, false); ok {
		t.Fatal("the reply to a greeting was auto-continued after a directory listing")
	}

	// Announcements still count, emoji or not, and a question that isn't
	// addressed to the user doesn't hide one.
	for _, text := range []string{
		"Let me fix that. 🚀",
		"Why does the build fail? Let me check the logs.",
	} {
		if !looksLikePrematureStop(text) {
			t.Errorf("a stalled announcement was missed: %q", text)
		}
	}
}

func TestIsSmallTalk(t *testing.T) {
	t.Parallel()
	for task, want := range map[string]bool{
		"hi":          true,
		"Hi!":         true,
		"hey there 👋": true,
		"Thanks!":     true,
		"[Workspace context: the user has project \"uuu\" open.]\n\nhello": true,
		"hi, fix the header":   false,
		"ok":                   false,
		"continue":             false,
		"build a kanban board": false,
	} {
		if got := isSmallTalk(task); got != want {
			t.Errorf("isSmallTalk(%q) = %v, want %v", task, got, want)
		}
	}
}

// A turn that ends with thinking only is asked, quietly and at most twice per
// run, for its reply. The ask doesn't push toward tools.
func TestEmptyReplyAsksForTheReply(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	if _, ok := tr.tryEmptyReply("Hi! What would you like to build?"); ok {
		t.Fatal("a reply with text is not empty")
	}
	for i := 0; i < maxEmptyRepliesPerRun; i++ {
		p, ok := tr.tryEmptyReply("  \n")
		if !ok || !strings.Contains(p, "Write your reply to the user") {
			t.Fatalf("ask %d: got %q ok=%v", i+1, p, ok)
		}
		if strings.Contains(p, "Resume NOW") || strings.Contains(p, "stopped without finishing") {
			t.Fatalf("the ask pushes toward work: %q", p)
		}
	}
	if _, ok := tr.tryEmptyReply(""); ok {
		t.Fatal("expected the empty-reply cap")
	}
}

// Still empty after the asks: not a "stopped mid-task", unless a plan is open.
func TestEmptyReplyIsNotAStall(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	if _, ok := tr.tryIncompleteResume("", false, true, false); ok {
		t.Fatal("an empty reply after tools was pushed into work")
	}
	if _, ok := tr.tryIncompleteResume("", false, false, false); ok {
		t.Fatal("an empty reply to a question was pushed into work")
	}
	if p, ok := tr.tryIncompleteResume("", true, true, false); !ok || !strings.Contains(p, `manage_plan action="check"`) {
		t.Fatalf("an open plan should still continue, got %q ok=%v", p, ok)
	}
}

// The reply that comes back after the quiet ask is the reply, not a stall,
// unless a plan is still open.
func TestReplyAfterTheAskIsFinal(t *testing.T) {
	t.Parallel()
	var tr truncRecovery
	if _, ok := tr.tryEmptyReply(""); !ok {
		t.Fatal("expected the ask")
	}
	if _, ok := tr.tryIncompleteResume("Both lookups came back. I'll add the server next.", false, true, false); ok {
		t.Fatal("the reply asked for was pushed into work")
	}
	// Later replies in the run are judged as usual again.
	if _, ok := tr.tryIncompleteResume("Let me fix the paste button.", false, true, false); !ok {
		t.Fatal("expected a later announcement to resume")
	}
	var plan truncRecovery
	plan.tryEmptyReply("")
	if _, ok := plan.tryIncompleteResume("Step one is done.", true, true, false); !ok {
		t.Fatal("an open plan should still continue after the ask")
	}
}

// Asking the user for something they have to hand over isn't a stall, even
// with "I'll" after it.
func TestHandOverIsNotAStall(t *testing.T) {
	t.Parallel()
	for _, reply := range []string{
		"Both lookups came back.\n\nPaste your API key and I'll add the server.",
		"Send me the file path and I'll take it from there.",
		"I can import your old CV. Please share the PDF and I'll fill the template.",
		"To install it: add your key to Settings, then I'll connect it.",
	} {
		if looksLikePrematureStop(reply) {
			t.Errorf("hand-over read as a stall: %q", reply)
		}
	}
	for _, reply := range []string{"I'll share the results next.", "Now let me send the request."} {
		if !looksLikePrematureStop(reply) {
			t.Errorf("announcement not caught: %q", reply)
		}
	}
}
