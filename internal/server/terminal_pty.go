package server

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
	"golang.org/x/net/websocket"

	"spinui/internal/paths"
	"spinui/internal/tools"
)

// The IDE's terminals. Each terminal tab is a real shell in a pseudo-terminal,
// started in the project's folder and reached over a WebSocket at
// /api/terminal/pty. The shell outlives the socket: a page reload reattaches
// to it and gets its recent output again, so a dev server started in a
// terminal keeps running.
//
// Frames from the page are JSON text:
//
//	{"type":"input","data":"ls\r"}                  keystrokes and pastes
//	{"type":"resize","cols":120,"rows":30}
//	{"type":"run","command":"npm test","cwd":"web"}  a Run button: checked, then typed
//
// The shell's output goes to the page as binary frames, and news as JSON text:
//
//	{"type":"hello","id":…,"root":…,"shell":"zsh","integration":true,"attached":false}
//	{"type":"live"}         after the replayed output of a reattached shell
//	{"type":"error","text":…}
//	{"type":"exit","code":0}
//	{"type":"taken"}        another page attached to this shell
//
// Closing the tab ends its shell with POST /api/terminal/close?id=…, which
// works whether or not the page is attached.
//
// The request guard has already refused a socket opened by any other site
// (browsers always send Origin with a WebSocket).

const (
	// ptyReplayBytes is how much recent output a reattached page gets back.
	ptyReplayBytes = 256 << 10
	// ptyDetachedLinger is how long an idle shell no page is attached to
	// keeps running: long enough for a reload, a sleeping laptop, or a
	// closed tab reopened. A shell running a job (a dev server) is kept.
	ptyDetachedLinger = 30 * time.Minute
	// ptyMaxSessions caps the shells one SpinUI runs.
	ptyMaxSessions = 32
	// ptyMaxFrameBytes caps one frame from the page (a large paste).
	ptyMaxFrameBytes = 1 << 20
	// ptyCloseGrace is how long a hung-up shell gets to end before it, and
	// everything in its process group, is killed.
	ptyCloseGrace = 2 * time.Second
	// ptyClientQueue is how many frames may wait for a slow page before it is
	// dropped; it reattaches and gets the replay.
	ptyClientQueue = 1024
)

type ptyRegistry struct {
	mu       sync.Mutex
	sessions map[string]*ptySession
}

func newPTYRegistry() *ptyRegistry {
	r := &ptyRegistry{sessions: make(map[string]*ptySession)}
	go r.reapDetached()
	return r
}

func (r *ptyRegistry) get(id string) *ptySession {
	if id == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[id]
}

func (r *ptyRegistry) remove(id string) {
	r.mu.Lock()
	delete(r.sessions, id)
	r.mu.Unlock()
}

func (r *ptyRegistry) list() []*ptySession {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*ptySession, 0, len(r.sessions))
	for _, p := range r.sessions {
		out = append(out, p)
	}
	return out
}

// start runs a new shell in root.
func (r *ptyRegistry) start(project, root string, cols, rows int) (*ptySession, error) {
	r.mu.Lock()
	n := len(r.sessions)
	r.mu.Unlock()
	if n >= ptyMaxSessions {
		return nil, fmt.Errorf("%d terminals are already open; close one first", n)
	}
	p, err := startPTYSession(project, root, cols, rows, r.remove)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.sessions[p.id] = p
	r.mu.Unlock()
	return p, nil
}

// stopAll ends every shell, so shutting SpinUI down doesn't leave dev servers
// running behind it.
func (r *ptyRegistry) stopAll() {
	if r == nil {
		return
	}
	var wg sync.WaitGroup
	for _, p := range r.list() {
		wg.Add(1)
		go func(p *ptySession) {
			defer wg.Done()
			p.close(500 * time.Millisecond)
		}(p)
	}
	wg.Wait()
}

func (r *ptyRegistry) reapDetached() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		for _, p := range r.list() {
			if p.reapable() {
				go p.close(ptyCloseGrace)
			}
		}
	}
}

