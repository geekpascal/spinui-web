package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
	"spinui/internal/config"
	"spinui/internal/llm"
	"spinui/internal/manage"
	"spinui/internal/planview"
	"spinui/internal/store"
	"spinui/internal/tools"
	"spinui/internal/util"
)

//go:embed web/*
var webFS embed.FS

// Session holds agent conversation histories for one workspace.
type Session struct {
	AgentHistories map[string][]llm.Message
	AgentEvents    map[string][][]agent.Event // Added for traces persistence
	Mu             sync.Mutex
	Registry       *tools.Registry

	// The Registry above serves the session's panels. Each agent run gets a
	// registry of its own (Registry.ForRun), so runs in two tabs at once
	// don't change each other's project; undo is each agent tab's own undo
	// stack, kept from run to run.
	undo map[string]*tools.UndoService
}

// undoFor returns an agent tab's undo stack, made from base the first time.
func (sess *Session) undoFor(agentID string, base *tools.Registry) *tools.UndoService {
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	if sess.undo == nil {
		sess.undo = make(map[string]*tools.UndoService)
	}
	u := sess.undo[agentID]
	if u == nil {
		u = base.NewUndo()
		sess.undo[agentID] = u
	}
	return u
}

// Server hosts the web UI and chat API.
type Server struct {
	stopAutoUpdate context.CancelFunc // ends the hourly look for updates

	port          string
	otherPorts    []string // tried in order when port is taken or reserved
	sessions      map[string]*Session
	mu            sync.RWMutex
	approvals     *approvalBroker
	planApprovals *planApprovalBroker
	askUsers      *askUserBroker
	// planExecutionApproved tracks session|project|agent keys whose plan was
	// already approved. Progress-only manage_plan set updates skip re-review.
	planExecutionApproved map[string]bool
	planExecMu            sync.Mutex
	devServers            *devServerBroker
	ptys                  *ptyRegistry
	httpServer            *http.Server // stored for graceful shutdown
	onReady               func(url string)
	onRestart             func() // set by the CLI; nil when SpinUI can't restart itself
	launches              *launchRegistry
	// commitMessageClient makes the model client the Source Control panel's
	// Suggest asks; nil means llm.NewClient. Tests set it so no real
	// provider is called.
	commitMessageClient func() (*llm.Client, error)
	// revealFolder shows a folder in the file manager; nil means
	// revealInFileManager. Tests set it so no window opens.
	revealFolder func(folder string) error
	// allowedTools holds session|agent|tool keys for MCP tools the user chose
	// to always allow in that chat.
	allowedTools sync.Map
	// runs holds each agent tab's latest run, by session and agent (runs.go).
	runs   map[string]*agentRun
	runsMu sync.Mutex
	// planPages serves each agent's plan page under /p/ (planpage.go), and
	// plans holds the plans waiting for an OK that those pages show.
	planPages *planview.Pages
	plans     planBook
}

// New creates a server.
func New(port string) *Server {
	if port == "" {
		port = "8080"
	}
	return &Server{
		port:                  port,
		sessions:              make(map[string]*Session),
		approvals:             newApprovalBroker(),
		planApprovals:         newPlanApprovalBroker(),
		askUsers:              newAskUserBroker(),
		planExecutionApproved: make(map[string]bool),
		devServers:            newDevServerBroker(),
		ptys:                  newPTYRegistry(),
		launches:              newLaunchRegistry(),
		runs:                  make(map[string]*agentRun),
		planPages:             planview.NewPages(),
	}
}

