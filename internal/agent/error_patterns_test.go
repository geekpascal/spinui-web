package agent

import "testing"

func TestErrorLearnerEmitsOnceUntilCountIncreases(t *testing.T) {
	el := newErrorLearner()
	el.observe("edit_file", `{"path":"a.js"}`, "matched 0 times")
	if g := el.guidance(); g != "" {
		t.Fatalf("no guidance until the pattern repeats, got %q", g)
	}
	el.observe("edit_file", `{"path":"a.js"}`, "matched 0 times")
	first := el.guidance()
	if first == "" {
		t.Fatal("expected guidance after two matching failures")
	}
	if again := el.guidance(); again != "" {
		t.Fatalf("same count must not re-emit, got %q", again)
	}
	el.observe("edit_file", `{"path":"a.js"}`, "matched 0 times")
	if third := el.guidance(); third == "" {
		t.Fatal("expected a new emit when the pattern happens again")
	}
}

func TestErrorLearnerResetClearsGuidance(t *testing.T) {
	el := newErrorLearner()
	el.observe("run_command", `{"command":"ls"}`, "blocked by sandbox")
	el.observe("run_command", `{"command":"ls"}`, "blocked by sandbox")
	if el.guidance() == "" {
		t.Fatal("expected guidance before reset")
	}
	el.reset()
	if g := el.guidance(); g != "" {
		t.Fatalf("reset should clear the pattern, got %q", g)
	}
}
