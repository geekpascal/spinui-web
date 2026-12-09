package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const bridgeMark = "<script data-spinui-preview-bridge>"

// bridgeHash is the CSP source that lets the bridge in body run.
func bridgeHash(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, bridgeMark)
	end := strings.Index(body[start:], "</script>")
	if start < 0 || end < 0 {
		t.Fatalf("no bridge in %q", body)
	}
	sum := sha256.Sum256([]byte(body[start+len(bridgeMark) : start+end]))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// The pages the preview frame loads through the proxy get the bridge, right
// after <head>: packed, streamed or under a policy that blocks inline
// scripts. Everything else passes as it was.
func TestFrameProxyPutsTheBridgeInTheFramesPages(t *testing.T) {
	const page = "<!doctype html><html><head><title>App</title></head><body><h1>Hi</h1></body></html>"
	release := make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/packed":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self'")
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				_, _ = io.WriteString(w, page)
				return
			}
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = io.WriteString(gz, page)
			_ = gz.Close()
		case "/inline":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Security-Policy", "script-src 'self' 'unsafe-inline'")
			_, _ = io.WriteString(w, page)
		case "/stream":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<!doctype html><html><head><title>Streamed</title>")
			w.(http.Flusher).Flush()
			<-release
			_, _ = io.WriteString(w, "</head><body><h1>Late</h1></body></html>")
		case "/brotli":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "br")
			_, _ = io.WriteString(w, "not really brotli")
		case "/app.js":
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, "console.log(1)")
		}
	}))
	defer app.Close()
	var port int
	fmt.Sscan(addrPort(t, app.Listener.Addr().String()), &port)
	const studio = "http://localhost:8080"
	var origin atomic.Value
	origin.Store(studio)
	proxy := httptest.NewServer(newFrameProxy(frameProxyApp{
		port:         func() int { return port },
		studioOrigin: func() string { return origin.Load().(string) },
	}))
	defer proxy.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	get := func(path, dest string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, proxy.URL+path, nil)
		req.Header.Set("Sec-Fetch-Dest", dest)
		req.Header.Set("Accept-Encoding", "gzip, deflate, br") // as a browser asks
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s as %s: %v", path, dest, err)
		}
		return res
	}
	read := func(res *http.Response) string {
		t.Helper()
		defer res.Body.Close()
		var r io.Reader = res.Body
		if res.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			r = gz
		}
		body, _ := io.ReadAll(r)
		return string(body)
	}

	// A packed page in the frame comes unpacked, with the bridge, and the
	// policy lets it run.
	res := get("/packed", "iframe")
	body := read(res)
	if res.Header.Get("Content-Encoding") != "" || !strings.HasPrefix(body, "<!doctype html><html><head>"+bridgeMark) ||
		!strings.HasSuffix(body, "</script><title>App</title></head><body><h1>Hi</h1></body></html>") {
		t.Errorf("the frame's packed page came %q as %q", res.Header.Get("Content-Encoding"), body)
	}
	if !strings.Contains(body, `const studio = "`+studio+`"`) {
		t.Errorf("the bridge doesn't report to %s", studio)
	}
	if got, want := res.Header.Get("Content-Security-Policy"), "default-src 'self'; script-src 'self' "+bridgeHash(t, body); got != want {
		t.Errorf("the policy is %q, want %q", got, want)
	}

	// The same page opened in a tab, or fetched by the page, is the app's.
	for _, dest := range []string{"document", "empty"} {
		res := get("/packed", dest)
		if body := read(res); body != page {
			t.Errorf("as %s the page came as %q, want it as the app sent it", dest, body)
		}
		if dest == "document" && res.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("as a document the page came %q, want it packed as the app sent it", res.Header.Get("Content-Encoding"))
		}
		if body := read(get("/inline", dest)); body != page {
			t.Errorf("as %s an unpacked page came as %q, want it as the app sent it", dest, body)
		}
	}

	// A policy that runs inline scripts runs the bridge as it is.
	res = get("/inline", "iframe")
	if body := read(res); !strings.Contains(body, "<head>"+bridgeMark) || !strings.HasSuffix(body, "</body></html>") ||
		res.Header.Get("Content-Security-Policy") != "script-src 'self' 'unsafe-inline'" {
		t.Errorf("under 'unsafe-inline' the policy became %q, the page %q", res.Header.Get("Content-Security-Policy"), body)
	}

	// What isn't a page, or is packed in a way that wasn't unpacked, passes.
	if body := read(get("/app.js", "iframe")); body != "console.log(1)" {
		t.Errorf("a script came as %q", body)
	}
	res = get("/brotli", "iframe")
	if body := read(res); body != "not really brotli" || res.Header.Get("Content-Encoding") != "br" {
		t.Errorf("a page packed as br came %q as %q", res.Header.Get("Content-Encoding"), body)
	}

	// A page that streams in shows as it comes, the bridge first.
	res = get("/stream", "iframe")
	got := make(chan string, 1)
	go func() {
		var seen bytes.Buffer
		buf := make([]byte, 1024)
		for !strings.Contains(seen.String(), "<title>Streamed</title>") {
			n, err := res.Body.Read(buf)
			seen.Write(buf[:n])
			if err != nil {
				break
			}
		}
		got <- seen.String()
	}()
	select {
	case head := <-got:
		if !strings.HasPrefix(head, "<!doctype html><html><head>"+bridgeMark) {
			t.Errorf("the streamed page began %q", head)
		}
	case <-time.After(3 * time.Second):
		t.Error("the streamed page's head didn't come until the whole page had")
	}
	close(release)
	if rest := read(res); !strings.HasSuffix(rest, "</head><body><h1>Late</h1></body></html>") {
		t.Errorf("the streamed page ended %q", rest)
	}

	// Without SpinUI's origin there's nothing to report to: no bridge.
	origin.Store("")
	if body := read(get("/inline", "iframe")); body != page {
		t.Errorf("with no SpinUI origin the page came as %q", body)
	}
}

