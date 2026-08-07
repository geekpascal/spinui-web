package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"spinui/internal/agent"
	"spinui/internal/assess"
	"spinui/internal/paths"
	"spinui/internal/tools"
)

func hyperhatURL() string {
	u := strings.TrimSpace(os.Getenv("HYPERHAT_URL"))
	if u == "" {
		u = strings.TrimSpace(os.Getenv("HYPERHAT_APP_URL"))
	}
	if u == "" {
		u = "http://localhost:5000"
	}
	return strings.TrimRight(u, "/")
}

func studioIntegrationSecret() string {
	return strings.TrimSpace(os.Getenv("STUDIO_INTEGRATION_SECRET"))
}

func (s *Server) initAssessmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/assessment/challenges", s.handleAssessmentChallenges)
	mux.HandleFunc("/api/assessment/launch", s.handleAssessmentLaunch)
	mux.HandleFunc("/api/assessment/notify-complete", s.handleAssessmentNotifyComplete)
	mux.HandleFunc("/api/assessment/start", s.handleAssessmentStart)
	mux.HandleFunc("/api/assessment/run", s.handleAssessmentRun)
	mux.HandleFunc("/api/assessment/telemetry", s.handleAssessmentTelemetry)
	mux.HandleFunc("/api/assessment/submit", s.handleAssessmentSubmit)
	mux.HandleFunc("/api/assessment/score", s.handleAssessmentScore)
}

func (s *Server) handleAssessmentChallenges(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenges": assess.ListChallenges(),
	})
}

func (s *Server) proxyHyperhatJSON(w http.ResponseWriter, r *http.Request, path string, payload any) {
	secret := studioIntegrationSecret()
	if secret == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "STUDIO_INTEGRATION_SECRET is not configured",
		})
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to encode request"})
		return
	}

	url := hyperhatURL() + path
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Studio-Secret", secret)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": fmt.Sprintf("hyperhat unreachable: %v", err),
		})
		return
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "failed to read hyperhat response"})
		return
	}

	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}

func (s *Server) handleAssessmentLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		Token           string `json:"token"`
		StudioSessionID string `json:"studioSessionId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
		return
	}

	sessionID := strings.TrimSpace(req.StudioSessionID)
	if sessionID == "" && r.URL.Query().Get("session") != "" {
		sessionID = r.URL.Query().Get("session")
	}
	if sessionID != "" {
		sessionID = sanitizeSessionID(sessionID)
	}

	s.proxyHyperhatJSON(w, r, "/api/studio/exchange", map[string]any{
		"token":           token,
		"studioSessionId": sessionID,
	})
}

func (s *Server) handleAssessmentNotifyComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		AssessmentID    string         `json:"assessmentId"`
		StudioRunID     string         `json:"studioRunId"`
		StudioSessionID string         `json:"studioSessionId"`
		Score           map[string]any `json:"score"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	assessmentID := strings.TrimSpace(req.AssessmentID)
	if assessmentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "assessmentId is required"})
		return
	}
	if req.Score == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "score object is required"})
		return
	}

	sessionID := strings.TrimSpace(req.StudioSessionID)
	if sessionID != "" {
		sessionID = sanitizeSessionID(sessionID)
	}

	s.proxyHyperhatJSON(w, r, "/api/studio/complete", map[string]any{
		"assessmentId":    assessmentID,
		"studioRunId":     strings.TrimSpace(req.StudioRunID),
		"studioSessionId": sessionID,
		"score":           req.Score,
	})
}

type assessmentStartRequest struct {
	ChallengeID string `json:"challengeId"`
	SessionID   string `json:"sessionId"`
	AgentID     string `json:"agentId"`
}

