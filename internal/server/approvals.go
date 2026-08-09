package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type commandApprovalResult struct {
	Approved bool   `json:"approved"`
	Command  string `json:"command"`
}

type commandApprovalRequest struct {
	SessionID  string `json:"sessionId"`
	ApprovalID string `json:"approvalId"`
	Approved   bool   `json:"approved"`
	Command    string `json:"command"`
}

type planApprovalResult struct {
	Approved bool   `json:"approved"`
	Content  string `json:"content"`
	Feedback string `json:"feedback,omitempty"`
}

type planApprovalRequest struct {
	SessionID  string `json:"sessionId"`
	ApprovalID string `json:"approvalId"`
	Approved   bool   `json:"approved"`
	Content    string `json:"content"`
	Feedback   string `json:"feedback,omitempty"`
	AgentID    string `json:"agentId"`
	Project    string `json:"project"`
}

type askUserAnswerPayload struct {
	QuestionID string   `json:"questionId"`
	OptionIDs  []string `json:"optionIds,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	OtherText  string   `json:"otherText,omitempty"`
	Skipped    bool     `json:"skipped,omitempty"`
}

type askUserResult struct {
	Approved  bool                   `json:"approved"`
	Answers   []askUserAnswerPayload `json:"answers,omitempty"`
	Cancelled bool                   `json:"cancelled,omitempty"`
}

type askUserRequest struct {
	SessionID  string                 `json:"sessionId"`
	ApprovalID string                 `json:"approvalId"`
	Approved   bool                   `json:"approved"`
	Answers    []askUserAnswerPayload `json:"answers,omitempty"`
	Cancelled  bool                   `json:"cancelled,omitempty"`
}

type approvalBroker struct {
	mu    sync.Mutex
	chans map[string]chan commandApprovalResult
}

type planApprovalBroker struct {
	mu    sync.Mutex
	chans map[string]chan planApprovalResult
}

type askUserBroker struct {
	mu    sync.Mutex
	chans map[string]chan askUserResult
}

func newApprovalBroker() *approvalBroker {
	return &approvalBroker{chans: make(map[string]chan commandApprovalResult)}
}

func newPlanApprovalBroker() *planApprovalBroker {
	return &planApprovalBroker{chans: make(map[string]chan planApprovalResult)}
}

func newAskUserBroker() *askUserBroker {
	return &askUserBroker{chans: make(map[string]chan askUserResult)}
}

func (b *approvalBroker) register(id string) chan commandApprovalResult {
	ch := make(chan commandApprovalResult, 1)
	b.mu.Lock()
	b.chans[id] = ch
	b.mu.Unlock()
	return ch
}

func (b *approvalBroker) resolve(id string, result commandApprovalResult) bool {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if !ok {
		return false
	}
	ch <- result
	return true
}

func (b *approvalBroker) cancel(id string) {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if ok {
		ch <- commandApprovalResult{Approved: false}
	}
}

func (b *planApprovalBroker) register(id string) chan planApprovalResult {
	ch := make(chan planApprovalResult, 1)
	b.mu.Lock()
	b.chans[id] = ch
	b.mu.Unlock()
	return ch
}

func (b *planApprovalBroker) resolve(id string, result planApprovalResult) bool {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if !ok {
		return false
	}
	ch <- result
	return true
}

func (b *planApprovalBroker) cancel(id string) {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if ok {
		ch <- planApprovalResult{Approved: false}
	}
}

func (b *askUserBroker) register(id string) chan askUserResult {
	ch := make(chan askUserResult, 1)
	b.mu.Lock()
	b.chans[id] = ch
	b.mu.Unlock()
	return ch
}

func (b *askUserBroker) resolve(id string, result askUserResult) bool {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if !ok {
		return false
	}
	ch <- result
	return true
}

func (b *askUserBroker) cancel(id string) {
	b.mu.Lock()
	ch, ok := b.chans[id]
	if ok {
		delete(b.chans, id)
	}
	b.mu.Unlock()
	if ok {
		ch <- askUserResult{Approved: false, Cancelled: true}
	}
}

func newApprovalID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

type runCommandArgs struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
}

type managePlanArgs struct {
	Action  string `json:"action"`
	Content string `json:"content"`
}

func extractRunCommandArgs(args string) runCommandArgs {
	var partial runCommandArgs
	if json.Unmarshal([]byte(args), &partial) == nil {
		return partial
	}
	return runCommandArgs{}
}

func extractCommandFromArgs(args string) string {
	return extractRunCommandArgs(args).Command
}

func rebuildCommandArgs(command, cwd string) string {
	payload := runCommandArgs{Command: command, Cwd: cwd}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func extractManagePlanArgs(args string) managePlanArgs {
	var partial managePlanArgs
	if json.Unmarshal([]byte(args), &partial) == nil {
		return partial
	}
	return managePlanArgs{}
}

func isManagePlanSet(args string) bool {
	return strings.EqualFold(strings.TrimSpace(extractManagePlanArgs(args).Action), "set")
}

func rebuildManagePlanArgs(action, content string) string {
	payload := managePlanArgs{Action: action, Content: content}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func (s *Server) waitForCommandApproval(ctx context.Context, approvalID, command string) (commandApprovalResult, error) {
	ch := s.approvals.register(approvalID)
	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		s.approvals.cancel(approvalID)
		return commandApprovalResult{Approved: false}, ctx.Err()
	}
}

func (s *Server) waitForPlanApproval(ctx context.Context, approvalID string) (planApprovalResult, error) {
	ch := s.planApprovals.register(approvalID)
	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		s.planApprovals.cancel(approvalID)
		return planApprovalResult{Approved: false}, ctx.Err()
	}
}

func (s *Server) waitForAskUser(ctx context.Context, approvalID string) (askUserResult, error) {
	ch := s.askUsers.register(approvalID)
	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		s.askUsers.cancel(approvalID)
		return askUserResult{Approved: false, Cancelled: true}, ctx.Err()
	}
}

func (s *Server) handleCommandApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req commandApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.ApprovalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "approvalId is required"})
		return
	}

	ok := s.approvals.resolve(req.ApprovalID, commandApprovalResult{
		Approved: req.Approved,
		Command:  req.Command,
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "approval not found or already resolved"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePlanApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req planApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.ApprovalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "approvalId is required"})
		return
	}

	content := strings.TrimSpace(req.Content)
	// Persist draft on revise (approved content is written again by manage_plan set).
	if content != "" && req.SessionID != "" && req.Project != "" {
		_ = writePlanMarkdown(req.SessionID, req.Project, req.AgentID, content)
	}

	ok := s.planApprovals.resolve(req.ApprovalID, planApprovalResult{
		Approved: req.Approved,
		Content:  content,
		Feedback: strings.TrimSpace(req.Feedback),
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "approval not found or already resolved"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAskUserAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req askUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if req.ApprovalID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "approvalId is required"})
		return
	}

	ok := s.askUsers.resolve(req.ApprovalID, askUserResult{
		Approved:  req.Approved && !req.Cancelled,
		Answers:   req.Answers,
		Cancelled: req.Cancelled || !req.Approved,
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "question not found or already answered"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

var planTodoLineRE = regexp.MustCompile(`(?m)^\s*[-*]\s*\[([ xX])\]\s+(\S.*)$`)

func planExecutionKey(sessionID, project, agentID string) string {
	return strings.TrimSpace(sessionID) + "|" + strings.TrimSpace(project) + "|" + strings.TrimSpace(agentID)
}

func (s *Server) isPlanExecutionApproved(sessionID, project, agentID string) bool {
	key := planExecutionKey(sessionID, project, agentID)
	s.planExecMu.Lock()
	defer s.planExecMu.Unlock()
	return s.planExecutionApproved[key]
}

func (s *Server) markPlanExecutionApproved(sessionID, project, agentID string, approved bool) {
	key := planExecutionKey(sessionID, project, agentID)
	s.planExecMu.Lock()
	defer s.planExecMu.Unlock()
	if approved {
		s.planExecutionApproved[key] = true
	} else {
		delete(s.planExecutionApproved, key)
	}
}

func planTodoTexts(content string) []string {
	matches := planTodoLineRE.FindAllStringSubmatch(content, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		text := strings.Join(strings.Fields(strings.TrimSpace(m[2])), " ")
		if text != "" {
			out = append(out, strings.ToLower(text))
		}
	}
	return out
}

// isPlanProgressOnlyUpdate is true when proposed content keeps the same todo
// texts as the existing plan and only checkbox / non-todo prose may differ.
func isPlanProgressOnlyUpdate(existing, proposed string) bool {
	a := planTodoTexts(existing)
	b := planTodoTexts(proposed)
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// planUpdateNeedsReview reports whether a manage_plan "set" has to pause for
// user review.
//
// Ticking checkboxes on a plan the user already approved is progress
// reporting, not a new plan, so it applies straight through — otherwise the
// agent is sent back to the approval gate every time it marks a step done, and
// the user is asked to approve work that is already finished.
//
// The comparison is against the *approved* plan, never the draft on disk: a
// draft is written before review, so comparing to it would let a rejected plan
// back in by resubmitting the same todos.
func planUpdateNeedsReview(approved, proposed string) bool {
	if strings.TrimSpace(proposed) == "" || strings.TrimSpace(approved) == "" {
		return true
	}
	return !isPlanProgressOnlyUpdate(approved, proposed)
}

func readPlanMarkdown(sessionID, project, agentID string) string {
	rel := agentPlanRelPath(agentID)
	abs, err := resolveProjectFilePath(sessionID, project, rel)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return ""
	}
	return string(data)
}

// The approved plan is kept beside the draft so the build phase survives a
// server restart or an agent switch — the in-memory approval flag does not.
func readApprovedPlanMarkdown(sessionID, project, agentID string) string {
	abs, err := resolveProjectFilePath(sessionID, project, approvedPlanRelPath(agentID))
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return ""
	}
	return string(data)
}

func writeApprovedPlanMarkdown(sessionID, project, agentID, content string) error {
	abs, err := resolveProjectFilePath(sessionID, project, approvedPlanRelPath(agentID))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, []byte(content), 0o644)
}

func writePlanMarkdown(sessionID, project, agentID, content string) error {
	rel := agentPlanRelPath(agentID)
	abs, err := resolveProjectFilePath(sessionID, project, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, []byte(content), 0o644)
}
