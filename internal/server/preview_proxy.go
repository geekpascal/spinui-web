package server

import (
	"context"
	"fmt"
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
	srv := &http.Server{Handler: newFrameProxy(e.livePort)}
	go func() { _ = srv.Serve(ln) }()
	e.frameProxy = srv
	e.framePort = ln.Addr().(*net.TCPAddr).Port
	return e.framePort, nil
}

// newFrameProxy forwards every request to the app on appPort() as the
// browser sent it (Host too, so the app builds links back to the proxy and
// its origin checks see the address the browser used), and lets the app's
// pages be framed.
func newFrameProxy(appPort func() int) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", appPort())})
			pr.Out.Host = pr.In.Host
		},
		ModifyResponse: func(resp *http.Response) error {
			allowFraming(resp.Header)
			if loc := resp.Header.Get("Location"); loc != "" && resp.Request != nil {
				resp.Header.Set("Location", backThroughProxy(loc, appPort(), resp.Request.Host))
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
