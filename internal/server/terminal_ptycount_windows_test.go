package server

import gopty "github.com/aymanbagabas/go-pty"

// countedPTY is a pseudo console that tells calls when it's closed or
// resized.
type countedPTY struct {
	gopty.ConPty
	calls *ptyCalls
}

func countPTY(pt gopty.Pty, calls *ptyCalls) gopty.Pty {
	return &countedPTY{ConPty: pt.(gopty.ConPty), calls: calls}
}

func (c *countedPTY) Close() error {
	c.calls.closed()
	return c.ConPty.Close()
}

func (c *countedPTY) Resize(width, height int) error {
	c.calls.resized()
	return c.ConPty.Resize(width, height)
}
