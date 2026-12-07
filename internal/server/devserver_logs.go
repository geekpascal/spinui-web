package server

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"spinui/internal/tools"
)

// devServerLogRetention caps how much dev-server output is kept in memory for
// the Output panel. A dev server that reloads for an hour would otherwise grow
// without bound; the panel only ever renders the tail anyway.
const devServerLogRetention = 2000

type devServerLogLine struct {
	Seq    int64  `json:"seq"`
	Stream string `json:"stream"`
	Text   string `json:"text"`
	Time   string `json:"time"`
}

// appendLog records one line of dev-server output, dropping the oldest lines
// once the buffer is full.
func (e *devServerEntry) appendLog(stream, text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.logSeq++
	e.logs = append(e.logs, devServerLogLine{
		Seq:    e.logSeq,
		Stream: stream,
		Text:   strings.TrimRight(text, "\r"),
		Time:   time.Now().UTC().Format(time.RFC3339),
	})
	if len(e.logs) > devServerLogRetention {
		e.logs = append([]devServerLogLine(nil), e.logs[len(e.logs)-devServerLogRetention:]...)
	}
}

// logsSince returns the buffered lines newer than seq, plus the highest seq
// held. Clients poll with the previous nextSeq to stream only what is new.
func (e *devServerEntry) logsSince(seq int64) ([]devServerLogLine, int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]devServerLogLine, 0, len(e.logs))
	for _, line := range e.logs {
		if line.Seq > seq {
			out = append(out, line)
		}
	}
	return out, e.logSeq
}

// handleDevServerLogs streams the buffered output of one project's dev server.
func (s *Server) handleDevServerLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)

	entry := s.devServers.get(sessionID, project)
	if entry == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"state":   "stopped",
			"lines":   []devServerLogLine{},
			"nextSeq": 0,
		})
		return
	}

	lines, next := entry.logsSince(since)
	entry.mu.Lock()
	state := string(entry.state)
	errMsg := entry.err
	entry.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"state":   state,
		"error":   errMsg,
		"lines":   lines,
		"nextSeq": next,
	})
}

// handlePorts lists every dev server running for a session, for the Ports panel.
func (s *Server) handlePorts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handlePortsList(w, r)
	case http.MethodDelete:
		s.handlePortStop(w, r)
	default:
		methodNotAllowed(w)
	}
}

// handlePortStop kills whatever is holding a detected port.
//
// Only ports the detector already accepted can be stopped, which is what makes
// this safe: that list is restricted to processes descending from SpinUI, so
// there is no way to reach a pid we did not start.
func (s *Server) handlePortStop(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("port")))
	if err != nil || port <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a valid port is required"})
		return
	}

	pid := 0
	for _, found := range detectListeningPorts() {
		if found.Port == port {
			pid = found.PID
			break
		}
	}
	if pid <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "that port is not held by a process SpinUI started",
		})
		return
	}
	if pid == os.Getpid() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that port belongs to SpinUI itself"})
		return
	}

	if err := tools.KillProcessTreeByPID(pid); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// The cached scan still lists the port we just killed; clear it so the
	// panel's next poll reflects reality instead of waiting out the cache.
	invalidateDetectedPorts()
	writeJSON(w, http.StatusOK, map[string]any{"state": "stopped", "port": port})
}

func (s *Server) handlePortsList(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")

	s.devServers.mu.Lock()
	entries := make([]*devServerEntry, 0, len(s.devServers.entries))
	for _, entry := range s.devServers.entries {
		if entry.sessionID == sessionID {
			entries = append(entries, entry)
		}
	}
	s.devServers.mu.Unlock()

	ports := make([]map[string]any, 0, len(entries))
	claimed := make(map[int]bool, len(entries))
	for _, entry := range entries {
		snapshot := entry.snapshot()
		snapshot["source"] = "dev"
		if port, ok := snapshot["port"].(int); ok {
			claimed[port] = true
		}
		// The preview frame's proxy is SpinUI's, not another server.
		if port, ok := snapshot["framePort"].(int); ok {
			claimed[port] = true
		}
		ports = append(ports, snapshot)
	}
	sort.Slice(ports, func(i, j int) bool {
		return firstNonEmpty(asString(ports[i]["project"]), "") < firstNonEmpty(asString(ports[j]["project"]), "")
	})

	// Servers the user starts themselves — from the terminal or anywhere else —
	// are not dev-server entries, so the panel would otherwise stay empty while
	// something is plainly listening. Find those too.
	ownPort, _ := strconv.Atoi(strings.TrimPrefix(s.port, ":"))
	for _, found := range detectListeningPorts() {
		if claimed[found.Port] || found.Port == ownPort {
			continue
		}
		ports = append(ports, map[string]any{
			"port":    found.Port,
			"pid":     found.PID,
			"process": found.Process,
			"state":   "ready",
			"source":  "detected",
			"url":     fmt.Sprintf("http://127.0.0.1:%d/", found.Port),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"ports": ports})
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
