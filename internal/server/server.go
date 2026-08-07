package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"spinui/internal/agent"
	"spinui/internal/assess"
	"spinui/internal/llm"
	"spinui/internal/store"
	"spinui/internal/tools"
	"spinui/internal/util"
)

//go:embed web/*
var webFS embed.FS

// bundleMode is true when web/dist/ exists (built via `node build.js`).
var bundleMode bool

func init() {
	if _, err := webFS.Open("web/dist/app.js"); err == nil {
		bundleMode = true
	}
}

// Session holds agent conversation histories for one workspace.
type Session struct {
	AgentHistories map[string][]llm.Message
	AgentEvents    map[string][][]agent.Event // Added for traces persistence
	Mu             sync.Mutex
	Registry       *tools.Registry
}

// Server hosts the web UI and chat API.
type Server struct {
	port          string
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
	httpServer            *http.Server // stored for graceful shutdown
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
		return sess.Registry, nil
	}
	r, err := tools.NewRegistry(sessionID)
	if err != nil {
		return nil, err
	}
	sess.Registry = r
	return r, nil
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	// Open SQLite database before serving any requests.
	if err := store.Open(); err != nil {
		return fmt.Errorf("database init failed: %w", err)
	}
	if err := assess.Init(); err != nil {
		return fmt.Errorf("assessment init failed: %w", err)
	}
	if err := assess.InitSchema(store.DB); err != nil {
		return fmt.Errorf("assessment schema failed: %w", err)
	}

	mux := http.NewServeMux()

	staticRoot := "web"
	if bundleMode {
		staticRoot = "web/dist"
	}
	static, err := fs.Sub(webFS, staticRoot)
	if err != nil {
		return err
	}
	mux.HandleFunc("/vendors/errors.css", serveErrorsCSS)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Root-relative URLs from inside a preview ("/styles.css", "/board")
		// arrive here. Route them back into the project that asked for them
		// before Studio claims the path as its own.
		if s.servePreviewRefererAsset(w, r) {
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			serveIndex(w)
			return
		}
		(&notFoundStaticFS{fs: http.FS(static)}).ServeHTTP(w, r)
	})
	mux.HandleFunc(previewPathPrefix, s.handlePreviewNamespace)

	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/providers", s.handleProviders)
	mux.HandleFunc("/api/projects", s.handleProjects)
	mux.HandleFunc("/api/project", s.handleProjectDelete)
	mux.HandleFunc("/api/project/tree", s.handleProjectTree)
	mux.HandleFunc("/api/project/file", s.handleProjectFile)
	mux.HandleFunc("/api/project/mkdir", s.handleProjectMkdir)
	mux.HandleFunc("/api/project/raw", s.handleProjectRaw)
	mux.HandleFunc("/api/project/preview/", s.handleProjectPreview)
	mux.HandleFunc("/api/project/dev", s.handleDevServer)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/command/approve", s.handleCommandApprove)
	mux.HandleFunc("/api/plan/approve", s.handlePlanApprove)
	mux.HandleFunc("/api/ask/answer", s.handleAskUserAnswer)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/agents", s.handleAgents)
	mux.HandleFunc("/api/agent/revert", s.handleAgentRevert)
	mux.HandleFunc("/api/agent", s.handleAgent)
	mux.HandleFunc("/api/image/upload", s.handleImageUpload)
	mux.HandleFunc("/api/image/serve", s.handleImageServe)
	mux.HandleFunc("/api/git/status", s.handleGitStatus)
	mux.HandleFunc("/api/terminal/run", s.handleTerminalRun)

	// File operations (rename, delete, copy, move) for the explorer context menu
	mux.HandleFunc("/api/project/file/delete", s.handleFileDelete)
	mux.HandleFunc("/api/project/file/rename", s.handleFileRename)
	mux.HandleFunc("/api/project/file/copy", s.handleFileCopy)
	mux.HandleFunc("/api/project/file/move", s.handleFileMove)

	s.initAssessmentRoutes(mux)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})

	addr := ":" + s.port
	handler := withRecovery(withSecurityHeaders(withCORS(mux)))
	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadTimeout:       20 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      900 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	fmt.Printf("HyperHat Harness -> http://localhost%s\n", addr)
	return s.httpServer.ListenAndServe()
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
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
		"status":              "ok",
		"default":             publicDefaultConfig(),
		"webSearch":           strings.TrimSpace(os.Getenv("TAVILY_API_KEY")) != "",
		"configuredProviders": configuredProviderNames(),
	})
}

