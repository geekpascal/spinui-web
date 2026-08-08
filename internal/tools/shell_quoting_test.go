package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A quoted argument must reach the program as ONE argument. On Windows,
// os/exec escapes inner quotes as \" for the C runtime, which cmd.exe does not
// understand — `git commit -m "fix the ui bug"` reached git as separate words
// and each word became a pathspec. newShellCommand passes the raw command line
// instead; this test pins that behaviour on every platform.
func TestRunShellCommandKeepsQuotedArgumentIntact(t *testing.T) {
	ws := testWorkspace(t)
	r := &Registry{workspace: ws, activeProject: "go-project"}

	// A Go program that reports its arguments one per line — the only reliable
	// way to observe argument boundaries without depending on a shell's echo.
	src := `package main

import "fmt"
import "os"

func main() {
	for _, a := range os.Args[1:] {
		fmt.Println(a)
	}
}
`
	dir := filepath.Join(ws.rootAbs, "go-project", "argv")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod := "module argvprobe\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(ws.rootAbs, "go-project", "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}

	res := r.runShell(`go run ./argv "changed our logo" second`, "go-project")
	if res.Error != "" {
		t.Fatalf("command failed: %s output=%q", res.Error, res.Output)
	}

	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(res.Output), "\r\n", "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("quoted argument was split: got %d args %q, want 2", len(lines), lines)
	}
	if lines[0] != "changed our logo" {
		t.Errorf("first arg = %q, want %q", lines[0], "changed our logo")
	}
	if lines[1] != "second" {
		t.Errorf("second arg = %q, want %q", lines[1], "second")
	}
}
