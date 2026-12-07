package server

import (
	"errors"
	"net/http"
	"strings"
	"sync"

	"spinui/internal/planview"
)

// Each chat agent's plan has a page, the same one the terminal opens in a
// browser: diagrams, live mockups, snapshots, swatches and phases, editable,
// with Approve & build. The IDE shows it in its Plan tab, served from the
// IDE's own server under /p/<token>/.

// pendingPlan is a plan waiting for the user's OK.
type pendingPlan struct {
	approvalID string
	content    string
}

// planBook holds the plans waiting for an OK, by session|project|agent.
type planBook struct {
	mu      sync.Mutex
	pending map[string]pendingPlan
}

func planKey(sessionID, project, agentID string) string {
	if sessionID == "" {
		sessionID = "default"
	}
	return sessionID + "|" + project + "|" + agentID
}

func (b *planBook) set(key string, p pendingPlan) {
	b.mu.Lock()
	if b.pending == nil {
		b.pending = map[string]pendingPlan{}
	}
	b.pending[key] = p
	b.mu.Unlock()
}

// clear drops the plan approvalID asked about, if it's still the one waiting.
func (b *planBook) clear(key, approvalID string) {
	b.mu.Lock()
	if p, ok := b.pending[key]; ok && p.approvalID == approvalID {
		delete(b.pending, key)
	}
	b.mu.Unlock()
}

func (b *planBook) get(key string) (pendingPlan, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, ok := b.pending[key]
	return p, ok
}

// revise replaces the waiting plan's text, keeping what it asks about.
func (b *planBook) revise(key, content string) (pendingPlan, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, ok := b.pending[key]
	if ok {
		p.content = content
		b.pending[key] = p
	}
	return p, ok
}

// planPage is the page for one agent's plan, made the first time it's asked
// for.
func (s *Server) planPage(sessionID, project, agentID string) *planview.Server {
	key := planKey(sessionID, project, agentID)
	return s.planPages.Page(key, func() planview.Host {
		return planview.Host{
			Dir: func() string {
				if project == "" {
					return "" // no folder yet: the page shows only the plan waiting for an OK
				}
				dir, err := resolveProjectFilePath(sessionID, project, "")
				if err != nil {
					return ""
				}
				return dir
			},
			Pending: func() (string, bool) {
				p, ok := s.plans.get(key)
				return p.content, ok
			},
			Revise: func(md string) {
				if _, ok := s.plans.revise(key, md); ok {
					_ = writePlanMarkdown(sessionID, project, agentID, md)
				}
			},
			Decide: func(d planview.Decision) {
				p, ok := s.plans.get(key)
				if !ok {
					return
				}
				_ = writePlanMarkdown(sessionID, project, agentID, d.Plan)
				s.planApprovals.resolve(p.approvalID, planApprovalResult{
					Approved: d.Approve,
					Content:  strings.TrimSpace(d.Plan),
					Feedback: strings.TrimSpace(d.Notes),
				})
			},
			Save: func(_, md string) error {
				if project == "" {
					return errors.New("open a project to save the plan in")
				}
				return writePlanMarkdown(sessionID, project, agentID, md)
			},
			// Approved with steps left, the page says Building only while
			// the agent's run is going, and Paused once it has stopped.
			Building: func() bool {
				run := s.findRun(firstNonEmpty(sessionID, "default"), agentID)
				return run != nil && run.live()
			},
		}
	})
}

// notifyPlanPage tells the agent's plan page, if one is open, its plan
// changed.
func (s *Server) notifyPlanPage(sessionID, project, agentID string) {
	if page, ok := s.planPages.Lookup(planKey(sessionID, project, agentID)); ok {
		page.Notify()
	}
}

// waitingPlan marks a plan as waiting for the user's OK, for its page.
func (s *Server) waitingPlan(sessionID, project, agentID, approvalID, content string) {
	s.plans.set(planKey(sessionID, project, agentID), pendingPlan{approvalID: approvalID, content: content})
	s.notifyPlanPage(sessionID, project, agentID)
}

// answeredPlan marks the plan approvalID asked about as answered.
func (s *Server) answeredPlan(sessionID, project, agentID, approvalID string) {
	s.plans.clear(planKey(sessionID, project, agentID), approvalID)
	s.notifyPlanPage(sessionID, project, agentID)
}

// handlePlanPage gives the address of an agent's plan page:
// GET /api/plan/page?session=…&project=…&agent=…
func (s *Server) handlePlanPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	q := r.URL.Query()
	project := strings.TrimSpace(q.Get("project"))
	sessionID, agentID := strings.TrimSpace(q.Get("session")), strings.TrimSpace(q.Get("agent"))
	if project != "" {
		if _, err := resolveProjectFilePath(sessionID, project, ""); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
	} else if _, waiting := s.plans.get(planKey(sessionID, "", agentID)); !waiting {
		// An agent with no project open can still plan. Its page shows the
		// plan while it waits for an OK; with no folder there's nothing else
		// for the page to read, so it isn't offered otherwise.
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": s.planPage(sessionID, project, agentID).Path()})
}
