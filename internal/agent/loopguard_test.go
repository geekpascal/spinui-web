package agent

import (
	"strings"
	"testing"

	"spinui/internal/tools"
)

func fail() tools.Result    { return tools.Result{Error: "boom"} }
func success() tools.Result { return tools.Result{Output: "ok"} }

func TestLoopGuardBlocksIdenticalFailures(t *testing.T) {
	t.Parallel()
	g := &loopGuard{}
	args := `{"command":"whoami"}`

	g.observe("run_command", args, fail())
	g.observe("run_command", args, fail())
	block, _ := g.observe("run_command", args, fail())
	if !block {
		t.Fatal("expected block after 3 identical failures")
	}
	if !g.shouldBlockBeforeRun("run_command", args) {
		t.Fatal("expected shouldBlockBeforeRun to be true")
	}
}

func TestLoopGuardSuccessResets(t *testing.T) {
	t.Parallel()
	g := &loopGuard{}
	args := `{"command":"go build"}`
	g.observe("run_command", args, fail())
	g.observe("run_command", args, success())
	if g.shouldBlockBeforeRun("run_command", args) {
		t.Fatal("success should reset the streak")
	}
}

func TestLoopGuardEditFileDifferentArgsNudge(t *testing.T) {
	t.Parallel()
	g := &loopGuard{}

	// Two failing edits on the same path but with DIFFERENT old_str each time —
	// the identical-signature guard would not catch this.
	_, note1 := g.observe("edit_file", `{"path":"app/x.js","old_str":"a","new_str":"b"}`, fail())
	if note1 != "" {
		t.Fatalf("did not expect a nudge on first failure, got %q", note1)
	}
	_, note2 := g.observe("edit_file", `{"path":"app/x.js","old_str":"c","new_str":"d"}`, fail())
	if !strings.Contains(note2, "read_file") {
		t.Fatalf("expected read_file nudge on second same-path failure, got %q", note2)
	}
}

func TestLoopGuardEditFileSuccessClearsPathStreak(t *testing.T) {
	t.Parallel()
	g := &loopGuard{}
	g.observe("edit_file", `{"path":"app/x.js","old_str":"a","new_str":"b"}`, fail())
	g.observe("edit_file", `{"path":"app/x.js","old_str":"a","new_str":"b"}`, success())
	if g.editFailsByPath["app/x.js"] != 0 {
		t.Fatalf("expected path streak cleared after success, got %d", g.editFailsByPath["app/x.js"])
	}
}
