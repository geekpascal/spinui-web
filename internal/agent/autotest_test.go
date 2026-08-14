package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/tools"
)

// newTestRegistry creates a scoped registry and returns it along with the
// absolute path of a freshly created project folder inside its workspace.
func newTestRegistry(t *testing.T, project string) (*tools.Registry, string) {
	t.Helper()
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
	t.Parallel()
	reg, proj := newTestRegistry(t, "goproj")
	writeManifest(t, proj, "go.mod", "module example\n\ngo 1.21\n")
	if got := detectTestCommand(reg, "goproj"); got != "go test ./..." {
		t.Fatalf("detectTestCommand = %q, want %q", got, "go test ./...")
	}
}

func TestDetectTestCommandNpmWithTestScript(t *testing.T) {
	t.Parallel()
	reg, proj := newTestRegistry(t, "npmproj")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"test":"vitest run"}}`)
	if got := detectTestCommand(reg, "npmproj"); got != "npm test" {
		t.Fatalf("detectTestCommand = %q, want %q", got, "npm test")
	}
}

func TestDetectTestCommandNpmWithoutTestScript(t *testing.T) {
	t.Parallel()
	reg, proj := newTestRegistry(t, "nopkg")
	writeManifest(t, proj, "package.json", `{"name":"x","scripts":{"build":"vite build"}}`)
	if got := detectTestCommand(reg, "nopkg"); got != "" {
		t.Fatalf("detectTestCommand = %q, want empty", got)
	}
}

func TestDetectTestCommandPython(t *testing.T) {
	t.Parallel()
	reg, proj := newTestRegistry(t, "pyproj")
	writeManifest(t, proj, "pyproject.toml", "[project]\nname = 'x'\n")
	if got := detectTestCommand(reg, "pyproj"); got != "pytest" {
		t.Fatalf("detectTestCommand = %q, want %q", got, "pytest")
	}
}

func TestDetectTestCommandNone(t *testing.T) {
	t.Parallel()
	reg, _ := newTestRegistry(t, "empty")
	if got := detectTestCommand(reg, "empty"); got != "" {
		t.Fatalf("detectTestCommand = %q, want empty", got)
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
