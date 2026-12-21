package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinui/internal/tools"
)

const (
	devServerStartTimeout = 90 * time.Second
	devServerIdleTimeout  = 45 * time.Minute
)

type devServerState string

const (
	devServerStarting devServerState = "starting"
	devServerReady    devServerState = "ready"
	devServerFailed   devServerState = "failed"
	devServerStopped  devServerState = "stopped"
)

type devServerEntry struct {
	sessionID string
	project   string
	root      string
	port      int
	// adoptsPort marks a server we could not assign a port to, whose real port
	// is learned from the URL it prints on startup.
	adoptsPort bool
	state      devServerState
	err        string
	// install names the packages a server that stopped needs installed
	// first ("python" or "node"), which the Preview offers to
	// (package_setup.go).
	install    string
	cmd        *exec.Cmd
	httpServer *http.Server
	cancel     context.CancelFunc
	lastUsed   time.Time
	startedAt  time.Time
	logs       []devServerLogLine
	logSeq     int64
	mu         sync.Mutex

	// studioOrigin is the SpinUI origin a static preview origin's pages,
	// and a dev server's pages in the frame, report their errors and routes
	// to (see preview_bridge.go).
	studioOrigin string

	// frameCookies is the Cookie header the preview frame last sent the
	// app through the frame proxy, so a picture of one of its pages is taken
	// signed in as the frame is (preview_shot.go). Kept in memory only.
	frameCookies string

	// frameProxy serves a dev server's app to the preview frame, without
	// the headers that stop it being framed (preview_proxy.go).
	frameProxy *http.Server
	framePort  int

	// static marks a static preview origin: SpinUI serving the project's
	// files on a port of its own, not a server the project runs.
	static bool
}

// outgrown reports whether e is a static preview origin for a project that
// is no longer a static site: an app that needs a server of its own, such as
// a Vite app once npm install has added Vite. Its pages only say the app
// needs a live server, so it isn't the project's preview any more.
func (e *devServerEntry) outgrown() bool {
	if !e.static {
		return false
	}
	switch detectPreviewMode(e.sessionID, e.project).Mode {
	case PreviewModeStatic, PreviewModeStaticBuild:
		return false
	}
	return true
}

type devServerBroker struct {
	mu      sync.Mutex
	entries map[string]*devServerEntry
}

func newDevServerBroker() *devServerBroker {
	b := &devServerBroker{entries: make(map[string]*devServerEntry)}
	go b.reapIdle()
	return b
}

func devServerKey(sessionID, project string) string {
	return sessionID + "\x00" + project
}

func (b *devServerBroker) get(sessionID, project string) *devServerEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.entries[devServerKey(sessionID, project)]
}

func (b *devServerBroker) stop(sessionID, project string) {
	key := devServerKey(sessionID, project)
	b.mu.Lock()
	entry, ok := b.entries[key]
	if ok {
		delete(b.entries, key)
	}
	b.mu.Unlock()
	if ok {
		entry.shutdown()
	}
}

func (b *devServerBroker) stopAll() {
	b.mu.Lock()
	entries := b.entries
	b.entries = make(map[string]*devServerEntry)
	b.mu.Unlock()
	for _, entry := range entries {
		entry.shutdown()
	}
}

func (e *devServerEntry) shutdown() {
	e.mu.Lock()
	cancel := e.cancel
	cmd := e.cmd
	port := e.port
	srv := e.httpServer
	e.httpServer = nil
	proxy := e.frameProxy
	e.frameProxy = nil
	e.framePort = 0
	e.state = devServerStopped
	e.mu.Unlock()

	if srv != nil {
		_ = srv.Close()
	}
	if proxy != nil {
		_ = proxy.Close()
	}
	// Kill the whole tree first. cmd.exe / sh is only a wrapper — Process.Kill
	// or cancelling CommandContext would stop that wrapper and leave node/python
	// holding the port, while the Ports panel already dropped the row.
	if cmd != nil && cmd.Process != nil {
		_ = tools.KillProcessTreeByPID(cmd.Process.Pid)
	}
	if cancel != nil {
		cancel()
	}
	if pid := pidHoldingPort(port); pid > 0 && pid != os.Getpid() {
		_ = tools.KillProcessTreeByPID(pid)
	}
	invalidateDetectedPorts()
}

