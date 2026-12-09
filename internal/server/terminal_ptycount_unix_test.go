//go:build !windows

package server

import gopty "github.com/aymanbagabas/go-pty"

// countedPTY is a terminal that tells calls when it's closed or resized.
type countedPTY struct {
	gopty.UnixPty
	calls *ptyCalls
}

func countPTY(pt gopty.Pty, calls *ptyCalls) gopty.Pty {
	return &countedPTY{UnixPty: pt.(gopty.UnixPty), calls: calls}
}

func (c *countedPTY) Close() error {
	c.calls.closed()
	return c.UnixPty.Close()
}

func (c *countedPTY) Resize(width, height int) error {
	c.calls.resized()
	return c.UnixPty.Resize(width, height)
}