type ptySession struct {
	id          string
	project     string
	root        string // the project's folder, where the shell starts
	shell       string // "bash", "zsh", "powershell", "cmd", or the shell's own name
	integration bool   // the shell marks its commands (OSC 633)
	pty         gopty.Pty
	cmd         *gopty.Cmd
	done        chan struct{} // closed once the shell has ended

	// ptyMu guards ptyClosed: the terminal is closed once, and not resized
	// after. Not mu, since closing a Windows pseudo console can wait for the
	// output that pump sends under mu.
	ptyMu     sync.Mutex
	ptyClosed bool

	mu         sync.Mutex
	replay     []byte
	client     *ptyClient
	detachedAt time.Time
	closing    bool
	exited     bool
}

// ptyClient is the page attached to a shell. Only the session sends to out,
// under its lock; closing out tells the socket's writer to finish up.
type ptyClient struct {
	out    chan ptyFrame
	closed bool
}

// ptyFrame is shell output (data) or a JSON message (text).
type ptyFrame struct {
	data []byte
	text string
}

func ptyMessage(v any) ptyFrame {
	b, _ := json.Marshal(v)
	return ptyFrame{text: string(b)}
}

// newPTY opens a pseudo terminal. Tests wrap it to see what SpinUI does
// with the terminal.
var newPTY = gopty.New

func startPTYSession(project, root string, cols, rows int, onEnd func(id string)) (*ptySession, error) {
	id, err := newPTYID()
	if err != nil {
		return nil, err
	}
	sh := userShell()
	args, env, integration := shellLaunch(sh)
	// The shell keeps the folder's name as given (not its real path through
	// a symlink, /private/var for /var on macOS), so the folders it reports
	// start with root.
	env = append(env, "PWD="+root)

	pt, err := newPTY()
	if err != nil {
		return nil, fmt.Errorf("couldn't open a terminal: %w", err)
	}
	_ = pt.Resize(clampPTYSize(cols, 80), clampPTYSize(rows, 24))
	cmd := pt.Command(sh.path, args...)
	cmd.Dir = root
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		_ = pt.Close()
		return nil, fmt.Errorf("couldn't start %s: %w", sh.path, err)
	}
	// The shell holds the terminal's other end now. Without SpinUI's copy,
	// reading ends once the shell and everything it started have exited.
	if u, ok := pt.(gopty.UnixPty); ok {
		_ = u.Slave().Close()
	}

	p := &ptySession{
		id:          id,
		project:     project,
		root:        root,
		shell:       sh.kind,
		integration: integration,
		pty:         pt,
		cmd:         cmd,
		done:        make(chan struct{}),
		detachedAt:  time.Now(),
	}
	pumped := make(chan struct{})
	go p.pump(pumped)
	go p.wait(pumped, onEnd)
	return p, nil
}

func newPTYID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "pty-" + hex.EncodeToString(b), nil
}

func clampPTYSize(n, fallback int) int {
	switch {
	case n <= 0:
		return fallback
	case n < 2:
		return 2
	case n > 1000:
		return 1000
	}
	return n
}

// pump copies the shell's output to the replay buffer and the attached page.
func (p *ptySession) pump(done chan<- struct{}) {
	defer close(done)
	buf := make([]byte, 32<<10)
	for {
		n, err := p.pty.Read(buf)
		if n > 0 {
			p.output(append([]byte(nil), buf[:n]...))
		}
		if err != nil {
			return
		}
	}
}

func (p *ptySession) output(data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.replay = append(p.replay, data...)
	// Trimmed in bulk, at a line break, so the replay doesn't start inside an
	// escape sequence or a character.
	if len(p.replay) > 2*ptyReplayBytes {
		p.replay = append([]byte(nil), replayTail(p.replay)...)
	}
	p.sendLocked(ptyFrame{data: data})
}

