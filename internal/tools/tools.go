package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"spinui/internal/skills"
)

// Result is returned after running a tool.
type Result struct {
	Output string
	Error  string
	// ExitCode is the shell exit status for command results. It stays 0 for
	// tools that don't run a process, and lets the UI tell a command that
	// merely printed to stderr apart from one that actually failed.
	ExitCode int
	// Images are pictures for the model to look at (view_image).
	Images []Image
	// Shots are screenshots saved for the UI to show (check_page).
	Shots []Shot
	// Problems are what a page check found, for the UI to list (check_page).
	Problems []PageProblem
}

// Shot is a screenshot saved in the session's uploads folder; the IDE serves
// it by file name.
type Shot struct {
	Label string `json:"label"` // e.g. "desktop" or "phone"
	File  string `json:"file"`
	Page  string `json:"page,omitempty"` // which page, in a check of several
}

// Tool is one capability the agent can invoke.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	Execute     func(args map[string]any) Result
	// ExecuteContext, when set, is what an agent run calls instead of
	// Execute. It gets the run's context, so stopping the run stops the
	// tool's work, such as a command it is running.
	ExecuteContext func(ctx context.Context, args map[string]any) Result
	// NeedsApproval, when set, says whether a call must wait for the user's
	// yes, and Describe what to show them: a short title and the details.
	// Tools that change SpinUI's own settings use these (internal/manage).
	NeedsApproval func(args map[string]any) bool
	Describe      func(args map[string]any) (title, detail string)
	// ApprovalLabel names what such a call touches, for the approval card:
	// "SpinUI settings", or ExternalFilesLabel for files outside the project.
	ApprovalLabel string
}

// Add registers more tools, from packages that tools can't import.
func (r *Registry) Add(ts ...Tool) {
	for _, t := range ts {
		r.register(t)
	}
}

// NeedsApproval reports whether this call of a registered tool must wait
// for the user's yes, by the tool's own rule.
func (r *Registry) NeedsApproval(name, argsJSON string) bool {
	t, ok := r.Get(name)
	if !ok || t.NeedsApproval == nil {
		return false
	}
	return t.NeedsApproval(parseArgs(argsJSON))
}

// Describe returns what an approval prompt shows for this call.
func (r *Registry) Describe(name, argsJSON string) (title, detail string) {
	t, ok := r.Get(name)
	if !ok || t.Describe == nil {
		return name, argsJSON
	}
	return t.Describe(parseArgs(argsJSON))
}

// ApprovalLabel returns what a tool that asks for approval touches, for the
// approval card ("" when the tool doesn't say).
func (r *Registry) ApprovalLabel(name string) string {
	if t, ok := r.Get(name); ok {
		return t.ApprovalLabel
	}
	return ""
}

func parseArgs(argsJSON string) map[string]any {
	var args map[string]any
	_ = json.Unmarshal([]byte(argsJSON), &args)
	if args == nil {
		args = map[string]any{}
	}
	return args
}

// Registry holds all available tools.
type Registry struct {
	workspace       *Workspace
	tools           map[string]Tool
	runProjectNames map[string]string
	activeProject   string
	activeAgent     string
	git             *GitService
	undo            *UndoService
	llm             LLMSynthesizer // optional, for the explore tool's synthesis
	previewLogs     PreviewLogsFunc
	previewRestart  PreviewRestartFunc
	loaded          *loadedServers // MCP servers loaded with load_tools
	mu              sync.Mutex
}

// SetActiveProject records the project the user has open in the UI.
func (r *Registry) SetActiveProject(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.activeProject = sanitizeProjectFolderName(strings.TrimSpace(name))
}

// SetActiveAgent records the current agent ID.
func (r *Registry) SetActiveAgent(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.activeAgent = strings.TrimSpace(id)
}

// ActiveAgent returns the current active agent ID.
func (r *Registry) ActiveAgent() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.activeAgent
}

