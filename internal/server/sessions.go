package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"spinui/internal/agent"
	"spinui/internal/llm"
	"spinui/internal/paths"
	"spinui/internal/store"
	"spinui/internal/tools"
)

// agentMeta mirrors store.AgentMeta so the rest of server/ keeps using the same
// type name without an import cycle.
type agentMeta = store.AgentMeta

func deriveAgentTitle(task string) string {
	task = strings.TrimSpace(task)
	task = strings.ReplaceAll(task, "\n", " ")
	task = strings.Join(strings.Fields(task), " ")
	if task == "" {
		return "Untitled agent"
	}
	const max = 42
	if utf8.RuneCountInString(task) <= max {
		return task
	}
	runes := []rune(task)
	return string(runes[:max-1]) + "…"
}

func sanitizeSessionID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ── Thin wrappers around store.* ─────────────────────────────────────────────

func listStoredAgents(sessionID string) ([]agentMeta, error) {
	return store.ListAgents(sessionID)
}

// undoTargets reads what undoing some turns has to put back, from those turns'
// events (oldest first). commits holds, per project, the earliest commit the
// turns made: a repository SpinUI created goes back to just before it. turns
// holds, per project, each turn's start and end checkpoints: a repository the
// user brought (where SpinUI makes no commits) has its files put back from
// them, without moving the branch.
func undoTargets(rounds [][]agent.Event) (commits map[string]string, turns map[string][]tools.TurnSpan) {
	commits = map[string]string{}
	turns = map[string][]tools.TurnSpan{}
	for _, round := range rounds {
		for _, e := range round {
			switch e.Type {
			case "git_commit":
				if _, exists := commits[e.Name]; !exists {
					commits[e.Name] = e.Output
				}
			case "git_checkpoint":
				spans := turns[e.Name]
				switch {
				case e.Content == "start" && e.Output != "":
					turns[e.Name] = append(spans, tools.TurnSpan{Start: e.Output})
				case e.Content == "end" && len(spans) > 0 && spans[len(spans)-1].End == "":
					spans[len(spans)-1].End = e.Output
				}
			}
		}
	}
	return commits, turns
}

func loadAgentFromDisk(sessionID, agentID string) (agentMeta, []llm.Message, [][]agent.Event, error) {
	meta, msgs, evts, err := store.LoadAgent(sessionID, agentID)
	if err == sql.ErrNoRows {
		return agentMeta{}, nil, nil, fmt.Errorf("agent not found")
	}
	return meta, msgs, evts, err
}

func getMessageText(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		for _, p := range v {
			if m, ok := p.(map[string]any); ok {
				if t, _ := m["type"].(string); t == "text" {
					if txt, _ := m["text"].(string); txt != "" {
						return txt
					}
				}
			}
		}
	case []llm.ContentPart:
		for _, p := range v {
			if p.Type == "text" {
				return p.Text
			}
		}
	}
	return ""
}

func saveAgentToDisk(sessionID, agentID, project, title string, messages []llm.Message, events [][]agent.Event) error {
	if meta, _, _, err := loadAgentFromDisk(sessionID, agentID); err == nil {
		title = resolveAgentTitle(meta.Title, title)
	} else if isPlaceholderAgentTitle(title) || strings.TrimSpace(title) == "" {
		for _, msg := range messages {
			if msg.Role == "user" {
				text := getMessageText(msg.Content)
				if strings.TrimSpace(text) != "" {
					title = resolveAgentTitle("", deriveAgentTitle(text))
					break
				}
			}
		}
	}
	return store.SaveAgent(sessionID, agentID, project, title, messages, events)
}

func deleteStoredAgent(sessionID, agentID string) error {
	return store.DeleteAgent(sessionID, agentID)
}

func isPlaceholderAgentTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return true
	}
	lower := strings.ToLower(t)
	return lower == "untitled agent" || lower == "untitled" || lower == "new chat"
}