// replayTail is the last ptyReplayBytes of b, from a line start.
func replayTail(b []byte) []byte {
	if len(b) <= ptyReplayBytes {
		return b
	}
	cut := len(b) - ptyReplayBytes
	if i := bytes.IndexByte(b[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	return b[cut:]
}

func (p *ptySession) sendLocked(f ptyFrame) {
	c := p.client
	if c == nil {
		return
	}
	select {
	case c.out <- f:
	default:
		// The page can't keep up; it reconnects and gets the replay.
		p.dropLocked(c)
	}
}

func (p *ptySession) dropLocked(c *ptyClient) {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	close(c.out)
	if p.client == c {
		p.client = nil
		p.detachedAt = time.Now()
	}
}

// wait reports the shell's end to the page and forgets the session.
func (p *ptySession) wait(pumped <-chan struct{}, onEnd func(id string)) {
	err := p.cmd.Wait()
	code := 0
	if p.cmd.ProcessState != nil {
		code = p.cmd.ProcessState.ExitCode()
	} else if err != nil {
		code = -1
	}
	// Let the last output through; a process the shell left running in the
	// background can hold the terminal open, so don't wait for it.
	select {
	case <-pumped:
	case <-time.After(time.Second):
	}
	p.closePTY()

	p.mu.Lock()
	p.exited = true
	p.sendLocked(ptyMessage(map[string]any{"type": "exit", "code": code}))
	p.dropLocked(p.client)
	p.mu.Unlock()
	close(p.done)
	if onEnd != nil {
		onEnd(p.id)
	}
}

// attach makes c the page this shell talks to, after the output it missed.
// A page already attached is told another one took over.
func (p *ptySession) attach(c *ptyClient, hello map[string]any) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exited || p.closing {
		return false
	}
	if old := p.client; old != nil {
		p.sendLocked(ptyMessage(map[string]string{"type": "taken"}))
		p.dropLocked(old)
	}
	p.client = c
	c.out <- ptyMessage(hello)
	if len(p.replay) > 0 {
		c.out <- ptyFrame{data: append([]byte(nil), replayTail(p.replay)...)}
	}
	c.out <- ptyMessage(map[string]string{"type": "live"})
	return true
}

func (p *ptySession) detach(c *ptyClient) {
	p.mu.Lock()
	p.dropLocked(c)
	p.mu.Unlock()
}

func (p *ptySession) detachedFor() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != nil || p.closing {
		return 0
	}
	return time.Since(p.detachedAt)
}

// reapable reports whether the shell has had no page for ptyDetachedLinger
// and runs nothing in the foreground.
func (p *ptySession) reapable() bool {
	return p.detachedFor() > ptyDetachedLinger && !p.runningJob()
}

// runningJob reports whether a job other than the shell itself has the
// terminal: a command is running.
func (p *ptySession) runningJob() bool {
	return foregroundJob(p.pty, p.cmd.Process.Pid)
}

func (p *ptySession) write(data []byte) {
	if len(data) > 0 {
		_, _ = p.pty.Write(data)
	}
}

func (p *ptySession) resize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	p.ptyMu.Lock()
	defer p.ptyMu.Unlock()
	if !p.ptyClosed {
		_ = p.pty.Resize(clampPTYSize(cols, 80), clampPTYSize(rows, 24))
	}
}

// closePTY closes the terminal, once. On Windows each close of go-pty's
// pseudo console frees it, so a second one frees it again and SpinUI
// crashes: closing a tab did that, since the hang-up closes the console and
// the shell's end closed it again. A resize after the close uses the freed
// console too.
func (p *ptySession) closePTY() {
	p.ptyMu.Lock()
	defer p.ptyMu.Unlock()
	if p.ptyClosed {
		return
	}
	p.ptyClosed = true
	_ = p.pty.Close()
}

// close hangs the shell up, as closing a terminal window does, and kills its
// process group if it hasn't ended after grace. It returns once the shell
// has ended or been killed.
func (p *ptySession) close(grace time.Duration) {
	p.mu.Lock()
	if p.closing || p.exited {
		p.mu.Unlock()
		select {
		case <-p.done:
		case <-time.After(grace + 2*time.Second):
		}
		return
	}
	p.closing = true
	p.mu.Unlock()

	pid := p.cmd.Process.Pid
	hangUpPTY(p, pid)
	select {
	case <-p.done:
		return
	case <-time.After(grace):
	}
	_ = tools.KillProcessTreeByPID(pid)
	p.closePTY()
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
	}
}

