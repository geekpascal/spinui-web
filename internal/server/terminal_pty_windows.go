package server

import gopty "github.com/aymanbagabas/go-pty"

// hangUpPTY closes the pseudo console, which ends the processes attached to
// it, as closing a console window does. It closes it through the session,
// so the shell's end doesn't close it again.
func hangUpPTY(p *ptySession, _ int) {
	p.closePTY()
}

// foregroundJob can't tell on Windows, so a detached shell is always
// reapable there once it has lingered.
func foregroundJob(gopty.Pty, int) bool { return false }
