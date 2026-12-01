package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"spinui/internal/tools"
)

func TestTerminalRunCollapsesProgressFrames(t *testing.T) {
	t.Parallel()

	run := &terminalRun{running: true}
	run.append(tools.ShellChunk{Stream: "stdout", Text: "Downloading flask"})
	run.append(tools.ShellChunk{Stream: "stdout", Text: " 10%", Progress: true})
	run.append(tools.ShellChunk{Stream: "stdout", Text: " 70%", Progress: true})
	// The bar's last frame ends in a newline, so it stays on screen.
	run.append(tools.ShellChunk{Stream: "stdout", Text: "100%"})
	run.append(tools.ShellChunk{Stream: "stdout", Text: "Installed"})

	chunks, next := run.since(0)

	// One download bar is one line, not four: the redraws replace each other.
	if len(chunks) != 3 {
		t.Fatalf("buffered %d chunks %+v, want 3", len(chunks), chunks)
	}
	if chunks[0].Text != "Downloading flask" || chunks[0].Replace {
		t.Errorf("first = %+v, want a plain line", chunks[0])
	}
	if chunks[1].Text != "100%" || !chunks[1].Replace {
		t.Errorf("second = %+v, want the final frame replacing the bar", chunks[1])
	}
	if chunks[2].Text != "Installed" || chunks[2].Replace {
		t.Errorf("third = %+v, want a plain line", chunks[2])
	}
	if next != run.seq {
		t.Errorf("nextSeq = %d, want %d", next, run.seq)
	}
}

func TestTerminalRunOverwritesAnUnterminatedProgressLine(t *testing.T) {
	t.Parallel()

	// A chunk ending in a bare carriage return leaves the cursor at column 0,
	// so the next write lands on that same line — as it would in a real shell.
	run := &terminalRun{running: true}
	run.append(tools.ShellChunk{Stream: "stdout", Text: "working 99%", Progress: true})
	run.append(tools.ShellChunk{Stream: "stdout", Text: "done"})

	chunks, _ := run.since(0)
	if len(chunks) != 1 {
		t.Fatalf("buffered %d chunks %+v, want 1", len(chunks), chunks)
	}
	if chunks[0].Text != "done" || !chunks[0].Replace {
		t.Errorf("chunk = %+v, want it to overwrite the unterminated bar", chunks[0])
	}
}

func TestTerminalRunReplacementGetsAFreshSeq(t *testing.T) {
	t.Parallel()

	run := &terminalRun{running: true}
	run.append(tools.ShellChunk{Stream: "stdout", Text: " 10%", Progress: true})

	// A client that already polled the first frame must still be told about the
	// redraw that replaced it, or its last line freezes at 10%.
	seen, after := run.since(0)
	if len(seen) != 1 {
		t.Fatalf("first poll returned %d chunks, want 1", len(seen))
	}

	run.append(tools.ShellChunk{Stream: "stdout", Text: " 90%", Progress: true})
	next, _ := run.since(after)
	if len(next) != 1 {
		t.Fatalf("second poll returned %d chunks %+v, want 1", len(next), next)
	}
	if next[0].Text != " 90%" || !next[0].Replace {
		t.Errorf("second poll = %+v, want the 90%% frame flagged as a replacement", next[0])
	}
}

func TestTerminalRunKeepsTheFinalProgressFrame(t *testing.T) {
	t.Parallel()

	// The real shape of pip's output: frames redrawn with \r, then a newline.
	// The newline arrives as an empty chunk, which must not blank the 100%
	// frame the user is meant to be left looking at.
	run := &terminalRun{running: true}
	run.append(tools.ShellChunk{Stream: "stdout", Text: "downloading 40%", Progress: true})
	run.append(tools.ShellChunk{Stream: "stdout", Text: "downloading 100%", Progress: true})
	run.append(tools.ShellChunk{Stream: "stdout", Text: ""})
	run.append(tools.ShellChunk{Stream: "stdout", Text: "done"})

	chunks, _ := run.since(0)
	if len(chunks) != 2 {
		t.Fatalf("buffered %d chunks %+v, want 2", len(chunks), chunks)
	}
	if chunks[0].Text != "downloading 100%" {
		t.Errorf("first = %q, want the completed bar left on screen", chunks[0].Text)
	}
	if chunks[1].Text != "done" || chunks[1].Replace {
		t.Errorf("second = %+v, want 'done' on its own line", chunks[1])
	}
}

func TestTerminalRunSinceReturnsOnlyNewChunks(t *testing.T) {
	t.Parallel()

	run := &terminalRun{running: true}
	run.append(tools.ShellChunk{Stream: "stdout", Text: "one"})
	run.append(tools.ShellChunk{Stream: "stderr", Text: "two"})
	_, after := run.since(0)
	run.append(tools.ShellChunk{Stream: "stdout", Text: "three"})

	chunks, _ := run.since(after)
	if len(chunks) != 1 || chunks[0].Text != "three" {
		t.Fatalf("since(%d) = %+v, want only the newest line", after, chunks)
	}
	if chunks[0].Stream != "stdout" {
		t.Errorf("stream = %q, want stdout", chunks[0].Stream)
	}
}

func TestTerminalRunRetentionDropsOldestLines(t *testing.T) {
	t.Parallel()

	run := &terminalRun{running: true}
	for i := 0; i < terminalRunRetention+50; i++ {
		run.append(tools.ShellChunk{Stream: "stdout", Text: "line"})
	}
	if len(run.chunks) != terminalRunRetention {
		t.Errorf("buffer holds %d lines, want it capped at %d", len(run.chunks), terminalRunRetention)
	}
}

func TestHandleTerminalStreamStreamsLiveChunksAndDone(t *testing.T) {
	t.Parallel()

	s := &Server{terminalRuns: &terminalRunRegistry{runs: make(map[string]*terminalRun)}}
	run := &terminalRun{running: true}
	s.terminalRuns.add(run)

	go func() {
		time.Sleep(15 * time.Millisecond)
		run.append(tools.ShellChunk{Stream: "stdout", Text: "hello sse"})
		time.Sleep(15 * time.Millisecond)
		run.finish(tools.Result{ExitCode: 0})
	}()

	req := httptest.NewRequest(http.MethodGet, "/api/terminal/stream?run="+run.id+"&since=0", nil)
	rec := httptest.NewRecorder()
	s.handleTerminalStream(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: chunk") || !strings.Contains(body, "hello sse") {
		t.Fatalf("expected live chunk event in SSE stream, got:\n%s", body)
	}
	if !strings.Contains(body, "event: done") || !strings.Contains(body, `"exitCode":0`) {
		t.Fatalf("expected done event in SSE stream, got:\n%s", body)
	}
}
