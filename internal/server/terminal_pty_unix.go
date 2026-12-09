//go:build !windows

package server

import (
	gopty "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/unix"
)

// hangUpPTY does what closing a terminal window does: the job in the
// foreground (a dev server, say) and the shell get SIGHUP, and the shell
// passes it on to its other jobs.
func hangUpPTY(p *ptySession, pid int) {
	if u, ok := p.pty.(gopty.UnixPty); ok {
		_ = u.Control(func(fd uintptr) {
			if pgrp, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); err == nil && pgrp > 0 {
				_ = unix.Kill(-pgrp, unix.SIGHUP)
			}
		})
	}
	_ = unix.Kill(pid, unix.SIGHUP)
}

// foregroundJob reports whether the terminal's foreground process group is
// a job rather than the shell (pid) at its prompt.
func foregroundJob(pt gopty.Pty, pid int) bool {
	u, ok := pt.(gopty.UnixPty)
	if !ok {
		return false
	}
	busy := false
	_ = u.Control(func(fd uintptr) {
		if pgrp, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); err == nil && pgrp > 0 && pgrp != pid {
			busy = true
		}
	})
	return busy
}
