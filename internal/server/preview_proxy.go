package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// A dev server's app often says it mustn't be shown inside another site's
// page: Flask security setups, Django, Rails and Express's helmet send
// X-Frame-Options or a Content-Security-Policy frame-ancestors by default.
// SpinUI's preview frame is on another port, so another site to the
// browser, and Chrome shows "localhost refused to connect" in place of the
// app, though it opens fine in a tab of its own.
//
// The preview frame loads such an app through a proxy of SpinUI's own on a
// loopback port, which passes everything through (WebSockets for hot reload
// too) and takes out only those two headers. "Open in new tab", the Ports
// panel and the agent's tools keep the app's own address.
//
// Pages the frame loads through it get the preview bridge
// (preview_bridge.go), so they report their errors and routes to SpinUI and
// elements can be picked from them, as on a static preview.

// startFrameProxyLocked starts e's frame proxy if it hasn't one, and
// returns its port. e.mu must be held.
func (e *devServerEntry) startFrameProxyLocked() (int, error) {
	if e.frameProxy != nil {
		return e.framePort, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	srv := &http.Server{Handler: newFrameProxy(frameProxyApp{
		port:         e.livePort,
		studioOrigin: e.getStudioOrigin,
		sawCookies:   e.noteFrameCookies,
	})}
	go func() { _ = srv.Serve(ln) }()
	e.frameProxy = srv
	e.framePort = ln.Addr().(*net.TCPAddr).Port
	return e.framePort, nil
}

// frameProxyApp is what the frame proxy knows of the app it shows.
type frameProxyApp struct {
	port func() int
	// studioOrigin is the SpinUI origin the bridge in the frame's pages
	// reports to; "" (or nil) puts no bridge in.
	studioOrigin func() string
	// sawCookies, if set, hears each request's Cookie header, and whether
	// it loads a page into the frame.
	sawCookies func(header string, page bool)
}

// newFrameProxy forwards every request to the app as the browser sent it
// (Host too, so the app builds links back to the proxy and its origin checks
// see the address the browser used), lets the app's pages be framed, and
// puts the bridge in the pages the frame loads.
func newFrameProxy(app frameProxyApp) http.Handler {
	bridgeOrigin := func() string {
		if app.studioOrigin == nil {
			return ""
		}
		return app.studioOrigin()
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", app.port())})
			pr.Out.Host = pr.In.Host
			page := isFramePage(pr.In)
			if app.sawCookies != nil {
				app.sawCookies(strings.Join(pr.In.Header.Values("Cookie"), "; "), page)
			}
			if page && bridgeOrigin() != "" {
				// The page comes unpacked, so the bridge can go in: Go's
				// transport asks for gzip itself and unpacks it.
				pr.Out.Header.Del("Accept-Encoding")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			allowFraming(resp.Header)
			if loc := resp.Header.Get("Location"); loc != "" && resp.Request != nil {
				resp.Header.Set("Location", backThroughProxy(loc, app.port(), resp.Request.Host))
			}
			if origin := bridgeOrigin(); origin != "" && takesBridge(resp) {
				script := previewBridgeScriptFor(origin)
				allowBridgeScript(resp.Header, script)
				resp.Body = &bridgeInjector{src: resp.Body, tag: previewBridgeTag(script)}
				resp.Header.Del("Content-Length")
				resp.ContentLength = -1
			}
			return nil
		},
		// Server-sent events and streamed pages arrive as they're written.
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == context.Canceled {
				return
			}
			http.Error(w, "SpinUI couldn't reach the app's server: "+err.Error(), http.StatusBadGateway)
		},
	}
}

// isFramePage says whether r loads a page into the frame, rather than a
// script, a picture or a fetch of the page's.
func isFramePage(r *http.Request) bool {
	return r.Header.Get("Sec-Fetch-Dest") == "iframe"
}

// takesBridge says whether resp is a page for the frame the bridge can go
// in: HTML with a body, not packed in a way Go's transport didn't unpack.
func takesBridge(resp *http.Response) bool {
	if resp.Request == nil || !isFramePage(resp.Request) || resp.Request.Method == http.MethodHead {
		return false
	}
	if resp.StatusCode < 200 || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified {
		return false
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return false
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return err == nil && media == "text/html"
}

// bridgeInjector hands a page on as it comes, with the bridge put in where
// bridgePlace says as soon as that is known, so a page that streams in
// still shows as it comes.
type bridgeInjector struct {
	src    io.ReadCloser
	tag    string
	seen   []byte // what has come while the place isn't known yet
	ready  []byte // to hand on before reading more
	placed bool
	err    error // the read that ended the wait
}

func (b *bridgeInjector) Read(p []byte) (int, error) {
	for len(b.ready) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		if b.placed {
			return b.src.Read(p)
		}
		chunk := make([]byte, 16<<10)
		n, err := b.src.Read(chunk)
		b.seen = append(b.seen, chunk[:n]...)
		if at, ok := bridgePlace(string(b.seen), err != nil); ok {
			b.ready = append(append(append(make([]byte, 0, len(b.seen)+len(b.tag)), b.seen[:at]...), b.tag...), b.seen[at:]...)
			b.seen, b.placed = nil, true
		}
		b.err = err
	}
	n := copy(p, b.ready)
	b.ready = b.ready[n:]
	return n, nil
}

