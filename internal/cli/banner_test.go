package cli

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"spinui/internal/tui"
)

const (
	hideCursor = "\x1b[?25l"
	showCursor = "\x1b[?25h"
)

// Piped, as the installers first call it, the banner is one plain line.
func TestBannerIsPlainWhenPiped(t *testing.T) {
	var out bytes.Buffer
	if !showBanner(&out, false, true, 80, 24, nil) {
		t.Fatal("stopped without a stop")
	}
	if got, want := out.String(), "SpinUI "+Version+"\n"; got != want {
		t.Fatalf("piped banner %q, want %q", got, want)
	}
}

// Without motion, or without room for the intro, it's the still mark: no
// cursor moves.
func TestBannerIsStillWithoutMotion(t *testing.T) {
	for _, c := range []struct {
		motion        bool
		width, height int
	}{{false, 80, 24}, {true, 80, 8}, {true, 40, 24}} {
		var out bytes.Buffer
		showBanner(&out, true, c.motion, c.width, c.height, nil)
		s := out.String()
		if strings.Contains(s, hideCursor) || strings.Contains(s, "\x1b[J") || !strings.Contains(s, Version) {
			t.Errorf("motion %v on %dx%d: not the still banner: %q", c.motion, c.width, c.height, s)
		}
	}
}

// The intro hides the cursor, draws frames in place and ends on the still
// banner with the cursor back: played out, or stopped by Ctrl+C at once.
func TestBannerIntroGivesTheCursorBack(t *testing.T) {
	b := tui.NewBanner(80, "TEXT")
	if !b.Animated() {
		t.Fatal("no intro at 80 columns")
	}
	up := "\x1b[" + strconv.Itoa(b.Height()-1) + "A\r"

	start := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	calls := 0
	clock := func() time.Time {
		calls++
		return start.Add(time.Duration(calls-1) * 400 * time.Millisecond)
	}
	var played bytes.Buffer
	if !playBanner(&played, b, nil, clock) {
		t.Fatal("the intro says it was stopped")
	}
	s := played.String()
	if !strings.HasPrefix(s, hideCursor+strings.Repeat("\n", b.Height()-1)) {
		t.Errorf("the intro doesn't hide the cursor and make room first: %q", s[:min(len(s), 40)])
	}
	if frames := strings.Count(s, up); frames < 6 {
		t.Errorf("%d frames drawn in place, want the intro's", frames)
	}
	if !strings.HasSuffix(s, up+"\x1b[J"+b.Still()+showCursor) {
		t.Errorf("the intro doesn't end on the still banner with the cursor back: %q", s[max(0, len(s)-80):])
	}

	stop := make(chan os.Signal, 1)
	stop <- os.Interrupt
	var stopped bytes.Buffer
	if playBanner(&stopped, b, stop, time.Now) {
		t.Fatal("Ctrl+C didn't stop the intro")
	}
	if s := stopped.String(); !strings.HasSuffix(s, b.Still()+showCursor) {
		t.Errorf("stopped, the cursor isn't given back after the still banner: %q", s[max(0, len(s)-80):])
	}
}