// ReloadMounts refreshes the workspace's view of opened local folders. The
// registry is cached per session, but folders are opened via a separate
// request that writes .mounts.json; without this the cached registry would
// never see a folder opened after it was first created.
//
// Locking note: r.mu is intentionally not held here because
// r.workspace.ReloadMounts() uses its own mountsMu for synchronisation, and
// the caller (the HTTP handler) already serialises at the session level.
func (r *Registry) ReloadMounts() error {
	return r.workspace.ReloadMounts()
}

// IsMounted reports whether a project name is an opened local folder.
func (r *Registry) IsMounted(name string) bool {
	return r.workspace.IsMounted(name)
}

// Git returns the git service for this registry.
func (r *Registry) Git() *GitService { return r.git }

// NewRegistry creates tools scoped to one session workspace.
func NewRegistry(sessionID string) (*Registry, error) {
	ws, err := NewWorkspace(sessionID)
	if err != nil {
		return nil, err
	}
	r := &Registry{
		workspace:       ws,
		tools:           make(map[string]Tool),
		runProjectNames: make(map[string]string),
		git:             NewGitService(ws.Root),
		undo:            NewUndoService(ws.Root),
		loaded:          &loadedServers{},
	}
	r.registerBuiltins()
	return r, nil
}

// ForRun makes a registry for one agent run. It shares this one's workspace,
// git service and preview logs, and has its own active project, agent, model
// client and tools, so runs in different agent tabs at the same time don't
// change each other's. undo is the agent tab's own undo stack; nil makes a
// new one. Tools added with Add (from other packages) aren't copied: add
// them to the run's registry.
func (r *Registry) ForRun(undo *UndoService) *Registry {
	r.mu.Lock()
	run := &Registry{
		workspace:       r.workspace,
		tools:           make(map[string]Tool),
		runProjectNames: make(map[string]string),
		activeProject:   r.activeProject,
		activeAgent:     r.activeAgent,
		git:             r.git,
		undo:            undo,
		llm:             r.llm,
		previewLogs:     r.previewLogs,
		loaded:          r.loaded,
	}
	r.mu.Unlock()
	if run.undo == nil {
		run.undo = NewUndoService(r.workspace.Root)
	}
	run.registerBuiltins()
	return run
}

// NewUndo makes an undo stack for this registry's workspace, for ForRun.
func (r *Registry) NewUndo() *UndoService {
	return NewUndoService(r.workspace.Root)
}

func (r *Registry) registerBuiltins() {
	ws := r.workspace
	r.register(r.listProjectsTool())
	r.register(r.readFileTool())
	r.register(r.writeFileTool())
	r.register(r.appendFileTool())
	r.register(r.editFileTool())
	r.register(r.deleteFileTool())
	r.register(r.deleteDirTool())
	r.register(r.listDirTool())
	r.register(r.renameProjectTool())
	r.register(r.grepFilesTool())
	r.register(r.runCommandTool())

	// Always registered; Definitions offers it only while a Tavily key is set,
	// so adding the key in Settings turns web search on without a restart.
	r.register(r.webSearchTool())
	r.register(r.useSkillTool())

	r.register(r.fetchURLTool())
	r.register(r.importFileTool())
	r.register(r.readExternalFileTool())
	r.register(r.viewImageTool())
	r.register(r.lintCodeTool())
	r.register(r.diffFilesTool())
	r.register(r.readDevLogsTool())
	r.register(r.restartPreviewTool())
	r.register(r.checkPageTool())
	r.register(r.lookAtSiteTool())
	r.register(r.cloneSiteTool())
	r.register(r.takeDesignTool())
	r.register(r.compareDesignTool())
	r.register(r.managePlanTool())
	r.register(r.projectBrainTool())
	r.register(r.rememberTool())
	r.register(r.recallTool())
	r.register(r.askUserTool())
	r.register(r.loadToolsTool())
	r.register(r.fanOutTool())
	r.register(r.exploreTool())
	r.register(r.git.GitTool(ws))
	r.register(r.undo.UndoTool(ws))
	r.register(r.DesignTool())
}