func (s *Server) handleAssessmentStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req assessmentStartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	challengeID := strings.TrimSpace(req.ChallengeID)
	if challengeID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "challengeId is required"})
		return
	}

	ch, err := assess.GetChallenge(challengeID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	sessionID = sanitizeSessionID(sessionID)

	// Resume an in-progress attempt for this session+challenge so refresh
	// does not reset the assessment timer or wipe the project.
	if existing, err := assess.GetActiveRun(sessionID); err == nil && existing != nil {
		if existing.ChallengeID == challengeID {
			updated, forced, _ := s.forceSubmitIfTimedOut(existing)
			if forced {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":     "assessment time limit exceeded",
					"timedOut":  true,
					"run":       updated,
					"score":     updated.Score,
					"returnUrl": updated.ExternalReturnURL,
				})
				return
			}
			_ = s.getSession(sessionID)
			writeJSON(w, http.StatusOK, assessmentStartPayload(existing, ch, true))
			return
		}
		assess.ExpireActiveRun(sessionID)
	}

	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := assess.SeedStarter(sessionDir, ch.ProjectName); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		agentID = uuid.NewString()
	}

	run, err := assess.CreateRun(sessionID, ch, agentID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	_ = s.getSession(sessionID)

	writeJSON(w, http.StatusOK, assessmentStartPayload(run, ch, false))
}

func assessmentStartPayload(run *assess.Run, ch assess.Challenge, resumed bool) map[string]any {
	return map[string]any{
		"runId":               run.ID,
		"sessionId":           run.SessionID,
		"agentId":             run.AgentID,
		"project":             ch.ProjectName,
		"challengeId":         ch.ID,
		"title":               ch.Title,
		"role":                ch.Role,
		"difficulty":          ch.Difficulty,
		"timeLimitMinutes":    ch.TimeLimitMinutes,
		"templateVersion":     ch.TemplateVersion,
		"scoringModelVersion": run.ScoringModelVersion,
		"calibrationStatus":   ch.CalibrationStatus,
		"pool":                ch.Pool,
		"brief":               ch.Brief,
		"startedAt":           run.StartedAt,
		"resumed":             resumed,
	}
}

func (s *Server) handleAssessmentRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := sanitizeSessionID(firstNonEmpty(r.URL.Query().Get("session"), ""))
	runID := strings.TrimSpace(r.URL.Query().Get("runId"))

	var run *assess.Run
	var err error
	if runID != "" {
		run, err = assess.GetRunByID(runID)
	} else if sessionID != "" {
		run, err = assess.GetActiveRun(sessionID)
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session or runId required"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no assessment run found"})
		return
	}

	if timedOut, forced, ferr := s.forceSubmitIfTimedOut(run); ferr == nil && forced {
		run = timedOut
	}

	ch, _ := assess.GetChallenge(run.ChallengeID)
	writeJSON(w, http.StatusOK, map[string]any{
		"run":              run,
		"brief":            ch.Brief,
		"title":            ch.Title,
		"role":             ch.Role,
		"difficulty":       ch.Difficulty,
		"timeLimitMinutes": ch.TimeLimitMinutes,
		"timedOut":         run.Status == assess.RunStatusSubmitted && assess.ElapsedMinutes(run) > run.TimeLimitMinutes,
	})
}

type telemetryBatchRequest struct {
	RunID  string                 `json:"runId"`
	Events []telemetryClientEvent `json:"events"`
}

type telemetryClientEvent struct {
	EventType string         `json:"eventType"`
	Turn      int            `json:"turn"`
	Payload   map[string]any `json:"payload"`
}

func (s *Server) handleAssessmentTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req telemetryBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.RunID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}

	run, err := assess.GetRunByID(req.RunID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	if timedOut, forced, ferr := s.forceSubmitIfTimedOut(run); ferr == nil && forced {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":       false,
			"timedOut": true,
			"run":      timedOut,
			"score":    timedOut.Score,
		})
		return
	}
	if run.Status != assess.RunStatusActive {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "assessment is no longer active"})
		return
	}

	for _, ev := range req.Events {
		_ = assess.LogEvent(req.RunID, ev.Turn, ev.EventType, ev.Payload)
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) scoreAndSubmitRun(run *assess.Run) (*assess.Run, *assess.Score, error) {
	if run == nil {
		return nil, nil, fmt.Errorf("run is nil")
	}
	if run.Status == assess.RunStatusSubmitted {
		return run, run.Score, nil
	}

	ch, err := assess.GetChallenge(run.ChallengeID)
	if err != nil {
		return nil, nil, err
	}
	sessionDir, err := paths.SessionDir(run.SessionID)
	if err != nil {
		return nil, nil, err
	}

	s.captureGitState(run)

	score, err := assess.ScoreRun(run, ch, sessionDir)
	if err != nil {
		return nil, nil, err
	}
	if err := assess.SubmitRun(run.ID, score); err != nil {
		return nil, nil, err
	}
	updated, err := assess.GetRunByID(run.ID)
	if err != nil {
		return run, score, nil
	}
	return updated, score, nil
}

