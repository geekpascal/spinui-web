// Package browser drives a Chromium-based browser that is already installed
// (Chrome, Edge, Brave or Chromium) through the Chrome DevTools Protocol, so
// the agent can open a page it built, look at it and check it.
//
// Each Launch starts a private headless instance with a throwaway profile, so
// it never touches the user's own browser windows, cookies or sign-ins.
package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/websocket"
)

// ErrNotFound means no supported browser is installed.
var ErrNotFound = errors.New("no Chrome, Edge, Brave or Chromium found; install one, or set SPINUI_BROWSER to its path")

// Find returns the path of an installed Chromium-based browser, or "".
// SPINUI_BROWSER overrides the search.
func Find() string {
	if p := strings.TrimSpace(os.Getenv("SPINUI_BROWSER")); p != "" {
		if isFile(p) {
			return p
		}
		if lp, err := exec.LookPath(p); err == nil {
			return lp
		}
		return ""
	}
	for _, p := range candidates() {
		if filepath.IsAbs(p) {
			if isFile(p) {
				return p
			}
			continue
		}
		if lp, err := exec.LookPath(p); err == nil {
			return lp
		}
	}
	return ""
}

func candidates() []string {
	switch runtime.GOOS {
	case "darwin":
		var out []string
		apps := []string{
			"Google Chrome.app/Contents/MacOS/Google Chrome",
			"Chromium.app/Contents/MacOS/Chromium",
			"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"Brave Browser.app/Contents/MacOS/Brave Browser",
			"Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
		}
		home, _ := os.UserHomeDir()
		for _, app := range apps {
			out = append(out, filepath.Join("/Applications", app))
			if home != "" {
				out = append(out, filepath.Join(home, "Applications", app))
			}
		}
		return append(out, "google-chrome", "chromium")
	case "windows":
		var out []string
		rel := []string{
			`Google\Chrome\Application\chrome.exe`,
			`Microsoft\Edge\Application\msedge.exe`,
			`BraveSoftware\Brave-Browser\Application\brave.exe`,
			`Chromium\Application\chrome.exe`,
		}
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			if base := os.Getenv(env); base != "" {
				for _, r := range rel {
					out = append(out, filepath.Join(base, r))
				}
			}
		}
		return append(out, "chrome.exe", "msedge.exe")
	default:
		return []string{
			"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
			"microsoft-edge", "microsoft-edge-stable", "brave-browser",
		}
	}
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// wsOrigin is the Origin the client sends. No web page can have it, so
// allowing it (Chrome requires --remote-allow-origins) lets in only us.
const wsOrigin = "http://spinui-check.invalid"

var devtoolsURLRE = regexp.MustCompile(`DevTools listening on (ws://\S+)`)

// Browser is one private headless browser process.
type Browser struct {
	cmd     *exec.Cmd
	profile string
	conn    *conn
	once    sync.Once
}

// Launch starts a headless browser. Close it when done.
func Launch(ctx context.Context) (*Browser, error) { return launch(ctx, nil) }

// launch starts a headless browser with extra command-line flags.
func launch(ctx context.Context, extra []string) (*Browser, error) {
	path := Find()
	if path == "" {
		return nil, ErrNotFound
	}
	profile, err := os.MkdirTemp("", "spinui-browser-")
	if err != nil {
		return nil, err
	}
	args := []string{
		"--headless=new",
		"--remote-debugging-port=0",
		"--remote-allow-origins=" + wsOrigin,
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-features=Translate,MediaRouter,OptimizationHints",
		"--metrics-recording-only",
		"--mute-audio",
		"--hide-scrollbars",
		"--password-store=basic",
		"--use-mock-keychain",
		"--force-color-profile=srgb",
	}
	args = append(append(args, extra...), "about:blank")
	cmd := exec.Command(path, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		os.RemoveAll(profile)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return nil, fmt.Errorf("start %s: %w", filepath.Base(path), err)
	}
	b := &Browser{cmd: cmd, profile: profile}

	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		sent := false
		for sc.Scan() {
			if m := devtoolsURLRE.FindStringSubmatch(sc.Text()); m != nil && !sent {
				found <- m[1]
				sent = true
			}
		}
		_, _ = io.Copy(io.Discard, stderr)
		if !sent {
			close(found)
		}
	}()

	// A busy computer (a local model loaded in memory, say) can take a while
	// to start Chrome, so allow a minute.
	wait, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var wsURL string
	select {
	case u, ok := <-found:
		if !ok {
			b.Close()
			return nil, fmt.Errorf("%s exited before it was ready", filepath.Base(path))
		}
		wsURL = u
	case <-wait.Done():
		b.Close()
		return nil, fmt.Errorf("%s did not start in time", filepath.Base(path))
	}

	dialCtx, cancelDial := context.WithTimeout(ctx, 30*time.Second)
	defer cancelDial()
	c, err := dial(dialCtx, wsURL)
	if err != nil {
		b.Close()
		return nil, err
	}
	b.conn = c
	return b, nil
}