// runCommand types a Run button's command into the shell, after the same
// check the old terminal made: a blocked command (sudo, deleting the whole
// project) is refused. With cwd set, the command runs from that folder of
// the project.
func (p *ptySession) runCommand(reg *tools.Registry, command string, cwd *string) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return errors.New("there's no command to run")
	}
	rel := p.project
	if cwd != nil {
		if r := terminalCwd(p.project, *cwd); r != "" {
			rel = r
		}
	}
	if check := reg.CheckCommand(command, rel); check.Verdict == tools.CommandBlocked {
		return fmt.Errorf("command not allowed for safety: %s", check.Reason)
	}
	line := command
	if cwd != nil {
		dir := p.root
		if rel != p.project {
			abs, err := reg.ProjectAbsPath(rel)
			if err != nil {
				return err
			}
			dir = abs
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("there's no folder %s in the project", *cwd)
		}
		line = cdThen(p.shell, dir, command)
	}
	p.write([]byte(line + "\r"))
	return nil
}

// cdThen is command, run from dir, in the given shell's syntax.
func cdThen(shell, dir, command string) string {
	switch shell {
	case "powershell":
		return "Set-Location -LiteralPath '" + strings.ReplaceAll(dir, "'", "''") + "'; " + command
	case "cmd":
		return `cd /d "` + dir + `" && ` + command
	}
	return "cd '" + strings.ReplaceAll(dir, "'", `'\''`) + "' && " + command
}

type ptyRequest struct {
	Type    string  `json:"type"`
	Data    string  `json:"data"`
	Cols    int     `json:"cols"`
	Rows    int     `json:"rows"`
	Command string  `json:"command"`
	Cwd     *string `json:"cwd"`
}

// handleTerminalPTY attaches the page to the shell named by id, or starts a
// shell in the project's folder when there is none (or it has ended).
func (s *Server) handleTerminalPTY(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this is a WebSocket endpoint"})
		return
	}
	q := r.URL.Query()
	sessionID := strings.TrimSpace(q.Get("session"))
	project := strings.TrimSpace(q.Get("project"))
	wantID := strings.TrimSpace(q.Get("id"))
	cols, _ := strconv.Atoi(q.Get("cols"))
	rows, _ := strconv.Atoi(q.Get("rows"))

	if sessionID == "" || project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session and project are required"})
		return
	}
	reg, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	existing := s.ptys.get(wantID)
	var root string
	if existing == nil {
		abs, err := reg.ProjectAbsPath(project)
		if err == nil {
			if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
				err = fmt.Errorf("project %q not found", project)
			}
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		root = abs
	}

	websocket.Server{
		// The request guard has checked Origin; x/net's own check would
		// also refuse clients that send none, like the CLI and tests.
		Handshake: func(*websocket.Config, *http.Request) error { return nil },
		Handler: func(ws *websocket.Conn) {
			s.servePTY(ws, reg, existing, wantID, project, root, cols, rows)
		},
	}.ServeHTTP(w, r)
}