func (b *bridgeInjector) Close() error { return b.src.Close() }

// allowBridgeScript lets the bridge run under a Content-Security-Policy that
// blocks inline scripts: the script's hash goes into the directive that
// decides them. A policy that runs inline scripts already is left as it is,
// as a hash there would stop the app's own.
func allowBridgeScript(h http.Header, script string) {
	sum := sha256.Sum256([]byte(script))
	hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	for _, name := range []string{"Content-Security-Policy", "Content-Security-Policy-Report-Only"} {
		values := h.Values(name)
		if len(values) == 0 {
			continue
		}
		h.Del(name)
		for _, value := range values {
			// One header can hold several policies, separated by commas;
			// each must let the bridge run.
			policies := strings.Split(value, ",")
			for i, policy := range policies {
				policies[i] = withScriptHash(policy, hash)
			}
			h.Add(name, strings.Join(policies, ", "))
		}
	}
}

// withScriptHash is policy with hash let in where it decides inline
// scripts: script-src-elem, else script-src, else a script-src made from
// default-src. A policy without them doesn't limit scripts.
func withScriptHash(policy, hash string) string {
	var directives [][]string
	for _, d := range strings.Split(policy, ";") {
		if fields := strings.Fields(d); len(fields) > 0 {
			directives = append(directives, fields)
		}
	}
	find := func(name string) int {
		for i, d := range directives {
			if strings.EqualFold(d[0], name) {
				return i
			}
		}
		return -1
	}
	at := find("script-src-elem")
	if at < 0 {
		at = find("script-src")
	}
	if at < 0 {
		def := find("default-src")
		if def < 0 {
			return policy
		}
		directives = append(directives, append([]string{"script-src"}, directives[def][1:]...))
		at = len(directives) - 1
	}
	sources := directives[at][1:]
	if runsInlineScripts(sources) {
		return policy
	}
	if len(sources) == 1 && strings.EqualFold(sources[0], "'none'") {
		sources = nil
	}
	directives[at] = append(append([]string{directives[at][0]}, sources...), hash)
	parts := make([]string, len(directives))
	for i, d := range directives {
		parts[i] = strings.Join(d, " ")
	}
	return strings.Join(parts, "; ")
}

// runsInlineScripts says whether sources let any inline script run:
// 'unsafe-inline', which a nonce, a hash or 'strict-dynamic' switch off.
func runsInlineScripts(sources []string) bool {
	unsafe := false
	for _, s := range sources {
		s = strings.ToLower(s)
		switch {
		case s == "'unsafe-inline'":
			unsafe = true
		case s == "'strict-dynamic'", strings.HasPrefix(s, "'nonce-"), strings.HasPrefix(s, "'sha256-"),
			strings.HasPrefix(s, "'sha384-"), strings.HasPrefix(s, "'sha512-"):
			return false
		}
	}
	return unsafe
}

// allowFraming takes out what stops a page from being shown in a frame: the
// X-Frame-Options header and a Content-Security-Policy's frame-ancestors
// directive. The rest of the policy stays.
func allowFraming(h http.Header) {
	h.Del("X-Frame-Options")
	for _, name := range []string{"Content-Security-Policy", "Content-Security-Policy-Report-Only"} {
		values := h.Values(name)
		if len(values) == 0 {
			continue
		}
		h.Del(name)
		for _, value := range values {
			// One header can hold several policies, separated by commas.
			var policies []string
			for _, policy := range strings.Split(value, ",") {
				var kept []string
				for _, directive := range strings.Split(policy, ";") {
					d := strings.TrimSpace(directive)
					if d == "" {
						continue
					}
					if fields := strings.Fields(d); strings.EqualFold(fields[0], "frame-ancestors") {
						continue
					}
					kept = append(kept, d)
				}
				if len(kept) > 0 {
					policies = append(policies, strings.Join(kept, "; "))
				}
			}
			if len(policies) > 0 {
				h.Add(name, strings.Join(policies, ", "))
			}
		}
	}
}

// backThroughProxy points a redirect at the app's own port (an app that
// knows its address, say) back through the proxy, so the frame stays on it.
func backThroughProxy(location string, appPort int, proxyHost string) string {
	u, err := url.Parse(location)
	if err != nil || u.Host == "" || proxyHost == "" {
		return location
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil || port != fmt.Sprint(appPort) {
		return location
	}
	switch strings.Trim(host, "[]") {
	case "127.0.0.1", "localhost", "::1":
		u.Host = proxyHost
		return u.String()
	}
	return location
}