func (e *devServerEntry) snapshot() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]any{
		"state":   string(e.state),
		"port":    e.port,
		"project": e.project,
	}
	if !e.startedAt.IsZero() {
		out["startedAt"] = e.startedAt.UTC().Format(time.RFC3339)
	}
	if e.port > 0 && e.state == devServerReady {
		out["url"] = fmt.Sprintf("http://127.0.0.1:%d/", e.port)
		// A server SpinUI started (not a static origin, which is SpinUI's
		// own and can be framed) is framed through the proxy.
		if e.cmd != nil && e.httpServer == nil {
			if port, err := e.startFrameProxyLocked(); err == nil {
				out["frameUrl"] = fmt.Sprintf("http://127.0.0.1:%d/", port)
				out["framePort"] = port
			}
		}
	}
	if e.err != "" {
		out["error"] = e.err
	}
	if e.install != "" && e.state == devServerFailed {
		out["install"] = e.install
	}
	return out
}

// livePort reports the port the server is currently expected on.
func (e *devServerEntry) livePort() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.port
}

// adoptPort records the port a server announced for itself. Only servers we
// could not assign a port to are allowed to move, so a framework logging its
// default cannot pull the preview away from the port we pinned.
func (e *devServerEntry) adoptPort(port int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.adoptsPort || port <= 0 || port == e.port {
		return false
	}
	e.port = port
	return true
}

func (e *devServerEntry) touch() {
	e.mu.Lock()
	e.lastUsed = time.Now()
	e.mu.Unlock()
}

func (b *devServerBroker) reapIdle() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		var stale []string
		b.mu.Lock()
		for key, entry := range b.entries {
			entry.mu.Lock()
			idle := now.Sub(entry.lastUsed) > devServerIdleTimeout
			state := entry.state
			entry.mu.Unlock()
			if idle && (state == devServerReady || state == devServerFailed) {
				stale = append(stale, key)
			}
		}
		b.mu.Unlock()
		for _, key := range stale {
			parts := strings.SplitN(key, "\x00", 2)
			if len(parts) == 2 {
				b.stop(parts[0], parts[1])
			}
		}
	}
}

