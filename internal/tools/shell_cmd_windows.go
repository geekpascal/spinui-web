//go:build windows

package tools

import (
	"context"
	"os/exec"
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
func newShellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd /S /C "` + command + `"`,
	}
	return cmd
}