// Close stops the browser and removes its profile.
func (b *Browser) Close() {
	b.once.Do(func() {
		if b.conn != nil {
			// Ask politely first, so Chrome can flush and exit on its own.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, _ = b.conn.call(ctx, "", "Browser.close", nil)
			cancel()
			b.conn.close()
		}
		if b.cmd != nil && b.cmd.Process != nil {
			done := make(chan struct{})
			go func() { _ = b.cmd.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				_ = b.cmd.Process.Kill()
				<-done
			}
		}
		if b.profile != "" {
			// Chrome can hold files open for a moment after exiting.
			for i := 0; i < 5; i++ {
				if os.RemoveAll(b.profile) == nil {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
	})
}

// NewPage opens a blank tab. Dialogs its pages open are answered with OK.
func (b *Browser) NewPage(ctx context.Context) (*Page, error) {
	res, err := b.conn.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return nil, err
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(res, &created); err != nil {
		return nil, err
	}
	res, err = b.conn.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true})
	if err != nil {
		return nil, err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(res, &attached); err != nil {
		return nil, err
	}
	p := &Page{b: b, targetID: created.TargetID, session: attached.SessionID}
	p.noDialogs = p.answerDialogs()
	return p, nil
}

// Page is one tab.
type Page struct {
	b        *Browser
	targetID string
	session  string

	noDialogs func() // stops answering dialogs
	mu        sync.Mutex
	dialogs   []Dialog
}

// Call sends a DevTools method to this tab and returns its raw result.
func (p *Page) Call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	return p.b.conn.call(ctx, p.session, method, params)
}

// On calls fn for every event with this method name from this tab, until
// the returned function is called.
func (p *Page) On(method string, fn func(params json.RawMessage)) (off func()) {
	return p.b.conn.subscribe(p.session, method, fn)
}

// Close closes the tab.
func (p *Page) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = p.b.conn.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": p.targetID})
	p.noDialogs()
}

// ── DevTools connection ────────────────────────────────────────────────────

type message struct {
	ID        int64           `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type subscription struct {
	session string
	method  string
	fn      func(json.RawMessage)
}

type conn struct {
	ws      *websocket.Conn
	writeMu sync.Mutex
	nextID  atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan message
	subs    map[int64]subscription
	subID   int64
	closed  chan struct{}
	err     error
}

func dial(ctx context.Context, wsURL string) (*conn, error) {
	cfg, err := websocket.NewConfig(wsURL, wsOrigin)
	if err != nil {
		return nil, err
	}
	ws, err := cfg.DialContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect to the browser: %w", err)
	}
	ws.MaxPayloadBytes = 64 << 20
	c := &conn{
		ws:      ws,
		pending: map[int64]chan message{},
		subs:    map[int64]subscription{},
		closed:  make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (c *conn) readLoop() {
	defer func() {
		c.mu.Lock()
		if c.err == nil {
			c.err = errors.New("browser connection closed")
		}
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.mu.Unlock()
		close(c.closed)
	}()
	for {
		var data []byte
		if err := websocket.Message.Receive(c.ws, &data); err != nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
			return
		}
		var msg message
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		if msg.ID != 0 {
			c.mu.Lock()
			ch := c.pending[msg.ID]
			delete(c.pending, msg.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- msg
			}
			continue
		}
		if msg.Method == "" {
			continue
		}
		c.mu.Lock()
		var fns []func(json.RawMessage)
		for _, s := range c.subs {
			if s.method == msg.Method && s.session == msg.SessionID {
				fns = append(fns, s.fn)
			}
		}
		c.mu.Unlock()
		for _, fn := range fns {
			fn(msg.Params)
		}
	}
}

func (c *conn) call(ctx context.Context, session, method string, params map[string]any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan message, 1)
	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return nil, err
	}
	c.pending[id] = ch
	c.mu.Unlock()

	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if session != "" {
		req["sessionId"] = session
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	c.writeMu.Lock()
	err = websocket.Message.Send(c.ws, string(data))
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}

	select {
	case msg, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("%s: browser connection closed", method)
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, msg.Error.Message)
		}
		return msg.Result, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

func (c *conn) subscribe(session, method string, fn func(json.RawMessage)) func() {
	c.mu.Lock()
	c.subID++
	id := c.subID
	c.subs[id] = subscription{session: session, method: method, fn: fn}
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.subs, id)
		c.mu.Unlock()
	}
}

func (c *conn) close() {
	_ = c.ws.Close()
	<-c.closed
}