func (s *Server) handleDevServer(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handleDevServerStart(w, r)
	case http.MethodGet:
		s.handleDevServerStatus(w, r)
	case http.MethodDelete:
		s.handleDevServerStop(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleDevServerStart(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	status, body := s.startPreview(sessionID, project, studioOriginOf(r), r.URL.Query().Get("static") == "1")
	writeJSON(w, status, body)
}

// startPreview starts a project's preview, as the Preview's request does: a
// static preview origin for a static site, otherwise its app's dev server,
// unless staticOnly. A preview that's running is kept. It returns the
// status and body of the Preview's request.
func (s *Server) startPreview(sessionID, project, studioOrigin string, staticOnly bool) (int, any) {
	if existing := s.devServers.get(sessionID, project); existing != nil {
		if !existing.outgrown() && !existing.hasFailed() {
			existing.touch()
			existing.setStudioOrigin(studioOrigin)
			return http.StatusOK, existing.snapshot()
		}
		// Start it again: a server that failed is retried, and a project
		// that was a static site when its preview started, and is an app
		// with a server of its own now, starts that instead.
		s.devServers.stop(sessionID, project)
	}

	root, err := projectRoot(sessionID, project)
	if err != nil {
		return http.StatusBadRequest, map[string]string{"error": err.Error()}
	}

	plan := detectPreviewModeAtRoot(sessionID, project, root)
	if plan.Mode == PreviewModeStatic || plan.Mode == PreviewModeStaticBuild {
		return s.startStaticPreviewOrigin(sessionID, project, plan, studioOrigin)
	}
	if staticOnly {
		// The caller only wants an isolated static origin; never fall through
		// to installing dependencies and starting a dev server.
		return http.StatusConflict, map[string]string{"error": "not a static project"}
	}
	// A worktree is set up before its app runs, as other coding agents set
	// theirs up (worktree_setup.go): the ignored files its .worktreeinclude
	// lists come from the main checkout, and its packages go into it. The
	// Preview installs them when the reply says "setup", saying so.
	worktree := mainCheckout(root) != ""
	if worktree {
		if _, err := copyWorktreeIncludes(root); err != nil {
			log.Printf("preview: %s: %v", project, err)
		}
	}
	if plan.Mode == PreviewModePyDev && worktree && ownPythonEnv(root) == "" && pythonDependencyFile(root) != "" {
		return http.StatusBadRequest, map[string]string{
			"error":   "This worktree's packages aren't installed: a worktree gets its own, in a .venv of its own.",
			"install": "python",
			"setup":   pythonSetupMessage(root),
		}
	}
	if plan.Mode == PreviewModeGoDev || plan.Mode == PreviewModePyDev {
		port, err := allocateLocalPort()
		if err != nil {
			return http.StatusInternalServerError, map[string]string{"error": err.Error()}
		}
		ctx, cancel := context.WithCancel(context.Background())
		entry := &devServerEntry{
			sessionID:    sessionID,
			project:      project,
			root:         root,
			port:         port,
			state:        devServerStarting,
			cancel:       cancel,
			lastUsed:     time.Now(),
			studioOrigin: studioOrigin,
		}
		key := devServerKey(sessionID, project)
		s.devServers.mu.Lock()
		s.devServers.entries[key] = entry
		s.devServers.mu.Unlock()

		command := buildGoDevCommand(entry.port)
		if plan.Mode == PreviewModePyDev {
			command = buildPythonDevCommand(root, plan.Framework, plan.DevEntry, entry.port)
			// A plain script picks its own port (Flask's 5000, and so on). We
			// cannot dictate one, so the port is learned from its output.
			entry.adoptsPort = !pythonCommandPinsPort(plan.Framework)
		}
		go s.runDevServerCommand(ctx, entry, command, plan.Framework)
		return http.StatusAccepted, entry.snapshot()
	}

	if !hasNodeModules(root) {
		reply := map[string]string{"error": nodeMissingMessage(root, ""), "install": "node"}
		if worktree {
			reply["error"] = "This worktree's packages aren't installed: a worktree gets its own node_modules."
			reply["setup"] = nodeSetupMessage(root)
		}
		return http.StatusBadRequest, reply
	}

	devScript := plan.DevScript
	if devScript == "" {
		var scriptErr error
		devScript, scriptErr = projectDevScript(root)
		if scriptErr != nil {
			return http.StatusBadRequest, map[string]string{"error": scriptErr.Error()}
		}
	}

	port, err := allocateLocalPort()
	if err != nil {
		return http.StatusInternalServerError, map[string]string{"error": err.Error()}
	}

	ctx, cancel := context.WithCancel(context.Background())
	entry := &devServerEntry{
		sessionID:    sessionID,
		project:      project,
		root:         root,
		port:         port,
		state:        devServerStarting,
		cancel:       cancel,
		lastUsed:     time.Now(),
		studioOrigin: studioOrigin,
	}

	key := devServerKey(sessionID, project)
	s.devServers.mu.Lock()
	s.devServers.entries[key] = entry
	s.devServers.mu.Unlock()

	command := buildNPMDevCommand(devScript, plan.Framework, port)
	go s.runDevServerCommand(ctx, entry, command, plan.Framework)

	return http.StatusAccepted, entry.snapshot()
}

func (s *Server) handleDevServerStatus(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	entry := s.devServers.get(sessionID, project)
	if entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"state": "stopped"})
		return
	}
	entry.touch()
	writeJSON(w, http.StatusOK, entry.snapshot())
}

func (s *Server) handleDevServerStop(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	s.devServers.stop(sessionID, project)
	writeJSON(w, http.StatusOK, map[string]string{"state": "stopped"})
}

func (s *Server) runDevServer(ctx context.Context, entry *devServerEntry, devScript string) {
	s.runDevServerCommand(ctx, entry, buildNPMDevCommand(devScript, "", entry.port), "")
}