// The proxy tells who listens the cookies the frame sends: a page loaded
// without any says the frame has none now, a fetch without any says nothing.
func TestFrameProxyHearsTheFramesCookies(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer app.Close()
	var port int
	fmt.Sscan(addrPort(t, app.Listener.Addr().String()), &port)
	e := &devServerEntry{}
	proxy := httptest.NewServer(newFrameProxy(frameProxyApp{port: func() int { return port }, sawCookies: e.noteFrameCookies}))
	defer proxy.Close()
	var mu sync.Mutex
	send := func(dest, cookie string) string {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		req, _ := http.NewRequest(http.MethodGet, proxy.URL+"/", nil)
		req.Header.Set("Sec-Fetch-Dest", dest)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return e.getFrameCookies()
	}
	for _, c := range []struct{ dest, cookie, want string }{
		{"iframe", "sid=1; theme=dark", "sid=1; theme=dark"},
		{"empty", "sid=2", "sid=2"},
		{"script", "", "sid=2"},
		{"iframe", "", ""},
	} {
		if got := send(c.dest, c.cookie); got != c.want {
			t.Errorf("after a %s request with %q the frame's cookies are %q, want %q", c.dest, c.cookie, got, c.want)
		}
	}
}

func TestWithScriptHash(t *testing.T) {
	const h = "'sha256-abc='"
	for _, c := range []struct{ policy, want string }{
		{"default-src 'self'", "default-src 'self'; script-src 'self' " + h},
		{"script-src 'self'; img-src *", "script-src 'self' " + h + "; img-src *"},
		{"script-src 'none'", "script-src " + h},
		{"script-src 'self' 'unsafe-inline'", "script-src 'self' 'unsafe-inline'"},
		{"default-src 'self' 'unsafe-inline'", "default-src 'self' 'unsafe-inline'"},
		{"script-src 'unsafe-inline' 'nonce-x1'", "script-src 'unsafe-inline' 'nonce-x1' " + h},
		{"script-src 'self' 'strict-dynamic'", "script-src 'self' 'strict-dynamic' " + h},
		{"script-src-elem 'self'; script-src 'self' 'unsafe-inline'", "script-src-elem 'self' " + h + "; script-src 'self' 'unsafe-inline'"},
		{"img-src *; style-src 'self'", "img-src *; style-src 'self'"},
	} {
		if got := withScriptHash(c.policy, h); got != c.want {
			t.Errorf("%q became %q, want %q", c.policy, got, c.want)
		}
	}
}

func TestBridgePlaceWaitsForTheHead(t *testing.T) {
	for _, c := range []struct {
		doc   string
		final bool
		at    int
		ok    bool
	}{
		{"<!doctype html><html><he", false, 0, false},
		{"<!doctype html><html><head", false, 0, false},
		{"<!doctype html><html><head lang=en>", false, len("<!doctype html><html><head lang=en>"), true},
		{"<!doctype html><html><header>", false, 0, false},
		{"<!doctype html><html><body>", false, len("<!doctype html><html>"), true},
		{"<!doctype html><html><he", true, len("<!doctype html><html>"), true},
		{"<!doctype html><p>hi", true, len("<!doctype html>"), true},
		{"hi", true, 0, true},
		{strings.Repeat("x", bridgeWaitBytes), false, 0, true},
	} {
		at, ok := bridgePlace(c.doc, c.final)
		if at != c.at || ok != c.ok {
			t.Errorf("bridgePlace(%.40q, %v) = %d, %v; want %d, %v", c.doc, c.final, at, ok, c.at, c.ok)
		}
	}
}

// A dev server SpinUI starts knows SpinUI's origin from its first start, so
// the bridge in its pages has somewhere to report to.
func TestDevServerKnowsSpinUIFromItsFirstStart(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"node": {
			"package.json":       `{"name":"app","scripts":{"dev":"node server.js"}}`,
			"server.js":          "setInterval(() => {}, 1000)\n",
			"node_modules/.keep": "",
		},
		"go": {
			"go.mod":  "module app\n\ngo 1.21\n",
			"main.go": "package main\n\nfunc main() { select {} }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			sessionID, project := newPreviewProject(t, files)
			s := &Server{devServers: newDevServerBroker()}
			t.Cleanup(func() { s.devServers.stop(sessionID, project) })
			req := httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil)
			req.Header.Set("Origin", "http://localhost:8080")
			rec := httptest.NewRecorder()
			s.handleDevServerStart(rec, req)
			entry := s.devServers.get(sessionID, project)
			if entry == nil || entry.cmd == nil && entry.httpServer != nil {
				t.Fatalf("starting it answered %d %s, want a dev server", rec.Code, rec.Body.String())
			}
			if got := entry.getStudioOrigin(); got != "http://localhost:8080" {
				t.Errorf("the dev server reports to %q, want SpinUI's origin, http://localhost:8080", got)
			}
		})
	}
}