// WorkspaceRoot returns the relative workspace path.
func (r *Registry) WorkspaceRoot() string {
	return r.workspace.Root
}

// SnapshotBeforeWrite saves undo state before a file mutation.
func (r *Registry) SnapshotBeforeWrite(path string) {
	r.undo.Snapshot(r.workspace, path)
}

// mapProjectPath resolves the project folder for a workspace-relative file path.
// It reads and mutates the shared activeProject / runProjectNames state, so the
// whole body runs under r.mu. Everything it calls (workspace.*) uses its own
// locking, so there is no re-entrancy on r.mu.
func (r *Registry) mapProjectPath(path string) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, rest, ok := splitProjectRel(path)
	if !ok {
		if r.activeProject != "" {
			return joinProjectPath(r.activeProject, path), fmt.Sprintf(" (wrote to active project %s)", r.activeProject), nil
		}
		return "", "", fmt.Errorf("files cannot be written directly to the workspace root. Please include a project folder name in the path, e.g. 'my-app/%s'", path)
	}

	if actual, exists := r.runProjectNames[project]; exists {
		return joinProjectPath(actual, rest), "", nil
	}

	full := joinProjectPath(project, rest)
	if abs, err := r.workspace.Resolve(full); err == nil {
		if _, err := os.Stat(abs); err == nil {
			r.runProjectNames[project] = project
			return path, "", nil
		}
	}

	if r.workspace.ProjectExists(project) {
		r.runProjectNames[project] = project
		return path, "", nil
	}

	// New top-level folder: if user has an active project open, steer writes there
	// unless the agent explicitly chose a different existing mapped name.
	if r.activeProject != "" && project != r.activeProject && r.workspace.ProjectExists(r.activeProject) {
		r.runProjectNames[project] = r.activeProject
		return joinProjectPath(r.activeProject, rest),
			fmt.Sprintf(" (wrote to active project %s instead of new folder %s)", r.activeProject, project), nil
	}

	r.runProjectNames[project] = project
	return path, "", nil
}

// ProjectAbsPath returns the absolute path for a project name.
func (r *Registry) ProjectAbsPath(project string) (string, error) {
	return r.workspace.Resolve(project)
}

func (r *Registry) register(t Tool) {
	r.tools[t.Name] = t
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Definitions returns tool schemas for the LLM, sorted by name. The order
// has to stay the same from one request to the next: providers cache a
// prompt by its start, and the tools come first, so a shuffled list (a Go
// map's order) made every new message miss the cache.
func (r *Registry) Definitions() []map[string]any {
	active := r.ActiveProjectName()
	r.mu.Lock()
	canRestartPreview := r.previewRestart != nil
	r.mu.Unlock()
	ready, waiting := r.splitExternal()
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	defs := make([]map[string]any, 0, len(r.tools))
	for _, name := range names {
		t := r.tools[name]
		if t.Name == "list_projects" && active != "" {
			continue
		}
		if t.Name == "web_search" && !WebSearchConfigured() {
			continue
		}
		// Only the browser IDE runs preview servers (SetPreviewRestart).
		if t.Name == "restart_preview" && !canRestartPreview {
			continue
		}
		if t.Name == "use_skill" && len(skills.Discover(r.activeProjectAbs())) == 0 {
			continue
		}
		if t.Name == loadToolsName && len(waiting) == 0 {
			continue
		}
		desc := t.Description
		if t.Name == loadToolsName {
			desc = waitingDescription(waiting)
		}
		if t.Name == "list_dir" && active != "" {
			desc = fmt.Sprintf("List files inside the open project %q only. Other projects in the workspace are not accessible.", active)
		}
		if t.Name == "grep_files" && active != "" {
			desc = fmt.Sprintf("Search text inside the open project %q. Omit path to search that project; do not search other projects.", active)
		}
		defs = append(defs, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        t.Name,
				"description": desc,
				"parameters":  t.Parameters,
			},
		})
	}
	for _, s := range ready {
		defs = append(defs, s.defs...)
	}
	return defs
}