func (s *Server) getSession(id string) *Session {
	s.mu.RLock()
	sess, ok := s.sessions[id]
	s.mu.RUnlock()
	if ok {
		return sess
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getSessionLocked(id)
}

func (s *Server) getSessionLocked(id string) *Session {
	if sess, ok := s.sessions[id]; ok {
		return sess
	}
	sess := &Session{
		AgentHistories: make(map[string][]llm.Message),
		AgentEvents:    make(map[string][][]agent.Event),
	}
	s.sessions[id] = sess
	return sess
}

func (s *Server) getRegistry(sessionID string) (*tools.Registry, error) {
	sess := s.getSession(sessionID)
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	if sess.Registry != nil {
		s.attachPreviewLogs(sessionID, sess.Registry)
		return sess.Registry, nil
	}
	r, err := tools.NewRegistry(sessionID)
	if err != nil {
		return nil, err
	}
	manage.Register(r)
	s.attachPreviewLogs(sessionID, r)
	sess.Registry = r
	return r, nil
}

func (s *Server) attachPreviewLogs(sessionID string, r *tools.Registry) {
	// The agent restarts the preview server itself after a change it
	// doesn't pick up (restart_preview), instead of asking the user to.
	r.SetPreviewRestart(func(ctx context.Context, project string) tools.PreviewRestart {
		if s.devServers == nil {
			return tools.PreviewRestart{State: "failed", Error: "this SpinUI runs no preview servers"}
		}
		return s.restartPreview(ctx, sessionID, project)
	})
	r.SetPreviewLogs(func(project string, since int64) tools.PreviewLogsSnapshot {
		if s.devServers == nil {
			return tools.PreviewLogsSnapshot{State: "stopped"}
		}
		entry := s.devServers.get(sessionID, project)
		// A static preview the project has outgrown only says the app
		// needs a live server: the app isn't running.
		if entry == nil || entry.outgrown() {
			return tools.PreviewLogsSnapshot{State: "stopped"}
		}
		lines, next := entry.logsSince(since)
		out := make([]tools.PreviewLogLine, len(lines))
		for i, line := range lines {
			out[i] = tools.PreviewLogLine{
				Seq:    line.Seq,
				Stream: line.Stream,
				Text:   line.Text,
				Time:   line.Time,
			}
		}
		snap := entry.snapshot()
		url, _ := snap["url"].(string)
		state, _ := snap["state"].(string)
		errMsg, _ := snap["error"].(string)
		return tools.PreviewLogsSnapshot{
			State:   state,
			Error:   errMsg,
			URL:     url,
			Lines:   out,
			NextSeq: next,
		}
	})
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	// Open SQLite database before serving any requests.
	if err := store.Open(); err != nil {
		return fmt.Errorf("database init failed: %w", err)
	}
	go pruneOldSessions()
	s.startAutoUpdate()

	mux := http.NewServeMux()

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return err
	}
	mux.HandleFunc("/vendors/errors.css", serveErrorsCSS)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// An agent's plan page (planpage.go). Only a live token's path is
		// one, so a previewed app's own /p/ routes still reach it below.
		if s.planPages.Serves(r.URL.Path) {
			s.planPages.ServeHTTP(w, r)
			return
		}
		// Root-relative URLs from inside a preview ("/styles.css", "/board")
		// arrive here. Route them back into the project that asked for them
		// before Studio claims the path as its own.
		if s.servePreviewRefererAsset(w, r) {
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			serveIndex(w, r)
			return
		}
		(&notFoundStaticFS{fs: http.FS(static)}).ServeHTTP(w, r)
	})
	mux.HandleFunc(previewPathPrefix, s.handlePreviewNamespace)

	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/providers", s.handleProviders)
	mux.HandleFunc("/api/projects", s.handleProjects)
	mux.HandleFunc("/api/project", s.handleProjectDelete)
	mux.HandleFunc("/api/project/create", s.handleProjectCreate)
	mux.HandleFunc("/api/project/open", s.handleProjectOpen)
	mux.HandleFunc("/api/launch", s.handleLaunch)
	mux.HandleFunc("/api/settings/provider-key", s.handleProviderKey)
	mux.HandleFunc("/api/settings/websearch", s.handleWebSearchKey)
	mux.HandleFunc("/api/update", s.handleUpdate)
	mux.HandleFunc("/api/update/settings", s.handleUpdateSettings)
	mux.HandleFunc("/api/restart", s.handleRestart)
	mux.HandleFunc("/api/mcp", s.handleMCP)
	mux.HandleFunc("/api/skills", s.handleSkills)
	mux.HandleFunc("/api/fs/list", s.handleFSList)
	mux.HandleFunc("/api/project/tree", s.handleProjectTree)
	mux.HandleFunc("/api/project/file", s.handleProjectFile)
	mux.HandleFunc("/api/project/mkdir", s.handleProjectMkdir)
	mux.HandleFunc("/api/project/raw", s.handleProjectRaw)
	mux.HandleFunc("/api/project/preview/", s.handleProjectPreview)
	mux.HandleFunc("/api/preview/element-shot", s.handlePreviewElementShot)
	mux.HandleFunc("/api/project/dev", s.handleDevServer)
	mux.HandleFunc("/api/project/dev/logs", s.handleDevServerLogs)
	mux.HandleFunc("/api/project/install", s.handleProjectInstall)
	mux.HandleFunc("/api/project/worktree-files", s.handleWorktreeFiles)
	mux.HandleFunc("/api/ports", s.handlePorts)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/command/approve", s.handleCommandApprove)
	mux.HandleFunc("/api/plan/approve", s.handlePlanApprove)
	mux.HandleFunc("/api/plan/page", s.handlePlanPage)
	mux.HandleFunc("/api/ask/answer", s.handleAskUserAnswer)
	mux.HandleFunc("/api/agents", s.handleAgents)
	mux.HandleFunc("/api/agent/revert", s.handleAgentRevert)
	mux.HandleFunc("/api/agent", s.handleAgent)
	mux.HandleFunc("/api/image/upload", s.handleImageUpload)
	mux.HandleFunc("/api/image/serve", s.handleImageServe)
	mux.HandleFunc("/api/usage", s.handleUsage)
	mux.HandleFunc("/api/brain", s.handleBrain)
	mux.HandleFunc("/api/brain/skills", s.handleBrainSkills)
	mux.HandleFunc("/api/memory", s.handleMemory)
	mux.HandleFunc("/api/git/status", s.handleGitStatus)
	s.initGitHubRoutes(mux)
	mux.HandleFunc("/api/git/log", s.handleGitLog)
	mux.HandleFunc("/api/git/diff", s.handleGitDiff)
	mux.HandleFunc("/api/git/rollback", s.handleGitRollback)
	s.initSourceControlRoutes(mux)
	s.initPullRequestRoutes(mux)
	s.initWorktreeRoutes(mux)
	s.initTaskRoutes(mux)
	s.initRunRoutes(mux)
	mux.HandleFunc("/api/terminal/pty", s.handleTerminalPTY)
	mux.HandleFunc("/api/terminal/close", s.handleTerminalClose)

	// File operations (rename, delete, copy, move) for the explorer context menu
	mux.HandleFunc("/api/project/file/delete", s.handleFileDelete)
	mux.HandleFunc("/api/project/file/rename", s.handleFileRename)
	mux.HandleFunc("/api/project/file/copy", s.handleFileCopy)
	mux.HandleFunc("/api/project/file/move", s.handleFileMove)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		// A previewed app's own /api/logout (etc.) shares this host in the
		// static preview. Known Studio routes are registered above; anything
		// else with a preview Referer belongs to the app, not a Studio 404.
		if s.servePreviewRefererAsset(w, r) {
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})

	host := listenHost()
	listeners, err := listenWithFallback(host, s.port, s.otherPorts)
	if err != nil {
		return err
	}
	// Port "0" asks the OS for a free port, and a taken port may have moved
	// to another; the guard and the printed URL need the one in use.
	s.port = fmt.Sprint(listeners[0].Addr().(*net.TCPAddr).Port)

	guard := newRequestGuard(s.port)
	handler := withRecovery(withSecurityHeaders(guard.wrap(mux)))
	s.httpServer = &http.Server{
		Handler:           handler,
		ReadTimeout:       20 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      900 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	if !isLoopbackHost(host) {
		fmt.Printf("WARNING: SPINUI_HOST=%s exposes SpinUI to the network. It has no login and can run commands on this machine.\n", host)
	}
	url := s.URL()
	if s.onReady != nil {
		go s.onReady(url) // the caller announces the URL its own way
	} else {
		fmt.Printf("SpinUI -> %s\n", url)
	}

	errCh := make(chan error, len(listeners))
	for _, ln := range listeners {
		go func(ln net.Listener) { errCh <- s.httpServer.Serve(ln) }(ln)
	}
	if err := <-errCh; err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// URL is the address the browser should open. Only valid once listening.
func (s *Server) URL() string {
	return "http://localhost:" + s.port
}

// Port is the port the server listens on. Only valid once listening.
func (s *Server) Port() string { return s.port }

// AllowOtherPorts lets ListenAndServe move to ports, tried in order, when its
// own port is taken by another program or reserved by the system. "0" asks
// the OS for any free port. Call before ListenAndServe.
func (s *Server) AllowOtherPorts(ports ...string) { s.otherPorts = ports }

// OnReady registers fn to run (in its own goroutine) once the server is
// accepting connections. Call before ListenAndServe.
func (s *Server) OnReady(fn func(url string)) {
	s.onReady = fn
}

// Shutdown gracefully stops the HTTP server, along with anything it started.
// Terminal shells and dev servers outlive a request by design, so they have
// to be stopped explicitly or they survive the app that spawned them.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.stopAutoUpdate != nil {
		s.stopAutoUpdate()
	}
	s.stopAllRuns(5 * time.Second)
	s.ptys.stopAll()
	s.devServers.stopAll()
	// Ends the plan pages' event streams, which would hold the shutdown open.
	s.planPages.Close()
	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app":                 "spinui",
		"status":              "ok",
		"version":             Version,
		"default":             publicDefaultConfig(),
		"webSearch":           tools.WebSearchConfigured(),
		"configuredProviders": configuredProviderNames(),
	})
}

