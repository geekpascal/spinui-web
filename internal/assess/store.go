package assess

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"spinui/internal/store"
)

// InitSchema creates assessment tables (called from store.initSchema).
func InitSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS assessment_runs (
			id                 TEXT PRIMARY KEY,
			session_id         TEXT NOT NULL,
			challenge_id       TEXT NOT NULL,
			template_version   TEXT NOT NULL DEFAULT '',
			scoring_model_version TEXT NOT NULL DEFAULT '',
			agent_id           TEXT NOT NULL DEFAULT '',
			project            TEXT NOT NULL DEFAULT '',
			role               TEXT NOT NULL DEFAULT '',
			difficulty         TEXT NOT NULL DEFAULT '',
			status             TEXT NOT NULL DEFAULT 'active',
			started_at         TEXT NOT NULL,
			submitted_at       TEXT,
			time_limit_minutes INTEGER NOT NULL DEFAULT 60,
			score_total        INTEGER,
			score_json         TEXT,
			external_assessment_id TEXT NOT NULL DEFAULT '',
			external_return_url    TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_assessment_runs_session ON assessment_runs(session_id)`,
		`CREATE INDEX IF NOT EXISTS idx_assessment_runs_challenge ON assessment_runs(challenge_id)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("assess schema: %w", err)
		}
	}
	if err := ensureRunMetadataColumns(db); err != nil {
		return err
	}
	return ensureTelemetrySchema(db)
}

func ensureRunMetadataColumns(db *sql.DB) error {
	cols := []struct {
		name string
		ddl  string
	}{
		{"external_assessment_id", `ALTER TABLE assessment_runs ADD COLUMN external_assessment_id TEXT NOT NULL DEFAULT ''`},
		{"external_return_url", `ALTER TABLE assessment_runs ADD COLUMN external_return_url TEXT NOT NULL DEFAULT ''`},
		{"template_version", `ALTER TABLE assessment_runs ADD COLUMN template_version TEXT NOT NULL DEFAULT ''`},
		{"scoring_model_version", `ALTER TABLE assessment_runs ADD COLUMN scoring_model_version TEXT NOT NULL DEFAULT ''`},
	}
	for _, c := range cols {
		has, err := tableHasColumn(db, "assessment_runs", c.name)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := db.Exec(c.ddl); err != nil {
			return fmt.Errorf("assess schema: add %s: %w", c.name, err)
		}
	}
	return nil
}

func ensureTelemetrySchema(db *sql.DB) error {
	var tableName string
	err := db.QueryRow(
		`SELECT name FROM sqlite_master WHERE type='table' AND name='telemetry_events'`,
	).Scan(&tableName)

	if err == sql.ErrNoRows {
		return createTelemetryTable(db)
	}
	if err != nil {
		return fmt.Errorf("assess schema: check telemetry_events: %w", err)
	}

	hasRunID, err := tableHasColumn(db, "telemetry_events", "run_id")
	if err != nil {
		return err
	}
	if hasRunID {
		_, err = db.Exec(`CREATE INDEX IF NOT EXISTS idx_telemetry_run ON telemetry_events(run_id, id)`)
		return err
	}

	// Legacy schema used assess_id/session_id — recreate (empty table) or migrate rows.
	if err := migrateLegacyTelemetry(db); err != nil {
		return fmt.Errorf("assess schema: migrate telemetry_events: %w", err)
	}
	return createTelemetryTable(db)
}

func tableHasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func migrateLegacyTelemetry(db *sql.DB) error {
	hasAssessID, err := tableHasColumn(db, "telemetry_events", "assess_id")
	if err != nil {
		return err
	}
	if !hasAssessID {
		_, _ = db.Exec(`DROP TABLE IF EXISTS telemetry_events`)
		return nil
	}

	// Preserve any legacy rows by copying assess_id → run_id.
	_, _ = db.Exec(`DROP TABLE IF EXISTS telemetry_events__new`)
	if _, err := db.Exec(`CREATE TABLE telemetry_events__new (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		run_id      TEXT NOT NULL,
		turn_number INTEGER NOT NULL DEFAULT 0,
		event_type  TEXT NOT NULL,
		timestamp   TEXT NOT NULL,
		payload     TEXT NOT NULL DEFAULT '{}'
	)`); err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT INTO telemetry_events__new (run_id, turn_number, event_type, timestamp, payload)
		SELECT assess_id,
		       COALESCE(step_number, 0),
		       event_type,
		       timestamp,
		       COALESCE(payload, '{}')
		FROM telemetry_events`)
	if err != nil {
		_, _ = db.Exec(`DROP TABLE IF EXISTS telemetry_events__new`)
		return err
	}

	_, _ = db.Exec(`DROP INDEX IF EXISTS idx_telemetry_assess`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS idx_telemetry_run`)
	_, _ = db.Exec(`DROP TABLE IF EXISTS telemetry_events`)
	_, err = db.Exec(`ALTER TABLE telemetry_events__new RENAME TO telemetry_events`)
	return err
}

