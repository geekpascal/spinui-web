//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// detach puts the background IDE in its own session, so Ctrl+C in the
// terminal UI and closing the terminal leave it running.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