// configuredProviderNames returns a list of provider names that have a valid API key set.
func configuredProviderNames() []string {
	providers := llm.Providers()
	var out []string
	for _, p := range providers {
		val := strings.TrimSpace(os.Getenv(p.EnvKey))
		if p.EnvKey != "" && val != "" && !strings.HasPrefix(val, "sk-your-") && !strings.HasPrefix(val, "your-") {
			out = append(out, p.Name)
		}
	}
	return out
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	providers := llm.Providers()
	for i := range providers {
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
	Task            string     `json:"task"`
	SessionID       string     `json:"sessionId"`
	AgentID         string     `json:"agentId"`
	ActiveProject   string     `json:"activeProject"`
	Config          llm.Config `json:"config"`
	Images          []imageRef `json:"images,omitempty"`
	Files           []fileRef  `json:"files,omitempty"`
	EditedMessageID string     `json:"editedMessageID,omitempty"`
	NewContent      string     `json:"newContent,omitempty"`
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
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
	_ = s.getSession(sessionID)
	s.logAssessmentPrompt(sessionID, agentID, task)
	promptTurn := assess.CountPromptTurnsForSession(sessionID) + 1

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		_ = json.NewEncoder(w).Encode(agent.Event{Type: "error", Error: "streaming unsupported"})
		return
	}

	enc := json.NewEncoder(w)
	ctx := r.Context()

	client := llm.NewClientFromConfig(cfg)
	registry, err := s.getRegistry(sessionID)
	if err != nil {
		_ = enc.Encode(agent.Event{Type: "error", Error: err.Error()})
		flusher.Flush()
		return
	}
	// Pick up any folders the user opened after this session's registry was
	// first created (the open-folder endpoint writes .mounts.json via a
	// separate workspace instance).
	if err := registry.ReloadMounts(); err != nil {
		_ = enc.Encode(agent.Event{Type: "error", Error: err.Error()})
		flusher.Flush()
		return
	}
	// Always set (or clear) the active project so a registry shared across
	// multiple agents in the same session doesn't carry over the project from
	// a previous agent's run.
	registry.SetActiveProject(strings.TrimSpace(req.ActiveProject))
	registry.SetActiveAgent(agentID)
	active := strings.TrimSpace(req.ActiveProject)
	// Fresh chat turn: require plan approval again if the agent proposes a new plan.
	// Within this turn, approval is granted once and subsequent manage_plan updates
	// (progress checkboxes, small rewrites) must not re-open the review gate.
	s.markPlanExecutionApproved(sessionID, active, agentID, false)
	ag := agent.New(client, registry)
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		if toolName == "ask_user" {
			payload, err := tools.ParseAskUserArgsJSON(args)
			if err != nil {
				return false, args, err
			}
			approvalID := newApprovalID()
			questionsJSON, _ := json.Marshal(payload.Questions)
			if err := enc.Encode(agent.Event{
				Type:       "user_question",
				ApprovalID: approvalID,
				Args:       args,
				Content:    string(questionsJSON),
			}); err != nil {
				return false, args, err
			}
			flusher.Flush()

			res, err := s.waitForAskUser(ctx, approvalID)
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
			if content != "" && s.isPlanExecutionApproved(sessionID, active, agentID) {
				if active != "" {
					_ = writePlanMarkdown(sessionID, active, agentID, content)
				}
				return true, rebuildManagePlanArgs("set", content), nil
			}
			// Pre-write internal plan memory before presenting the dedicated review surface.
			if content != "" && active != "" {
				_ = writePlanMarkdown(sessionID, active, agentID, content)
			}
			approvalID := newApprovalID()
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
			flusher.Flush()

			res, err := s.waitForPlanApproval(ctx, approvalID)
			if err != nil {
				return false, args, err
			}
			approvedContent := strings.TrimSpace(res.Content)
			if approvedContent == "" {
				approvedContent = planArgs.Content
			}
			s.markPlanExecutionApproved(sessionID, active, agentID, res.Approved)
			if !res.Approved {
				// Return conversational feedback with the draft so the agent can
				// revise the plan without exposing or manually editing plan.md.
				if feedback := strings.TrimSpace(res.Feedback); feedback != "" {
					approvedContent += "\n\n## User-requested changes\n" + feedback
				}
				return false, rebuildManagePlanArgs("set", approvedContent), nil
			}
			return true, rebuildManagePlanArgs("set", approvedContent), nil
		}

		if toolName != "run_command" {
			return true, args, nil
		}

		runArgs := extractRunCommandArgs(args)
		command := runArgs.Command
		cwd := runArgs.Cwd

		if cfg.AutoApprove {
			// YOLO mode: run immediately; UI shows running state from tool_call/tool_result.
			return true, args, nil
		}

		approvalID := newApprovalID()
		if err := enc.Encode(agent.Event{
			Type:       "command_approval",
			ApprovalID: approvalID,
			Command:    command,
			Name:       cwd,
			Args:       args,
		}); err != nil {
			return false, args, err
		}
		flusher.Flush()

		res, err := s.waitForCommandApproval(ctx, approvalID, command)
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

	prevHistory := append([]llm.Message{}, s.getAgentHistory(sessionID, agentID)...)

	// Handle edit-and-resend: if the user edited a previous message, find it,
	// update its content, and truncate all subsequent messages + events.
	if req.EditedMessageID != "" {
		found := false
		for i, msg := range prevHistory {
			// Match by message ID — for now, match by role + content text.
			// The frontend sends the original text as the editedMessageID for matching.
			if msg.Role == "user" && getMessageText(msg.Content) == req.EditedMessageID {
				// Update the message content with the new text.
				prevHistory[i].Content = req.NewContent
				// Truncate everything after this message.
				prevHistory = prevHistory[:i+1]
				// Also truncate events to match.
				s.mu.Lock()
				sess := s.getSessionLocked(sessionID)
				s.mu.Unlock()
				sess.Mu.Lock()
				// Each user+assistant pair corresponds to one event group.
				turnIndex := (i + 1) / 2
				if turnIndex < len(sess.AgentEvents[agentID]) {
					sess.AgentEvents[agentID] = sess.AgentEvents[agentID][:turnIndex]
				}
				sess.Mu.Unlock()
				found = true
				break
			}
		}
		if !found {
			// If the message wasn't found by text matching, try position-based matching
			// using the last user message as a fallback.
			if req.NewContent != "" {
				for i := len(prevHistory) - 1; i >= 0; i-- {
					if prevHistory[i].Role == "user" {
						prevHistory[i].Content = req.NewContent
						break
					}
				}
			}
		}
		// Save the truncated history.
		s.setAgentHistory(sessionID, agentID, prevHistory)
		s.persistAgent(sessionID, agentID, active, "", prevHistory)
	}

	agentMsgContent := task
	if active != "" {
		// Build workspace context header
		ctx := fmt.Sprintf("[Workspace context: the user has project %q open. Work ONLY inside that project — do not list the workspace root, do not list other projects, and do not read or write files outside %q. Modify in-place unless they explicitly ask for a new app.", active, active)

		// Inject .agent memory files when they exist (.spinui fallback for older projects).
		var memParts []string
		for _, spec := range []struct {
			rel   string
			intro string
		}{
			{agentPlanRelPath(agentID), "Approved / current task plan (.agent/plan.md) — follow this checklist; update checkboxes as you complete steps:"},
			{agentMemoryDir + "/design.md", "Project design DNA (.agent/design.md) — USE THESE EXACT palette values; do NOT override:"},
			{agentMemoryDir + "/arch.md", "Project architecture (.agent/arch.md) — follow this structure:"},
		} {
			data, err := readAgentMemoryFile(sessionID, active, spec.rel)
			if err == nil && len(data) > 0 {
				memParts = append(memParts, spec.intro+"\n"+string(data))
			}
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
		flusher.Flush()
	}

	s.setAgentHistory(sessionID, agentID, savedHistory)
	s.persistAgent(sessionID, agentID, active, title, savedHistory)

	_ = enc.Encode(agent.Event{
		Type:    "config",
		Content: cfg.Provider,
		Name:    cfg.Model,
		Output:  cfg.BaseURL,
	})
	flusher.Flush()

	var turnEvents []agent.Event
	var partialAnswer strings.Builder

	finalAnswer, err := ag.RunWithMessages(ctx, agentMessages, func(e agent.Event) bool {
		if err := enc.Encode(e); err != nil {
			return false
		}
		flusher.Flush()

		// Store traces for reload
		if e.Type == "token" {
			partialAnswer.WriteString(e.Content)
		} else {
			turnEvents = append(turnEvents, e)
			s.logAssessmentAgentEvent(sessionID, agentID, promptTurn, e)
		}
		return true
	})

	if err != nil {
		// Save whatever was generated so far before returning!
		partialText := partialAnswer.String()
		if partialText == "" {
			partialText = "*(Agent run was interrupted or failed)*"
		}
		completed := append(savedHistory, llm.Message{Role: "assistant", Content: partialText})

		s.mu.Lock()
		sess := s.getSessionLocked(sessionID)
		s.mu.Unlock()

		sess.Mu.Lock()
		sess.AgentHistories[agentID] = append([]llm.Message(nil), completed...)
		sess.AgentEvents[agentID] = append(sess.AgentEvents[agentID], turnEvents)
		allEvents := sess.AgentEvents[agentID]
		sess.Mu.Unlock()

		s.persistAgentWithEvents(sessionID, agentID, active, title, completed, allEvents)
		return
	}

	completed := append(savedHistory, llm.Message{Role: "assistant", Content: finalAnswer})

	s.mu.Lock()
	sess := s.getSessionLocked(sessionID)
	s.mu.Unlock()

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
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			if !isAllowedOrigin(origin) {
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			} else {
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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

func isAllowedOrigin(origin string) bool {
	origin = strings.ToLower(strings.TrimSpace(origin))
	if origin == "" || origin == "null" {
		return false
	}
	allowedPrefixes := []string{
		"http://localhost:",
		"http://127.0.0.1:",
		"http://[::1]:",
		"https://localhost:",
		"https://127.0.0.1:",
		"https://[::1]:",
	}
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(origin, prefix) {
			return true
		}
	}
	for _, host := range productionAllowedOrigins() {
		if origin == host {
			return true
		}
	}
	return false
}

func productionAllowedOrigins() []string {
	var out []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		raw = strings.TrimRight(strings.TrimSpace(raw), "/")
		if raw == "" {
			return
		}
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		key := strings.ToLower(raw)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	add(os.Getenv("HYPERHAT_APP_URL"))
	add(os.Getenv("HYPERHAT_URL"))
	add(os.Getenv("STUDIO_PUBLIC_URL"))
	for _, part := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		add(part)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	return util.FirstNonEmpty(values...)
}

func publicDefaultConfig() llm.Config {
	cfg := llm.DefaultConfig()
	cfg.APIKey = ""
	return cfg
}
