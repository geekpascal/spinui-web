package steps

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestStepsReachTheListenerInOrder(t *testing.T) {
	var got []Update
	ctx, end := Listen(context.Background(), func(u Update) { got = append(got, u) })
	// What a tool calls gets a context of its own; its steps come through.
	inner, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	s := Start(inner, "Opening it")
	s.Count("1 file") // too soon after the start to pass on
	s.Now("Scrolling through it")
	s.Done("Scrolled through it", "3 files")
	s.Count("4 files") // over: none of these count
	s.Now("Scrolling again")
	s.Done("Scrolled again", "")

	left := Start(inner, "Trying the pointer")
	Start(inner, "Downloading the rest") // the one before ends as it is
	left.Done("Tried the pointer", "")
	end() // the tool failed while downloading
	Start(inner, "Too late").Done("Too late", "")
	end()

	want := []Update{
		{Text: "Opening it", Going: true},
		{Text: "Scrolling through it", Count: "1 file", Going: true},
		{Text: "Scrolled through it", Count: "3 files"},
		{Text: "Trying the pointer", Going: true},
		{Text: "Trying the pointer"},
		{Text: "Downloading the rest", Going: true},
		{Text: "Downloading the rest"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the listener heard\n%+v\nwant\n%+v", got, want)
	}
}

func TestCountIsPassedOnOnceASecond(t *testing.T) {
	var got []Update // not locked: the listener is called one at a time
	ctx, end := Listen(context.Background(), func(u Update) { got = append(got, u) })
	s := Start(ctx, "Downloading")
	s.l.mu.Lock()
	s.sent = s.sent.Add(-countEvery) // a second ago
	s.l.mu.Unlock()
	var wg sync.WaitGroup
	for i := 1; i <= 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.Count(fmt.Sprintf("%d files", i)) }()
	}
	wg.Wait()
	s.Done("Downloaded", "50 files")
	end()
	if len(got) != 3 || !got[1].Going || got[1].Count == "" || got[2] != (Update{Text: "Downloaded", Count: "50 files"}) {
		t.Errorf("50 counts in an instant reached the listener as %+v, want one of them between the start and the end", got)
	}
}

// A count that came too soon to pass on goes out later, even if it's still
// the same by then.
func TestCountHeldBackIsPassedOnLater(t *testing.T) {
	var got []Update
	ctx, end := Listen(context.Background(), func(u Update) { got = append(got, u) })
	defer end()
	s := Start(ctx, "Opening it")
	s.Count("2 files")
	if len(got) != 1 {
		t.Fatalf("the count went out at once: %+v", got)
	}
	for range 2 {
		s.sent = s.sent.Add(-countEvery) // a second goes by
		s.Count("2 files")
	}
	want := []Update{{Text: "Opening it", Going: true}, {Text: "Opening it", Count: "2 files", Going: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the listener heard\n%+v\nwant the count once:\n%+v", got, want)
	}
}

func TestStepsWithoutAListenerDoNothing(t *testing.T) {
	s := Start(context.Background(), "Downloading")
	s.Count("1 file")
	s.Now("Still downloading")
	s.Done("Downloaded", "1 file")
}