func resolveAgentTitle(existingTitle, proposedTitle string) string {
	existingIsPlaceholder := isPlaceholderAgentTitle(existingTitle) || strings.TrimSpace(existingTitle) == ""
	proposedIsPlaceholder := isPlaceholderAgentTitle(proposedTitle) || strings.TrimSpace(proposedTitle) == ""

	if !existingIsPlaceholder && existingTitle != "" {
		return existingTitle
	}
	if !proposedIsPlaceholder && proposedTitle != "" {
		return proposedTitle
	}
	return "Untitled agent"
}

// ── Server helpers ────────────────────────────────────────────────────────────

func (s *Server) hydrateAgentFromDisk(sessionID, agentID string) {
	meta, msgs, events, err := loadAgentFromDisk(sessionID, agentID)
	if err != nil {
		return
	}
	_ = meta
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.getSessionLocked(sessionID)
	sess.Mu.Lock()
	if len(sess.AgentHistories[agentID]) == 0 && len(msgs) > 0 {
		sess.AgentHistories[agentID] = append([]llm.Message(nil), msgs...)
	}
	if len(sess.AgentEvents[agentID]) == 0 && len(events) > 0 {
		sess.AgentEvents[agentID] = events
	}
	sess.Mu.Unlock()
}

func (s *Server) getAgentHistory(sessionID, agentID string) []llm.Message {
	s.hydrateAgentFromDisk(sessionID, agentID)
	s.mu.RLock()
	sess, ok := s.sessions[sessionID]
	s.mu.RUnlock()
	if ok {
		sess.Mu.Lock()
		defer sess.Mu.Unlock()
		if h, ok := sess.AgentHistories[agentID]; ok && len(h) > 0 {
			return append([]llm.Message(nil), h...)
		}
	}
	if _, msgs, _, err := loadAgentFromDisk(sessionID, agentID); err == nil {
		return msgs
	}
	return nil
}

func (s *Server) setAgentHistory(sessionID, agentID string, messages []llm.Message) {
	s.mu.Lock()
	sess := s.getSessionLocked(sessionID)
	s.mu.Unlock()
	sess.Mu.Lock()
	sess.AgentHistories[agentID] = append([]llm.Message(nil), messages...)
	sess.Mu.Unlock()
}

func (s *Server) persistAgent(sessionID, agentID, project, title string, messages []llm.Message) {
	s.mu.Lock()
	sess := s.getSessionLocked(sessionID)
	s.mu.Unlock()

	sess.Mu.Lock()
	events := sess.AgentEvents[agentID]
	sess.Mu.Unlock()

	if err := saveAgentToDisk(sessionID, agentID, project, title, messages, events); err != nil {
		slog.Error("agent save failed", "session", sessionID, "agent", agentID, "error", err)
	}
}

func (s *Server) persistAgentWithEvents(sessionID, agentID, project, title string, messages []llm.Message, events [][]agent.Event) {
	if err := saveAgentToDisk(sessionID, agentID, project, title, messages, events); err != nil {
		slog.Error("agent save with events failed", "session", sessionID, "agent", agentID, "error", err)
	}
}

