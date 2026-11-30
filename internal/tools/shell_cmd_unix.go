//go:build !windows

package tools

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

// newShellCommand runs the command through sh, which parses quoting itself.
//
// The shell gets its own process group so the whole tree can be signalled at
// once: killing sh alone would orphan a dev server it started.
func newShellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stopTreeOnCancel(cmd)
	return cmd
}

// killProcessTree stops a command and every process it started.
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
	// A negative pid signals the whole process group; fall back to the single
	// process when it is not a group leader.
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	return nil
}