// Run executes a tool by name with JSON argument string.
func (r *Registry) Run(name, argsJSON string) Result {
	return r.RunContext(context.Background(), name, argsJSON)
}

// RunContext is Run for an agent run: when ctx is done, tools that take
// a while (run_command) stop instead of finishing first.
func (r *Registry) RunContext(ctx context.Context, name, argsJSON string) Result {
	if e := externalTools(); e != nil && e.Handles(name) {
		if c, ok := e.(ContextCaller); ok {
			return c.CallContext(ctx, name, argsJSON)
		}
		return e.Call(name, argsJSON)
	}
	t, ok := r.Get(name)
	if !ok {
		return Result{Error: fmt.Sprintf("unknown tool: %s. There is no tool by that name: use only the tools you were given (for files: write_file, read_file, edit_file, list_dir; for shell commands: run_command)", name)}
	}

	var args map[string]any
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return Result{Error: fmt.Sprintf("invalid arguments: %v", err)}
		}
	}
	if args == nil {
		args = map[string]any{}
	}

	if t.ExecuteContext != nil {
		return t.ExecuteContext(ctx, args)
	}
	return t.Execute(args)
}

func (r *Registry) listProjectsTool() Tool {
	return Tool{
		Name:        "list_projects",
		Description: "List app projects already generated in the current workspace.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(args map[string]any) Result {
			if active := r.ActiveProjectName(); active != "" {
				note := ""
				if r.workspace.IsMounted(active) {
					note = " (opened local folder)"
				}
				return Result{Output: fmt.Sprintf("[project] %s%s — this is the open project. Work only inside it; other projects are not visible while it is selected.", active, note)}
			}
			entries, err := os.ReadDir(r.workspace.rootAbs)
			if err != nil {
				return Result{Error: err.Error()}
			}
			mounted := r.workspace.MountedProjects()
			names := make([]string, 0, len(entries)+len(mounted))
			for _, name := range mounted {
				names = append(names, fmt.Sprintf("[project] %s (opened folder)", name))
			}
			for _, e := range entries {
				if e.Name() == ".mounts.json" || e.Name() == ".uploads" {
					continue
				}
				prefix := "file"
				if e.IsDir() {
					prefix = "project"
				}
				names = append(names, fmt.Sprintf("[%s] %s", prefix, e.Name()))
			}
			if len(names) == 0 {
				return Result{Output: "No projects yet. Create one with write_file, e.g. my-app/index.html"}
			}
			return Result{Output: strings.Join(names, "\n")}
		},
	}
}

func (r *Registry) readFileTool() Tool {
	return Tool{
		Name:        "read_file",
		Description: "Read a file from a generated app project. Path is relative to the workspace, e.g. todo-app/index.html",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path inside the generated workspace",
				},
			},
			"required": []string{"path"},
		},
		Execute: func(args map[string]any) Result {
			path, ok := args["path"].(string)
			if !ok || path == "" {
				return Result{Error: "path is required"}
			}
			path, err := r.resolveScopedPath(path)
			if err != nil {
				return Result{Error: err.Error()}
			}
			abs, err := r.workspace.Resolve(path)
			if err != nil {
				return Result{Error: err.Error()}
			}
			data, err := os.ReadFile(abs)
			if err != nil {
				return Result{Error: err.Error()}
			}
			return Result{Output: string(data)}
		},
	}
}

