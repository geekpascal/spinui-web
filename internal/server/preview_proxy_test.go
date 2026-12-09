package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// An app that refuses to be framed, as Flask security setups, Django, Rails
// and helmet do by default, comes through the frame proxy without the
// headers that refuse it, and otherwise as it was sent.
func TestAllowFramingTakesOutOnlyWhatRefusesFrames(t *testing.T) {
	h := http.Header{}
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Add("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; img-src * data:")
	h.Add("Content-Security-Policy", "frame-ancestors 'self'")
	h.Set("Content-Security-Policy-Report-Only", "script-src 'self'; FRAME-ANCESTORS 'none', frame-ancestors 'self'; connect-src 'self'")
	h.Set("X-Content-Type-Options", "nosniff")
	allowFraming(h)

	if got := h.Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options is still %q", got)
	}
	if got := h.Values("Content-Security-Policy"); len(got) != 1 || got[0] != "default-src 'self'; img-src * data:" {
		t.Errorf("Content-Security-Policy is %q, want the policy without frame-ancestors, and the policy that was only that gone", got)
	}
	if got := h.Get("Content-Security-Policy-Report-Only"); got != "script-src 'self', connect-src 'self'" {
		t.Errorf("Content-Security-Policy-Report-Only is %q", got)
	}
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("an unrelated header changed: %q", got)
	}
}

// Through the proxy, the app gets the request as the browser sent it, Host
// included; a redirect to the app's own port comes back through the proxy;
// a streamed response arrives as it's written; and a WebSocket (hot reload)
// works.
func TestFrameProxyPassesTheAppThrough(t *testing.T) {
	release := make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		switch r.URL.Path {
		case "/login":
			http.Redirect(w, r, "http://127.0.0.1:"+addrPort(t, r.Context().Value(http.LocalAddrContextKey).(net.Addr).String())+"/home?next=1", http.StatusFound)
		case "/events":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: first\n\n")
			w.(http.Flusher).Flush()
			<-release
		case "/ws":
			if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				http.Error(w, "not an upgrade", http.StatusBadRequest)
				return
			}
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
			rw.Flush()
			line, _ := rw.ReadString('\n')
			fmt.Fprint(rw, "echo "+line)
			rw.Flush()
		default:
			fmt.Fprintf(w, "host=%s path=%s", r.Host, r.URL.RequestURI())
		}
	}))
	defer app.Close()
	defer close(release)
	appPort := addrPort(t, app.Listener.Addr().String())
	var port int
	fmt.Sscan(appPort, &port)

	proxy := httptest.NewServer(newFrameProxy(frameProxyApp{port: func() int { return port }}))
	defer proxy.Close()
	proxyHost := strings.TrimPrefix(proxy.URL, "http://")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 5 * time.Second}

	res, err := client.Get(proxy.URL + "/page?x=1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if want := "host=" + proxyHost + " path=/page?x=1"; string(body) != want {
		t.Errorf("the app got %q, want %q", body, want)
	}
	if res.Header.Get("X-Frame-Options") != "" || res.Header.Get("Content-Security-Policy") != "" {
		t.Errorf("the frame-refusing headers came through: %v", res.Header)
	}

	res, err = client.Get(proxy.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got, want := res.Header.Get("Location"), "http://"+proxyHost+"/home?next=1"; got != want {
		t.Errorf("the redirect goes to %q, want %q (back through the proxy)", got, want)
	}

	res, err = client.Get(proxy.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	first, err := bufio.NewReader(res.Body).ReadString('\n')
	res.Body.Close()
	if err != nil || first != "data: first\n" {
		t.Errorf("the stream's first event: %q (%v), want it before the stream ends", first, err)
	}

	conn, err := net.DialTimeout("tcp", proxyHost, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n", proxyHost)
	r := bufio.NewReader(conn)
	status, _ := r.ReadString('\n')
	if !strings.HasPrefix(status, "HTTP/1.1 101") {
		t.Fatalf("the upgrade answered %q, want 101", status)
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil || line == "\r\n" {
			break
		}
	}
	fmt.Fprint(conn, "ping\n")
	if got, _ := r.ReadString('\n'); got != "echo ping\n" {
		t.Errorf("over the WebSocket the app answered %q, want \"echo ping\"", got)
	}
}

// A dev server SpinUI started gets a frame address, through the proxy, as
// well as its own; a static preview origin, which SpinUI serves itself,
// doesn't. Stopping the server closes the proxy.
func TestDevServerSnapshotGivesAFrameAddress(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		fmt.Fprint(w, "the app")
	}))
	defer app.Close()
	var port int
	fmt.Sscan(addrPort(t, app.Listener.Addr().String()), &port)

	e := &devServerEntry{project: "app", port: port, state: devServerReady, cmd: &exec.Cmd{}}
	snap := e.snapshot()
	if got, want := snap["url"], fmt.Sprintf("http://127.0.0.1:%d/", port); got != want {
		t.Errorf("url is %v, want the app's own %s", got, want)
	}
	frameURL, _ := snap["frameUrl"].(string)
	if frameURL == "" || frameURL == snap["url"] {
		t.Fatalf("frameUrl is %q, want the proxy's address", frameURL)
	}
	if again := e.snapshot()["frameUrl"]; again != frameURL {
		t.Errorf("a second look started another proxy: %v, then %v", frameURL, again)
	}
	res, err := http.Get(frameURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "the app" || res.Header.Get("X-Frame-Options") != "" {
		t.Errorf("through the frame address: %q, X-Frame-Options %q", body, res.Header.Get("X-Frame-Options"))
	}

	static := &devServerEntry{project: "site", port: port, state: devServerReady, httpServer: &http.Server{}}
	if got, ok := static.snapshot()["frameUrl"]; ok {
		t.Errorf("a static preview origin got a frame address: %v", got)
	}

	e.mu.Lock()
	proxy := e.frameProxy
	e.mu.Unlock()
	_ = proxy.Close()
	e.mu.Lock()
	e.frameProxy, e.framePort = nil, 0
	e.mu.Unlock()
	if _, err := http.Get(frameURL); err == nil {
		t.Errorf("the proxy still answers after it was closed")
	}
}

func addrPort(t *testing.T, addr string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	return port
}
