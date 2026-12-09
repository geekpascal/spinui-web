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
	// Always (MCP tools only): don't ask again for this tool in this chat.
	Always bool `json:"always,omitempty"`
}

type commandApprovalRequest struct {
	SessionID  string `json:"sessionId"`
	ApprovalID string `json:"approvalId"`
	Approved   bool   `json:"approved"`
	Command    string `json:"command"`
	Always     bool   `json:"always,omitempty"`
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

// forget drops an approval without answering it. It reports false when the
// approval was answered first.
func (b *approvalBroker) forget(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.chans[id]
	delete(b.chans, id)
	return ok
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
	// Feedback is what the user asked to change when they sent a plan back.
	// It rides with a declined plan only, so the agent can show it in the
	// chat (a plan_feedback event, kept with the turn).
	Feedback string `json:"feedback,omitempty"`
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

// waitForSkippableApproval waits for an approval that YOLO mode skips: the
// user's answer, or YOLO mode being turned on for the run, which approves it
// as asked (command is what runs).
func (s *Server) waitForSkippableApproval(ctx context.Context, run *agentRun, approvalID, command string) (commandApprovalResult, error) {
	ch := s.approvals.register(approvalID)
	for {
		on, turnedOn := run.yolo()
		if on {
			if !s.approvals.forget(approvalID) {
				return <-ch, nil // answered just before
			}
			return commandApprovalResult{Approved: true, Command: command}, nil
		}
		select {
		case res := <-ch:
			return res, nil
		case <-ctx.Done():
			s.approvals.cancel(approvalID)
			return commandApprovalResult{Approved: false}, ctx.Err()
		case <-turnedOn:
		}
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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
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
		Always:   req.Approved && req.Always,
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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": decodeErrorMessage(err, 2<<20)})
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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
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

// planTodo is one checklist row of a plan document.
type planTodo struct {
	text string // normalized for comparison
	done bool
}

var (
	planStepMarkupRE = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`) // [label](url) -> label
	planStepNoiseRE  = regexp.MustCompile("[`*_~#]+")
	planStepPunctRE  = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// normalizePlanStep reduces a todo line to comparable words. Markdown emphasis,
// link targets, and punctuation are dropped so that re-formatting a step during
// the build does not read as a different step.
func normalizePlanStep(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = planStepMarkupRE.ReplaceAllString(s, "$1")
	s = planStepNoiseRE.ReplaceAllString(s, " ")
	s = planStepPunctRE.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

func planTodos(content string) []planTodo {
	matches := planTodoLineRE.FindAllStringSubmatch(content, -1)
	out := make([]planTodo, 0, len(matches))
	for _, m := range matches {
		text := normalizePlanStep(m[2])
		if text == "" {
			continue
		}
		out = append(out, planTodo{text: text, done: m[1] != " "})
	}
	return out
}

// planStepSimilarity is the Jaccard overlap of two normalized step texts.
func planStepSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	left := make(map[string]bool)
	for _, w := range strings.Fields(a) {
		left[w] = true
	}
	shared, right := 0, make(map[string]bool)
	for _, w := range strings.Fields(b) {
		if right[w] {
			continue
		}
		right[w] = true
		if left[w] {
			shared++
		}
	}
	union := len(left) + len(right) - shared
	if union == 0 {
		return 0
	}
	return float64(shared) / float64(union)
}

// planStepMatchThreshold is how much wording may drift before a step counts as
// a different step. Tuned so "verify with node --check" still matches
// "verify: node --check on app.js", but a step swapped for unrelated work does not.
const planStepMatchThreshold = 0.6

// matchPlanStep returns the index of the best unclaimed match for want, or -1.
func matchPlanStep(want string, in []planTodo, claimed []bool) int {
	best, bestScore := -1, planStepMatchThreshold
	for i, cand := range in {
		if claimed[i] {
			continue
		}
		if score := planStepSimilarity(want, cand.text); score >= bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// planUpdateNeedsReview reports whether a manage_plan "set" has to pause for
// user review.
//
// Once the user has approved a plan, the agent keeps rewriting the same
// document as it works — ticking checkboxes, tidying wording, appending steps
// it has already finished. None of that is a new plan, so it applies straight
// through; otherwise the user is sent back to the approval gate to re-approve
// work that is already done, which is exactly what the gate exists to avoid.
//
// Review is required only when the plan stops being the approved plan:
//   - an approved step disappears or is reworded past recognition (scope changed)
//   - a step that is NOT yet done appears (new, unstarted work the user has
//     not agreed to)
//
// The comparison is against the *approved* plan, never the draft on disk: a
// draft is written before review, so comparing to it would let a rejected plan
// back in by resubmitting the same todos.
func planUpdateNeedsReview(approved, proposed string) bool {
	want := planTodos(approved)
	got := planTodos(proposed)
	if len(want) == 0 || len(got) == 0 {
		return true
	}

	claimed := make([]bool, len(got))
	for _, step := range want {
		idx := matchPlanStep(step.text, got, claimed)
		if idx < 0 {
			return true
		}
		claimed[idx] = true
	}
	for i, step := range got {
		if !claimed[i] && !step.done {
			return true
		}
	}
	return false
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
