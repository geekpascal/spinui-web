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
// The console code page is switched to UTF-8 first: without it a child process
// emits text in the legacy OEM code page, and Go — which assumes UTF-8 —
// renders anything outside ASCII as replacement characters.
func newShellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd /S /C "chcp 65001>nul & ` + command + `"`,
	}
	return cmd
}