func (r *Registry) writeFileTool() Tool {
	return Tool{
		Name:        "write_file",
		Description: "Create or update a file in a generated app project. Always use a project folder, e.g. my-app/index.html. Keep content under 6000 characters: your reply has an output limit, and a call cut off by it leaves the file half-written. For a longer file, write the first part here, ending at a clean break, then add the rest with append_file, one part per reply.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path, e.g. portfolio-site/index.html",
				},
				"content": map[string]any{
					"type":        "string",
					"description": "File content",
				},
			},
			"required": []string{"path", "content"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			content, _ := args["content"].(string)
			r.SnapshotBeforeWrite(path)
			return r.WriteFileAuto(path, content)
		},
	}
}

func (r *Registry) appendFileTool() Tool {
	return Tool{
		Name:        "append_file",
		Description: "Append content to an existing file, or create it if missing. Use it to write a long file in parts after write_file, one part per reply. Keep content under 6000 characters: your reply has an output limit, and a call cut off by it leaves the file half-written.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path, e.g. my-app/styles.css",
				},
				"content": map[string]any{
					"type":        "string",
					"description": "Content to append",
				},
			},
			"required": []string{"path", "content"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			content, _ := args["content"].(string)
			r.SnapshotBeforeWrite(path)
			return r.AppendFileAuto(path, content)
		},
	}
}

// ReadFile returns workspace file content if it exists.
func (r *Registry) ReadFile(path string) (string, bool) {
	abs, err := r.workspace.Resolve(path)
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func (r *Registry) deleteFileTool() Tool {
	return Tool{
		Name:        "delete_file",
		Description: "Delete a file from a generated app project.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path to delete, e.g. my-app/old-page.html",
				},
			},
			"required": []string{"path"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			if path == "" {
				return Result{Error: "path is required"}
			}
			scoped, abs, err := r.resolveDeletePath(path)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot delete %s: %v", path, err)}
			}
			r.SnapshotBeforeWrite(scoped)
			info, err := os.Stat(abs)
			if err != nil {
				return Result{Error: fmt.Sprintf("%s not found", path)}
			}
			if info.IsDir() {
				return Result{Error: fmt.Sprintf("%s is a directory; use delete_dir instead", path)}
			}
			if err := os.Remove(abs); err != nil {
				return Result{Error: fmt.Sprintf("cannot delete %s: %v", path, err)}
			}
			return Result{Output: fmt.Sprintf("Deleted %s", path)}
		},
	}
}

func (r *Registry) deleteDirTool() Tool {
	return Tool{
		Name:        "delete_dir",
		Description: "Delete a folder and everything inside it from the workspace.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative directory path to delete, e.g. my-app/old-feature",
				},
			},
			"required": []string{"path"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			if path == "" {
				return Result{Error: "path is required"}
			}
			scoped, abs, err := r.resolveDeletePath(path)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot delete %s: %v", path, err)}
			}
			r.SnapshotBeforeWrite(scoped)
			info, err := os.Stat(abs)
			if err != nil {
				return Result{Error: fmt.Sprintf("%s not found", path)}
			}
			if !info.IsDir() {
				return Result{Error: fmt.Sprintf("%s is a file; use delete_file instead", path)}
			}
			if err := os.RemoveAll(abs); err != nil {
				return Result{Error: fmt.Sprintf("cannot delete %s: %v", path, err)}
			}
			return Result{Output: fmt.Sprintf("Deleted directory %s", path)}
		},
	}
}
func (r *Registry) listDirTool() Tool {
	return Tool{
		Name:        "list_dir",
		Description: "List files and folders inside the generated workspace or a project folder.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative directory path (default: workspace root)",
				},
			},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			path, err := r.scopedDirPath(path)
			if err != nil {
				return Result{Error: err.Error()}
			}
			abs, err := r.workspace.Resolve(path)
			if err != nil {
				return Result{Error: err.Error()}
			}
			entries, err := os.ReadDir(abs)
			if err != nil {
				return Result{Error: err.Error()}
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if e.Name() == ".mounts.json" || e.Name() == ".uploads" {
					continue
				}
				prefix := "file"
				if e.IsDir() {
					prefix = "dir"
				}
				names = append(names, fmt.Sprintf("[%s] %s", prefix, e.Name()))
			}
			return Result{Output: strings.Join(names, "\n")}
		},
	}
}