func (s *Server) servePTY(ws *websocket.Conn, reg *tools.Registry, p *ptySession, wantID, project, root string, cols, rows int) {
	// A terminal stays open for hours: clear the HTTP server's timeouts,
	// which the hijacked connection still carries.
	_ = ws.SetDeadline(time.Time{})
	ws.MaxPayloadBytes = ptyMaxFrameBytes

	c := &ptyClient{out: make(chan ptyFrame, ptyClientQueue)}
	hello := func(p *ptySession, attached bool) map[string]any {
		return map[string]any{
			"type": "hello", "id": p.id, "root": filepath.ToSlash(p.root), "shell": p.shell,
			"integration": p.integration, "attached": attached,
			"restarted": !attached && wantID != "",
		}
	}
	if p == nil || !p.attach(c, hello(p, true)) {
		if p != nil {
			// Its shell ended between the lookup and now: start another there.
			project, root = p.project, p.root
		}
		started, err := s.ptys.start(project, root, cols, rows)
		if err != nil {
			_ = websocket.Message.Send(ws, ptyMessage(map[string]string{"type": "error", "text": err.Error()}).text)
			return
		}
		p = started
		if !p.attach(c, hello(p, false)) {
			return
		}
	}

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer ws.Close()
		for f := range c.out {
			var err error
			if f.data != nil {
				err = websocket.Message.Send(ws, f.data)
			} else {
				err = websocket.Message.Send(ws, f.text)
			}
			if err != nil {
				p.detach(c)
				// Drain, so the session never waits on a full queue.
				for range c.out {
				}
				return
			}
		}
	}()

	for {
		var raw string
		if err := websocket.Message.Receive(ws, &raw); err != nil {
			break
		}
		var req ptyRequest
		if json.Unmarshal([]byte(raw), &req) != nil {
			continue
		}
		switch req.Type {
		case "input":
			p.write([]byte(req.Data))
		case "resize":
			p.resize(req.Cols, req.Rows)
		case "run":
			if err := p.runCommand(reg, req.Command, req.Cwd); err != nil {
				p.mu.Lock()
				if p.client == c {
					p.sendLocked(ptyMessage(map[string]string{"type": "error", "text": err.Error()}))
				}
				p.mu.Unlock()
			}
		}
	}
	p.detach(c)
	<-writerDone
}

// handleTerminalClose ends a closed tab's shell and everything running in it.
func (s *Server) handleTerminalClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	p := s.ptys.get(strings.TrimSpace(r.URL.Query().Get("id")))
	if p == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"state": "gone"})
		return
	}
	go func() {
		p.close(ptyCloseGrace)
		invalidateDetectedPorts()
	}()
	writeJSON(w, http.StatusOK, map[string]string{"state": "closing"})
}

// A user's shell and how SpinUI starts it.

type shellInfo struct {
	path string
	kind string
}

func userShell() shellInfo {
	if runtime.GOOS == "windows" {
		for _, name := range []string{"pwsh.exe", "powershell.exe"} {
			if path, err := exec.LookPath(name); err == nil {
				return shellInfo{path: path, kind: "powershell"}
			}
		}
		comspec := os.Getenv("COMSPEC")
		if comspec == "" {
			comspec = "cmd.exe"
		}
		return shellInfo{path: comspec, kind: "cmd"}
	}
	candidates := []string{os.Getenv("SHELL")}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates, "/bin/zsh")
	}
	candidates = append(candidates, "/bin/bash", "/bin/sh")
	for _, path := range candidates {
		if !filepath.IsAbs(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return shellInfo{path: path, kind: strings.TrimSuffix(filepath.Base(path), ".exe")}
		}
	}
	return shellInfo{path: "/bin/sh", kind: "sh"}
}

// shellLaunch is the arguments and environment for sh, and whether its
// commands will be marked. macOS terminals start login shells, so SpinUI's
// do there too.
func shellLaunch(sh shellInfo) (args, env []string, integration bool) {
	login := runtime.GOOS == "darwin"
	env = ptyEnv()
	dir, err := shellIntegrationDir()
	switch {
	case sh.kind == "bash" && err == nil:
		if login {
			env = append(env, "SPINUI_SHELL_LOGIN=1")
		}
		return []string{"--init-file", filepath.Join(dir, "spinui.bash"), "-i"}, env, true
	case sh.kind == "zsh" && err == nil:
		if user := os.Getenv("ZDOTDIR"); user != "" {
			env = append(env, "SPINUI_USER_ZDOTDIR="+user)
		}
		env = append(env, "ZDOTDIR="+filepath.Join(dir, "zsh"))
		if login {
			return []string{"-i", "-l"}, env, true
		}
		return []string{"-i"}, env, true
	case sh.kind == "powershell":
		return []string{"-NoLogo"}, env, false
	}
	if login {
		switch sh.kind {
		case "sh", "bash", "zsh", "fish", "ksh", "tcsh", "csh":
			return []string{"-l"}, env, false
		}
	}
	return nil, env, false
}

