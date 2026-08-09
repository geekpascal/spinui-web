package tools

import (
	"bufio"
	"strings"
	"testing"
)

// scanAll runs the chunk splitter over a whole string, the way the output pump
// does, and reports the chunks it produced.
func scanAll(t *testing.T, input string) []string {
	t.Helper()
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Split(scanTerminalChunks)
	var out []string
	for scanner.Scan() {
		out = append(out, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	return out
}

func TestScanTerminalChunksSplitsProgressRedraws(t *testing.T) {
	t.Parallel()

	// pip redraws one download line by rewriting it after a carriage return.
	// Each frame has to surface separately or the bar never animates.
	got := scanAll(t, "Downloading flask\n 10%\r 55%\r100%\rdone\n")
	want := []string{"Downloading flask\n", " 10%\r", " 55%\r", "100%\r", "done\n"}

	if len(got) != len(want) {
		t.Fatalf("got %d chunks %q, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("chunk %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestScanTerminalChunksKeepsCRLFTogether(t *testing.T) {
	t.Parallel()

	// cmd.exe ends every line with \r\n. Splitting on the \r would double each
	// line: one empty redraw, then the text.
	got := scanAll(t, "first\r\nsecond\r\n")
	if len(got) != 2 {
		t.Fatalf("got %d chunks %q, want 2", len(got), got)
	}
	if got[0] != "first\r\n" || got[1] != "second\r\n" {
		t.Errorf("chunks = %q, want first/second with CRLF intact", got)
	}
}

func TestScanTerminalChunksEmitsUnterminatedTail(t *testing.T) {
	t.Parallel()

	// A process that exits without a trailing newline still has to show its
	// last line.
	got := scanAll(t, "no trailing newline")
	if len(got) != 1 || got[0] != "no trailing newline" {
		t.Errorf("chunks = %q, want the bare tail", got)
	}
}

func TestPumpShellOutputFlagsProgressChunks(t *testing.T) {
	t.Parallel()

	var got []ShellChunk
	pumpShellOutput(strings.NewReader("building\n 50%\rdone\r\n"), "stdout", func(c ShellChunk) {
		got = append(got, c)
	})

	if len(got) != 3 {
		t.Fatalf("got %d chunks %+v, want 3", len(got), got)
	}
	if got[0].Text != "building" || got[0].Progress {
		t.Errorf("first chunk = %+v, want plain line", got[0])
	}
	if got[1].Text != " 50%" || !got[1].Progress {
		t.Errorf("second chunk = %+v, want a progress redraw", got[1])
	}
	// A CRLF line is a normal line, not a redraw.
	if got[2].Text != "done" || got[2].Progress {
		t.Errorf("third chunk = %+v, want plain line", got[2])
	}
	for _, c := range got {
		if c.Stream != "stdout" {
			t.Errorf("chunk %+v lost its stream name", c)
		}
	}
}
