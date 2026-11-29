package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// SpinUI's API can run shell commands, read and write files anywhere the user
// opens, and spend the user's provider credit — and it has no login. Three
// things keep it to the person sitting at this machine:
//
//  1. It listens on loopback only (listenHost).
//  2. Every request must name a loopback Host (or one the user allowed), which
//     defeats DNS rebinding: a hostile site that re-points its own name at
//     127.0.0.1 still sends its own name in the Host header.
//  3. Browser requests to /api/ must come from SpinUI's own origin — the exact
//     port it serves on. Previews and dev servers run on other ports, so a
//     generated or cloned app cannot drive the API, and neither can any other
//     website the user happens to have open.

// listenHost is the interface the main server binds to. SPINUI_HOST overrides
// it; anything other than loopback exposes the API to the network.
func listenHost() string {
	if h := strings.TrimSpace(os.Getenv("SPINUI_HOST")); h != "" {
		return h
	}
	return "127.0.0.1"
}

// isLoopbackHost reports whether h (a bare host, optionally bracketed) only
// ever reaches this machine.
func isLoopbackHost(h string) bool {
	h = strings.Trim(strings.ToLower(strings.TrimSpace(h)), "[]")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// listenLoopback opens the listeners for host:port. For the default loopback
// bind it also opens [::1], because browsers resolve "localhost" to ::1 first
// on many systems. A missing IPv6 stack is not an error.
func listenLoopback(host, port string) ([]net.Listener, error) {
	primary, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	listeners := []net.Listener{primary}
	if host == "127.0.0.1" {
		actual := fmt.Sprint(primary.Addr().(*net.TCPAddr).Port)
		if v6, err := net.Listen("tcp", net.JoinHostPort("::1", actual)); err == nil {
			listeners = append(listeners, v6)
		}
	}
	return listeners, nil
}

// requestGuard enforces the Host and Origin rules above.
type requestGuard struct {
	port         string
	extraHosts   map[string]bool
	extraOrigins map[string]bool
}

func newRequestGuard(port string) *requestGuard {
	g := &requestGuard{
		port:         port,
		extraHosts:   make(map[string]bool),
		extraOrigins: make(map[string]bool),
	}
	addOrigin := func(raw string) {
		raw = strings.TrimRight(strings.TrimSpace(raw), "/")
		if raw == "" {
			return
		}
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return
		}
		g.extraOrigins[strings.ToLower(u.Scheme+"://"+u.Host)] = true
		g.extraHosts[strings.ToLower(u.Hostname())] = true
	}
	addOrigin(os.Getenv("SPINUI_PUBLIC_URL"))
	for _, part := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		addOrigin(part)
	}
	for _, part := range strings.Split(os.Getenv("SPINUI_ALLOWED_HOSTS"), ",") {
		if h := strings.Trim(strings.ToLower(strings.TrimSpace(part)), "[]"); h != "" {
			g.extraHosts[h] = true
		}
	}
	if h := strings.Trim(strings.ToLower(listenHost()), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		g.extraHosts[h] = true
	}
	return g
}

func (g *requestGuard) hostAllowed(hostHeader string) bool {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "" {
		// HTTP/1.0 clients may omit Host; they are not browsers.
		return true
	}
	return isLoopbackHost(host) || g.extraHosts[host]
}

// originAllowed accepts SpinUI's own origin on any loopback name, plus origins
// the user configured. "null" (sandboxed documents) never qualifies.
func (g *requestGuard) originAllowed(origin string) bool {
	origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if isLoopbackHost(u.Hostname()) && u.Port() == g.port {
		return true
	}
	return g.extraOrigins[u.Scheme+"://"+u.Host]
}

func (g *requestGuard) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.hostAllowed(r.Host) {
			http.Error(w, "SpinUI only answers to localhost. Add other host names with SPINUI_ALLOWED_HOSTS.", http.StatusForbidden)
			return
		}

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		allowedOrigin := origin != "" && g.originAllowed(origin)
		if allowedOrigin {
			h := w.Header()
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
		}

		if strings.HasPrefix(r.URL.Path, "/api/") && !g.apiRequestAllowed(r, origin, allowedOrigin) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "cross-origin request blocked: SpinUI's API only accepts requests from its own page",
			})
			return
		}

		if r.Method == http.MethodOptions {
			if origin != "" && !allowedOrigin {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// apiRequestAllowed decides whether a request may reach an /api/ handler.
// Non-browser clients (the spinui CLI, curl) send neither Origin nor
// Sec-Fetch-Site and are allowed: anything that can already run code as this
// user could read the same files directly.
func (g *requestGuard) apiRequestAllowed(r *http.Request, origin string, allowedOrigin bool) bool {
	if origin != "" {
		return allowedOrigin
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
	case "", "same-origin", "none":
		return true
	default:
		// cross-site / same-site with no Origin: an <img>, <link> or navigation
		// launched by some other page.
		return false
	}
}
