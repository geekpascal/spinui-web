package agent

import (
	"strings"
	"testing"
)

func TestScriptCleanupTrackerRecordAndCleanup(t *testing.T) {
	t.Parallel()

	tracker := newScriptCleanupTracker()
	tracker.recordWrite("my-app/add_route.py", "created")
	tracker.recordWrite("my-app/main.py", "created")
	tracker.recordRun("python add_route.py", "my-app")

	if !tracker.executed["my-app/add_route.py"] {
		t.Fatal("expected add_route.py to be marked executed")
	}
	if tracker.executed["my-app/main.py"] {
		t.Fatal("main.py should not be auto-tracked as executed without a matching run")
	}
}

func TestScriptCleanupTrackerProtectedScripts(t *testing.T) {
	t.Parallel()

	tracker := newScriptCleanupTracker()
	tracker.recordWrite("my-app/main.py", "created")
	tracker.recordRun("python main.py", "my-app")

	if len(tracker.created) != 0 {
		t.Fatalf("protected scripts should not be tracked, got %v", tracker.created)
	}
	if len(tracker.executed) != 0 {
		t.Fatalf("protected scripts should not be marked executed, got %v", tracker.executed)
	}
}

func TestExtractScriptRefs(t *testing.T) {
	t.Parallel()

	refs := extractScriptRefs("python add_route.py && python add_route2.py")
	if len(refs) != 2 {
		t.Fatalf("got %d refs, want 2: %v", len(refs), refs)
	}
	if refs[0] != "add_route.py" || refs[1] != "add_route2.py" {
		t.Fatalf("unexpected refs: %v", refs)
	}
}

func TestResolveScriptPath(t *testing.T) {
	t.Parallel()

	got := resolveScriptPath("spinui", "add_route.py")
	if got != "spinui/add_route.py" {
		t.Fatalf("got %q", got)
	}
	got = resolveScriptPath("", "spinui/add_route.py")
	if got != "spinui/add_route.py" {
		t.Fatalf("got %q", got)
	}
}

func TestMatchTrackedByBasename(t *testing.T) {
	t.Parallel()

	tracker := newScriptCleanupTracker()
	tracker.recordWrite("opened-project/add_route.py", "created")
	path := tracker.matchTracked("add_route.py")
	if path != "opened-project/add_route.py" {
		t.Fatalf("got %q", path)
	}
}

func TestIsDisposableScript(t *testing.T) {
	t.Parallel()

	if !isDisposableScript("proj/add_route.py") {
		t.Fatal("helper .py should be disposable")
	}
	if isDisposableScript("proj/main.py") {
		t.Fatal("main.py should be protected")
	}
	if isDisposableScript("proj/index.html") {
		t.Fatal("html should not be disposable")
	}
}

func TestSplitCommandSegments(t *testing.T) {
	t.Parallel()

	parts := splitCommandSegments("cd app && python fix.py | head")
	if len(parts) != 3 {
		t.Fatalf("got %v", parts)
	}
	if !strings.Contains(parts[1], "python fix.py") {
		t.Fatalf("unexpected middle segment: %q", parts[1])
	}
}
