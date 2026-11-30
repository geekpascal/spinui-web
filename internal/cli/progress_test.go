package cli

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var ansiCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// lastFrame is what the terminal shows after the bar's redraws: the text
// after the last carriage return, without colour codes.
func lastFrame(out string) string {
	out = ansiCodes.ReplaceAllString(out, "")
	return out[strings.LastIndex(out, "\r")+1:]
}

func TestDownloadBarFitsAnEightyColumnTerminal(t *testing.T) {
	var out bytes.Buffer
	b := newDownloadBar(&out, "Downloading v0.12.10") // not a terminal: drawn for 80 columns
	b.start = time.Now().Add(-2 * time.Second)
	b.update(1, 10<<20+1) // the first byte starts the speed's clock
	b.first, b.drawn = b.first.Add(-time.Second), time.Time{}
	b.update(10<<20, 10<<20+1)
	line := lastFrame(out.String())
	if n := utf8.RuneCountInString(line); n >= 80 {
		t.Errorf("the line is %d columns wide, so it would wrap: %q", n, line)
	}
	for _, want := range []string{"Downloading v0.12.10", "10.0 MB / 10.0 MB", "MB/s", "99%"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q is missing %q", line, want)
		}
	}

	out.Reset()
	b.finish(10 << 20)
	if got := lastFrame(out.String()); !strings.HasPrefix(got, "  ✓ Downloaded 10.0 MB in 2.") {
		t.Errorf("finish drew %q", got)
	}
}

func TestDownloadBarWithoutASize(t *testing.T) {
	var out bytes.Buffer
	b := newDownloadBar(&out, "Downloading v0.2.3")
	b.update(0, 0)
	if line := lastFrame(out.String()); !strings.Contains(line, "Connecting…") {
		t.Errorf("before any data it drew %q", line)
	}
	b.drawn = time.Time{}
	b.update(512<<10, 0) // the server sent no Content-Length
	line := lastFrame(out.String())
	if !strings.Contains(line, "512 KB") || strings.Contains(line, "%") {
		t.Errorf("an unknown size drew %q", line)
	}
	if strings.Count(line, "━") != 6 {
		t.Errorf("want a sliding six-cell segment, got %q", line)
	}
}

func TestDownloadBarKeepsTurningWhileWaiting(t *testing.T) {
	var out bytes.Buffer
	b := newDownloadBar(&out, "Downloading v0.2.3")
	b.update(0, 0)
	b.animate()
	time.Sleep(450 * time.Millisecond) // no data arrives
	b.finish(0)
	frames := strings.Count(out.String(), "\r\033[K") - 1 // the last is finish's
	if frames < 3 {
		t.Errorf("drew %d frames in 450ms with no data; the spinner should keep turning", frames)
	}
	if spun := strings.Count(out.String(), spinnerFrames[2]); spun == 0 {
		t.Error("the spinner never moved past its second frame")
	}
	if last := out.String()[strings.LastIndex(out.String(), "\r"):]; !strings.Contains(last, "✓ Downloaded 0 B in ") {
		t.Errorf("it ended with %q", last)
	}
	n := out.Len()
	time.Sleep(250 * time.Millisecond)
	if out.Len() != n {
		t.Error("the bar kept drawing after finish")
	}
}