// forceSubmitIfTimedOut auto-submits an active run that exceeded its time limit.
// Returns (run, true, nil) when a force-submit happened.
func (s *Server) forceSubmitIfTimedOut(run *assess.Run) (*assess.Run, bool, error) {
	if run == nil || !assess.IsPastDeadline(run) {
		return run, false, nil
	}
	updated, _, err := s.scoreAndSubmitRun(run)
	if err != nil {
		return run, false, err
	}
	_ = assess.LogEvent(run.ID, 0, "session_timeout", map[string]any{
		"timeLimitMinutes": run.TimeLimitMinutes,
		"elapsedMinutes":   assess.ElapsedMinutes(updated),
	})
	return updated, true, nil
}

func (s *Server) handleAssessmentSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		RunID string `json:"runId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.RunID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}

	run, err := assess.GetRunByID(req.RunID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	if run.Status == assess.RunStatusSubmitted {
		writeJSON(w, http.StatusOK, map[string]any{"run": run, "score": run.Score})
		return
	}

	run, score, err := s.scoreAndSubmitRun(run)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"run":   run,
		"score": score,
	})
}

func (s *Server) handleAssessmentScore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	runID := strings.TrimSpace(r.URL.Query().Get("runId"))
	if runID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}
	run, err := assess.GetRunByID(runID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	ch, _ := assess.GetChallenge(run.ChallengeID)
	events, _ := assess.ListEvents(runID)

	writeJSON(w, http.StatusOK, map[string]any{
		"run":    run,
		"score":  run.Score,
		"title":  ch.Title,
		"role":   ch.Role,
		"events": events,
		"turns":  assess.CountPromptTurns(runID),
	})
}

func (s *Server) captureGitState(run *assess.Run) {
	if run.Project == "" {
		return
	}
	ws, err := tools.NewWorkspace(run.SessionID)
	if err != nil {
		return
	}
	projectPath, err := ws.Resolve(run.Project)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(projectPath)
	if err != nil {
		return
	}
	fileCount := 0
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			fileCount++
		}
	}
	_ = assess.LogEvent(run.ID, 0, "git_state", map[string]any{
		"filesChanged": fileCount,
		"project":      run.Project,
		"capturedAt":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) logAssessmentPrompt(sessionID, agentID, prompt string) {
	run, err := assess.GetActiveRun(sessionID)
	if err != nil || run == nil {
		return
	}
	if timedOut, forced, _ := s.forceSubmitIfTimedOut(run); forced {
		_ = timedOut
		return
	}
	// Always credit prompts to the active assessment run. The UI may switch
	// agent tabs after launch; dropping those prompts left VERIFY-only timelines.
	turn := assess.CountPromptTurns(run.ID) + 1
	_ = assess.LogEvent(run.ID, turn, "prompt_sent", map[string]any{
		"text":    prompt,
		"length":  len(prompt),
		"agentId": agentID,
		"actor":   "candidate",
	})
}

func (s *Server) logAssessmentAgentEvent(sessionID, agentID string, turn int, ev agent.Event) {
	run, err := assess.GetActiveRun(sessionID)
	if err != nil || run == nil {
		return
	}
	if timedOut, forced, _ := s.forceSubmitIfTimedOut(run); forced {
		_ = timedOut
		return
	}
	// Same policy as prompts: tool/lint from any agent in the session
	// still counts toward the active assessment attempt.
	assess.OnAgentEvent(sessionID, turn, ev)
}
