package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"spinui/internal/tools"
)

// ClientVersion is reported to MCP servers; the CLI sets it at startup.
var ClientVersion = "dev"

const (
	connectTimeout = 60 * time.Second // npx/uvx may download the server first
	callTimeout    = 3 * time.Minute
	maxResultBytes = 24 << 10
	toolPrefix     = "mcp__"
)

// Server states.
const (
	StateOff      = "off"
	StateStarting = "starting"
	StateReady    = "ready"
	StateError    = "error"
)

// ServerStatus is what the UI and CLI show for one server. It never carries
// env values or headers, which may hold tokens.
type ServerStatus struct {
	Name      string   `json:"name"`
	Transport string   `json:"transport"`
	Target    string   `json:"target"`
	State     string   `json:"state"`
	Error     string   `json:"error,omitempty"`
	Enabled   bool     `json:"enabled"`
	Trusted   bool     `json:"trusted"`
	Tools     []string `json:"tools"`
}

type connectFunc func(ctx context.Context, name string, cfg ServerConfig, stderr io.Writer) (*sdk.ClientSession, error)

type conn struct {
	name    string
	cfg     ServerConfig
	state   string
	err     string
	session *sdk.ClientSession
	tools   []*sdk.Tool
	stderr  *tail
}

type toolRef struct{ server, tool string }

// Manager runs the configured MCP servers and exposes their tools to the
// agent (it implements tools.ExternalTools). Servers start in the background,
// so a slow one never holds up a chat; its tools appear once it is ready.
type Manager struct {
	mu      sync.Mutex
	conns   map[string]*conn
	byTool  map[string]toolRef
	loadErr string
	connect connectFunc
}

// NewManager returns an empty manager that connects for real.
func NewManager() *Manager {
	return &Manager{conns: map[string]*conn{}, byTool: map[string]toolRef{}, connect: defaultConnect}
}

var std = NewManager()

// Default is the process-wide manager.
func Default() *Manager { return std }

// Sync loads mcp.json and brings the running servers in line with it.
func (m *Manager) Sync() error {
	f, err := Load()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.loadErr = err.Error()
		return err
	}
	m.loadErr = ""
	m.applyLocked(f)
	return nil
}

func (m *Manager) applyLocked(f File) {
	for name, c := range m.conns {
		cfg, ok := f.MCPServers[name]
		if !ok || cfg.Disabled != (c.state == StateOff) || !sameLaunch(cfg, c.cfg) {
			m.stopLocked(name)
			continue
		}
		c.cfg.Trusted = cfg.Trusted // trust changes need no restart
	}
	for name, cfg := range f.MCPServers {
		if _, ok := m.conns[name]; ok {
			continue
		}
		c := &conn{name: name, cfg: cfg, state: StateOff}
		m.conns[name] = c
		if cfg.Disabled {
			continue
		}
		c.state = StateStarting
		c.stderr = newTail(4096)
		go m.start(c)
	}
	m.reindexLocked()
}

func (m *Manager) start(c *conn) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	session, err := m.connect(ctx, c.name, c.cfg, c.stderr)
	var list []*sdk.Tool
	if err == nil {
		for t, terr := range session.Tools(ctx, nil) {
			if terr != nil {
				err = terr
				break
			}
			list = append(list, t)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conns[c.name] != c { // removed or replaced while starting
		if session != nil {
			_ = session.Close()
		}
		return
	}
	if err != nil {
		if session != nil {
			_ = session.Close()
		}
		c.state, c.err = StateError, describeErr(err, c.stderr)
		return
	}
	c.session, c.tools, c.state, c.err = session, list, StateReady, ""
	m.reindexLocked()
}

func (m *Manager) stopLocked(name string) {
	if c, ok := m.conns[name]; ok {
		if c.session != nil {
			go c.session.Close()
		}
		delete(m.conns, name)
	}
	m.reindexLocked()
}

// Close stops every server.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name := range m.conns {
		m.stopLocked(name)
	}
}

