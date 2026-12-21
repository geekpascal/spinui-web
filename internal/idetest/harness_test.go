// Package idetest drives the browser IDE end to end: the real server, a
// scripted stand-in model, and a headless Chrome through internal/browser.
// The tests skip when no Chromium-based browser is installed, or with -short.
package idetest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/browser"
	"spinui/internal/server"
)

// ide is one IDE server, its stand-in model and a browser, shared by every
// test in the package.
type ide struct {
	url     string // e.g. http://localhost:51234
	code    string // where test projects are made
	model   *fakeModel
	browser *browser.Browser
}

var (
	startOnce sync.Once
	shared    *ide
	startErr  error
	cleanups  []func()
)

func TestMain(m *testing.M) {
	code := m.Run()
	for i := len(cleanups) - 1; i >= 0; i-- {
		cleanups[i]()
	}
	os.Exit(code)
}

// start returns the shared IDE, starting it the first time.
func start(t *testing.T) *ide {
	t.Helper()
	if browser.Find() == "" {
		t.Skip("no Chromium-based browser installed")
	}
	if testing.Short() {
		t.Skip("starts the IDE and a real browser")
	}
	startOnce.Do(func() { shared, startErr = launchIDE() })
	if startErr != nil {
		t.Fatal(startErr)
	}
	return shared
}

func launchIDE() (*ide, error) {
	root, err := os.MkdirTemp("", "spinui-idetest-")
	if err != nil {
		return nil, err
	}
	cleanups = append(cleanups, func() { _ = os.RemoveAll(root) })
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real // macOS: /var is /private/var
	}
	home := filepath.Join(root, "home")
	code := filepath.Join(home, "code")
	for _, d := range []string{code, filepath.Join(root, "data"), filepath.Join(root, "config")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	// A git identity, as on a machine set up to commit. Without one, macOS
	// makes one up but Linux doesn't, so there SpinUI's own commits quietly
	// didn't happen. A repo's own identity still comes first.
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = SpinUI Smoke\n\temail = smoke@spinui.invalid\n"), 0o644); err != nil {
		return nil, err
	}

	model := newFakeModel()
	cleanups = append(cleanups, model.Close)

	// A private home, data and config, no real keys, and the stand-in model.
	env := map[string]string{
		"HOME":                   home,
		"USERPROFILE":            home,
		"SPINUI_DATA_DIR":        filepath.Join(root, "data"),
		"SPINUI_CONFIG_DIR":      filepath.Join(root, "config"),
		"SPINUI_PROVIDER":        "local",
		"SPINUI_MODEL":           fakeModelName,
		"LOCAL_BASE_URL":         model.baseURL(),
		"SPINUI_LOCAL_FULL":      "1",
		"SPINUI_NO_UPDATE_CHECK": "1",
		"SPINUI_AUTO_CHECK":      "0",
		// Terminals run bash, with SpinUI's shell integration, wherever
		// the tests run.
		"SHELL": "/bin/bash",
	}
	for _, k := range []string{"DEEPSEEK_API_KEY", "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY",
		"GROQ_API_KEY", "OPENROUTER_API_KEY", "MOONSHOT_API_KEY", "KIMI_API_KEY", "TAVILY_API_KEY"} {
		env[k] = ""
	}
	for k, v := range env {
		if err := os.Setenv(k, v); err != nil {
			return nil, err
		}
	}

	srv := server.New("0")
	ready := make(chan string, 1)
	srv.OnReady(func(url string) { ready <- url })
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	var url string
	select {
	case url = <-ready:
	case err := <-failed:
		return nil, fmt.Errorf("the IDE server didn't start: %v", err)
	case <-time.After(30 * time.Second):
		return nil, fmt.Errorf("the IDE server didn't start in 30s")
	}
	cleanups = append(cleanups, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	b, err := browser.Launch(context.Background())
	if err != nil {
		return nil, err
	}
	cleanups = append(cleanups, b.Close)
	return &ide{url: url, code: code, model: model, browser: b}, nil
}