func buildNPMDevCommand(script, framework string, port int) string {
	base := fmt.Sprintf("npm run %s", script)
	switch framework {
	case "vite", "astro":
		return fmt.Sprintf("%s -- --host 127.0.0.1 --port %d", base, port)
	case "next":
		return fmt.Sprintf("%s -- --hostname 127.0.0.1 -p %d", base, port)
	case "nuxt":
		return fmt.Sprintf("%s -- --host 127.0.0.1 --port %d", base, port)
	case "angular":
		return fmt.Sprintf("%s -- --host 127.0.0.1 --port %d", base, port)
	case "cra":
		// CRA respects PORT env; no extra flags needed.
		return base
	default:
		// Vite is the most common case when framework detection is empty but
		// a bundler script exists — pass host/port in a way Vite accepts and
		// other tools usually ignore.
		if script == "dev" {
			return fmt.Sprintf("%s -- --host 127.0.0.1 --port %d", base, port)
		}
		return base
	}
}

func buildGoDevCommand(port int) string {
	// Many Go HTTP samples read PORT; keep the command simple and portable.
	return "go run ."
}

// pythonCommandPinsPort reports whether we can tell the framework which port to
// listen on. When we cannot, the port has to be read back from its output.
func pythonCommandPinsPort(framework string) bool {
	switch framework {
	case "django", "flask", "fastapi", "asgi":
		return true
	default:
		return false
	}
}

// buildPythonDevCommand builds the launch command for a Python web project.
//
// Each framework has an official runner that accepts a host and port, which is
// what we want: a script calling app.run() would bind whatever port is
// hardcoded in it, and two projects previewing at once would collide. Anything
// unrecognised is run as a plain script and its port read from its output.
func buildPythonDevCommand(root, framework, entry string, port int) string {
	python := quoteCommandArg(pythonExecutable(root))
	module := strings.TrimSuffix(entry, ".py")

	switch framework {
	case "django":
		return fmt.Sprintf("%s manage.py runserver 127.0.0.1:%d --noreload", python, port)
	case "flask":
		return fmt.Sprintf("%s -m flask --app %s run --host 127.0.0.1 --port %d", python, module, port)
	case "fastapi", "asgi":
		return fmt.Sprintf("%s -m uvicorn %s:app --host 127.0.0.1 --port %d", python, module, port)
	default:
		return fmt.Sprintf("%s -u %s", python, quoteCommandArg(entry))
	}
}

// quoteCommandArg quotes a path for the shell only when it needs it, keeping
// simple commands readable in the Output panel.
func quoteCommandArg(arg string) string {
	if !strings.ContainsAny(arg, " \t") {
		return arg
	}
	return `"` + arg + `"`
}

