package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/tools"
)

// newTestRegistry creates a scoped registry inside a temporary SPINUI_DATA_DIR
// so tests never touch the developer's real SpinUI data folder.
func newTestRegistry(t *testing.T, project string) (*tools.Registry, string) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "autotest-" + strings.ReplaceAll(time.Now().Format("20060102-150405.000000000"), ".", "-")
	reg, err := tools.NewRegistry(sessionID)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	root := reg.WorkspaceRoot()
	proj := filepath.Join(root, project)
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return reg, proj
}

func writeManifest(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestDetectTestCommandGo(t *testing.T) {
	reg, proj := newTestRegistry(t, "goproj")
	writeManifest(t, proj, "go.mod", "module example\n\ngo 1.21\n")
	if got := detectTestCommand(reg, "goproj"); got != "go test ./..." {
		t.Fatalf("detectTestCommand = %q, want %q", got, "go test ./...")
	}
}

func TestDetectTestCommandNpmWithTestScript(t *testing.T) {
	reg, proj := newTestRegistry(t, "npmproj")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"test":"vitest run"}}`)
	if got := detectTestCommand(reg, "npmproj"); got != "npm test" {
		t.Fatalf("detectTestCommand = %q, want %q", got, "npm test")
	}
}

func TestDetectTestCommandNpmWithoutTestScript(t *testing.T) {
	reg, proj := newTestRegistry(t, "nopkg")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"build":"vite build"}}`)
	if got := detectTestCommand(reg, "nopkg"); got != "" {
		t.Fatalf("detectTestCommand = %q, want empty", got)
	}
}

func TestDetectTestCommandPython(t *testing.T) {
	reg, proj := newTestRegistry(t, "pyproj")
	writeManifest(t, proj, "pyproject.toml", "[project]\nname = 'x'\n")
	if got := detectTestCommand(reg, "pyproj"); got != "pytest" {
		t.Fatalf("detectTestCommand = %q, want %q", got, "pytest")
	}
}

func TestDetectTestCommandNone(t *testing.T) {
	reg, _ := newTestRegistry(t, "empty")
	if got := detectTestCommand(reg, "empty"); got != "" {
		t.Fatalf("detectTestCommand = %q, want empty", got)
	}
}

