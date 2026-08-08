package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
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
	state     devServerState
	err       string
	cmd       *exec.Cmd
	cancel    context.CancelFunc
	lastUsed  time.Time
	startedAt time.Time
	logs      []devServerLogLine
	logSeq    int64
	mu        sync.Mutex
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
	e.state = devServerStopped
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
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
	}
	if e.err != "" {
		out["error"] = e.err
	}
	return out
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

	if existing := s.devServers.get(sessionID, project); existing != nil {
		existing.touch()
		writeJSON(w, http.StatusOK, existing.snapshot())
		return
	}

	root, err := projectRoot(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	plan := detectPreviewModeAtRoot(sessionID, project, root)
	if plan.Mode == PreviewModeGoDev {
		port, err := allocateLocalPort()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		entry := &devServerEntry{
			sessionID: sessionID,
			project:   project,
			root:      root,
			port:      port,
			state:     devServerStarting,
			cancel:    cancel,
			lastUsed:  time.Now(),
		}
		key := devServerKey(sessionID, project)
		s.devServers.mu.Lock()
		s.devServers.entries[key] = entry
		s.devServers.mu.Unlock()
		go s.runDevServerCommand(ctx, entry, buildGoDevCommand(entry.port), plan.Framework)
		writeJSON(w, http.StatusAccepted, entry.snapshot())
		return
	}

	if _, err := os.Stat(filepath.Join(root, "node_modules")); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "node_modules is missing — run npm install in this project first",
		})
		return
	}

	devScript := plan.DevScript
	if devScript == "" {
		var scriptErr error
		devScript, scriptErr = projectDevScript(root)
		if scriptErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": scriptErr.Error()})
			return
		}
	}

	port, err := allocateLocalPort()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	entry := &devServerEntry{
		sessionID: sessionID,
		project:   project,
		root:      root,
		port:      port,
		state:     devServerStarting,
		cancel:    cancel,
		lastUsed:  time.Now(),
	}

	key := devServerKey(sessionID, project)
	s.devServers.mu.Lock()
	s.devServers.entries[key] = entry
	s.devServers.mu.Unlock()

	command := buildNPMDevCommand(devScript, plan.Framework, port)
	go s.runDevServerCommand(ctx, entry, command, plan.Framework)

	writeJSON(w, http.StatusAccepted, entry.snapshot())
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

func (s *Server) runDevServerCommand(ctx context.Context, entry *devServerEntry, command, _framework string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = entry.root
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("PORT=%d", entry.port),
		fmt.Sprintf("APP_PORT=%d", entry.port),
		"HOST=127.0.0.1",
		"HOSTNAME=127.0.0.1",
		"BROWSER=none",
		"CI=1",
	)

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
		entry.setFailed(err.Error())
		s.devServers.mu.Lock()
		delete(s.devServers.entries, devServerKey(entry.sessionID, entry.project))
		s.devServers.mu.Unlock()
		return
	}

	entry.mu.Lock()
	entry.startedAt = time.Now()
	entry.mu.Unlock()
	entry.appendLog("system", "$ "+command)

	readyCh := make(chan struct{}, 1)
	go watchDevServerOutput(stdout, entry, "stdout", readyCh)
	go watchDevServerOutput(stderr, entry, "stderr", readyCh)
	go probeDevServerUntilReady(ctx, entry.port, readyCh)

	select {
	case <-readyCh:
		if !entry.tryMarkReadyByProbe() {
			// Log suggested readiness but probe missed — still expose the URL;
			// the iframe load will surface a real failure if the port is wrong.
			entry.setReady()
		}
	case <-time.After(devServerStartTimeout):
		if entry.tryMarkReadyByProbe() {
			return
		}
		entry.setFailed("dev server did not become ready in time")
		s.devServers.stop(entry.sessionID, entry.project)
	case <-ctx.Done():
		return
	}

	waitErr := cmd.Wait()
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

func probeDevServerUntilReady(ctx context.Context, port int, readyCh chan<- struct{}) {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			resp, err := client.Get(url)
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

func watchDevServerOutput(r io.Reader, entry *devServerEntry, stream string, readyCh chan<- struct{}) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	portNeedle := fmt.Sprintf(":%d", entry.port)
	for scanner.Scan() {
		line := scanner.Text()
		entry.appendLog(stream, line)
		lower := strings.ToLower(line)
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

func (e *devServerEntry) setFailed(msg string) {
	e.mu.Lock()
	e.state = devServerFailed
	e.err = msg
	e.mu.Unlock()
}

func (e *devServerEntry) tryMarkReadyByProbe() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d/", e.port)
	for i := 0; i < 5; i++ {
		resp, err := client.Get(url)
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
