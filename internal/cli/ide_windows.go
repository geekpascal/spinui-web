//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// detach starts the background IDE without a console of its own and outside
// the terminal UI's process group, so Ctrl+C there and closing the window
// leave it running.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008 // DETACHED_PROCESS
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess,
		HideWindow:    true,
	}
}