// ptyEnv is SpinUI's environment without its secrets (the provider keys it
// loaded), with a terminal's settings.
func ptyEnv() []string {
	drop := map[string]bool{
		"TERM": true, "COLORTERM": true, "TERM_PROGRAM": true, "TERM_PROGRAM_VERSION": true,
		"ZDOTDIR": true, "SPINUI_USER_ZDOTDIR": true, "SPINUI_SHELL_LOGIN": true,
		"PWD": true, "OLDPWD": true,
	}
	var env []string
	hasLocale := false
	for _, kv := range tools.SanitizedEnv() {
		name, _, _ := strings.Cut(kv, "=")
		if drop[strings.ToUpper(name)] {
			continue
		}
		switch name {
		case "LANG", "LC_ALL", "LC_CTYPE":
			hasLocale = true
		}
		env = append(env, kv)
	}
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=spinui")
	if !hasLocale && runtime.GOOS != "windows" {
		// Started from the Dock there's no locale, and shells then show
		// anything past ASCII as escapes.
		env = append(env, "LANG=en_US.UTF-8")
	}
	return env
}

//go:embed shellintegration/*
var shellIntegrationFS embed.FS

// shellIntegrationDir writes SpinUI's shell startup files into its data
// folder, when they aren't there already, and returns where they are.
func shellIntegrationDir() (string, error) {
	return writeShellIntegration()
}

const zshHistoryFix = `# /etc/zshrc names the history file after ZDOTDIR, which is SpinUI's folder
# for now; keep the user's history where it belongs.
if [[ $HISTFILE == "$ZDOTDIR"/* ]]; then
  HISTFILE=${SPINUI_USER_ZDOTDIR:-$HOME}/${HISTFILE:t}
fi
`

const zshRestoreZDOTDIR = `
# Startup is over: give the user's ZDOTDIR back.
if [[ -n $SPINUI_USER_ZDOTDIR && $SPINUI_USER_ZDOTDIR != $HOME ]]; then
  ZDOTDIR=$SPINUI_USER_ZDOTDIR
else
  unset ZDOTDIR
fi
unset SPINUI_USER_ZDOTDIR SPINUI_ZDOTDIR
`

func writeShellIntegration() (string, error) {
	root, err := paths.DataRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "shell-integration")
	read := func(name string) string {
		b, _ := shellIntegrationFS.ReadFile("shellintegration/" + name)
		return string(b)
	}
	forward := func(file string) string {
		return strings.ReplaceAll(read("zsh-forward.zsh"), "FILE", file)
	}
	files := map[string]string{
		"spinui.bash":   read("spinui.bash"),
		"zsh/.zshenv":   forward(".zshenv"),
		"zsh/.zprofile": forward(".zprofile"),
		"zsh/.zshrc": zshHistoryFix + forward(".zshrc") + read("zsh-hooks.zsh") +
			"\nif [[ ! -o login ]]; then" + indent(zshRestoreZDOTDIR) + "fi\n",
		"zsh/.zlogin": forward(".zlogin") + zshRestoreZDOTDIR,
	}
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if old, err := os.ReadFile(path); err == nil && string(old) == body {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		// Written aside and renamed, so a shell starting meanwhile never
		// reads half a file.
		tmp, err := os.CreateTemp(filepath.Dir(path), ".spinui-*")
		if err != nil {
			return "", err
		}
		_, werr := tmp.WriteString(body)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr); err != nil {
			_ = os.Remove(tmp.Name())
			return "", err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			_ = os.Remove(tmp.Name())
			return "", err
		}
	}
	return dir, nil
}

func indent(s string) string {
	lines := strings.Split(strings.Trim(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return "\n" + strings.Join(lines, "\n") + "\n"
}
