package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// openResult runs cmd, and the commands it batches, until one answers with
// how /open went. Ticks sleep when run, so each command gets a moment.
func openResult(t *testing.T, cmd tea.Cmd) openDoneMsg {
	t.Helper()
	var find func(tea.Cmd) (openDoneMsg, bool)
	find = func(c tea.Cmd) (openDoneMsg, bool) {
		if c == nil {
			return openDoneMsg{}, false
		}
		got := make(chan tea.Msg, 1)
		go func() { got <- c() }()
		select {
		case msg := <-got:
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, b := range batch {
					if done, ok := find(b); ok {
						return done, true
					}
				}
			}
			done, ok := msg.(openDoneMsg)
			return done, ok
		case <-time.After(time.Second):
			return openDoneMsg{}, false
		}
	}
	done, ok := find(cmd)
	if !ok {
		t.Fatal("/open never reported back")
	}
	return done
}

// /open reaches or starts the browser IDE off the event loop, so the screen
// keeps drawing while the IDE starts, and the one notice says how it went.
func TestOpenStartsTheIDEWithoutBlocking(t *testing.T) {
	m := newTestModel(t)
	release := make(chan struct{})
	m.opts.OpenInBrowser = func(dir string) (string, error) {
		if dir != m.sess.Dir {
			t.Errorf("opened %q, want this folder %q", dir, m.sess.Dir)
		}
		select {
		case <-release:
		case <-time.After(2 * time.Second):
			t.Error("/open waited for the IDE on the event loop")
		}
		return "http://localhost:8080", nil
	}

	m.input.SetValue("/open")
	_, cmd := m.Update(key("enter"))
	if v := view(m); !strings.Contains(v, "Opening this folder in the browser IDE…") {
		t.Fatalf("no notice while the IDE starts:\n%s", v)
	}
	// A second /open while the first is under way does nothing.
	m.input.SetValue("/open")
	m.Update(key("enter"))
	if n := strings.Count(view(m), "Opening this folder"); n != 1 {
		t.Fatalf("%d notices, want 1", n)
	}

	close(release)
	m.Update(openResult(t, cmd))
	v := view(m)
	if strings.Contains(v, "Opening this folder") {
		t.Errorf("the waiting notice stayed:\n%s", v)
	}
	if !strings.Contains(v, "Started the browser IDE at http://localhost:8080 and opened this folder") {
		t.Errorf("no word that the IDE was started:\n%s", v)
	}
}

func TestOpenReportsARunningIDEAndErrors(t *testing.T) {
	m := newTestModel(t)
	m.opts.OpenInBrowser = func(string) (string, error) { return "", nil }
	m.input.SetValue("/open")
	_, cmd := m.Update(key("enter"))
	m.Update(openResult(t, cmd))
	if v := view(m); !strings.Contains(v, "Opened this folder in the browser IDE.") || strings.Contains(v, "Started the browser IDE") {
		t.Errorf("want the plain opened notice:\n%s", v)
	}

	m.opts.OpenInBrowser = func(string) (string, error) {
		return "", errors.New("the browser IDE did not start within 20s")
	}
	m.input.SetValue("/open")
	_, cmd = m.Update(key("enter"))
	m.Update(openResult(t, cmd))
	if v := view(m); !strings.Contains(v, "the browser IDE did not start within 20s") {
		t.Errorf("the error isn't shown:\n%s", v)
	}
}