func TestAutoTestsRequireApprovalAndCacheDecision(t *testing.T) {
	reg, proj := newTestRegistry(t, "untrusted")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"test":"echo should-not-run"}}`)

	prompts := 0
	ag := &Agent{tools: reg}
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		prompts++
		if toolName != "run_command" {
			t.Errorf("approval toolName = %q, want run_command", toolName)
		}
		if !strings.Contains(args, "npm test") {
			t.Errorf("approval args = %q, want npm test", args)
		}
		return false, args, nil
	})

	decisions := make(testApprovals)
	projects := map[string]bool{"untrusted": true}
	if out := ag.runAutoTests(context.Background(), projects, decisions); len(out) != 0 {
		t.Fatalf("denied auto-test should produce no outcomes, got %#v", out)
	}
	if out := ag.runAutoTests(context.Background(), projects, decisions); len(out) != 0 {
		t.Fatalf("second denied auto-test should produce no outcomes, got %#v", out)
	}
	if prompts != 1 {
		t.Fatalf("approval prompted %d times, want 1 (decision cached per run)", prompts)
	}
}

func TestAutoTestsRespectCancelledContext(t *testing.T) {
	reg, proj := newTestRegistry(t, "cancelled")
	writeManifest(t, proj, "go.mod", "module example\n\ngo 1.21\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	prompts := 0
	ag := &Agent{tools: reg}
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		prompts++
		return true, args, nil
	})

	if out := ag.runAutoTests(ctx, map[string]bool{"cancelled": true}, testApprovals{}); len(out) != 0 {
		t.Fatalf("cancelled context should skip auto-tests, got %#v", out)
	}
	if prompts != 0 {
		t.Fatalf("cancelled context should not prompt for approval, got %d", prompts)
	}
}

func TestNpmTestScript(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeManifest(t, dir, "package.json", `{"scripts":{"test":"jest"}}`)
	if !npmTestScript(filepath.Join(dir, "package.json")) {
		t.Fatal("expected npmTestScript true when a test script exists")
	}
	writeManifest(t, dir, "package.json", `{"scripts":{"lint":"eslint"}}`)
	if npmTestScript(filepath.Join(dir, "package.json")) {
		t.Fatal("expected npmTestScript false when no test script exists")
	}
}

func TestFormatTestFeedbackOnlyFailures(t *testing.T) {
	t.Parallel()
	outcomes := []testOutcome{
		{project: "a", command: "go test ./...", passed: true},
		{project: "b", command: "pytest", passed: false, rolledBack: true, output: "1 failed"},
	}
	got := formatTestFeedback(outcomes)
	if !strings.Contains(got, "Auto Test Results") {
		t.Fatalf("expected header, got %q", got)
	}
	if !strings.Contains(got, "b — pytest") {
		t.Fatalf("expected failing project line, got %q", got)
	}
	if !strings.Contains(got, "rolled back") {
		t.Fatalf("expected rollback note, got %q", got)
	}
	if strings.Contains(got, "a — go test") {
		t.Fatalf("passing project should not appear in failure feedback, got %q", got)
	}
}

func TestFormatTestFeedbackNoFailures(t *testing.T) {
	t.Parallel()
	outcomes := []testOutcome{{project: "a", command: "go test ./...", passed: true}}
	if got := formatTestFeedback(outcomes); got != "" {
		t.Fatalf("expected empty feedback when all pass, got %q", got)
	}
}

func TestFirstLine(t *testing.T) {
	t.Parallel()
	if got := firstLine("\n  hello\nworld"); got != "hello" {
		t.Fatalf("firstLine = %q, want %q", got, "hello")
	}
	if got := firstLine("   "); got != "(no output)" {
		t.Fatalf("firstLine = %q, want placeholder", got)
	}
}

func TestIsCommandSafetyBlock(t *testing.T) {
	t.Parallel()
	if !isCommandSafetyBlock("command not allowed for safety: pytest") {
		t.Fatal("expected safety block to be detected")
	}
	if isCommandSafetyBlock("1 failed, 2 passed") {
		t.Fatal("real pytest output is not a safety block")
	}
}

// With auto-rollback on, a failed test resets only a repository SpinUI
// created. A repository the user cloned gets no commits from SpinUI, so its
// last commit is the user's: resetting to it wiped every earlier step, earlier
// turns and the user's own uncommitted work.
func TestAutoRollbackLeavesTheUsersRepositoryAlone(t *testing.T) {
	t.Setenv("SPINUI_AUTO_ROLLBACK", "1")
	for _, kv := range [][2]string{
		{"GIT_AUTHOR_NAME", "Test"}, {"GIT_AUTHOR_EMAIL", "test@example.com"},
		{"GIT_COMMITTER_NAME", "Test"}, {"GIT_COMMITTER_EMAIL", "test@example.com"},
	} {
		t.Setenv(kv[0], kv[1])
	}
	reg, cloned := newTestRegistry(t, "cloned")
	gitOut(t, cloned, "init")
	put(t, cloned, "app.go", "v1\n")
	gitOut(t, cloned, "add", "-A")
	gitOut(t, cloned, "commit", "-m", "the user's")
	put(t, cloned, "wip.txt", "the user's uncommitted work\n")
	put(t, cloned, "step1.js", "an earlier step\n")

	if rollbackFailedTest(reg, "cloned") {
		t.Fatal("rolled back the user's repository")
	}
	for _, name := range []string{"wip.txt", "step1.js"} {
		if _, err := os.Stat(filepath.Join(cloned, name)); err != nil {
			t.Fatalf("%s is gone: %v", name, err)
		}
	}

	// A project SpinUI created goes back to its last commit.
	made := filepath.Join(reg.WorkspaceRoot(), "made")
	if err := os.MkdirAll(made, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := reg.Git().EnsureInit(made); err != nil {
		t.Fatal(err)
	}
	put(t, made, "broken.js", "fails\n")
	if !rollbackFailedTest(reg, "made") {
		t.Fatal("SpinUI's own project should be rolled back")
	}
	if _, err := os.Stat(filepath.Join(made, "broken.js")); err == nil {
		t.Fatal("the failing change should be gone")
	}
}

// A test command the user edited when approving it is the one every later
// auto-test in the run uses, not the detected one.
func TestAutoTestsKeepTheEditedCommand(t *testing.T) {
	reg, proj := newTestRegistry(t, "edited")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"test":"echo detected"}}`)

	prompts := 0
	ag := &Agent{tools: reg}
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		prompts++
		return true, `{"command":"echo edited-by-user","cwd":"edited"}`, nil
	})

	approvals := make(testApprovals)
	projects := map[string]bool{"edited": true}
	ag.runAutoTests(context.Background(), projects, approvals)
	ag.runAutoTests(context.Background(), projects, approvals)
	if prompts != 1 {
		t.Fatalf("approval prompted %d times, want 1", prompts)
	}
	for key, command := range approvals {
		if command != "echo edited-by-user" {
			t.Fatalf("approval for %q remembers %q, want the edited command", key, command)
		}
	}
}
