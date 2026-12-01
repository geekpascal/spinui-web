package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinui/internal/tools"
)

const (
	// terminalRunRetention caps the lines held per run. The pane only renders
	// a tail anyway, and a chatty build would otherwise grow without bound.
	terminalRunRetention = 5000

	// terminalRunLinger keeps a finished run readable long enough for the last
	// poll to collect its final lines and exit code.
	terminalRunLinger = 2 * time.Minute
)

// terminalChunk is one line of terminal output as the client sees it.
//
// Replace marks a progress redraw: the client overwrites the previous line
// instead of appending, the way a real terminal handles a carriage return.
type terminalChunk struct {
	Seq     int64  `json:"seq"`
	Stream  string `json:"stream"`
	Text    string `json:"text"`
	Replace bool   `json:"replace,omitempty"`
}

type terminalRun struct {
	id        string
	sessionID string
	command   string
	stream    *tools.ShellStream
	startedAt time.Time

	mu       sync.Mutex
	chunks   []terminalChunk
	seq      int64
	progress bool // last chunk was a progress redraw
	running  bool
	exitCode int
	errText  string
	endedAt  time.Time
	notify   chan struct{}
}

type terminalRunRegistry struct {
	mu   sync.Mutex
	runs map[string]*terminalRun
	next int64
}

func newTerminalRunRegistry() *terminalRunRegistry {
	r := &terminalRunRegistry{runs: make(map[string]*terminalRun)}
	go r.reapFinished()
	return r
}

func (r *terminalRunRegistry) add(run *terminalRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	run.id = fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), r.next)
	r.runs[run.id] = run
}

func (r *terminalRunRegistry) get(id string) *terminalRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.runs[id]
}

// stopAll kills every live command, so shutting the server down does not leave
// dev servers running behind it.
func (r *terminalRunRegistry) stopAll() {
	r.mu.Lock()
	runs := make([]*terminalRun, 0, len(r.runs))
	for _, run := range r.runs {
		runs = append(runs, run)
	}
	r.runs = make(map[string]*terminalRun)
	r.mu.Unlock()
	for _, run := range runs {
		run.stream.Kill()
	}
}

func (r *terminalRunRegistry) reapFinished() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		r.mu.Lock()
		for id, run := range r.runs {
			run.mu.Lock()
			expired := !run.running && !run.endedAt.IsZero() && now.Sub(run.endedAt) > terminalRunLinger
			run.mu.Unlock()
			if expired {
				delete(r.runs, id)
			}
		}
		r.mu.Unlock()
	}
}

// append records one chunk of output.
//
// A progress redraw replaces the previous one rather than piling up: pip alone
// emits hundreds of frames for a single download. The replacement still gets a
// fresh sequence number so a client that already fetched the old frame is told
// to overwrite it.
func (run *terminalRun) append(chunk tools.ShellChunk) {
	run.mu.Lock()
	defer run.mu.Unlock()

	replace := false
	if run.progress && len(run.chunks) > 0 {
		// A newline straight after a progress frame moves to the next line and
		// leaves the frame on screen — that is how "downloading 100%" survives
		// instead of being blanked by the write that follows it.
		if chunk.Text == "" {
			run.progress = false
			return
		}
		run.chunks = run.chunks[:len(run.chunks)-1]
		replace = true
	}

	run.seq++
	run.chunks = append(run.chunks, terminalChunk{
		Seq:     run.seq,
		Stream:  chunk.Stream,
		Text:    chunk.Text,
		Replace: replace,
	})
	run.progress = chunk.Progress

	if len(run.chunks) > terminalRunRetention {
		run.chunks = append([]terminalChunk(nil), run.chunks[len(run.chunks)-terminalRunRetention:]...)
	}
	run.broadcastLocked()
}

func (run *terminalRun) broadcastLocked() {
	if run.notify != nil {
		close(run.notify)
		run.notify = nil
	}
}

func (run *terminalRun) finish(res tools.Result) {
	run.mu.Lock()
	run.running = false
	run.exitCode = res.ExitCode
	run.errText = res.Error
	run.endedAt = time.Now()
	run.broadcastLocked()
	run.mu.Unlock()
}

