package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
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
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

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
	for _, entry := range entries {
		ports = append(ports, entry.snapshot())
	}
	sort.Slice(ports, func(i, j int) bool {
		return firstNonEmpty(asString(ports[i]["project"]), "") < firstNonEmpty(asString(ports[j]["project"]), "")
	})

	writeJSON(w, http.StatusOK, map[string]any{"ports": ports})
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