// ── HTTP handlers ─────────────────────────────────────────────────────────────

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session"))
	if sessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session is required"})
		return
	}
	agents, err := listStoredAgents(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *Server) handleAgent(w http.ResponseWriter, r *http.Request) {
	sessionID := strings.TrimSpace(r.URL.Query().Get("session"))
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	if sessionID == "" || agentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session and agent are required"})
		return
	}

	switch r.Method {
	case http.MethodDelete:
		// A closed tab's run stops first: otherwise it would save the agent
		// back when it ends.
		s.stopRun(sessionID, agentID, 10*time.Second)
		s.dropRun(sessionID, agentID)
		s.mu.Lock()
		if sess, ok := s.sessions[sessionID]; ok {
			delete(sess.AgentHistories, agentID)
			delete(sess.AgentEvents, agentID)
		}
		s.mu.Unlock()
		if err := deleteStoredAgent(sessionID, agentID); err != nil && !os.IsNotExist(err) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		return

	case http.MethodGet:
		// While the agent's run hasn't saved its turn, the page follows the
		// run for it (GET /api/agent/attach): "run" says so. Read under the
		// run's saveMu, so the turn is either on disk or in the run.
		var follow *runStatus
		if run := s.findRun(sessionID, agentID); run != nil {
			run.saveMu.Lock()
			defer run.saveMu.Unlock()
			if !run.saved {
				st := run.status()
				follow = &st
			} else if !run.live() {
				// Its tab is open: its done or failed badge has been seen.
				run.markSeen()
			}
		}
		s.hydrateAgentFromDisk(sessionID, agentID)
		meta, msgs, events, err := loadAgentFromDisk(sessionID, agentID)
		if err != nil {
			history := s.getAgentHistory(sessionID, agentID)
			fallbackTitle := "Untitled agent"
			for _, msg := range history {
				if msg.Role == "user" {
					text := getMessageText(msg.Content)
					if strings.TrimSpace(text) != "" {
						fallbackTitle = deriveAgentTitle(text)
						break
					}
				}
			}
			if len(history) > 0 {
				writeJSON(w, http.StatusOK, map[string]any{
					"agent":    agentMeta{ID: agentID, Title: fallbackTitle},
					"messages": uiMessagesFromHistory(history),
					"events":   [][]agent.Event{},
					"run":      follow,
				})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"agent":    agentMeta{ID: agentID, Title: fallbackTitle},
				"messages": []llm.Message{},
				"events":   [][]agent.Event{},
				"run":      follow,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"agent":    meta,
			"messages": uiMessagesFromHistory(msgs),
			"events":   events,
			"run":      follow,
		})

	default:
		methodNotAllowed(w)
	}
}

func uiMessagesFromHistory(messages []llm.Message) []llm.Message {
	out := make([]llm.Message, 0, len(messages))
	for _, msg := range messages {
		switch msg.Role {
		case "user", "assistant":
			out = append(out, llm.Message{Role: msg.Role, Content: msg.Content})
		}
	}
	return out
}