func (r *Registry) renameProjectTool() Tool {
	return Tool{
		Name:        "rename_project",
		Description: "Rename an existing top-level project folder. Use when the user wants to rename an app — do NOT recreate all files in a new folder.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"from": map[string]any{
					"type":        "string",
					"description": "Current project folder name, e.g. quiz-app",
				},
				"to": map[string]any{
					"type":        "string",
					"description": "New project folder name, e.g. qtest",
				},
			},
			"required": []string{"from", "to"},
		},
		Execute: func(args map[string]any) Result {
			from, _ := args["from"].(string)
			to, _ := args["to"].(string)
			from = sanitizeProjectFolderName(from)
			to = sanitizeProjectFolderName(to)
			if from == "" || to == "" {
				return Result{Error: "from and to are required"}
			}
			if err := r.workspace.RenameProject(from, to); err != nil {
				return Result{Error: err.Error()}
			}
			r.mu.Lock()
			for key, actual := range r.runProjectNames {
				if actual == from {
					r.runProjectNames[key] = to
				}
			}
			r.runProjectNames[from] = to
			r.mu.Unlock()
			return Result{Output: fmt.Sprintf("Renamed project %s to %s", from, to)}
		},
	}
}

func (r *Registry) grepFilesTool() Tool {
	return Tool{
		Name:        "grep_files",
		Description: "Search for text or regex patterns in project files. Use to find references before renaming or refactoring.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern": map[string]any{
					"type":        "string",
					"description": "Text or regex pattern to search for",
				},
				"regex": map[string]any{
					"type":        "boolean",
					"description": "When true, treat pattern as a Go regular expression",
				},
				"ignore_case": map[string]any{
					"type":        "boolean",
					"description": "When true, match case-insensitively",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Optional project folder or subpath to limit search, e.g. quiz-app or quiz-app/js",
				},
			},
			"required": []string{"pattern"},
		},
		Execute: func(args map[string]any) Result {
			pattern, _ := args["pattern"].(string)
			subPath, _ := args["path"].(string)
			useRegex, _ := args["regex"].(bool)
			ignoreCase, _ := args["ignore_case"].(bool)
			pattern = strings.TrimSpace(pattern)
			if pattern == "" {
				return Result{Error: "pattern is required"}
			}

			matchesLine, err := compileGrepMatcher(pattern, useRegex, ignoreCase)
			if err != nil {
				return Result{Error: err.Error()}
			}

			scopedPath, scopeErr := r.scopedDirPath(subPath)
			if scopeErr != nil {
				return Result{Error: scopeErr.Error()}
			}
			root, err := r.workspace.Resolve(scopedPath)
			if err != nil {
				return Result{Error: err.Error()}
			}

			const maxMatches = 80
			matches := make([]string, 0, 16)
			err = filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if info.IsDir() {
					if info.Name() == ".uploads" {
						return filepath.SkipDir
					}
					return nil
				}
				if len(matches) >= maxMatches {
					return filepath.SkipAll
				}
				if !isSearchableFile(path) {
					return nil
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return nil
				}
				rel, err := r.workspace.RelForAbs(path)
				if err != nil {
					return nil
				}
				for i, line := range strings.Split(string(data), "\n") {
					if matchesLine(line) {
						matches = append(matches, fmt.Sprintf("%s:%d:%s", rel, i+1, strings.TrimSpace(line)))
						if len(matches) >= maxMatches {
							return filepath.SkipAll
						}
					}
				}
				return nil
			})
			if err != nil && err != filepath.SkipAll {
				return Result{Error: err.Error()}
			}
			if len(matches) == 0 {
				return Result{Output: fmt.Sprintf("No matches for %q", pattern)}
			}
			out := strings.Join(matches, "\n")
			if len(matches) >= maxMatches {
				out += fmt.Sprintf("\n… truncated after %d matches", maxMatches)
			}
			return Result{Output: out}
		},
	}
}

func isSearchableFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".html", ".htm", ".css", ".js", ".mjs", ".json", ".md", ".txt", ".svg", ".yaml", ".yml", ".go", ".ts", ".tsx", ".jsx":
		return true
	default:
		return ext == ""
	}
}

func (r *Registry) runCommandTool() Tool {
	return Tool{
		Name: "run_command",
		Description: "Run build/test/install/shell commands (go, npm, python, pip, cargo, make, cat, grep, ls, etc) inside a project. " +
			"Ordinary shell works: pipes, && and ;, loops, if/test, $(…), and common tools. " +
			"A command that reaches outside the project, runs inline code (node -e, python -c), or uses a program SpinUI doesn't know " +
			"waits for the user's OK. sudo, shutting the computer down, and deleting the whole project or home folder are always refused. " +
			"Prefer cwd over leading cd when working in a project; cwd defaults to the user's open project.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "Shell command to run, e.g. go build ./... or npm test",
				},
				"cwd": map[string]any{
					"type":        "string",
					"description": "Optional project folder to run in, relative to workspace, e.g. go-project. Defaults to the open project.",
				},
			},
			"required": []string{"command"},
		},
		Execute: func(args map[string]any) Result {
			return r.runCommand(context.Background(), args)
		},
		ExecuteContext: r.runCommand,
	}
}

// runCommand is run_command: it runs until done or until ctx (the agent
// run) is stopped.
func (r *Registry) runCommand(ctx context.Context, args map[string]any) Result {
	command, _ := args["command"].(string)
	cwd, _ := args["cwd"].(string)
	res := runShellCommand(ctx, r.workspace, command, cwd, r.ActiveProjectName(), false)
	if res.Error == "" && res.ExitCode == 0 {
		r.captureCommands(command, cwd)
	}
	return res
}

// ProjectForPath returns the project a file tool's path lands in, routed the
// way mapProjectPath routes writes: "name/rest" belongs to project name when
// that is one of the workspace's projects (or a name this run already mapped,
// or a new folder when no project is open); any other path, such as a bare
// "note.txt" in the terminal UI, belongs to the active project.
func (r *Registry) ProjectForPath(path string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if project, _, ok := splitProjectRel(path); ok {
		if actual, exists := r.runProjectNames[project]; exists {
			return actual
		}
		if r.activeProject == "" || r.workspace.ProjectExists(project) {
			return project
		}
	}
	return r.activeProject
}

// ActiveProjectName returns the currently active project.
func (r *Registry) ActiveProjectName() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.activeProject
}

// RunShellCommand executes a shell command in the given relative cwd and active
// project. It backs the interactive terminal pane, so it asks tools for
// coloured output; the agent-facing shell tool stays plain.
func (r *Registry) RunShellCommand(command, cwd string) Result {
	return runShellCommand(context.Background(), r.workspace, command, cwd, r.ActiveProjectName(), true)
}

// ImageTool returns a tool that lets the agent list available uploaded images.
func (r *Registry) ImageTool(sessionID string) Tool {
	return Tool{
		Name:        "list_images",
		Description: "List uploaded images available for vision-based analysis. Use before referencing images in a request.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(args map[string]any) Result {
			entries, err := os.ReadDir(filepath.Join(r.workspace.rootAbs, ".uploads"))
			if err != nil {
				return Result{Output: "No images uploaded yet. Use the image upload button in the UI to add images."}
			}
			var names []string
			for _, e := range entries {
				if !e.IsDir() {
					names = append(names, e.Name())
				}
			}
			if len(names) == 0 {
				return Result{Output: "No images uploaded yet."}
			}
			return Result{Output: fmt.Sprintf("Uploaded images:\n%s", strings.Join(names, "\n"))}
		},
	}
}