func (run *terminalRun) snapshot(seq int64) (chunks []terminalChunk, next int64, running bool, exitCode int, errText string, wait <-chan struct{}) {
	run.mu.Lock()
	defer run.mu.Unlock()
	for _, chunk := range run.chunks {
		if chunk.Seq > seq {
			chunks = append(chunks, chunk)
		}
	}
	next = run.seq
	running = run.running
	exitCode = run.exitCode
	errText = run.errText
	if running && len(chunks) == 0 {
		if run.notify == nil {
			run.notify = make(chan struct{})
		}
		wait = run.notify
	}
	return chunks, next, running, exitCode, errText, wait
}

func (run *terminalRun) since(seq int64) ([]terminalChunk, int64) {
	run.mu.Lock()
	defer run.mu.Unlock()
	out := make([]terminalChunk, 0, len(run.chunks))
	for _, chunk := range run.chunks {
		if chunk.Seq > seq {
			out = append(out, chunk)
		}
	}
	return out, run.seq
}

type terminalStartRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd"`
}

// handleTerminalStart launches a command and returns immediately with an id to
// poll. The terminal cannot wait for the process to exit: `python run.py` is
// supposed to keep running, and its output is the whole point.
func (s *Server) handleTerminalStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req terminalStartRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.SessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId is required"})
		return
	}
	if strings.TrimSpace(req.Command) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}

	reg, err := s.getRegistry(req.SessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project != "" {
		reg.SetActiveProject(project)
	}

	run := &terminalRun{
		sessionID: req.SessionID,
		command:   req.Command,
		startedAt: time.Now(),
		running:   true,
	}

	stream, err := reg.StartShellCommand(req.Command, terminalCwd(project, req.Cwd), run.append)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	run.stream = stream
	s.terminalRuns.add(run)

	go func() {
		<-stream.Done()
		run.finish(stream.Result())
	}()

	writeJSON(w, http.StatusAccepted, map[string]any{"runId": run.id})
}

// handleTerminalOutput returns whatever the run has produced since seq.
func (s *Server) handleTerminalOutput(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	run := s.terminalRuns.get(strings.TrimSpace(r.URL.Query().Get("run")))
	if run == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"state": "gone"})
		return
	}

	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	chunks, next := run.since(since)

	run.mu.Lock()
	state := "running"
	if !run.running {
		state = "done"
	}
	exitCode, errText := run.exitCode, run.errText
	run.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"state":    state,
		"chunks":   chunks,
		"nextSeq":  next,
		"exitCode": exitCode,
		"error":    errText,
	})
}

// handleTerminalStream streams terminal output in real time over Server-Sent
// Events (SSE), eliminating polling latency while keeping /api/terminal/output
// available as a fallback.
func (s *Server) handleTerminalStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	run := s.terminalRuns.get(strings.TrimSpace(r.URL.Query().Get("run")))
	if run == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"state": "gone"})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	// Dev servers and long builds can stream for hours; clear the server's
	// default WriteTimeout for this SSE stream.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	writeEvent := func(name string, payload any) bool {
		b, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	for {
		chunks, next, running, exitCode, errText, wait := run.snapshot(since)
		if len(chunks) > 0 {
			since = next
			if !writeEvent("chunk", map[string]any{
				"chunks":  chunks,
				"nextSeq": next,
			}) {
				return
			}
		}
		if !running {
			writeEvent("done", map[string]any{
				"state":    "done",
				"nextSeq":  next,
				"exitCode": exitCode,
				"error":    errText,
			})
			return
		}
		if wait == nil {
			continue
		}
		select {
		case <-wait:
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// handleTerminalStop kills a running command — the pane's Ctrl+C.
func (s *Server) handleTerminalStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	run := s.terminalRuns.get(strings.TrimSpace(r.URL.Query().Get("run")))
	if run == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"state": "gone"})
		return
	}
	run.stream.Kill()
	invalidateDetectedPorts()
	writeJSON(w, http.StatusOK, map[string]any{"state": "stopping"})
}