func (s *Server) handleAgentRevert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	sessionID := strings.TrimSpace(r.URL.Query().Get("session"))
	agentID := strings.TrimSpace(r.URL.Query().Get("agent"))
	if sessionID == "" || agentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session and agent are required"})
		return
	}

	if run := s.findRun(sessionID, agentID); run != nil && run.live() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "stop the agent before going back to an earlier message"})
		return
	}

	var req struct {
		TurnIndex int `json:"turnIndex"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	meta, msgs, events, err := loadAgentFromDisk(sessionID, agentID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "agent not found"})
		return
	}

	if req.TurnIndex < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid turn index"})
		return
	}

	// The full text, untruncated: the client puts it straight back into the
	// composer so the user can edit and resend. Clipping it here would silently
	// corrupt the resent prompt.
	revertedText := ""
	if req.TurnIndex < len(msgs) && msgs[req.TurnIndex].Role == "user" {
		revertedText = getMessageText(msgs[req.TurnIndex].Content)
	}

	var newMsgs []llm.Message
	if req.TurnIndex < len(msgs) {
		newMsgs = msgs[:req.TurnIndex]
	} else {
		newMsgs = msgs
	}

	numRounds := req.TurnIndex / 2
	if numRounds > len(events) {
		numRounds = len(events)
	}
	// Always allocate a non-nil slice so SaveAgent clears event_rounds when
	// reverting all the way back to turn 0.
	newEvents := make([][]agent.Event, numRounds)
	copy(newEvents, events[:numRounds])

	deletedEvents := events[numRounds:]
	projectCommits, projectTurns := undoTargets(deletedEvents)

	// Phase 1: put the projects' files back. Only a missing registry stops the
	// revert (nothing has been touched then, and a retry can work); a project
	// or file that can't be put back is reported and the chat is reverted
	// anyway, so one bad turn can never block revert for good.
	registry, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"status": "error",
			"error":  fmt.Sprintf("Failed to revert some project files: failed to get tool registry: %v", err),
		})
		return
	}
	_ = registry.ReloadMounts()
	skipped, problems := undoProjectFiles(registry.Git(), registry.ProjectAbsPath, projectCommits, projectTurns)

	// Phase 2: update the in-memory session and persist it to disk.
	s.mu.Lock()
	sess := s.getSessionLocked(sessionID)
	s.mu.Unlock()

	sess.Mu.Lock()
	sess.AgentHistories[agentID] = append([]llm.Message(nil), newMsgs...)
	sess.AgentEvents[agentID] = newEvents
	sess.Mu.Unlock()

	s.persistAgentWithEvents(sessionID, agentID, meta.Project, meta.Title, newMsgs, newEvents)

	resp := map[string]any{
		"status":       "success",
		"revertedText": revertedText,
		"skipped":      skipped,
	}
	if len(problems) > 0 {
		resp["status"] = "partial"
		resp["problems"] = problems
	}
	writeJSON(w, http.StatusOK, resp)
}

// undoProjectFiles puts back the files the undone turns changed, project by
// project, and never stops at one that fails. A repository SpinUI created goes
// back to just before the turns' first commit (RollbackBefore); the user's own
// repository has the turns' files put back from their checkpoints
// (UndoTurns). skipped names the projects where nothing could be done because
// the commit or checkpoints no longer exist; problems says, per project and
// file, what was left as it was and why.
func undoProjectFiles(gitSvc *tools.GitService, resolve func(string) (string, error), commits map[string]string, turns map[string][]tools.TurnSpan) (skipped, problems []string) {
	for _, project := range sortedKeys(commits) {
		hash := commits[project]
		absPath, err := resolve(project)
		if err != nil {
			continue
		}
		if _, err := gitSvc.RollbackBefore(absPath, hash); err != nil {
			// A commit the history references can vanish — the folder was
			// replaced, or its history rewritten outside SpinUI.
			if strings.Contains(err.Error(), "unknown commit") {
				slog.Warn("revert: commit no longer exists, skipping project", "project", project, "hash", hash)
				skipped = append(skipped, project)
				continue
			}
			slog.Error("revert: failed to rollback", "project", project, "hash", hash, "error", err)
			problems = append(problems, fmt.Sprintf("%s: files not rolled back: %v", project, err))
		}
	}
	// The user's own repositories (and any turn that ended before its
	// commit): their files go back from the turns' checkpoints, the branch
	// stays where it is.
	for _, project := range sortedKeys(turns) {
		if _, committed := commits[project]; committed {
			continue
		}
		absPath, err := resolve(project)
		if err != nil {
			continue
		}
		left, err := gitSvc.UndoTurns(absPath, turns[project])
		if err != nil {
			if strings.Contains(err.Error(), "unknown commit") {
				slog.Warn("revert: checkpoints no longer exist, skipping project", "project", project)
				skipped = append(skipped, project)
				continue
			}
			slog.Error("revert: failed to undo turns", "project", project, "error", err)
			problems = append(problems, fmt.Sprintf("%s: files not put back: %v", project, err))
			continue
		}
		for _, p := range left {
			if p.Path == "" {
				problems = append(problems, fmt.Sprintf("%s: %s", project, p.Reason))
			} else {
				problems = append(problems, fmt.Sprintf("%s/%s: %s", project, p.Path, p.Reason))
			}
		}
		if len(left) > 0 {
			slog.Warn("revert: some files were left as they were", "project", project, "count", len(left))
		}
	}
	return skipped, problems
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// pruneOldSessions deletes session workspaces untouched for longer than
// SPINUI_RETENTION_DAYS (off by default), together with their chats in the
// database so the sidebar does not list conversations whose files are gone.
// It runs after store.Open and logs every deletion.
func pruneOldSessions() {
	days := paths.RetentionDays()
	if days <= 0 {
		return
	}
	pruned, err := paths.PruneOldSessions(days)
	if err != nil {
		slog.Error("Pruning old sessions failed", "error", err)
		return
	}
	for _, id := range pruned {
		if err := store.DeleteAgentsForSession(id); err != nil {
			slog.Error("Pruned session left chats behind", "session", id, "error", err)
		}
		slog.Warn("Deleted session workspace untouched beyond retention",
			"session", id, "retentionDays", days,
			"hint", "set SPINUI_RETENTION_DAYS=0 to keep everything")
	}
}
