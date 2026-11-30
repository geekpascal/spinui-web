//go:build !windows

package tools

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Stopping an agent run must stop the command it is running, and everything
// that command started, rather than waiting for it to finish.
func TestStoppingTheRunStopsItsCommand(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("needs python3")
	}
	ws := testWorkspace(t)
	dir := filepath.Join(ws.Root, "go-project")
	script := "import subprocess, sys, time\n" +
		"child = subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(60)'])\n" +
		"open('child.pid', 'w').write(str(child.pid))\n" +
		"time.sleep(60)\n"
	if err := os.WriteFile(filepath.Join(dir, "slow.py"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Registry{workspace: ws, activeProject: "go-project", tools: map[string]Tool{}}
	r.register(r.runCommandTool())

	ctx, stop := context.WithCancel(context.Background())
	go func() {
		// Stop once the script has started its child.
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(filepath.Join(dir, "child.pid")); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		stop()
	}()
	start := time.Now()
	res := r.RunContext(ctx, "run_command", `{"command": "python3 slow.py"}`)
	if took := time.Since(start); took > 15*time.Second {
		t.Fatalf("the command ran %s after the run was stopped", took)
	}
	if !strings.Contains(res.Error, "stopped") {
		t.Fatalf("result = %+v; want it to say the command was stopped", res)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "child.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("the command's child process %d outlived the stop", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("child %d: %v", pid, err)
	}
}

// Without a run to stop it (the terminal pane, old callers), a command still
// runs to the end.
func TestRunWithoutAContextStillFinishes(t *testing.T) {
	ws := testWorkspace(t)
	r := &Registry{workspace: ws, activeProject: "go-project", tools: map[string]Tool{}}
	r.register(r.runCommandTool())
	if res := r.Run("run_command", `{"command": "go version"}`); res.Error != "" || !strings.Contains(res.Output, "go version") {
		t.Fatalf("result = %+v", res)
	}
}