func createTelemetryTable(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS telemetry_events (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			run_id      TEXT NOT NULL,
			turn_number INTEGER NOT NULL DEFAULT 0,
			event_type  TEXT NOT NULL,
			timestamp   TEXT NOT NULL,
			payload     TEXT NOT NULL DEFAULT '{}'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_run ON telemetry_events(run_id, id)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("assess schema: %w", err)
		}
	}
	return nil
}

// ExpireActiveRun marks the active run for a session as expired.
func ExpireActiveRun(sessionID string) {
	run, err := GetActiveRun(sessionID)
	if err != nil || run == nil {
		return
	}
	_, _ = store.DB.Exec(`UPDATE assessment_runs SET status = 'expired' WHERE id = ?`, run.ID)
}

// CreateRunOptions configures an optional hyperhat.com link on a new run.
type CreateRunOptions struct {
	ExternalAssessmentID string
	ExternalReturnURL    string
}

// CreateRun starts a new assessment attempt.
func CreateRun(sessionID string, ch Challenge, agentID string, opts ...CreateRunOptions) (*Run, error) {
	if store.DB == nil {
		return nil, fmt.Errorf("database not open")
	}
	var opt CreateRunOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	run := &Run{
		ID:                   uuid.NewString(),
		SessionID:            sessionID,
		ChallengeID:          ch.ID,
		TemplateVersion:      ch.TemplateVersion,
		ScoringModelVersion:  ScoringModelVersion,
		AgentID:              agentID,
		Project:              ch.ProjectName,
		Role:                 ch.Role,
		Difficulty:           ch.Difficulty,
		Status:               RunStatusActive,
		StartedAt:            time.Now().UTC(),
		TimeLimitMinutes:     ch.TimeLimitMinutes,
		ExternalAssessmentID: strings.TrimSpace(opt.ExternalAssessmentID),
		ExternalReturnURL:    strings.TrimSpace(opt.ExternalReturnURL),
	}
	_, err := store.DB.Exec(
		`INSERT INTO assessment_runs
		 (id, session_id, challenge_id, template_version, scoring_model_version, agent_id, project, role, difficulty, status, started_at, time_limit_minutes, external_assessment_id, external_return_url)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.SessionID, run.ChallengeID, run.TemplateVersion, run.ScoringModelVersion, run.AgentID, run.Project,
		run.Role, run.Difficulty, string(run.Status), run.StartedAt.Format(time.RFC3339), run.TimeLimitMinutes,
		run.ExternalAssessmentID, run.ExternalReturnURL,
	)
	if err != nil {
		return nil, err
	}
	_ = LogEvent(run.ID, 0, "session_start", map[string]any{
		"challengeId":          ch.ID,
		"templateVersion":      ch.TemplateVersion,
		"scoringModelVersion":  run.ScoringModelVersion,
		"role":                 ch.Role,
		"difficulty":           ch.Difficulty,
		"externalAssessmentId": run.ExternalAssessmentID,
	})
	return run, nil
}

// GetActiveRun returns the active run for a session, if any.
func GetActiveRun(sessionID string) (*Run, error) {
	row := store.DB.QueryRow(
		`SELECT id, session_id, challenge_id, COALESCE(template_version, ''), COALESCE(scoring_model_version, ''), agent_id, project, role, difficulty, status,
		        started_at, submitted_at, time_limit_minutes, score_total, score_json,
		        COALESCE(external_assessment_id, ''), COALESCE(external_return_url, '')
		 FROM assessment_runs
		 WHERE session_id = ? AND status = 'active'
		 ORDER BY started_at DESC LIMIT 1`,
		sessionID,
	)
	return scanRun(row)
}

// GetRunByID loads a run by primary key.
func GetRunByID(runID string) (*Run, error) {
	row := store.DB.QueryRow(
		`SELECT id, session_id, challenge_id, COALESCE(template_version, ''), COALESCE(scoring_model_version, ''), agent_id, project, role, difficulty, status,
		        started_at, submitted_at, time_limit_minutes, score_total, score_json,
		        COALESCE(external_assessment_id, ''), COALESCE(external_return_url, '')
		 FROM assessment_runs WHERE id = ?`,
		runID,
	)
	return scanRun(row)
}

func scanRun(row *sql.Row) (*Run, error) {
	var run Run
	var status, startedAt string
	var submittedAt sql.NullString
	var scoreTotal sql.NullInt64
	var scoreJSON sql.NullString
	err := row.Scan(
		&run.ID, &run.SessionID, &run.ChallengeID, &run.TemplateVersion, &run.ScoringModelVersion, &run.AgentID, &run.Project,
		&run.Role, &run.Difficulty, &status, &startedAt, &submittedAt,
		&run.TimeLimitMinutes, &scoreTotal, &scoreJSON,
		&run.ExternalAssessmentID, &run.ExternalReturnURL,
	)
	if err != nil {
		return nil, err
	}
	run.Status = RunStatus(status)
	if t, err := time.Parse(time.RFC3339, startedAt); err == nil {
		run.StartedAt = t
	}
	if submittedAt.Valid {
		if t, err := time.Parse(time.RFC3339, submittedAt.String); err == nil {
			run.SubmittedAt = &t
		}
	}
	if scoreTotal.Valid {
		run.ScoreTotal = int(scoreTotal.Int64)
	}
	if scoreJSON.Valid && scoreJSON.String != "" {
		var score Score
		if err := json.Unmarshal([]byte(scoreJSON.String), &score); err == nil {
			run.Score = &score
		}
	}
	return &run, nil
}

// LogEvent appends a telemetry event for a run.
func LogEvent(runID string, turn int, eventType string, payload map[string]any) error {
	if store.DB == nil {
		return nil
	}
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = store.DB.Exec(
		`INSERT INTO telemetry_events (run_id, turn_number, event_type, timestamp, payload)
		 VALUES (?, ?, ?, ?, ?)`,
		runID, turn, eventType, time.Now().UTC().Format(time.RFC3339), string(raw),
	)
	return err
}

// LogEventForSession logs to the active run for a session, if one exists.
func LogEventForSession(sessionID string, turn int, eventType string, payload map[string]any) {
	run, err := GetActiveRun(sessionID)
	if err != nil || run == nil {
		return
	}
	_ = LogEvent(run.ID, turn, eventType, payload)
}

// ListEvents returns all telemetry events for a run.
func ListEvents(runID string) ([]TelemetryEvent, error) {
	rows, err := store.DB.Query(
		`SELECT id, run_id, turn_number, event_type, timestamp, payload
		 FROM telemetry_events WHERE run_id = ? ORDER BY id`,
		runID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TelemetryEvent
	for rows.Next() {
		var ev TelemetryEvent
		var ts string
		var payloadRaw string
		if err := rows.Scan(&ev.ID, &ev.RunID, &ev.TurnNumber, &ev.EventType, &ts, &payloadRaw); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			ev.Timestamp = t
		} else if t, err := time.Parse(time.RFC3339, ts); err == nil {
			ev.Timestamp = t
		}
		_ = json.Unmarshal([]byte(payloadRaw), &ev.Payload)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// SubmitRun marks a run submitted and stores the score.
func SubmitRun(runID string, score *Score) error {
	now := time.Now().UTC()
	scoreRaw, err := json.Marshal(score)
	if err != nil {
		return err
	}
	_, err = store.DB.Exec(
		`UPDATE assessment_runs
		 SET status = 'submitted', submitted_at = ?, score_total = ?, score_json = ?
		 WHERE id = ?`,
		now.Format(time.RFC3339), score.Total, string(scoreRaw), runID,
	)
	if err != nil {
		return err
	}
	return LogEvent(runID, 0, "session_submit", map[string]any{
		"scoreTotal": score.Total,
	})
}

// UpdateRunScore replaces the stored score JSON for a run (e.g. after the
// async AI judge finishes) without touching status or timestamps.
func UpdateRunScore(runID string, score *Score) error {
	scoreRaw, err := json.Marshal(score)
	if err != nil {
		return err
	}
	_, err = store.DB.Exec(
		`UPDATE assessment_runs SET score_total = ?, score_json = ? WHERE id = ?`,
		score.Total, string(scoreRaw), runID,
	)
	return err
}

// CountPromptTurns counts prompt_sent events for a run.
func CountPromptTurns(runID string) int {
	var n int
	_ = store.DB.QueryRow(
		`SELECT COUNT(1) FROM telemetry_events WHERE run_id = ? AND event_type = 'prompt_sent'`,
		runID,
	).Scan(&n)
	return n
}

// CountPromptTurnsForSession counts prompts for the active run in a session.
func CountPromptTurnsForSession(sessionID string) int {
	run, err := GetActiveRun(sessionID)
	if err != nil || run == nil {
		return 0
	}
	return CountPromptTurns(run.ID)
}
