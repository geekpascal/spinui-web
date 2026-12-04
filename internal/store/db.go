// Package store manages the SQLite-backed persistence layer for SpinUi.
// All session, agent, message, and event data lives in a single spinui.db file
// at the data root (see paths.DataRoot). The package exposes a small set of
// typed functions that mirror the old JSON-file helpers in server/sessions.go.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
	"spinui/internal/llm"
	"spinui/internal/paths"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// DB is the package-level database connection. Initialised by Open().
var (
	DB     *sql.DB
	openMu sync.Mutex
)

// EnsureOpen opens the SQLite database if it has not been opened yet.
func EnsureOpen() error {
	openMu.Lock()
	defer openMu.Unlock()
	if DB != nil {
		return nil
	}
	return Open()
}

// AgentMeta holds the lightweight metadata stored for every agent thread.
type AgentMeta struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Project   string `json:"project,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Open opens (or creates) the SQLite database, applies the schema, runs any
// pending one-time migrations, and stores the connection in DB.
func Open() error {
	dbPath, err := paths.DBPath()
	if err != nil {
		return fmt.Errorf("store: resolve db path: %w", err)
	}

	// In modernc.org/sqlite, standard SQLite DSN parameters like _busy_timeout are ignored.
	// We must pass them as PRAGMAs via the _pragma parameter so they are applied to all connections in the pool.
	// Specifying _txlock=immediate is crucial to force BEGIN IMMEDIATE transactions,
	// ensuring concurrent writers serialize and wait at BEGIN instead of deadlocking with SQLITE_BUSY mid-transaction.
	escapedPath := filepath.ToSlash(dbPath)
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(on)&_txlock=immediate", escapedPath)
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("store: open: %w", err)
	}
	// With _txlock=immediate and WAL mode, readers can read concurrently while writers safely serialize.
	d.SetMaxOpenConns(4)

	DB = d
	if err := initSchema(); err != nil {
		return fmt.Errorf("store: init schema: %w", err)
	}
	if err := migrateFromJSON(); err != nil {
		// Migration failures are non-fatal — existing JSON files remain readable.
		slog.Warn("JSON migration warning", "error", err)
	}
	return nil
}

// ── Schema ────────────────────────────────────────────────────────────────────

func initSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS agents (
			id         TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			title      TEXT NOT NULL DEFAULT 'Untitled agent',
			project    TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agents_session ON agents(session_id)`,

		// Each row = one message; payload is the full llm.Message JSON blob.
		`CREATE TABLE IF NOT EXISTS messages (
			id       INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_id TEXT    NOT NULL,
			ordinal  INTEGER NOT NULL,
			payload  TEXT    NOT NULL DEFAULT '{}'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_agent ON messages(agent_id, ordinal)`,

		// Each row = one round of events; payload is a JSON array of agent.Event.
		`CREATE TABLE IF NOT EXISTS event_rounds (
			id       INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_id TEXT    NOT NULL,
			round    INTEGER NOT NULL,
			payload  TEXT    NOT NULL DEFAULT '[]'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_event_rounds_agent ON event_rounds(agent_id, round)`,

		// Key/value store for internal flags (e.g. migration tracking).
		`CREATE TABLE IF NOT EXISTS meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, s := range stmts {
		if _, err := DB.Exec(s); err != nil {
			return fmt.Errorf("exec %q: %w", s[:min(40, len(s))], err)
		}
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ── Public CRUD API ───────────────────────────────────────────────────────────

// ListAgents returns lightweight metadata for all agents in a session,
// ordered most-recently-updated first.
func ListAgents(sessionID string) ([]AgentMeta, error) {
	rows, err := DB.Query(
		`SELECT id, title, project, created_at, updated_at
		 FROM agents WHERE session_id = ?
		 ORDER BY updated_at DESC, created_at DESC`,
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AgentMeta
	for rows.Next() {
		var m AgentMeta
		m.ID = sessionID // will be overwritten below
		if err := rows.Scan(&m.ID, &m.Title, &m.Project, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// LoadAgent returns the metadata, message history, and event rounds for one agent.
// Returns sql.ErrNoRows if the agent does not exist.
func LoadAgent(sessionID, agentID string) (AgentMeta, []llm.Message, [][]agent.Event, error) {
	var meta AgentMeta
	err := DB.QueryRow(
		`SELECT id, title, project, created_at, updated_at
		 FROM agents WHERE id = ? AND session_id = ?`,
		agentID, sessionID,
	).Scan(&meta.ID, &meta.Title, &meta.Project, &meta.CreatedAt, &meta.UpdatedAt)
	if err != nil {
		return AgentMeta{}, nil, nil, err
	}

	msgs, err := loadMessages(agentID)
	if err != nil {
		return meta, nil, nil, err
	}
	evts, err := loadEventRounds(agentID)
	if err != nil {
		return meta, msgs, nil, err
	}
	return meta, msgs, evts, nil
}

// ErrOtherSession is SaveAgent's answer when the agent was saved under
// another session: saving would replace that session's chat.
var ErrOtherSession = errors.New("store: the agent belongs to another session")

// SaveAgent upserts the agent record and replaces its messages and event rounds.
// An agent stays in the session it was first saved in, as with DeleteAgent.
func SaveAgent(sessionID, agentID, project, title string, messages []llm.Message, events [][]agent.Event) error {
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	var owner string
	switch err := tx.QueryRow(`SELECT session_id FROM agents WHERE id = ?`, agentID).Scan(&owner); {
	case err == sql.ErrNoRows:
	case err != nil:
		return err
	case owner != sessionID:
		return ErrOtherSession
	}

	// Upsert agent metadata.
	_, err = tx.Exec(
		`INSERT INTO agents (id, session_id, title, project, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   title      = CASE
		     WHEN title != '' AND title != 'Untitled agent' AND (excluded.title = '' OR excluded.title = 'Untitled agent') THEN title
		     WHEN excluded.title != '' THEN excluded.title
		     ELSE title
		   END,
		   project    = CASE WHEN excluded.project != '' THEN excluded.project ELSE project END,
		   updated_at = excluded.updated_at,
		   created_at = CASE WHEN created_at = '' THEN excluded.created_at ELSE created_at END`,
		agentID, sessionID, title, project, now, now,
	)
	if err != nil {
		return err
	}

	// Replace messages.
	if _, err = tx.Exec(`DELETE FROM messages WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	for i, msg := range messages {
		payload, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(
			`INSERT INTO messages (agent_id, ordinal, payload) VALUES (?, ?, ?)`,
			agentID, i, string(payload),
		); err != nil {
			return err
		}
	}

	// Replace event rounds whenever the caller explicitly provides an events
	// slice (including a non-nil empty slice, e.g. when reverting to turn 0).
	// Passing nil leaves existing event rounds untouched.
	if events != nil {
		if _, err = tx.Exec(`DELETE FROM event_rounds WHERE agent_id = ?`, agentID); err != nil {
			return err
		}
		for round, evts := range events {
			payload, err := json.Marshal(evts)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(
				`INSERT INTO event_rounds (agent_id, round, payload) VALUES (?, ?, ?)`,
				agentID, round, string(payload),
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// DeleteAgent removes an agent and all its associated messages and event rounds
// only when the agent belongs to sessionID.
func DeleteAgent(sessionID, agentID string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	res, err := tx.Exec(`DELETE FROM agents WHERE id = ? AND session_id = ?`, agentID, sessionID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		for _, stmt := range []string{
			`DELETE FROM messages     WHERE agent_id = ?`,
			`DELETE FROM event_rounds WHERE agent_id = ?`,
		} {
			if _, err := tx.Exec(stmt, agentID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// DeleteAgentsForSession removes every agent (and related rows) for a session.
func DeleteAgentsForSession(sessionID string) error {
	if DB == nil || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	agents, err := ListAgents(sessionID)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if err := DeleteAgent(sessionID, a.ID); err != nil {
			return err
		}
	}
	return nil
}

// ── Internal helpers ──────────────────────────────────────────────────────────

func loadMessages(agentID string) ([]llm.Message, error) {
	rows, err := DB.Query(
		`SELECT payload FROM messages WHERE agent_id = ? ORDER BY ordinal`,
		agentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []llm.Message
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var msg llm.Message
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			return nil, err
		}
		msgs = append(msgs, msg)
	}
	return msgs, rows.Err()
}

func loadEventRounds(agentID string) ([][]agent.Event, error) {
	rows, err := DB.Query(
		`SELECT payload FROM event_rounds WHERE agent_id = ? ORDER BY round`,
		agentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out [][]agent.Event
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var evts []agent.Event
		if err := json.Unmarshal([]byte(payload), &evts); err != nil {
			return nil, err
		}
		out = append(out, evts)
	}
	return out, rows.Err()
}

// ── One-time JSON → SQLite migration ─────────────────────────────────────────

// migrateFromJSON scans all session directories for legacy session.json files
// and imports them into SQLite. Runs only once (tracked by the "json_migrated"
// meta key). Existing JSON files are left in place as a safety backup.
func migrateFromJSON() error {
	var flag string
	_ = DB.QueryRow(`SELECT value FROM meta WHERE key = 'json_migrated'`).Scan(&flag)
	if flag == "1" {
		return nil // already done
	}

	sessionIDs, err := paths.ListSessionIDs()
	if err != nil {
		return err
	}

	type legacyMessage struct {
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		ToolCalls json.RawMessage `json:"tool_calls,omitempty"`
	}
	type legacyAgent struct {
		ID        string            `json:"id"`
		Title     string            `json:"title"`
		Project   string            `json:"project,omitempty"`
		CreatedAt string            `json:"createdAt,omitempty"`
		UpdatedAt string            `json:"updatedAt,omitempty"`
		Messages  []legacyMessage   `json:"messages"`
		Events    []json.RawMessage `json:"events,omitempty"`
	}
	type legacySession struct {
		Agents   []legacyAgent   `json:"agents"`
		Messages []legacyMessage `json:"messages,omitempty"` // old single-thread format
		Meta     struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			CreatedAt string `json:"createdAt,omitempty"`
			UpdatedAt string `json:"updatedAt,omitempty"`
		} `json:"meta,omitempty"`
	}

	imported := 0
	for _, sessionID := range sessionIDs {
		jsonPath, err := paths.SessionDataFile(sessionID)
		if err != nil {
			continue
		}
		data, err := os.ReadFile(jsonPath)
		if err != nil {
			continue // session dir exists but no json yet — skip
		}
		var sess legacySession
		if err := json.Unmarshal(data, &sess); err != nil {
			continue
		}

		// Handle legacy single-thread sessions.
		if len(sess.Agents) == 0 && len(sess.Messages) > 0 {
			id := sess.Meta.ID
			if id == "" {
				id = "legacy"
			}
			title := sess.Meta.Title
			if title == "" {
				title = "Untitled agent"
			}
			sess.Agents = []legacyAgent{{
				ID:        id,
				Title:     title,
				CreatedAt: sess.Meta.CreatedAt,
				UpdatedAt: sess.Meta.UpdatedAt,
				Messages:  sess.Messages,
			}}
		}

		for _, a := range sess.Agents {
			// Re-marshal each message as a full llm.Message JSON blob.
			msgs := make([]llm.Message, 0, len(a.Messages))
			for _, lm := range a.Messages {
				var msg llm.Message
				raw, _ := json.Marshal(lm)
				if err := json.Unmarshal(raw, &msg); err == nil {
					msgs = append(msgs, msg)
				}
			}

			// Re-marshal each event round.
			evts := make([][]agent.Event, 0, len(a.Events))
			for _, re := range a.Events {
				var round []agent.Event
				if err := json.Unmarshal(re, &round); err == nil {
					evts = append(evts, round)
				}
			}

			title := a.Title
			if title == "" {
				title = "Untitled agent"
			}
			if err := SaveAgent(sessionID, a.ID, a.Project, title, msgs, evts); err != nil {
				slog.Error("migrate agent failed", "session", sessionID, "agent", a.ID, "error", err)
			} else {
				imported++
				// Backfill timestamps if missing
				if a.CreatedAt != "" || a.UpdatedAt != "" {
					_, _ = DB.Exec(
						`UPDATE agents SET
						   created_at = CASE WHEN ? != '' THEN ? ELSE created_at END,
						   updated_at = CASE WHEN ? != '' THEN ? ELSE updated_at END
						 WHERE id = ?`,
						a.CreatedAt, a.CreatedAt, a.UpdatedAt, a.UpdatedAt, a.ID,
					)
				}
			}
		}
	}

	if imported > 0 {
		slog.Info("migrated agent(s) from JSON files to SQLite", "count", imported)
	}

	_, err = DB.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('json_migrated', '1')`)
	return err
}

// Close closes the database connection.
func Close() error {
	if DB != nil {
		return DB.Close()
	}
	return nil
}

// AgentExists reports whether an agent row exists in the database.
func AgentExists(sessionID, agentID string) bool {
	var n int
	_ = DB.QueryRow(
		`SELECT COUNT(1) FROM agents WHERE id = ? AND session_id = ?`,
		agentID, sessionID,
	).Scan(&n)
	return n > 0
}

// DBPath is the path to the SQLite file (for diagnostics).
func DBPath() string {
	p, _ := paths.DBPath()
	return filepath.Clean(p)
}
