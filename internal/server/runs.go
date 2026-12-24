package server

// runs.go — agent runs that live on their own.
//
// A run belongs to one agent tab (its session and agent id) and holds the
// folder of the project it works in. It goes on when the page that started it
// switches to another tab, reloads or closes: its events are kept, and a page
// that attaches gets them from the start and then follows along. Only Stop
// ends a run early.
//
// Another run in the same tab is refused, and so is one in a folder a live
// run holds — the same folder, or one inside the other, in any session — with
// a task in a worktree suggested instead. A run with no project open holds
// its whole session.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
)

const (
	runRunning = "running"
	runDone    = "done"
	runFailed  = "failed"
	runStopped = "stopped"

	// runEventsKept is how long an ended run keeps its events, for a page
	// that loaded the agent just before the turn was saved and attaches
	// after. Then they go: the turn is on disk.
	runEventsKept = 2 * time.Minute
)

// agentRun is one agent turn, from the message sent to the answer.
type agentRun struct {
	sessionID string
	agentID   string
	project   string
	folder    string // absolute; "" when no project is open
	started   time.Time
	cancel    context.CancelFunc

	mu       sync.Mutex
	lines    [][]byte      // the events so far, one JSON line each
	wake     chan struct{} // closed, and replaced, when something changes
	waiting  int           // approvals and questions waiting for the user
	state    string
	ended    time.Time
	seen     bool          // someone watched it end, or opened its tab since
	finished chan struct{} // closed when it ends

	// autoApprove is YOLO mode for the run. It starts as the message's
	// setting, and the page changes it when YOLO is switched in Settings, so
	// a run already going follows the switch. yoloOn is closed, and replaced,
	// each time it turns on, to answer the approvals it would have skipped.
	autoApprove bool
	yoloOn      chan struct{}

	// saveMu orders the run's last save against a page loading the agent:
	// saved is set, under it, once the turn is on disk. Until then a page
	// that loads the agent attaches to the run for the turn.
	saveMu sync.Mutex
	saved  bool

	// suggested is the message suggested once the turn finished (suggestapi.go),
	// nil when none was asked for. Under mu.
	suggested *nextSuggestion
}

func newAgentRun(sessionID, agentID, project, folder string, cancel context.CancelFunc) *agentRun {
	return &agentRun{
		sessionID: sessionID,
		agentID:   agentID,
		project:   project,
		folder:    folder,
		started:   time.Now(),
		cancel:    cancel,
		wake:      make(chan struct{}),
		state:     runRunning,
		finished:  make(chan struct{}),
		yoloOn:    make(chan struct{}),
	}
}

// yolo reports whether YOLO mode is on for the run, and a channel that is
// closed when it is next turned on.
func (run *agentRun) yolo() (bool, <-chan struct{}) {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.autoApprove, run.yoloOn
}

// setAutoApprove turns YOLO mode on or off for the run.
func (run *agentRun) setAutoApprove(on bool) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if on && !run.autoApprove {
		close(run.yoloOn)
		run.yoloOn = make(chan struct{})
	}
	run.autoApprove = on
}

// Write keeps one event line. A json.Encoder writes each event in one call.
func (run *agentRun) Write(p []byte) (int, error) {
	line := append([]byte(nil), p...)
	run.mu.Lock()
	run.lines = append(run.lines, line)
	run.wakeLocked()
	run.mu.Unlock()
	return len(p), nil
}

func (run *agentRun) wakeLocked() {
	close(run.wake)
	run.wake = make(chan struct{})
}

func (run *agentRun) emit(e agent.Event) {
	_ = json.NewEncoder(run).Encode(e)
}

// setWaiting counts an approval or question that waits for the user (+1),
// or one that was answered (-1).
func (run *agentRun) setWaiting(delta int) {
	run.mu.Lock()
	run.waiting += delta
	if run.waiting < 0 {
		run.waiting = 0
	}
	run.wakeLocked()
	run.mu.Unlock()
}

// finish ends the run as done, failed or stopped. Only the first call counts.
func (run *agentRun) finish(state string) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.state != runRunning {
		return
	}
	run.state = state
	run.ended = time.Now()
	run.waiting = 0
	run.wakeLocked()
	close(run.finished)
}

// next returns the lines from index from on, a channel closed when there's
// more, and whether the run has ended (then the lines are the last ones).
func (run *agentRun) next(from int) ([][]byte, <-chan struct{}, bool) {
	run.mu.Lock()
	defer run.mu.Unlock()
	var lines [][]byte
	if from < len(run.lines) { // none once released
		lines = run.lines[from:len(run.lines):len(run.lines)]
	}
	return lines, run.wake, run.state != runRunning
}

// releaseEvents lets an ended run's events go.
func (run *agentRun) releaseEvents() {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.state != runRunning {
		run.lines = nil
	}
}

