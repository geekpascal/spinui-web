package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDevServerLogsSinceReturnsOnlyNewLines(t *testing.T) {
	t.Parallel()

	entry := &devServerEntry{}
	entry.appendLog("stdout", "first")
	entry.appendLog("stderr", "second\r")

	lines, next := entry.logsSince(0)
	if len(lines) != 2 {
		t.Fatalf("logsSince(0) returned %d lines, want 2", len(lines))
	}
	if lines[1].Text != "second" {
		t.Errorf("trailing CR was kept: %q", lines[1].Text)
	}
	if next != 2 {
		t.Errorf("nextSeq = %d, want 2", next)
	}

	// A client that already saw everything gets nothing back.
	lines, _ = entry.logsSince(next)
	if len(lines) != 0 {
		t.Fatalf("logsSince(%d) returned %d lines, want 0", next, len(lines))
	}

	entry.appendLog("stdout", "third")
	lines, next = entry.logsSince(2)
	if len(lines) != 1 || lines[0].Text != "third" {
		t.Fatalf("logsSince(2) = %+v, want just the third line", lines)
	}
	if next != 3 {
		t.Errorf("nextSeq = %d, want 3", next)
	}
}

func TestDevServerLogsAreBounded(t *testing.T) {
	t.Parallel()

	entry := &devServerEntry{}
	for i := 0; i < devServerLogRetention+50; i++ {
		entry.appendLog("stdout", fmt.Sprintf("line %d", i))
	}

	lines, next := entry.logsSince(0)
	if len(lines) != devServerLogRetention {
		t.Fatalf("kept %d lines, want %d", len(lines), devServerLogRetention)
	}
	if lines[0].Text != "line 50" {
		t.Errorf("oldest kept line = %q, want %q", lines[0].Text, "line 50")
	}
	if next != int64(devServerLogRetention+50) {
		t.Errorf("nextSeq = %d, want %d", next, devServerLogRetention+50)
	}
}

func TestHandleDevServerLogsWithoutServerReportsStopped(t *testing.T) {
	t.Parallel()

	s := &Server{devServers: newDevServerBroker()}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/project/dev/logs?session=s1&project=demo", nil)

	s.handleDevServerLogs(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body struct {
		State string             `json:"state"`
		Lines []devServerLogLine `json:"lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.State != "stopped" {
		t.Errorf("state = %q, want %q", body.State, "stopped")
	}
	if len(body.Lines) != 0 {
		t.Errorf("lines = %d, want 0", len(body.Lines))
	}
}

func TestHandlePortsListsOnlyTheRequestedSession(t *testing.T) {
	t.Parallel()

	s := &Server{devServers: newDevServerBroker()}
	s.devServers.entries[devServerKey("s1", "alpha")] = &devServerEntry{
		sessionID: "s1", project: "alpha", port: 4001, state: devServerReady,
	}
	s.devServers.entries[devServerKey("s2", "beta")] = &devServerEntry{
		sessionID: "s2", project: "beta", port: 4002, state: devServerReady,
	}

	rec := httptest.NewRecorder()
	s.handlePorts(rec, httptest.NewRequest(http.MethodGet, "/api/ports?session=s1", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body struct {
		Ports []map[string]any `json:"ports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	// The response also carries ports detected on the machine, so assert against
	// the dev-server rows: those are the ones scoped to a session.
	var devPorts []map[string]any
	for _, port := range body.Ports {
		if port["source"] == "dev" {
			devPorts = append(devPorts, port)
		}
	}

	if len(devPorts) != 1 {
		t.Fatalf("returned %d dev-server ports, want 1: %v", len(devPorts), devPorts)
	}
	if devPorts[0]["project"] != "alpha" {
		t.Errorf("project = %v, want alpha", devPorts[0]["project"])
	}
	if devPorts[0]["url"] != "http://127.0.0.1:4001/" {
		t.Errorf("url = %v, want the ready server's address", devPorts[0]["url"])
	}
	for _, port := range devPorts {
		if port["project"] == "beta" {
			t.Errorf("session s1 must not see another session's dev server: %v", port)
		}
	}
}
