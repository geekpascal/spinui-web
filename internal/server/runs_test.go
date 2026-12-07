package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/agent"
	"spinui/internal/store"
)

// openTestStore opens a database of the test's own, for what loads agents.
func openTestStore(t *testing.T) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	if err := store.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.Close()
		store.DB = nil
	})
}

// holdRun puts a live run in an agent tab, working in folder ("" for no
// project open), as a chat would. release ends it.
func holdRun(t *testing.T, s *Server, sessionID, agentID, project, folder string) (release func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	run, busy := s.startRun(sessionID, agentID, project, folder, cancel)
	if run == nil {
		cancel()
		t.Fatalf("a run is in the way: %+v", busy.status())
	}
	// Stop works as it does for a chat: the run ends once its context does.
	go func() {
		<-ctx.Done()
		run.finish(runStopped)
	}()
	return func() { run.finish(runDone); cancel() }
}

func TestRunsHoldTheirFolder(t *testing.T) {
	s := New("0")
	root := t.TempDir()
	app := filepath.Join(root, "app")
	other := filepath.Join(root, "other")
	for _, dir := range []string{filepath.Join(app, "web"), other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	release := holdRun(t, s, "s1", "a1", "app", app)

	for _, c := range []struct {
		why                string
		session, agent, at string
		refused            bool
	}{
		{"the same tab again", "s1", "a1", other, true},
		{"another tab in the same folder", "s1", "a2", app, true},
		{"a folder inside it", "s1", "a2", filepath.Join(app, "web"), true},
		{"the folder it's in", "s1", "a2", root, true},
		{"another session in the same folder", "s2", "a1", app, true},
		{"the same folder by a link", "s2", "a1", link(t, app), true},
		{"no project, in the same session", "s1", "a2", "", true},
		{"no project, in another session", "s2", "a2", "", false},
		{"a folder of its own", "s1", "a3", other, false},
	} {
		run, busy := s.startRun(c.session, c.agent, "x", c.at, func() {})
		if c.refused != (run == nil) {
			t.Errorf("%s: refused %v, want %v", c.why, run == nil, c.refused)
		}
		if run == nil && (busy == nil || busy.agentID != "a1") {
			t.Errorf("%s: the run in the way is %+v", c.why, busy)
		}
		if run != nil {
			run.finish(runDone)
		}
	}

	// Once it ends, the folder is free.
	release()
	if run, _ := s.startRun("s1", "a2", "app", app, func() {}); run == nil {
		t.Error("the folder is still held after the run ended")
	}
}

func link(t *testing.T, to string) string {
	at := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(to, at); err != nil {
		t.Skip("no symlinks here")
	}
	return at
}

// The claim is the lock: of many runs started at once in one folder, one gets it.
func TestRunClaimIsExclusive(t *testing.T) {
	s := New("0")
	dir := t.TempDir()
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if run, _ := s.startRun("s", fmt.Sprintf("agent-%d", i), "app", dir, func() {}); run != nil {
				mu.Lock()
				won++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if won != 1 {
		t.Errorf("%d runs got the folder, want 1", won)
	}
}

// A chat in a folder an agent is at work in is refused before it starts,
// with a task suggested; one in the same tab says the tab is busy.
func TestChatRefusesABusyFolder(t *testing.T) {
	s, dir := newPanelServer(t)
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-key-not-used")
	release := holdRun(t, s, "sess", "agent-1", "site", dir)
	defer release()

	chat := func(agentID string) (int, map[string]any, string) {
		body, _ := json.Marshal(map[string]any{"task": "do something", "sessionId": "sess", "agentId": agentID, "activeProject": "site"})
		rec := httptest.NewRecorder()
		s.handleChat(rec, httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(string(body))))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Header().Get("Content-Type")
	}

	code, out, ct := chat("agent-2")
	if code != http.StatusConflict || out["suggestTask"] != true || out["busyProject"] != "site" || out["busyAgent"] != "agent-1" {
		t.Errorf("another tab in the folder: %d %v", code, out)
	}
	if msg, _ := out["error"].(string); !strings.Contains(msg, "working in site") || !strings.Contains(msg, "start a task") {
		t.Errorf("the refusal says %q", msg)
	}
	// Plain JSON, not a stream: the page reads the status before the events.
	if !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type %q, want JSON", ct)
	}

	code, out, _ = chat("agent-1")
	if code != http.StatusConflict || !strings.Contains(out["error"].(string), "already working") || out["busyAgent"] != "agent-1" {
		t.Errorf("the same tab again: %d %v", code, out)
	}
}

// readTypes reads a stream's event types until it ends.
func readTypes(t *testing.T, body *bufio.Scanner) []string {
	t.Helper()
	var types []string
	for body.Scan() {
		var e agent.Event
		if err := json.Unmarshal(body.Bytes(), &e); err != nil {
			t.Fatalf("a line that isn't an event: %q", body.Text())
		}
		types = append(types, e.Type)
	}
	return types
}