func (run *agentRun) live() bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.state == runRunning
}

func (run *agentRun) markSeen() {
	run.mu.Lock()
	run.seen = true
	run.mu.Unlock()
}

// runStatus is what the IDE shows on an agent's tab.
type runStatus struct {
	AgentID string `json:"agentId"`
	Project string `json:"project,omitempty"`
	// State is running, waiting (for the user), done, failed or stopped.
	State   string    `json:"state"`
	Waiting int       `json:"waiting,omitempty"`
	Seen    bool      `json:"seen"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
}

func (run *agentRun) status() runStatus {
	run.mu.Lock()
	defer run.mu.Unlock()
	state := run.state
	if state == runRunning && run.waiting > 0 {
		state = "waiting"
	}
	return runStatus{
		AgentID: run.agentID,
		Project: run.project,
		State:   state,
		Waiting: run.waiting,
		Seen:    run.seen,
		Started: run.started,
		Ended:   run.ended,
	}
}

func runKey(sessionID, agentID string) string { return sessionID + "\x00" + agentID }

// canonFolder makes folders comparable: absolute, clean, links resolved.
func canonFolder(folder string) string {
	if folder == "" {
		return ""
	}
	if abs, err := filepath.Abs(folder); err == nil {
		folder = abs
	}
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		folder = real
	}
	return filepath.Clean(folder)
}

// foldersOverlap reports whether two folders are the same, or one is inside
// the other.
func foldersOverlap(a, b string) bool {
	if a == b {
		return true
	}
	sep := string(os.PathSeparator)
	return strings.HasPrefix(a, strings.TrimSuffix(b, sep)+sep) ||
		strings.HasPrefix(b, strings.TrimSuffix(a, sep)+sep)
}

// holds reports whether a live run is in the way of work in folder ("" for
// a whole session) in sessionID. Caller holds s.runsMu.
func (run *agentRun) holds(sessionID, folder string) bool {
	if !run.live() {
		return false
	}
	if run.folder == "" || folder == "" {
		return run.sessionID == sessionID
	}
	return foldersOverlap(run.folder, folder)
}

// runInTheWay returns the live run that holds folder, or nil. Caller holds
// s.runsMu.
func (s *Server) runInTheWayLocked(sessionID, folder string) *agentRun {
	for _, run := range s.runs {
		if run.holds(sessionID, folder) {
			return run
		}
	}
	return nil
}

// startRun claims folder for a new run in an agent tab. When something is in
// the way it returns nil and the run that is.
func (s *Server) startRun(sessionID, agentID, project, folder string, cancel context.CancelFunc) (*agentRun, *agentRun) {
	folder = canonFolder(folder)
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	if run := s.runs[runKey(sessionID, agentID)]; run != nil && run.live() {
		return nil, run
	}
	if run := s.runInTheWayLocked(sessionID, folder); run != nil {
		return nil, run
	}
	if old := s.runs[runKey(sessionID, agentID)]; old != nil {
		old.dropSuggestion() // a new turn: the last one's suggestion is moot
	}
	run := newAgentRun(sessionID, agentID, project, folder, cancel)
	s.runs[runKey(sessionID, agentID)] = run
	return run, nil
}

// findRun returns an agent tab's latest run, live or ended, or nil.
func (s *Server) findRun(sessionID, agentID string) *agentRun {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	return s.runs[runKey(sessionID, agentID)]
}

// dropRun forgets an agent tab's run, once it has ended (the tab was closed).
func (s *Server) dropRun(sessionID, agentID string) {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	if run := s.runs[runKey(sessionID, agentID)]; run != nil {
		run.dropSuggestion()
	}
	delete(s.runs, runKey(sessionID, agentID))
}

// stopRun stops an agent tab's live run and waits up to wait for it to end.
// It reports whether there was one.
func (s *Server) stopRun(sessionID, agentID string, wait time.Duration) bool {
	run := s.findRun(sessionID, agentID)
	if run == nil || !run.live() {
		return false
	}
	run.cancel()
	if wait > 0 {
		select {
		case <-run.finished:
		case <-time.After(wait):
		}
	}
	return true
}

// stopAllRuns stops every live run, for shutdown.
func (s *Server) stopAllRuns(wait time.Duration) {
	s.runsMu.Lock()
	var live []*agentRun
	for _, run := range s.runs {
		if run.live() {
			live = append(live, run)
		}
	}
	s.runsMu.Unlock()
	deadline := time.After(wait)
	for _, run := range live {
		run.cancel()
	}
	for _, run := range live {
		select {
		case <-run.finished:
		case <-deadline:
			return
		}
	}
}

// folderBusy returns the live run in the way of changing files in folders,
// or nil.
func (s *Server) folderBusy(sessionID string, folders ...string) *agentRun {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	if len(folders) == 0 {
		folders = []string{""}
	}
	for _, folder := range folders {
		if run := s.runInTheWayLocked(sessionID, canonFolder(folder)); run != nil {
			return run
		}
	}
	return nil
}

// anyRunLive reports whether an agent is at work anywhere.
func (s *Server) anyRunLive() bool {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	for _, run := range s.runs {
		if run.live() {
			return true
		}
	}
	return false
}

// refuseRun answers a run that can't start, with why and, for a folder
// another agent holds, that a task would let both work at once.
func (s *Server) refuseRun(w http.ResponseWriter, sessionID, agentID string, busy *agentRun) {
	if busy.sessionID == sessionID && busy.agentID == agentID {
		// busyAgent tells a page that lost track of its own run (its stream
		// dropped) to follow it, and send the message once it's done.
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":     "this agent is already working: wait for it, or stop it first",
			"busyAgent": agentID,
		})
		return
	}
	// One line, then what to do after the colon: the page shows them as a
	// title and a detail.
	msg := "another agent is already working in this session: wait for it to finish"
	if busy.project != "" {
		msg = "another agent is already working in " + busy.project + ": wait for it, or start a task to work alongside it"
	}
	out := map[string]any{
		"error":       msg,
		"busyProject": busy.project,
		"suggestTask": busy.project != "",
	}
	if busy.sessionID == sessionID {
		out["busyAgent"] = busy.agentID
	}
	writeJSON(w, http.StatusConflict, out)
}

// streamRun sends a run's events from the start and follows it until it
// ends or the page goes away. A page that saw it end has seen it.
func (s *Server) streamRun(w http.ResponseWriter, r *http.Request, run *agentRun) {
	// A run can take far longer than the server's write timeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// How old the run is, for a page that joins it late and shows how long
	// something in it has been going.
	w.Header().Set("X-SpinUI-Run-Ms", strconv.FormatInt(time.Since(run.started).Milliseconds(), 10))
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	from := 0
	for {
		lines, wake, ended := run.next(from)
		for _, line := range lines {
			if _, err := w.Write(line); err != nil {
				return
			}
		}
		from += len(lines)
		if flusher != nil {
			flusher.Flush()
		}
		if ended {
			run.markSeen()
			return
		}
		select {
		case <-wake:
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) initRunRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent/runs", s.handleAgentRuns)
	mux.HandleFunc("/api/agent/attach", s.handleAgentAttach)
	mux.HandleFunc("/api/agent/stop", s.handleAgentStop)
	mux.HandleFunc("/api/agent/auto-approve", s.handleAgentAutoApprove)
	mux.HandleFunc("/api/agent/suggestion", s.handleAgentSuggestion)
	mux.HandleFunc("/api/suggestions", s.handleSuggestionSettings)
}

// handleAgentRuns lists the session's runs, for the tabs' badges.
func (s *Server) handleAgentRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	s.runsMu.Lock()
	var runs []*agentRun
	for _, run := range s.runs {
		if run.sessionID == sessionID {
			runs = append(runs, run)
		}
	}
	s.runsMu.Unlock()
	out := make([]runStatus, 0, len(runs))
	for _, run := range runs {
		out = append(out, run.status())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

// handleAgentAttach streams an agent tab's run: everything so far, then what
// comes, until it ends. It's for a page that loaded the agent while the run
// was going, so it sends the whole run even when it has ended since.
func (s *Server) handleAgentAttach(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	run := s.findRun(sessionID, agentID)
	if agentID == "" || run == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this agent has no run to follow"})
		return
	}
	s.streamRun(w, r, run)
}

// handleAgentStop stops an agent tab's run. It's the only way a run ends
// before it's done.
func (s *Server) handleAgentStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		AgentID   string `json:"agentId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	sessionID := firstNonEmpty(req.SessionID, "default")
	stopped := s.stopRun(sessionID, strings.TrimSpace(req.AgentID), 5*time.Second)
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": stopped})
}

// handleAgentAutoApprove switches YOLO mode for the session's runs that are
// going, when it's switched in Settings: a run reads it at each approval, not
// only when its message was sent. Turning it on answers the approvals waiting
// that YOLO mode would have skipped; the ones it always asks about stay.
func (s *Server) handleAgentAutoApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		SessionID   string `json:"sessionId"`
		AutoApprove bool   `json:"autoApprove"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	sessionID := firstNonEmpty(req.SessionID, "default")
	s.runsMu.Lock()
	var live []*agentRun
	for _, run := range s.runs {
		if run.sessionID == sessionID && run.live() {
			live = append(live, run)
		}
	}
	s.runsMu.Unlock()
	for _, run := range live {
		run.setAutoApprove(req.AutoApprove)
	}
	writeJSON(w, http.StatusOK, map[string]int{"runs": len(live)})
}
