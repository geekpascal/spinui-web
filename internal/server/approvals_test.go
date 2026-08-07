package server

import "testing"

func TestPlanApprovalBrokerPreservesFeedback(t *testing.T) {
	broker := newPlanApprovalBroker()
	ch := broker.register("plan-review")
	want := planApprovalResult{
		Approved: false,
		Content:  "# Plan\n\n- [ ] Build it",
		Feedback: "Use the existing API instead of adding a new endpoint.",
	}

	if ok := broker.resolve("plan-review", want); !ok {
		t.Fatal("expected pending plan approval to resolve")
	}

	got := <-ch
	if got != want {
		t.Fatalf("resolved plan approval = %#v, want %#v", got, want)
	}
}

func TestIsPlanProgressOnlyUpdate(t *testing.T) {
	existing := "# Board\n\n## Todos\n- [ ] Create columns\n- [ ] Add cards\n- [x] Done setup\n"
	progress := "# Board\n\n## Todos\n- [x] Create columns\n- [x] Add cards\n- [x] Done setup\n"
	rewrite := "# Board\n\n## Todos\n- [ ] Create columns\n- [ ] Wire drag and drop\n"

	if !isPlanProgressOnlyUpdate(existing, progress) {
		t.Fatal("checkbox-only updates should skip re-review")
	}
	if isPlanProgressOnlyUpdate(existing, rewrite) {
		t.Fatal("step-list changes must require review")
	}
	if isPlanProgressOnlyUpdate("", progress) {
		t.Fatal("first plan with no existing content must require review")
	}
}

func TestPlanExecutionApprovedTracking(t *testing.T) {
	s := New("0")
	if s.isPlanExecutionApproved("sess", "proj", "agent") {
		t.Fatal("expected unapproved initially")
	}
	s.markPlanExecutionApproved("sess", "proj", "agent", true)
	if !s.isPlanExecutionApproved("sess", "proj", "agent") {
		t.Fatal("expected approved after mark")
	}
	s.markPlanExecutionApproved("sess", "proj", "agent", false)
	if s.isPlanExecutionApproved("sess", "proj", "agent") {
		t.Fatal("expected cleared after reject")
	}
}

func TestAskUserBrokerPreservesAnswers(t *testing.T) {
	broker := newAskUserBroker()
	ch := broker.register("ask-1")
	want := askUserResult{
		Approved: true,
		Answers: []askUserAnswerPayload{{
			QuestionID: "pricing",
			OptionIDs:  []string{"per_course"},
			Labels:     []string{"Per course"},
		}},
	}
	if ok := broker.resolve("ask-1", want); !ok {
		t.Fatal("expected pending ask_user to resolve")
	}
	got := <-ch
	if !got.Approved || len(got.Answers) != 1 || got.Answers[0].QuestionID != "pricing" {
		t.Fatalf("resolved ask_user = %#v, want %#v", got, want)
	}
}