func (s *Server) runDevServerCommand(ctx context.Context, entry *devServerEntry, command, _framework string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = entry.root
	cmd.Env = append(tools.SanitizedEnv(),
		fmt.Sprintf("PORT=%d", entry.port),
		fmt.Sprintf("APP_PORT=%d", entry.port),
		"HOST=127.0.0.1",
		"HOSTNAME=127.0.0.1",
		"BROWSER=none",
		"CI=1",
	)
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		entry.setFailed(err.Error())
		s.devServers.mu.Lock()
		delete(s.devServers.entries, devServerKey(entry.sessionID, entry.project))
		s.devServers.mu.Unlock()
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		entry.setFailed(err.Error())
		s.devServers.mu.Lock()
		delete(s.devServers.entries, devServerKey(entry.sessionID, entry.project))
		s.devServers.mu.Unlock()
		return
	}

	entry.mu.Lock()
	entry.cmd = cmd
	entry.mu.Unlock()

	if err := cmd.Start(); err != nil {
		// Kept, failed, so the Preview and the agent see why.
		entry.setFailed("The dev server didn't start: " + err.Error())
		return
	}

	entry.mu.Lock()
	entry.startedAt = time.Now()
	entry.mu.Unlock()
	entry.appendLog("system", "$ "+command)

	readyCh := make(chan struct{}, 1)
	// The exit is read once both streams are read to the end (Wait closes
	// them), so a server's last lines, which say why it stopped, are logged.
	var streams sync.WaitGroup
	streams.Add(2)
	go func() { defer streams.Done(); watchDevServerOutput(stdout, entry, "stdout", readyCh) }()
	go func() { defer streams.Done(); watchDevServerOutput(stderr, entry, "stderr", readyCh) }()
	exited := make(chan error, 1)
	go func() {
		streams.Wait()
		exited <- cmd.Wait()
	}()
	go probeDevServerUntilReady(ctx, entry, readyCh)

	exitedEarly := func(err error) {
		if ctx.Err() != nil {
			return
		}
		// A command that only starts the server, and ends, leaves it
		// answering.
		if entry.tryMarkReadyByProbe() {
			return
		}
		// It stopped before it was ready: a crash on start, such as a
		// config error. It's kept, failed, with its output, so the Preview
		// and the agent see why, and starting the preview again retries it.
		failure := startFailure(entry, exitDescription(err))
		if message, kind := missingPackages(entry.root, failure); kind != "" {
			failure = message
			entry.mu.Lock()
			entry.install = kind
			entry.mu.Unlock()
		}
		entry.setFailed(failure)
		entry.cancel()
	}

	startDeadline := time.Now().Add(devServerStartTimeout)
	select {
	case <-readyCh:
		// Its log says it's up, which a server can say before it listens:
		// Django prints its address first, and Python's HTTPServer binds,
		// looks up the host's name (seconds on some machines, more than 20
		// on macOS CI), and only then listens. A page framed in that time
		// stays on an error, so it waits for an answer while the server
		// runs, as long as it gives any server to start. One that never
		// answers on the port is still shown: the frame says what's wrong.
		answered, err, gone := entry.waitUntilAnswering(ctx, exited, time.Until(startDeadline))
		if gone {
			exitedEarly(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		if !answered {
			entry.setReady()
		}
	case err := <-exited:
		exitedEarly(err)
		return
	case <-time.After(devServerStartTimeout):
		if entry.tryMarkReadyByProbe() {
			return
		}
		port := entry.livePort()
		entry.shutdown()
		entry.setFailed(startFailure(entry, fmt.Sprintf("nothing answered on port %d within %s", port, devServerStartTimeout)))
		return
	case <-ctx.Done():
		return
	}

	waitErr := <-exited
	if ctx.Err() != nil {
		return
	}
	if waitErr != nil {
		entry.mu.Lock()
		if entry.state == devServerReady {
			entry.state = devServerFailed
			entry.err = "dev server exited unexpectedly"
		}
		entry.mu.Unlock()
	}
}

func probeDevServerUntilReady(ctx context.Context, entry *devServerEntry, readyCh chan<- struct{}) {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Re-read the port each tick: a server that chose its own port may
			// have moved us onto it since the last probe.
			resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", entry.livePort()))
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode < 500 {
					select {
					case readyCh <- struct{}{}:
					default:
					}
					return
				}
			}
		}
	}
}

// localURLPortPattern matches the address a dev server prints when it starts,
// e.g. "Running on http://127.0.0.1:5000".
var localURLPortPattern = regexp.MustCompile(`https?://(?:127\.0\.0\.1|0\.0\.0\.0|localhost|\[::\]):(\d{2,5})`)

func watchDevServerOutput(r io.Reader, entry *devServerEntry, stream string, readyCh chan<- struct{}) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		entry.appendLog(stream, line)
		lower := strings.ToLower(line)

		// A server that chose its own port tells us which one in its banner.
		if match := localURLPortPattern.FindStringSubmatch(line); match != nil {
			if found, err := strconv.Atoi(match[1]); err == nil {
				entry.adoptPort(found)
			}
		}

		portNeedle := fmt.Sprintf(":%d", entry.livePort())
		// Require the allocated port when possible so we don't mark ready on
		// Vite's default :5173 while the iframe points elsewhere.
		mentionsPort := strings.Contains(line, portNeedle)
		readyHint := strings.Contains(lower, "ready in") ||
			strings.Contains(lower, "started server on") ||
			strings.Contains(lower, "listening on") ||
			strings.Contains(lower, "server running") ||
			(strings.Contains(lower, "local:") && mentionsPort)
		if mentionsPort || readyHint {
			select {
			case readyCh <- struct{}{}:
			default:
			}
		}
		if strings.Contains(lower, "eaddrinuse") {
			select {
			case readyCh <- struct{}{}:
			default:
			}
		}
	}
}

func (e *devServerEntry) setReady() {
	e.mu.Lock()
	e.state = devServerReady
	e.lastUsed = time.Now()
	e.mu.Unlock()
}

// hasFailed reports whether the server failed: it crashed, or never started.
func (e *devServerEntry) hasFailed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state == devServerFailed
}

