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

// undoTarget is what undoing some turns has to put back in one project.
type undoTarget struct {
	// commits are the commits the turns made, oldest first. SpinUI commits
	// each turn in the repositories it created.
	commits []string
	// spans are each turn's start and end checkpoints, recorded in the
	// project the turn had open.
	spans []tools.TurnSpan
	// unspanned: a turn committed here without checkpoints of its own (the
	// agent changed a project it didn't have open), so only going back to
	// before the commits undoes it.
	unspanned bool
}

// undoTargets reads, per project, what undoing some turns has to put back,
// from those turns' events (oldest first).
func undoTargets(rounds [][]agent.Event) map[string]*undoTarget {
	targets := map[string]*undoTarget{}
	target := func(project string) *undoTarget {
		if targets[project] == nil {
			targets[project] = &undoTarget{}
		}
		return targets[project]
	}
	for _, round := range rounds {
		started, committed := map[string]bool{}, map[string]bool{}
		for _, e := range round {
			switch e.Type {
			case "git_commit":
				t := target(e.Name)
				t.commits = append(t.commits, e.Output)
				committed[e.Name] = true
			case "git_checkpoint":
				switch t := targets[e.Name]; {
				case e.Content == "start" && e.Output != "":
					t = target(e.Name)
					t.spans = append(t.spans, tools.TurnSpan{Start: e.Output})
					started[e.Name] = true
				case e.Content == "end" && t != nil && len(t.spans) > 0 && t.spans[len(t.spans)-1].End == "":
					t.spans[len(t.spans)-1].End = e.Output
				}
			}
		}
		for project := range committed {
			if !started[project] {
				targets[project].unspanned = true
			}
		}
	}
	return targets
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
	// The tab bar shows the open project's agents and those of the other
	// folders of its repository (its task worktrees, or the main checkout):
	// each agent says which repository its folder is in, and so does the
	// open project.
	repos := map[string]string{}
	repoOf := func(project string) string {
		if project == "" {
			return ""
		}
		if repo, ok := repos[project]; ok {
			return repo
		}
		repo := ""
		if root, err := projectRoot(sessionID, project); err == nil {
			repo = tools.RepoOf(root)
		}
		repos[project] = repo
		return repo
	}
	listed := make([]agentListItem, len(agents))
	for i, a := range agents {
		listed[i] = agentListItem{AgentMeta: a, Repo: repoOf(a.Project)}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"agents":   listed,
		"openRepo": repoOf(strings.TrimSpace(r.URL.Query().Get("project"))),
	})
}

// agentListItem is an agent as the tab bar lists it.
type agentListItem struct {
	store.AgentMeta
	// Repo is the repository its project's folder is a checkout of
	// (tools.RepoOf), or "".
	Repo string `json:"repo,omitempty"`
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
				messages, _ := chatForUI(history, nil)
				writeJSON(w, http.StatusOK, map[string]any{
					"agent":    agentMeta{ID: agentID, Title: fallbackTitle},
					"messages": messages,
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
		messages, rounds := chatForUI(msgs, events)
		writeJSON(w, http.StatusOK, map[string]any{
			"agent":    meta,
			"messages": messages,
			"events":   rounds,
			"run":      follow,
		})

	default:
		methodNotAllowed(w)
	}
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

	// turnIndex numbers the message among the chat's messages, as the IDE
	// shows them. shown is how many messages that window shows and text the
	// message's text there, so a window that missed a change (another window
	// went back, or sent something since; a turn it shows was never saved) is
	// told so instead of cutting the chat in the wrong place.
	var req struct {
		TurnIndex int     `json:"turnIndex"`
		Shown     *int    `json:"shown"`
		Text      *string `json:"text"`
	}
	// text is as long as the message was, so the limit is a chat message's.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChatRequestBytes)).Decode(&req); err != nil {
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
	stale := func() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "this chat has changed since this window showed it",
			"stale": true,
		})
	}
	pos := chatPositions(msgs)
	if req.TurnIndex >= len(pos) || msgs[pos[req.TurnIndex]].Role != "user" || (req.Shown != nil && *req.Shown != len(pos)) {
		stale()
		return
	}
	cut := pos[req.TurnIndex]

	// The message as the user wrote it, untruncated: the IDE puts it straight
	// back in the composer to edit and resend.
	brief := briefFor(msgs, events, cut)
	if req.Text != nil && *req.Text != brief.Text {
		stale()
		return
	}

	newMsgs := msgs[:cut]

	// One round per turn that saved a reply.
	numRounds := repliesIn(newMsgs)
	if numRounds > len(events) {
		numRounds = len(events)
	}
	// Always allocate a non-nil slice so SaveAgent clears event_rounds when
	// reverting all the way back to turn 0.
	newEvents := make([][]agent.Event, numRounds)
	copy(newEvents, events[:numRounds])

	deletedEvents := events[numRounds:]
	targets := undoTargets(deletedEvents)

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
	skipped, problems := undoProjectFiles(registry.Git(), registry.ProjectAbsPath, targets)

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
		"status":  "success",
		"brief":   brief,
		"skipped": skipped,
	}
	if len(problems) > 0 {
		resp["status"] = "partial"
		resp["problems"] = problems
	}
	writeJSON(w, http.StatusOK, resp)
}

// undoProjectFiles puts back the files the undone turns changed, project by
// project, and never stops at one that fails. Only the turns' own changes go:
// each file they changed goes back from their checkpoints (UndoTurns), and
// whatever the user did outside those files, between the turns or since,
// stays. In a repository SpinUI created the branch then goes back to before
// the turns' commits (RewindCommits). A project the turns committed to
// without checkpoints (not the one they had open) can only go back as a
// whole, to just before their first commit (RollbackBefore). skipped names
// the projects where nothing could be done because the commit or checkpoints
// no longer exist; problems says, per project and file, what was left as it
// was and why.
func undoProjectFiles(gitSvc *tools.GitService, resolve func(string) (string, error), targets map[string]*undoTarget) (skipped, problems []string) {
	rollback := func(project, absPath, hash string) {
		if _, err := gitSvc.RollbackBefore(absPath, hash); err != nil {
			// A commit the history references can vanish — the folder was
			// replaced, or its history rewritten outside SpinUI.
			if strings.Contains(err.Error(), "unknown commit") {
				slog.Warn("revert: commit no longer exists, skipping project", "project", project, "hash", hash)
				skipped = append(skipped, project)
				return
			}
			slog.Error("revert: failed to rollback", "project", project, "hash", hash, "error", err)
			problems = append(problems, fmt.Sprintf("%s: files not rolled back: %v", project, err))
		}
	}
	for _, project := range sortedKeys(targets) {
		t := targets[project]
		absPath, err := resolve(project)
		if err != nil {
			continue
		}
		if len(t.spans) == 0 || t.unspanned {
			if len(t.commits) > 0 {
				rollback(project, absPath, t.commits[0])
			}
			continue
		}
		left, err := gitSvc.UndoTurns(absPath, t.spans)
		if err != nil {
			if strings.Contains(err.Error(), "unknown commit") {
				if len(t.commits) > 0 {
					rollback(project, absPath, t.commits[0])
					continue
				}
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
		if len(t.commits) > 0 {
			if _, err := gitSvc.RewindCommits(absPath, t.commits); err != nil {
				slog.Error("revert: failed to move the branch back", "project", project, "error", err)
				problems = append(problems, fmt.Sprintf("%s: files put back, but the branch still has the agent's commits: %v", project, err))
			}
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