// A page that attaches gets the run from the start, then follows it to the
// end; one that attaches after the end gets all of it at once.
func TestAttachReplaysAndFollowsARun(t *testing.T) {
	s := New("0")
	mux := http.NewServeMux()
	s.initRunRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	run, _ := s.startRun("sess", "agent-1", "app", t.TempDir(), func() {})
	run.emit(agent.Event{Type: "config"})
	run.emit(agent.Event{Type: "token", Content: "Working"})

	resp, err := http.Get(srv.URL + "/api/agent/attach?session=sess&agent=agent-1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "ndjson") {
		t.Fatalf("attach: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(resp.Body)
	got := make(chan []string, 1)
	go func() { got <- readTypes(t, lines) }()

	// What comes after the page attached reaches it too.
	time.Sleep(50 * time.Millisecond)
	run.setWaiting(1)
	if st := run.status(); st.State != "waiting" {
		t.Errorf("a run waiting for the user is %q", st.State)
	}
	run.emit(agent.Event{Type: "command_approval", ApprovalID: "ap-1"})
	run.setWaiting(-1)
	run.emit(agent.Event{Type: "approval_done", ApprovalID: "ap-1", Content: "approved"})
	run.emit(agent.Event{Type: "done"})
	run.finish(runDone)

	select {
	case types := <-got:
		if strings.Join(types, " ") != "config token command_approval approval_done done" {
			t.Errorf("the page got %v", types)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream didn't end with the run")
	}
	if st := run.status(); st.State != runDone || !st.Seen {
		t.Errorf("after the page watched it end: %+v", st)
	}

	// Later, all at once.
	resp2, err := http.Get(srv.URL + "/api/agent/attach?session=sess&agent=agent-1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if types := readTypes(t, bufio.NewScanner(resp2.Body)); len(types) != 5 {
		t.Errorf("attaching after the end: %v", types)
	}

	// An agent with no run.
	resp3, err := http.Get(srv.URL + "/api/agent/attach?session=sess&agent=agent-9")
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusNotFound {
		t.Errorf("attaching to an agent with no run: %d", resp3.StatusCode)
	}
}

// Stop ends a run; the list says how each tab's run stands.
func TestStopAndListRuns(t *testing.T) {
	s := New("0")
	mux := http.NewServeMux()
	s.initRunRoutes(mux)

	holdRun(t, s, "sess", "agent-1", "app", t.TempDir())
	release := holdRun(t, s, "sess", "agent-2", "site", t.TempDir())
	release()
	holdRun(t, s, "sess", "agent-3", "shop", t.TempDir())
	s.findRun("sess", "agent-3").finish(runFailed)
	holdRun(t, s, "other", "agent-1", "", "")

	call := func(method, target, body string) map[string]any {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, target, rec.Code, rec.Body)
		}
		return out
	}
	states := func() string {
		var got []string
		for _, r := range call(http.MethodGet, "/api/agent/runs?session=sess", "")["runs"].([]any) {
			run := r.(map[string]any)
			got = append(got, run["agentId"].(string)+"="+run["state"].(string))
		}
		return strings.Join(got, " ")
	}
	if got := states(); got != "agent-1=running agent-2=done agent-3=failed" {
		t.Errorf("the session's runs: %s", got)
	}

	if out := call(http.MethodPost, "/api/agent/stop", `{"sessionId":"sess","agentId":"agent-1"}`); out["stopped"] != true {
		t.Errorf("stopping a run: %v", out)
	}
	if got := states(); got != "agent-1=stopped agent-2=done agent-3=failed" {
		t.Errorf("after the stop: %s", got)
	}
	if out := call(http.MethodPost, "/api/agent/stop", `{"sessionId":"sess","agentId":"agent-1"}`); out["stopped"] != false {
		t.Errorf("stopping it again: %v", out)
	}
	if s.anyRunLive() != true {
		t.Error("the other session's run isn't live")
	}
}

// Loading an agent says to follow its run until the run's turn is saved.
func TestAgentLoadSaysToFollowItsRun(t *testing.T) {
	openTestStore(t)
	s := New("0")
	load := func() map[string]any {
		rec := httptest.NewRecorder()
		s.handleAgent(rec, httptest.NewRequest(http.MethodGet, "/api/agent?session=sess&agent=agent-1", nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	if out := load(); out["run"] != nil {
		t.Errorf("an agent with no run: %v", out["run"])
	}
	release := holdRun(t, s, "sess", "agent-1", "app", t.TempDir())
	if run, _ := load()["run"].(map[string]any); run == nil || run["state"] != "running" {
		t.Errorf("while it runs: %v", run)
	}
	r := s.findRun("sess", "agent-1")
	r.saveMu.Lock()
	r.saved = true
	r.saveMu.Unlock()
	release()
	if out := load(); out["run"] != nil {
		t.Errorf("once the turn is saved: %v", out["run"])
	}
}

// Closing a tab stops its run.
func TestClosingATabStopsItsRun(t *testing.T) {
	openTestStore(t)
	s := New("0")
	holdRun(t, s, "sess", "agent-1", "app", t.TempDir())
	rec := httptest.NewRecorder()
	s.handleAgent(rec, httptest.NewRequest(http.MethodDelete, "/api/agent?session=sess&agent=agent-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("closing the tab: %d %s", rec.Code, rec.Body)
	}
	if s.anyRunLive() || s.findRun("sess", "agent-1") != nil {
		t.Error("the closed tab's run goes on")
	}
}

// Switching YOLO mode on reaches the runs already going: a waiting command
// is answered with the command as asked, a change YOLO doesn't cover (adding
// an MCP server) keeps waiting, and another session's runs are left as they
// are. A run read the
// setting once, from its message, so switching it on changed nothing until
// the next message.
func TestYOLOSwitchedOnAnswersTheRunsWaitingApprovals(t *testing.T) {
	s := New("0")
	ctx := context.Background()
	release := holdRun(t, s, "s1", "a1", "", "")
	defer release()
	other := holdRun(t, s, "s2", "a1", "", "")
	defer other()
	run, otherRun := s.findRun("s1", "a1"), s.findRun("s2", "a1")

	type answer struct {
		res commandApprovalResult
		err error
	}
	skippable, flagged, elsewhere := make(chan answer, 1), make(chan answer, 1), make(chan answer, 1)
	go func() {
		res, err := s.waitForSkippableApproval(ctx, run, "ap-skip", "ls -la")
		skippable <- answer{res, err}
	}()
	go func() {
		res, err := s.waitForCommandApproval(ctx, "ap-flagged", "Add MCP server github")
		flagged <- answer{res, err}
	}()
	go func() {
		res, err := s.waitForSkippableApproval(ctx, otherRun, "ap-other", "ls")
		elsewhere <- answer{res, err}
	}()
	time.Sleep(50 * time.Millisecond)

	switchYOLO := func(on bool) int {
		t.Helper()
		body := fmt.Sprintf(`{"sessionId":"s1","autoApprove":%t}`, on)
		rec := httptest.NewRecorder()
		s.handleAgentAutoApprove(rec, httptest.NewRequest(http.MethodPost, "/api/agent/auto-approve", strings.NewReader(body)))
		var out struct{ Runs int }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("switching YOLO: %d %s", rec.Code, rec.Body.String())
		}
		return out.Runs
	}
	if n := switchYOLO(true); n != 1 {
		t.Fatalf("YOLO reached %d runs, want the session's one", n)
	}

	select {
	case a := <-skippable:
		if a.err != nil || !a.res.Approved || a.res.Command != "ls -la" {
			t.Fatalf("the waiting command got %+v, %v; want it approved as asked", a.res, a.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("switching YOLO on left the command waiting")
	}
	select {
	case a := <-flagged:
		t.Fatalf("a change YOLO doesn't cover was answered by it: %+v", a.res)
	case a := <-elsewhere:
		t.Fatalf("another session's command was answered: %+v", a.res)
	case <-time.After(100 * time.Millisecond):
	}
	if on, _ := run.yolo(); !on {
		t.Error("the run doesn't say YOLO is on, so its next command would ask")
	}

	// Switched off again, the next one asks.
	switchYOLO(false)
	if on, _ := run.yolo(); on {
		t.Error("YOLO is still on for the run after switching it off")
	}
	s.approvals.resolve("ap-flagged", commandApprovalResult{Approved: false})
	s.approvals.resolve("ap-other", commandApprovalResult{Approved: false})
	<-flagged
	<-elsewhere
}

// The user's own answer stands when it comes before YOLO mode is switched
// on: a declined command stays declined.
func TestAnAnswerBeforeYOLOStands(t *testing.T) {
	s := New("0")
	release := holdRun(t, s, "s1", "a1", "", "")
	defer release()
	run := s.findRun("s1", "a1")
	done := make(chan commandApprovalResult, 1)
	go func() {
		res, _ := s.waitForSkippableApproval(context.Background(), run, "ap-1", "make deploy")
		done <- res
	}()
	time.Sleep(50 * time.Millisecond)
	if !s.approvals.resolve("ap-1", commandApprovalResult{Approved: false}) {
		t.Fatal("the approval wasn't waiting")
	}
	run.setAutoApprove(true)
	if res := <-done; res.Approved {
		t.Fatalf("YOLO overrode the user's No: %+v", res)
	}
}
