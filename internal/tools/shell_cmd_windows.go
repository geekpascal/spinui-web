//go:build windows

package tools

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"syscall"
)

// newShellCommand builds the cmd.exe invocation for a terminal command.
//
// os/exec builds a Windows command line by quoting each Args entry and
// escaping inner quotes as \" — the C runtime convention. cmd.exe does not
// understand \", so `git commit -m "fix the ui bug"` arrived at git as
// separate bare words and every word was treated as a pathspec. Passing the
// raw command line through SysProcAttr.CmdLine skips that re-quoting, and /S
// tells cmd.exe to strip only the outer quotes and keep the rest verbatim.
// The console code page is switched to UTF-8 first: without it a child process
// emits text in the legacy OEM code page, and Go — which assumes UTF-8 —
// renders anything outside ASCII as replacement characters.
func newShellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd /S /C "chcp 65001>nul & ` + command + `"`,
	}
	stopTreeOnCancel(cmd)
	return cmd
}

// killProcessTree stops a command and every process it started.
//
// Killing the cmd.exe wrapper on its own orphans the real work — a dev server
// would keep running and keep holding its port. Windows has no process groups
// to signal, so taskkill walks the tree for us.
func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if err := KillProcessTreeByPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
	}
}

// KillProcessTreeByPID stops a process and its children by pid, for callers
// that hold only the pid — the Ports panel's stop button.
func KillProcessTreeByPID(pid int) error {
	if pid <= 0 {
		return errors.New("invalid pid")
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return kill.Run()
}