// WaitIdle waits until no server is still starting, or timeout.
func (m *Manager) WaitIdle(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		busy := false
		m.mu.Lock()
		for _, c := range m.conns {
			if c.state == StateStarting {
				busy = true
			}
		}
		m.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Status lists every configured server.
func (m *Manager) Status() []ServerStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ServerStatus, 0, len(m.conns))
	for _, c := range m.conns {
		st := ServerStatus{
			Name: c.name, Transport: c.cfg.Transport(), Target: target(c.cfg),
			State: c.state, Error: c.err, Enabled: !c.cfg.Disabled, Trusted: c.cfg.Trusted,
			Tools: []string{},
		}
		for _, t := range c.tools {
			st.Tools = append(st.Tools, t.Name)
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// LoadError is the problem with mcp.json, if any.
func (m *Manager) LoadError() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadErr
}

// ── tools.ExternalTools ─────────────────────────────────────────────────────

// Definitions returns the ready servers' tools in the agent's tool format.
func (m *Manager) Definitions() []map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	names := make([]string, 0, len(m.byTool))
	for q := range m.byTool {
		names = append(names, q)
	}
	sort.Strings(names)
	defs := make([]map[string]any, 0, len(names))
	for _, q := range names {
		ref := m.byTool[q]
		t := m.toolLocked(ref)
		if t == nil {
			continue
		}
		desc := strings.TrimSpace(t.Description)
		if len(desc) > 1000 {
			desc = desc[:1000] + "…"
		}
		defs = append(defs, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        q,
				"description": fmt.Sprintf("[%s MCP server] %s", ref.server, desc),
				"parameters":  normalizeSchema(t.InputSchema),
			},
		})
	}
	return defs
}

// Handles reports whether name is a tool of a ready server.
func (m *Manager) Handles(name string) bool {
	if !strings.HasPrefix(name, toolPrefix) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.byTool[name]
	return ok
}

// NeedsApproval is true unless the tool's server is trusted.
func (m *Manager) NeedsApproval(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ref, ok := m.byTool[name]
	if !ok {
		return true
	}
	c := m.conns[ref.server]
	return c == nil || !c.cfg.Trusted
}

// ReadOnly reports whether the server marks the tool as one that changes
// nothing. The mark is the server's own word, so it only decides what runs at
// the same time, never what runs without asking.
func (m *Manager) ReadOnly(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.toolLocked(m.byTool[name])
	return t != nil && t.Annotations != nil && t.Annotations.ReadOnlyHint
}

// Describe returns the server and tool names behind a qualified name.
func (m *Manager) Describe(name string) (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ref, ok := m.byTool[name]; ok {
		return ref.server, ref.tool
	}
	return "", name
}

// Call runs a tool on its server.
func (m *Manager) Call(name, argsJSON string) tools.Result {
	return m.CallContext(context.Background(), name, argsJSON)
}

// CallContext is Call for an agent run: it ends when ctx does.
func (m *Manager) CallContext(ctx context.Context, name, argsJSON string) tools.Result {
	m.mu.Lock()
	ref, ok := m.byTool[name]
	c := m.conns[ref.server]
	var session *sdk.ClientSession
	if ok && c != nil && c.state == StateReady {
		session = c.session
	}
	m.mu.Unlock()
	if session == nil {
		return tools.Result{Error: fmt.Sprintf("MCP tool %s is not available (its server is not connected)", name)}
	}

	args := map[string]any{}
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return tools.Result{Error: fmt.Sprintf("invalid arguments: %v", err)}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: ref.tool, Arguments: args})
	if err != nil {
		return tools.Result{Error: fmt.Sprintf("%s/%s failed: %v", ref.server, ref.tool, err)}
	}
	text := renderResult(res)
	if res.IsError {
		if text == "" {
			text = "the tool reported an error"
		}
		return tools.Result{Error: text}
	}
	if text == "" {
		text = "(no output)"
	}
	return tools.Result{Output: text}
}

// ── helpers ─────────────────────────────────────────────────────────────────

func (m *Manager) toolLocked(ref toolRef) *sdk.Tool {
	c := m.conns[ref.server]
	if c == nil {
		return nil
	}
	for _, t := range c.tools {
		if t.Name == ref.tool {
			return t
		}
	}
	return nil
}