// project makes a folder of files for one test and returns its path. Its
// name is the folder name, which is also the project's name in the IDE.
func (e *ide) project(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(e.code, name)
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// site is a small plain site for a test project.
func site(title string) map[string]string {
	return map[string]string{
		"index.html": "<!doctype html>\n<html lang=\"en\">\n<head>\n  <meta charset=\"utf-8\">\n" +
			"  <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
			"  <title>" + title + "</title>\n  <link rel=\"stylesheet\" href=\"styles.css\">\n</head>\n" +
			"<body>\n  <h1>" + title + "</h1>\n  <p>A page for the IDE smoke tests.</p>\n</body>\n</html>\n",
		"styles.css": "body { font-family: system-ui, sans-serif; margin: 40px; }\n",
	}
}

// page is one browser tab with the IDE open on a project.
type page struct {
	t   *testing.T
	p   *browser.Page
	ide *ide

	mu       sync.Mutex
	problems []string             // script errors and IDE files that failed to load
	inflight map[string]time.Time // API requests still waiting for an answer
	openURL  map[string]string    // their paths, for a message
	lastAPI  time.Time            // when an API request last started or ended
}

// open opens the IDE on dir in a new tab, the way `spinui open` does, and
// waits until it has finished starting. When the test ends it fails on any
// script error or IDE file that didn't load.
func (e *ide) open(t *testing.T, dir string) *page {
	t.Helper()
	// Ready once start-up has opened index.html and loaded the model list;
	// a click or a message before then can lose to start-up. Where focus
	// ends up isn't part of it: on the macOS CI runner the chat box never
	// has it. Key presses get their own focus check (pressShortcut).
	return e.openWhen(t, dir, `!!document.querySelector("#explorerTree [data-path='index.html']") &&
		document.querySelector("#openFileLabel").textContent.trim() === "index.html" &&
		document.querySelector("#composerModelLabel").textContent.trim() !== "" &&
		!document.querySelector("#taskInput").disabled`)
}

// openWhen is open for a project without an index.html: started is
// JavaScript that's true once the IDE has finished starting on it.
func (e *ide) openWhen(t *testing.T, dir, started string) *page {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"path": dir})
	resp, err := http.Post(e.url+"/api/launch", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var launch struct{ URL, Error string }
	_ = json.NewDecoder(resp.Body).Decode(&launch)
	resp.Body.Close()
	if launch.URL == "" {
		t.Fatalf("launching %s: %s", dir, launch.Error)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bp, err := e.browser.NewPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p := &page{t: t, p: bp, ide: e, inflight: map[string]time.Time{}, openURL: map[string]string{}}
	t.Cleanup(func() {
		bp.Close()
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, prob := range p.problems {
			t.Errorf("in the IDE: %s", prob)
		}
	})

	// Watch for script errors, and for the IDE's own files failing to load.
	urls := map[string]string{}
	bp.On("Runtime.exceptionThrown", func(raw json.RawMessage) {
		var ev struct {
			ExceptionDetails struct {
				Text      string `json:"text"`
				URL       string `json:"url"`
				Line      int    `json:"lineNumber"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		_ = json.Unmarshal(raw, &ev)
		d := ev.ExceptionDetails
		// A page in the preview frame is the project's, on an origin of its
		// own: its errors are the preview's to report, not the IDE's.
		if d.URL != "" && !strings.HasPrefix(d.URL, e.url+"/") {
			return
		}
		msg := d.Exception.Description
		if msg == "" {
			msg = d.Text
		}
		p.problem(fmt.Sprintf("script error at %s:%d: %s", strings.TrimPrefix(d.URL, e.url), d.Line+1, firstLine(msg)))
	})
	bp.On("Network.requestWillBeSent", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		_ = json.Unmarshal(raw, &ev)
		p.mu.Lock()
		urls[ev.RequestID] = ev.Request.URL
		if strings.HasPrefix(ev.Request.URL, e.url+"/api/") {
			p.inflight[ev.RequestID] = time.Now()
			p.openURL[ev.RequestID] = strings.TrimPrefix(ev.Request.URL, e.url)
			p.lastAPI = time.Now()
		}
		p.mu.Unlock()
	})
	settled := func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
		}
		_ = json.Unmarshal(raw, &ev)
		p.mu.Lock()
		if _, ok := p.inflight[ev.RequestID]; ok {
			delete(p.inflight, ev.RequestID)
			p.lastAPI = time.Now()
		}
		p.mu.Unlock()
	}
	bp.On("Network.loadingFinished", settled)
	bp.On("Network.responseReceived", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
			Response  struct {
				URL      string `json:"url"`
				Status   int    `json:"status"`
				MimeType string `json:"mimeType"`
			} `json:"response"`
		}
		_ = json.Unmarshal(raw, &ev)
		if m := ev.Response.MimeType; m == "text/event-stream" || m == "application/x-ndjson" {
			settled(raw) // a stream stays open; it isn't start-up still going
		}
		if ev.Response.Status >= 400 && e.ownFile(ev.Response.URL) {
			p.problem(fmt.Sprintf("%s returned %d", strings.TrimPrefix(ev.Response.URL, e.url), ev.Response.Status))
		}
	})
	bp.On("Network.loadingFailed", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
			ErrorText string `json:"errorText"`
			Canceled  bool   `json:"canceled"`
		}
		_ = json.Unmarshal(raw, &ev)
		settled(raw)
		p.mu.Lock()
		u := urls[ev.RequestID]
		p.mu.Unlock()
		if !ev.Canceled && e.ownFile(u) {
			p.problem(fmt.Sprintf("%s failed to load: %s", strings.TrimPrefix(u, e.url), ev.ErrorText))
		}
	})
	for _, domain := range []string{"Runtime.enable", "Network.enable", "Page.enable"} {
		if _, err := bp.Call(ctx, domain, nil); err != nil {
			t.Fatal(err)
		}
	}
	// A tab in the background gets no focus, so typing would go nowhere.
	// Page.bringToFront isn't needed for that, and the one macOS CI run
	// with it failed two tests that pass there without it.
	if _, err := bp.Call(ctx, "Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := bp.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": 1440, "height": 900, "deviceScaleFactor": 1, "mobile": false,
	}); err != nil {
		t.Fatal(err)
	}

	// The IDE's saved settings: the stand-in model, and shell commands
	// waiting for approval (the default).
	config, _ := json.Marshal(map[string]any{
		"provider": "local", "model": fakeModelName, "baseUrl": e.model.baseURL(), "autoApprove": false,
	})
	// Each test gets a chat session of its own, as one browser tab would;
	// tabs share localStorage, which is where the IDE keeps its session.
	// A tab with idetest.ownStorage in its sessionStorage keeps what it has
	// over a reload, to start the IDE as a browser that was here before.
	preload := fmt.Sprintf(`if (location.origin === %q && !sessionStorage.getItem("idetest.ownStorage")) {
  localStorage.setItem("spinui.modelConfig", %q);
  localStorage.setItem("spinui.approvalDefault.v3", "1");
  localStorage.setItem("spinui.sessionId", %q);
}`, e.url, string(config), fmt.Sprintf("idetest-%d-%s", time.Now().UnixNano(), strings.ReplaceAll(t.Name(), "/", "-")))
	if _, err := bp.Call(ctx, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": preload}); err != nil {
		t.Fatal(err)
	}
	if _, err := bp.Call(ctx, "Page.navigate", map[string]any{"url": launch.URL}); err != nil {
		t.Fatal(err)
	}
	p.waitFor("the IDE to finish starting", started)
	// Opening a folder chains requests the IDE doesn't all wait for, so
	// it's settled once its API calls have gone quiet.
	p.quiet(500 * time.Millisecond)
	return p
}

// ownFile reports whether u is one of the IDE's own static files, not an
// API call or a project's preview.
func (e *ide) ownFile(u string) bool {
	if !strings.HasPrefix(u, e.url+"/") {
		return false
	}
	path := strings.TrimPrefix(u, e.url)
	return !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/preview") && !strings.HasPrefix(path, "/__")
}

func (p *page) problem(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.problems = append(p.problems, s)
}

// eval runs js in the IDE and returns its value. A thrown error fails the
// test.
func (p *page) eval(js string) json.RawMessage {
	p.t.Helper()
	v, err := p.tryEval(js)
	if err != nil {
		p.t.Fatal(err)
	}
	return v
}

// tryEval runs js in the IDE and returns its value, or why it has none.
func (p *page) tryEval(js string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := p.p.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression": js, "awaitPromise": true, "returnByValue": true,
	})
	if err != nil {
		return nil, fmt.Errorf("evaluating %s: %v", firstLine(js), err)
	}
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	_ = json.Unmarshal(raw, &res)
	if res.ExceptionDetails != nil {
		return nil, fmt.Errorf("evaluating %s: %s", firstLine(js), firstLine(res.ExceptionDetails.Exception.Description+" "+res.ExceptionDetails.Text))
	}
	return res.Result.Value, nil
}

// cutOffByNavigation is whether err is an evaluation the page dropped as it
// went to a new document, as on a reload: the wait goes on with the new one.
func cutOffByNavigation(err error) bool {
	for _, s := range []string{"Inspected target navigated or closed", "Execution context was destroyed", "Cannot find context with specified id"} {
		if strings.Contains(err.Error(), s) {
			return true
		}
	}
	return false
}

// text returns js's value as a string.
func (p *page) text(js string) string {
	p.t.Helper()
	var s string
	_ = json.Unmarshal(p.eval(js), &s)
	return s
}

// waitFor waits until js is true, up to 20 seconds, through reloads of the
// page. If it isn't, it says what has focus, the IDE's toasts and the end of
// the chat, and what explain, a JS string expression, gives if there is one.
func (p *page) waitFor(what, js string, explain ...string) {
	p.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var ok bool
		v, err := p.tryEval("!!(" + js + ")")
		if err != nil && !cutOffByNavigation(err) {
			p.t.Fatal(err)
		}
		_ = json.Unmarshal(v, &ok)
		if ok {
			return
		}
		if time.Now().After(deadline) {
			focus := p.text(describeElementJS + `describeElement(document.activeElement)`)
			toast := p.text(`(document.querySelector("#toastStack")?.textContent || "").replace(/\s+/g, " ").trim()`)
			if toast != "" {
				toast = " (the IDE says: " + toast + ")"
			}
			chat := p.text(`(document.querySelector("#messages")?.textContent || "").replace(/\s+/g, " ").trim().slice(-400)`)
			if chat != "" {
				chat = "\nthe chat ends: " + chat
			}
			more := ""
			for _, js := range explain {
				more += "\n" + p.text(js)
			}
			p.t.Fatalf("waited 20s for %s, with focus on %s%s%s%s", what, focus, toast, more, chat)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// click clicks the element sel picks, after scrolling it into view.
func (p *page) click(sel string) {
	p.t.Helper()
	p.eval(fmt.Sprintf(`(() => {
  const sel = %q;
  const el = document.querySelector(sel);
  if (!el) throw new Error("nothing matches " + sel);
  el.scrollIntoView({ block: "center" });
  el.click();
})()`, sel))
}

// typeInto focuses sel and types text, as a keyboard would. Like
// focusEditor, it first waits until sel has kept focus for two checks in a
// row, 200ms apart, so a step the IDE finishes late can't take the keys.
func (p *page) typeInto(sel, text string) {
	p.t.Helper()
	p.focusOn(sel)
	p.insertText(text)
}

// retype replaces what the field sel holds with text, as a person does:
// focus it, select it all, type. Clearing it before it has focus races the
// page, which may fill it again meanwhile (the preview's address did, on a
// slow machine, and the typing went after its "/").
func (p *page) retype(sel, text string) {
	p.t.Helper()
	p.focusOn(sel)
	p.eval(fmt.Sprintf(`document.querySelector(%q).select(), true`, sel))
	p.insertText(text)
}

// focusOn gives sel the focus and waits until it keeps it.
func (p *page) focusOn(sel string) {
	p.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	held, took := 0, ""
	for {
		// "" while sel has focus; otherwise what has it, before focusing sel.
		holder := p.text(describeElementJS + fmt.Sprintf(`(() => {
  const sel = %q;
  const el = document.querySelector(sel);
  if (!el) throw new Error("nothing matches " + sel);
  if (document.activeElement === el) return "";
  const who = describeElement(document.activeElement);
  el.focus();
  return who;
})()`, sel))
		if holder == "" {
			held++
		} else {
			held, took = 0, holder
		}
		if held == 2 {
			break
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("%s didn't keep focus for 5s: %s took it", sel, took)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// press presses a key such as "Enter" in whatever has focus.
func (p *page) press(key string) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	code := map[string]int{"Enter": 13, "Escape": 27, "Tab": 9}[key]
	for _, typ := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": typ, "key": key, "code": key, "windowsVirtualKeyCode": code}
		if typ == "keyDown" && key == "Enter" {
			params["text"] = "\r"
		}
		if _, err := p.p.Call(ctx, "Input.dispatchKeyEvent", params); err != nil {
			p.t.Fatal(err)
		}
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// send types a chat message and sends it.
func (p *page) send(msg string) {
	p.t.Helper()
	p.typeInto("#taskInput", msg)
	p.waitFor("the send button to be ready", `!document.querySelector("#sendButton").disabled`)
	p.click("#sendButton")
}

// insertText types text where the caret is.
func (p *page) insertText(text string) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := p.p.Call(ctx, "Input.insertText", map[string]any{"text": text}); err != nil {
		p.t.Fatal(err)
	}
}

// frameText runs js in the first frame whose URL starts with prefix (the
// preview, say) and returns its value as a string, or "" if there's no
// such frame yet.
func (p *page) frameText(prefix, js string) string {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := p.p.Call(ctx, "Page.getFrameTree", nil)
	if err != nil {
		p.t.Fatal(err)
	}
	type frameTree struct {
		Frame struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"frame"`
		ChildFrames []frameTree `json:"childFrames"`
	}
	var res struct {
		FrameTree frameTree `json:"frameTree"`
	}
	_ = json.Unmarshal(raw, &res)
	var find func(f frameTree) string
	find = func(f frameTree) string {
		if strings.HasPrefix(f.Frame.URL, prefix) {
			return f.Frame.ID
		}
		for _, c := range f.ChildFrames {
			if id := find(c); id != "" {
				return id
			}
		}
		return ""
	}
	var id string
	for _, c := range res.FrameTree.ChildFrames {
		if id = find(c); id != "" {
			break
		}
	}
	if id == "" {
		return ""
	}
	raw, err = p.p.Call(ctx, "Page.createIsolatedWorld", map[string]any{"frameId": id, "worldName": "idetest"})
	if err != nil {
		return ""
	}
	var world struct {
		ContextID int `json:"executionContextId"`
	}
	_ = json.Unmarshal(raw, &world)
	raw, err = p.p.Call(ctx, "Runtime.evaluate", map[string]any{"expression": js, "contextId": world.ContextID, "returnByValue": true})
	if err != nil {
		return ""
	}
	var out struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
	}
	_ = json.Unmarshal(raw, &out)
	s, _ := out.Result.Value.(string)
	return s
}

// visible is JavaScript that's true when sel matches an element on screen.
func visible(sel string) string {
	return fmt.Sprintf(`(() => { const el = document.querySelector(%q); return !!el && !!el.offsetParent; })()`, sel)
}

// waitForFile waits up to 10 seconds for path to exist and contain want.
func waitForFile(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(b), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 10s for %s to contain %q; it has %q (err %v)", path, want, b, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// quiet waits, up to 20 seconds, until no API request has started or ended
// for d. A request open for more than longPoll is a long poll (the dev
// server's status, say), not start-up still going, so it doesn't count.
const longPoll = 1500 * time.Millisecond

func (p *page) quiet(d time.Duration) {
	p.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		p.mu.Lock()
		var open []string
		for id, started := range p.inflight {
			if time.Since(started) < longPoll {
				open = append(open, p.openURL[id])
			}
		}
		idle := len(open) == 0 && time.Since(p.lastAPI) >= d
		p.mu.Unlock()
		if idle {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("the IDE's API calls didn't go quiet in 20s; still open: %v", open)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
