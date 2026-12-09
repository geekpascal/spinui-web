package server

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
)

// ptyCalls counts what SpinUI does with a terminal after it starts a shell.
type ptyCalls struct {
	mu                sync.Mutex
	closes            int
	resizesAfterClose int
}

func (c *ptyCalls) closed() {
	c.mu.Lock()
	c.closes++
	c.mu.Unlock()
}

func (c *ptyCalls) resized() {
	c.mu.Lock()
	if c.closes > 0 {
		c.resizesAfterClose++
	}
	c.mu.Unlock()
}

// countPTYCalls makes the terminals started from now on count their closes,
// and the resizes after one.
func countPTYCalls(t *testing.T) *ptyCalls {
	t.Helper()
	calls := &ptyCalls{}
	open := newPTY
	newPTY = func() (gopty.Pty, error) {
		pt, err := open()
		if err != nil {
			return nil, err
		}
		return countPTY(pt, calls), nil
	}
	t.Cleanup(func() { newPTY = open })
	return calls
}

// startTestShell starts a terminal's shell in a folder of its own: sh, on
// Windows the shell SpinUI picks there.
func startTestShell(t *testing.T) *ptySession {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	if runtime.GOOS != "windows" {
		t.Setenv("SHELL", "/bin/sh")
	}
	p, err := startPTYSession("demo", t.TempDir(), 80, 24, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.close(500 * time.Millisecond) })
	return p
}

func waitShellEnded(t *testing.T, p *ptySession) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		t.Fatal("the shell didn't end")
	}
}

// waitShellOutput waits for text in what the shell has written.
func waitShellOutput(t *testing.T, p *ptySession, text string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		got := string(p.replay)
		p.mu.Unlock()
		if strings.Contains(got, text) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t.Fatalf("the shell never wrote %q; it wrote %q", text, p.replay)
}

// A terminal is closed once and not resized after. On Windows each close
// of the pseudo console frees it, so a second one took SpinUI down: closing
// a tab hangs its shell up by closing the console, and the shell's end
// closed it again, so every terminal the page had lost its connection.
func TestTerminalClosesItsConsoleOnce(t *testing.T) {
	check := func(t *testing.T, calls *ptyCalls) {
		t.Helper()
		calls.mu.Lock()
		defer calls.mu.Unlock()
		if calls.closes != 1 {
			t.Errorf("the terminal was closed %d times, want once: on Windows a second close crashes SpinUI", calls.closes)
		}
		if calls.resizesAfterClose != 0 {
			t.Errorf("the terminal was resized %d times after it was closed: on Windows that uses the freed console", calls.resizesAfterClose)
		}
	}

	t.Run("a closed tab", func(t *testing.T) {
		calls := countPTYCalls(t)
		p := startTestShell(t)
		p.close(ptyCloseGrace)
		waitShellEnded(t, p)
		p.resize(100, 30) // the page's last resize can come after
		check(t, calls)
	})

	t.Run("a shell that ignores the hang-up", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a Windows console has no hang-up to ignore")
		}
		calls := countPTYCalls(t)
		p := startTestShell(t)
		// The echo prints "ready"; the terminal echoes what was typed.
		p.write([]byte("trap '' HUP; echo re''ady\n"))
		waitShellOutput(t, p, "ready")
		p.close(300 * time.Millisecond) // the hang-up, then the kill
		waitShellEnded(t, p)
		check(t, calls)
	})
}