func (m *Manager) reindexLocked() {
	m.byTool = map[string]toolRef{}
	names := make([]string, 0, len(m.conns))
	for n := range m.conns {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c := m.conns[n]
		if c.state != StateReady {
			continue
		}
		for _, t := range c.tools {
			q := qualify(n, t.Name)
			for i := 2; ; i++ {
				if _, taken := m.byTool[q]; !taken {
					break
				}
				q = fmt.Sprintf("%s_%d", qualify(n, t.Name), i)
			}
			m.byTool[q] = toolRef{server: n, tool: t.Name}
		}
	}
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// qualify names a server's tool for the model: mcp__<server>__<tool>, within
// the 64-character limit providers put on tool names.
func qualify(server, tool string) string {
	q := toolPrefix + unsafeName.ReplaceAllString(server, "_") + "__" + unsafeName.ReplaceAllString(tool, "_")
	if len(q) > 60 {
		q = q[:60]
	}
	return q
}

// normalizeSchema turns a tool's input schema into the plain object form
// model providers accept.
func normalizeSchema(schema any) map[string]any {
	out := map[string]any{}
	if schema != nil {
		if raw, err := json.Marshal(schema); err == nil {
			_ = json.Unmarshal(raw, &out)
		}
	}
	delete(out, "$schema")
	if t, _ := out["type"].(string); t != "object" {
		out = map[string]any{"type": "object", "properties": out["properties"]}
	}
	if out["properties"] == nil {
		out["properties"] = map[string]any{}
	}
	return out
}

func renderResult(res *sdk.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		switch v := c.(type) {
		case *sdk.TextContent:
			b.WriteString(v.Text)
		case *sdk.ImageContent:
			fmt.Fprintf(&b, "[image %s, %d bytes — not shown]", v.MIMEType, len(v.Data))
		case *sdk.AudioContent:
			b.WriteString("[audio — not shown]")
		case *sdk.ResourceLink:
			fmt.Fprintf(&b, "[resource %s] %s", v.URI, v.Name)
		case *sdk.EmbeddedResource:
			if v.Resource != nil && v.Resource.Text != "" {
				fmt.Fprintf(&b, "[resource %s]\n%s", v.Resource.URI, v.Resource.Text)
			} else if v.Resource != nil {
				fmt.Fprintf(&b, "[resource %s — binary, not shown]", v.Resource.URI)
			}
		}
	}
	if b.Len() == 0 && res.StructuredContent != nil {
		if raw, err := json.MarshalIndent(res.StructuredContent, "", "  "); err == nil {
			b.Write(raw)
		}
	}
	out := b.String()
	if len(out) > maxResultBytes {
		out = out[:maxResultBytes] + "\n… (output truncated)"
	}
	return out
}

func defaultConnect(ctx context.Context, name string, cfg ServerConfig, stderr io.Writer) (*sdk.ClientSession, error) {
	client := sdk.NewClient(&sdk.Implementation{Name: "spinui", Version: ClientVersion}, nil)
	var transport sdk.Transport
	switch cfg.Transport() {
	case "stdio":
		cmd := exec.Command(cfg.Command, cfg.Args...)
		// Local servers get a scrubbed environment plus only what the user
		// configured for them, never SpinUI's own provider keys.
		cmd.Env = tools.SanitizedEnv()
		for k, v := range cfg.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		cmd.Stderr = stderr
		transport = &sdk.CommandTransport{Command: cmd}
	case "sse":
		transport = &sdk.SSEClientTransport{Endpoint: cfg.URL, HTTPClient: headerClient(cfg.Headers)}
	default:
		transport = &sdk.StreamableClientTransport{Endpoint: cfg.URL, HTTPClient: headerClient(cfg.Headers)}
	}
	return client.Connect(ctx, transport, nil)
}

type headerTransport struct {
	headers map[string]string
	next    http.RoundTripper
}

func (h headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}
	return h.next.RoundTrip(req)
}

func headerClient(headers map[string]string) *http.Client {
	if len(headers) == 0 {
		return &http.Client{}
	}
	return &http.Client{Transport: headerTransport{headers: headers, next: http.DefaultTransport}}
}

// sameLaunch reports whether two configs start the same server (trust is a
// policy flag and needs no restart).
func sameLaunch(a, b ServerConfig) bool {
	a.Trusted, b.Trusted = false, false
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func target(cfg ServerConfig) string {
	if cfg.Transport() == "stdio" {
		return strings.TrimSpace(cfg.Command + " " + strings.Join(cfg.Args, " "))
	}
	return cfg.URL
}

func describeErr(err error, stderr *tail) string {
	msg := err.Error()
	if stderr != nil {
		if last := stderr.lastLine(); last != "" {
			msg += " — " + last
		}
	}
	return msg
}

// tail keeps the end of a server's stderr for error messages.
type tail struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func newTail(max int) *tail { return &tail{max: max} }

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tail) lastLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