// configuredProviderNames returns a list of provider names that have a valid API key set.
func configuredProviderNames() []string {
	config.Refresh()
	providers := llm.Providers()
	var out []string
	for _, p := range providers {
		val := strings.TrimSpace(os.Getenv(p.EnvKey))
		if p.EnvKey != "" && val != "" && !strings.HasPrefix(val, "sk-your-") && !strings.HasPrefix(val, "your-") {
			out = append(out, p.Name)
		}
	}
	if llm.LocalProvider(context.Background()).Configured {
		out = append(out, "Local models")
	}
	return out
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	config.Refresh() // keys saved by spinui setup since the IDE started
	providers := llm.Providers()
	for i := range providers {
		if providers[i].ID == llm.LocalProviderID {
			providers[i] = llm.LocalProvider(r.Context()) // probe the local servers now
			continue
		}
		providers[i].Configured = providerHasKey(providers[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": providers,
		"default":   publicDefaultConfig(),
	})
}

func providerHasKey(p llm.Provider) bool {
	if !p.NeedsKey {
		return true
	}
	val := strings.TrimSpace(os.Getenv(p.EnvKey))
	if val == "" {
		return false
	}
	return !strings.HasPrefix(val, "sk-your-") && !strings.HasPrefix(val, "your-")
}

type chatRequest struct {
	Task          string     `json:"task"`
	SessionID     string     `json:"sessionId"`
	AgentID       string     `json:"agentId"`
	ActiveProject string     `json:"activeProject"`
	Config        llm.Config `json:"config"`
	Images        []imageRef `json:"images,omitempty"`
	Files         []fileRef  `json:"files,omitempty"`
	// Brief is the message as the user wrote it, kept with the turn (see
	// userBrief); Task is what the agent reads.
	Brief *userBrief `json:"brief,omitempty"`
	// SuggestNext asks for a suggested next message once the turn finishes,
	// from a page that can show one (suggestapi.go). The Settings switch can
	// still turn it off.
	SuggestNext bool `json:"suggestNext,omitempty"`
}

// imageRef describes an uploaded image for vision model support.
type imageRef struct {
	DataURL  string `json:"dataUrl"`
	MimeType string `json:"mimeType"`
}

// fileRef describes a file or directory attached to the agent by the user.
type fileRef struct {
	Project string `json:"project"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req chatRequest
	// Pasted screenshots ride along as base64 data URLs, so this body is
	// legitimately large — but it was previously unbounded, and a runaway
	// paste would be buffered in full before anything looked at its size.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChatRequestBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": decodeErrorMessage(err, maxChatRequestBytes)})
		return
	}

	task := strings.TrimSpace(req.Task)
	if task == "" && len(req.Images) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "task is required"})
		return
	}
	if task == "" {
		task = "Please analyze the attached image(s)."
	}

	// A key saved by spinui setup in a terminal since the IDE started is in
	// the settings file, not yet in this process.
	config.Refresh()
	cfg, err := llm.ResolveConfig(req.Config)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if len(req.Images) > 0 && !llm.SupportsVision(cfg) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": llm.VisionUnsupportedMessage(cfg)})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "agentId is required"})
		return
	}
	sess := s.getSession(sessionID)
	base, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Pick up any folders the user opened after this session's registry was
	// first created (the open-folder endpoint writes .mounts.json via a
	// separate workspace instance).
	if err := base.ReloadMounts(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// The run's own registry: its project, agent and model client are its
	// own, so another tab's run can't repoint them.
	client := llm.NewClientFromConfig(cfg)
	registry := base.ForRun(sess.undoFor(agentID, base))
	manage.Register(registry)
	s.attachPreviewLogs(sessionID, registry)
	registry.SetActiveProject(strings.TrimSpace(req.ActiveProject))
	registry.SetActiveAgent(agentID)
	registry.SetLLMClient(client)
	folder := ""
	if name := registry.ActiveProjectName(); name != "" {
		if abs, err := registry.ProjectAbsPath(name); err == nil {
			folder = abs
		}
	}

	// Claim the folder. Refused here — before the stream starts, so the page
	// gets a real status code — when this tab is already running, or another
	// run works in the same folder.
	ctx, cancel := context.WithCancel(context.Background())
	run, busy := s.startRun(sessionID, agentID, registry.ActiveProjectName(), folder, cancel)
	if run == nil {
		cancel()
		s.refuseRun(w, sessionID, agentID, busy)
		return
	}
	run.setAutoApprove(cfg.AutoApprove)

	// The run goes on by itself; this request only follows it, like a page
	// that attaches later.
	go s.runChat(ctx, run, sess, req, cfg, client, registry, task)
	s.streamRun(w, r, run)
}

// runChat is one agent turn, from the message to the answer. It writes its
// events into the run, for whichever pages follow it.
func (s *Server) runChat(ctx context.Context, run *agentRun, sess *Session, req chatRequest, cfg llm.Config, client *llm.Client, registry *tools.Registry, task string) {
	sessionID, agentID := run.sessionID, run.agentID
	enc := json.NewEncoder(run)
	endState := runFailed
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("agent run %s/%s: %v", sessionID, agentID, rec)
			run.emit(agent.Event{Type: "error", Error: fmt.Sprintf("internal error: %v", rec)})
			endState = runFailed
		}
		run.cancel()
		agent.Forget(registry)
		run.saveMu.Lock()
		run.saved = true
		run.saveMu.Unlock()
		run.emit(agent.Event{Type: "run_end", Content: endState})
		run.finish(endState)
		time.AfterFunc(runEventsKept, run.releaseEvents)
	}()

	active := strings.TrimSpace(req.ActiveProject)
	// What the turn did, for the message suggested once it finishes: the
	// user's own words, without the files and selections attached to them.
	recapTask := task
	if req.Brief != nil && strings.TrimSpace(req.Brief.Text) != "" {
		recapTask = req.Brief.Text
	}
	recap := agent.NewTurnRecap(recapTask)
	// Fresh chat turn: require plan approval again if the agent proposes a new plan.
	// Within this turn, approval is granted once and subsequent manage_plan updates
	// (progress checkboxes, small rewrites) must not re-open the review gate.
	s.markPlanExecutionApproved(sessionID, active, agentID, false)
	// Load history early so a brand-new agent cannot inherit another agent's
	// approved plan baseline — otherwise "new chat" silently continues old work.
	prevHistory := append([]llm.Message{}, s.getAgentHistory(sessionID, agentID)...)
	agentContinuing := len(prevHistory) > 0
	ag := agent.New(client, registry)
	// settle marks an approval or question answered in the run's events, so
	// a page that replays the run later shows it decided, not asking again.
	settle := func(approvalID string, err error, approved bool) {
		run.setWaiting(-1)
		outcome := "declined"
		switch {
		case err != nil:
			outcome = "cancelled"
		case approved:
			outcome = "approved"
		}
		run.emit(agent.Event{Type: "approval_done", ApprovalID: approvalID, Content: outcome})
	}
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		if toolName == "ask_user" {
			payload, err := tools.ParseAskUserArgsJSON(args)
			if err != nil {
				return false, args, err
			}
			approvalID := newApprovalID()
			questionsJSON, _ := json.Marshal(payload.Questions)
			run.setWaiting(1)
			if err := enc.Encode(agent.Event{
				Type:       "user_question",
				ApprovalID: approvalID,
				Args:       args,
				Content:    string(questionsJSON),
			}); err != nil {
				return false, args, err
			}

			res, err := s.waitForAskUser(ctx, approvalID)
			settle(approvalID, err, res.Approved && !res.Cancelled)
			if err != nil {
				return false, args, err
			}
			if res.Cancelled || !res.Approved {
				return false, args, nil
			}
			answers := make([]tools.AskUserAnswer, 0, len(res.Answers))
			for _, a := range res.Answers {
				answers = append(answers, tools.AskUserAnswer{
					QuestionID: a.QuestionID,
					OptionIDs:  a.OptionIDs,
					Labels:     a.Labels,
					OtherText:  a.OtherText,
					Skipped:    a.Skipped,
				})
			}
			return true, tools.RebuildAskUserArgsJSON(payload.Questions, answers), nil
		}

		// Plan review: first set waits for the user. After approval in this turn,
		// further manage_plan sets apply immediately (Cursor-style build phase).
		if toolName == "manage_plan" && isManagePlanSet(args) {
			planArgs := extractManagePlanArgs(args)
			planPath := agentPlanRelPath(agentID)
			content := strings.TrimSpace(planArgs.Content)

			// Two ways past the gate: this agent already got approval in
			// memory, or (only when continuing the same agent) the update is
			// still the plan the user approved earlier — which survives a
			// server restart or a new chat turn on that agent.
			approvedThisRun := s.isPlanExecutionApproved(sessionID, active, agentID)
			stillApprovedPlan := agentContinuing && content != "" && active != "" &&
				!planUpdateNeedsReview(readApprovedPlanMarkdown(sessionID, active, agentID), content)

			if content != "" && (approvedThisRun || stillApprovedPlan) {
				if active != "" {
					_ = writePlanMarkdown(sessionID, active, agentID, content)
					if stillApprovedPlan {
						// Move the approved baseline forward with the plan the
						// user is watching get built, so the next turn compares
						// against current reality instead of the original draft.
						_ = writeApprovedPlanMarkdown(sessionID, active, agentID, content)
					}
				}
				// Reinstate the flag so the rest of the build phase skips the
				// disk read on every checkbox update.
				s.markPlanExecutionApproved(sessionID, active, agentID, true)
				return true, rebuildManagePlanArgs("set", content), nil
			}
			// Pre-write internal plan memory before presenting the dedicated review surface.
			if content != "" && active != "" {
				_ = writePlanMarkdown(sessionID, active, agentID, content)
			}
			approvalID := newApprovalID()
			run.setWaiting(1)
			s.waitingPlan(sessionID, active, agentID, approvalID, content)
			defer s.answeredPlan(sessionID, active, agentID, approvalID)
			if err := enc.Encode(agent.Event{
				Type:       "plan_approval",
				ApprovalID: approvalID,
				Content:    planArgs.Content,
				Name:       active,
				Path:       planPath,
				Args:       args,
			}); err != nil {
				return false, args, err
			}

			res, err := s.waitForPlanApproval(ctx, approvalID)
			settle(approvalID, err, res.Approved)
			if err != nil {
				return false, args, err
			}
			approvedContent := strings.TrimSpace(res.Content)
			if approvedContent == "" {
				approvedContent = planArgs.Content
			}
			s.markPlanExecutionApproved(sessionID, active, agentID, res.Approved)
			if res.Approved && active != "" {
				// Recorded only on approval, so a rejected draft can never pass
				// later as a "progress only" update.
				_ = writeApprovedPlanMarkdown(sessionID, active, agentID, approvedContent)
			}
			if !res.Approved {
				// Return conversational feedback with the draft so the agent can
				// revise the plan without exposing or manually editing plan.md.
				feedback := strings.TrimSpace(res.Feedback)
				if feedback != "" {
					approvedContent += "\n\n## User-requested changes\n" + feedback
				}
				raw, _ := json.Marshal(managePlanArgs{Action: "set", Content: approvedContent, Feedback: feedback})
				return false, string(raw), nil
			}
			return true, rebuildManagePlanArgs("set", approvedContent), nil
		}

		// Changes to SpinUI's own MCP servers and skills, and files outside
		// the project, always wait for a yes, even in YOLO mode: adding a
		// server means running a new program, and outside files may be private.
		if registry.NeedsApproval(toolName, args) {
			title, detail := registry.Describe(toolName, args)
			label := registry.ApprovalLabel(toolName)
			if label == "" {
				label = manage.Label
			}
			approvalID := newApprovalID()
			run.setWaiting(1)
			if err := enc.Encode(agent.Event{
				Type:       "tool_approval",
				ApprovalID: approvalID,
				Name:       title,
				Content:    label,
				Args:       detail,
			}); err != nil {
				return false, args, err
			}
			res, err := s.waitForCommandApproval(ctx, approvalID, title)
			settle(approvalID, err, res.Approved)
			if err != nil {
				return false, args, err
			}
			return res.Approved, args, nil
		}

		// MCP tools from servers the user has not marked trusted wait for a
		// yes, like shell commands (YOLO mode skips both).
		if tools.ExternalNeedsApproval(toolName) {
			if yolo, _ := run.yolo(); yolo {
				return true, args, nil
			}
			allowKey := sessionID + "|" + agentID + "|" + toolName
			if _, ok := s.allowedTools.Load(allowKey); ok {
				return true, args, nil
			}
			server, tool := tools.DescribeExternal(toolName)
			approvalID := newApprovalID()
			run.setWaiting(1)
			if err := enc.Encode(agent.Event{
				Type:       "tool_approval",
				ApprovalID: approvalID,
				Name:       tool,
				Content:    server,
				Args:       args,
				Summary:    tools.ExternalSummary(toolName),
			}); err != nil {
				return false, args, err
			}
			res, err := s.waitForSkippableApproval(ctx, run, approvalID, server+"/"+tool)
			settle(approvalID, err, res.Approved)
			if err != nil {
				return false, args, err
			}
			if res.Approved && res.Always {
				s.allowedTools.Store(allowKey, true)
			}
			return res.Approved, args, nil
		}

		if toolName != "run_command" {
			return true, args, nil
		}

		runArgs := extractRunCommandArgs(args)
		command := runArgs.Command
		cwd := runArgs.Cwd

		// YOLO mode runs every command at once, as Claude Code's bypass mode
		// does (the UI shows the running state from tool_call/tool_result),
		// including one the checker can't vouch for. A command the checker
		// blocks still never runs: run_command refuses it.
		if yolo, _ := run.yolo(); yolo {
			return true, args, nil
		}
		check := registry.CheckRunCommand(args)
		note := ""
		if check.Verdict == tools.CommandAsks {
			note = "SpinUI asks because " + check.Reason
		}

		approvalID := newApprovalID()
		run.setWaiting(1)
		if err := enc.Encode(agent.Event{
			Type:       "command_approval",
			ApprovalID: approvalID,
			Command:    command,
			Name:       cwd,
			Args:       args,
			Content:    note,
		}); err != nil {
			return false, args, err
		}

		// Switching YOLO mode on while this waits answers it.
		res, err := s.waitForSkippableApproval(ctx, run, approvalID, command)
		settle(approvalID, err, res.Approved)
		if err != nil {
			return false, args, err
		}
		if !res.Approved {
			return false, args, nil
		}
		if strings.TrimSpace(res.Command) == "" {
			return false, args, fmt.Errorf("command cannot be empty")
		}
		return true, rebuildCommandArgs(res.Command, cwd), nil
	})

	// If the user attached files via "Add to agent", read their contents and
	// prepend them to the task so the agent can reason about the actual code.
	if len(req.Files) > 0 {
		var fileCtx strings.Builder
		fileCtx.WriteString("[Attached context — files/directories shared by the user:]\n")
		for _, f := range req.Files {
			ref := f.Path
			if ref == "" {
				ref = f.Project
			}
			fullRef := f.Project + "/" + ref
			if f.Project != "" && strings.HasPrefix(ref, f.Project+"/") {
				fullRef = ref
			}
			if f.IsDir {
				fileCtx.WriteString(fmt.Sprintf("\n--- Directory: %s ---\n", fullRef))
				// List top-level contents of the directory
				if absPath, err := resolveProjectFilePath(sessionID, f.Project, f.Path); err == nil {
					if entries, err := os.ReadDir(absPath); err == nil {
						for _, e := range entries {
							if e.IsDir() {
								fileCtx.WriteString(fmt.Sprintf("  📁 %s/\n", e.Name()))
							} else {
								fileCtx.WriteString(fmt.Sprintf("  📄 %s\n", e.Name()))
							}
						}
					}
				}
				fileCtx.WriteString("--- END ---\n")
			} else {
				fileCtx.WriteString(fmt.Sprintf("\n--- File: %s ---\n", fullRef))
				if absPath, err := resolveProjectFilePath(sessionID, f.Project, f.Path); err == nil {
					if content, err := os.ReadFile(absPath); err == nil {
						const maxFileBytes = 8000
						text := string(content)
						if len(text) > maxFileBytes {
							text = text[:maxFileBytes] + fmt.Sprintf("\n... [truncated — %d bytes total] ...", len(content))
						}
						fileCtx.WriteString(text)
					} else {
						fileCtx.WriteString(fmt.Sprintf("[Could not read file: %v]", err))
					}
				} else {
					fileCtx.WriteString(fmt.Sprintf("[Could not resolve path: %v]", err))
				}
				fileCtx.WriteString("\n--- END ---\n")
			}
		}
		fileCtx.WriteString("\n[End of attached context. Use the above to inform your response and any file edits.]\n\n")
		task = fileCtx.String() + task
	}

	// Edit-and-resend needs no special handling here: /api/agent/revert has
	// already truncated the history and rolled the files back, so the edited
	// prompt arrives as an ordinary next turn.
	agentMsgContent := task
	if active != "" {
		// Build workspace context header
		ctx := agent.WorkspaceContextPrefix(active)

		// Inject .spinui/plan.md status (live vs stale depends on chat history).
		// The rest of the .spinui/ Project Brain (context, research, design,
		// icons, arch, practices, deliverables, notes) is injected uniformly by
		// agent.RunWithMessages across Web IDE, TUI, and CLI.
		var memParts []string
		if agentContinuing {
			if data, err := readAgentMemoryFile(sessionID, active, agentPlanRelPath(agentID)); err == nil && len(data) > 0 {
				memParts = append(memParts, "Approved / current task plan (.spinui/plan.md) — this is the live checklist for THIS chat. Keep working until every `- [ ]` is `- [x]`. Do not stop after announcing the next step — call tools. Update checkboxes as you complete steps:\n"+string(data))
			}
		} else if data, err := readAgentMemoryFile(sessionID, active, agentPlanRelPath(agentID)); err == nil && len(data) > 0 {
			memParts = append(memParts, "Stopped plan exists in .spinui/plan.md from a previous session — STALE. Do NOT read or continue it unless the user explicitly asks to resume. Start fresh with manage_plan for new work.")
		}
		if len(memParts) > 0 {
			ctx += "\n\nProject memory:"
			for _, p := range memParts {
				ctx += "\n• " + p
			}
		}
		ctx += "]\n\n"
		agentMsgContent = ctx + task
	}

	// Build user message — may include images for vision models.
	userMsg := buildUserMessage(agentMsgContent, req.Images)

	agentMessages := make([]llm.Message, len(prevHistory)+1)
	copy(agentMessages, prevHistory)
	agentMessages[len(prevHistory)] = userMsg

	savedHistory := make([]llm.Message, len(prevHistory)+1)
	copy(savedHistory, prevHistory)
	savedHistory[len(prevHistory)] = llm.Message{Role: "user", Content: task}

	existingTitle := ""
	if meta, _, _, err := loadAgentFromDisk(sessionID, agentID); err == nil {
		existingTitle = meta.Title
	}

	proposedTitle := ""
	if isPlaceholderAgentTitle(existingTitle) || existingTitle == "" {
		proposedTitle = deriveAgentTitle(task)
	}
	title := resolveAgentTitle(existingTitle, proposedTitle)
	if title != existingTitle || (len(prevHistory) == 0 && title != "") {
		_ = enc.Encode(agent.Event{Type: "agent_title", Content: title})
	}

	s.setAgentHistory(sessionID, agentID, savedHistory)
	s.persistAgent(sessionID, agentID, active, title, savedHistory)

	_ = enc.Encode(agent.Event{
		Type:    "config",
		Content: cfg.Provider,
		Name:    cfg.Model,
		Output:  cfg.BaseURL,
	})

	var turnEvents []agent.Event
	if e, ok := briefEvent(req.Brief); ok {
		turnEvents = append(turnEvents, e)
	}
	var partialAnswer strings.Builder

	runStart := time.Now()
	finalAnswer, err := ag.RunWithMessages(ctx, agentMessages, func(e agent.Event) bool {
		// At 1ms or later, so a stamp is never left out as zero.
		e.At = max(1, time.Since(runStart).Milliseconds())
		if err := enc.Encode(e); err != nil {
			return false
		}
		recap.Note(e)

		// Store traces for reload
		switch {
		case e.Type == "token":
			partialAnswer.WriteString(e.Content)
		case e.Type == "tool_step" && e.Going:
			// Only for pages that watch: it's kept once it's over.
		default:
			turnEvents = append(turnEvents, e)
		}
		return true
	})

	switch {
	case err == nil:
		endState = runDone
		// Only a finished turn suggests what to send next; it's asked while
		// the turn is saved and the run ends, not before.
		if req.SuggestNext && agent.SuggestionsEnabled() {
			run.suggestNext(client, recap)
		}
	case ctx.Err() != nil:
		endState = runStopped
	}
	// The turn goes to disk with saved set at once, so a page that loads the
	// agent either finds the turn there or follows the run for it.
	run.saveMu.Lock()
	defer run.saveMu.Unlock()
	run.saved = true

	if err != nil {
		// Save whatever was generated so far before returning!
		partialText := partialAnswer.String()
		if partialText == "" {
			partialText = "*(Agent run was interrupted or failed)*"
		}
		completed := append(savedHistory, llm.Message{Role: "assistant", Content: partialText})

		// Same session pointer claimed at the top of the run.
		sess.Mu.Lock()
		sess.AgentHistories[agentID] = append([]llm.Message(nil), completed...)
		sess.AgentEvents[agentID] = append(sess.AgentEvents[agentID], turnEvents)
		allEvents := sess.AgentEvents[agentID]
		sess.Mu.Unlock()

		s.persistAgentWithEvents(sessionID, agentID, active, title, completed, allEvents)
		return
	}

	completed := append(savedHistory, llm.Message{Role: "assistant", Content: finalAnswer})

	// sess was claimed at the top of the run — same pointer, no need to re-look it up.
	sess.Mu.Lock()
	sess.AgentHistories[agentID] = append([]llm.Message(nil), completed...)
	sess.AgentEvents[agentID] = append(sess.AgentEvents[agentID], turnEvents)
	allEvents := sess.AgentEvents[agentID]
	sess.Mu.Unlock()

	s.persistAgentWithEvents(sessionID, agentID, active, title, completed, allEvents)
}

// buildUserMessage creates a user message that may include images for vision models.
func buildUserMessage(text string, images []imageRef) llm.Message {
	if len(images) == 0 {
		return llm.Message{Role: "user", Content: text}
	}
	stored := make([]llm.StoredImage, len(images))
	for i, img := range images {
		stored[i] = llm.StoredImage{
			DataURL:  img.DataURL,
			MimeType: img.MimeType,
			Detail:   "auto",
		}
	}
	return llm.BuildVisionMessage(text, stored)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' 'unsafe-inline' https://cdnjs.cloudflare.com; "+
				"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com https://cdn.jsdelivr.net https://cdnjs.cloudflare.com; "+
				"font-src 'self' https://fonts.gstatic.com https://cdn.jsdelivr.net data:; "+
				"img-src 'self' data: https:; "+
				"connect-src 'self'; "+
				"frame-src 'self' http://127.0.0.1:* http://localhost:*; "+
				"base-uri 'self'; "+
				"form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func firstNonEmpty(values ...string) string {
	return util.FirstNonEmpty(values...)
}

func publicDefaultConfig() llm.Config {
	cfg := llm.DefaultConfig()
	cfg.APIKey = ""
	return cfg
}
