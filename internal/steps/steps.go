// Package steps lets a tool that takes a while say what it's doing as it
// works: "Scrolling through it at desktop size", "93 files", and in the end
// "Scrolled through it at desktop size", "167 files".
//
// Whoever runs the tool puts a listener in its context with Listen; the tool,
// and what it calls, report with Start. With no listener nothing happens, so
// code reports its steps without asking who runs it.
package steps

import (
	"context"
	"sync"
	"time"
)

// Update is what a step says now.
type Update struct {
	Text  string // what it's doing or, once done, what it did
	Count string // how far it is, if it can tell: "93 files"
	Going bool   // the step isn't over yet
}

// countEvery is how often a step's count goes to the listener at most.
const countEvery = time.Second

type key struct{}

// listener passes the updates of one tool call on, one at a time.
type listener struct {
	mu      sync.Mutex
	fn      func(Update)
	current *Step // the step going on, if any
	closed  bool
}

// Listen returns a context whose steps go to fn, one at a time and in order.
// Call end when the tool returns: it ends a step the tool left open (it
// failed there), and nothing reaches fn after it.
func Listen(ctx context.Context, fn func(Update)) (_ context.Context, end func()) {
	l := &listener{fn: fn}
	return context.WithValue(ctx, key{}, l), func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.endCurrentLocked()
		l.closed = true
	}
}

// endCurrentLocked ends the step going on as it last read.
func (l *listener) endCurrentLocked() {
	if s := l.current; s != nil && !l.closed {
		l.current = nil
		l.fn(Update{Text: s.text, Count: s.count})
	}
}

// Step is one thing a tool does. Its methods may be called from any
// goroutine, and do nothing on a nil Step or once the step is over.
type Step struct {
	l           *listener
	text, count string
	sent        time.Time // when the listener last heard of it
	sentCount   string    // and the count it heard
}

// Start begins a step: doing says what the tool does now ("Downloading the
// rest"). A step still going on ends as it is.
func Start(ctx context.Context, doing string) *Step {
	l, _ := ctx.Value(key{}).(*listener)
	s := &Step{l: l}
	if l == nil {
		return s
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.endCurrentLocked()
	l.current = s
	s.sayLocked(doing)
	return s
}

func (s *Step) sayLocked(doing string) {
	if s.l.closed || s.l.current != s {
		return
	}
	s.text, s.sent, s.sentCount = doing, time.Now(), s.count
	s.l.fn(Update{Text: s.text, Count: s.count, Going: true})
}

// Now changes what the step says it's doing.
func (s *Step) Now(doing string) {
	if s == nil || s.l == nil {
		return
	}
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	s.sayLocked(doing)
}

// Count says how far the step is. The listener hears of it once a second at
// most, so call it again even when nothing changed: one that came too soon
// goes out then.
func (s *Step) Count(count string) {
	if s == nil || s.l == nil {
		return
	}
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	s.count = count
	if count != s.sentCount && time.Since(s.sent) >= countEvery {
		s.sayLocked(s.text)
	}
}

// Done ends the step: did says what it did ("Downloaded the rest"), and
// count how much, "" when there's nothing to say.
func (s *Step) Done(did, count string) {
	if s == nil || s.l == nil {
		return
	}
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	if s.l.closed || s.l.current != s {
		return
	}
	s.l.current = nil
	s.l.fn(Update{Text: did, Count: count})
}