func exitDescription(err error) string {
	if err == nil {
		return "it exited"
	}
	return err.Error()
}

// ansiEscape matches the terminal colour codes dev servers print.
var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// startFailure says why a dev server stopped before it was ready: how it
// ended, then what it printed from its first error on (Vite's "error when
// starting dev server:" and the reason), without stack frames or npm's own
// lines. The whole output stays in its log.
func startFailure(e *devServerEntry, ended string) string {
	lines, _ := e.logsSince(0)
	var out []string
	for _, line := range lines {
		if line.Stream == "system" {
			continue
		}
		text := strings.TrimSpace(ansiEscape.ReplaceAllString(line.Text, ""))
		switch {
		case text == "", text == "{", text == "}", text == "^",
			strings.HasPrefix(text, "at "),
			strings.HasPrefix(text, "> "),
			strings.HasPrefix(text, "npm error"),
			strings.HasPrefix(text, "npm ERR!"):
			continue
		}
		out = append(out, text)
	}
	// From the first line that mentions an error, else the last lines.
	first := -1
	for i, text := range out {
		if strings.Contains(strings.ToLower(text), "error") {
			first = i
			break
		}
	}
	if first >= 0 {
		out = out[first:]
	} else if len(out) > 5 {
		out = out[len(out)-5:]
	}
	if len(out) > 5 {
		out = out[:5]
	}
	msg := "The dev server stopped before it was ready (" + ended + ")."
	if len(out) > 0 {
		msg += "\n" + strings.Join(out, "\n")
	}
	return msg
}

func (e *devServerEntry) setFailed(msg string) {
	e.mu.Lock()
	e.state = devServerFailed
	e.err = msg
	e.mu.Unlock()
}

// waitUntilAnswering probes the server's port until it answers, and marks it
// ready then, for at most wait. It stops early if the server exits, and
// says so with its exit error, or if ctx ends.
func (e *devServerEntry) waitUntilAnswering(ctx context.Context, exited <-chan error, wait time.Duration) (answered bool, exitErr error, gone bool) {
	client := &http.Client{Timeout: time.Second}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		// Any answer will do, an error page too: it's listening.
		if resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", e.livePort())); err == nil {
			resp.Body.Close()
			e.setReady()
			return true, nil, false
		}
		select {
		case err := <-exited:
			return false, err, true
		case <-deadline.C:
			return false, nil, false
		case <-ctx.Done():
			return false, nil, false
		case <-tick.C:
		}
	}
}

func (e *devServerEntry) tryMarkReadyByProbe() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 5; i++ {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", e.livePort()))
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				e.setReady()
				return true
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func allocateLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func projectDevScript(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return "", fmt.Errorf("package.json not found")
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("invalid package.json")
	}
	if _, ok := pkg.Scripts["dev"]; ok {
		return "dev", nil
	}
	if _, ok := pkg.Scripts["start"]; ok {
		return "start", nil
	}
	return "", fmt.Errorf("no dev or start script in package.json")
}

func hasNextJSAPIRoutes(sessionID, project string) bool {
	// Check for API route directories
	for _, dir := range []string{"pages/api", "src/pages/api", "app/api", "src/app/api"} {
		abs, err := projectFilePath(sessionID, project, dir)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err == nil && info.IsDir() {
			return true
		}
	}
	// Check for Next.js middleware files that also prevent static export
	for _, mw := range []string{"middleware.ts", "middleware.js", "src/middleware.ts", "src/middleware.js"} {
		abs, err := projectFilePath(sessionID, project, mw)
		if err != nil {
			continue
		}
		if _, err := os.Stat(abs); err == nil {
			return true
		}
	}
	return false
}

func nextPreviewError(sessionID, project string) string {
	if hasNextJSAPIRoutes(sessionID, project) {
		return "Next.js app uses API routes — static export is not supported. Use dev preview (npm run dev) or open the local dev URL."
	}
	if _, err := statProjectFile(sessionID, project, ".next/BUILD_ID"); err == nil {
		return "Next.js SSR build found — static preview needs output: 'export', or use dev preview for full SSR."
	}
	return "Next.js project found but out/index.html is missing — set output: 'export' and run npm run build, or use dev preview."
}
