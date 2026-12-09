//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// detach starts the background IDE on a console of its own that has no
// window, outside the terminal UI's console and process group, so Ctrl+C
// there and closing the window leave it running.
//
// The console matters: the IDE runs programs all the time (netstat for the
// Ports panel every couple of seconds, git, dev servers), and each shares
// the IDE's console. With no console at all (DETACHED_PROCESS), Windows gave
// each of them a new one, and a window opened and closed for every netstat.
func detach(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000 // CREATE_NO_WINDOW
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow,
		HideWindow:    true,
	}
}
