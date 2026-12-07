package browser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrBlocked is what a Dial for LookAt returns, wrapped, for an address a
// page from the internet may not reach: this computer or a private network.
var ErrBlocked = errors.New("the address is on this computer or a private network")

// guardMaxBytes is how much a page may download in all, through the guard.
const guardMaxBytes = 64 << 20

// guard is an HTTP proxy that the browser sends all its traffic through, so
// every connection a page makes (the page itself, a redirect, an image, a
// script's fetch, a WebSocket) is made by dial, which refuses this computer
// and the local network. dial resolves the name and connects to the address
// it checked, so a name that later resolves somewhere else can't get past it.
type guard struct {
	ln    net.Listener
	srv   *http.Server
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	plain *http.Transport
	bytes atomic.Int64

	mu      sync.Mutex
	blocked map[string]bool // host:port refused
	conns   map[net.Conn]bool
}

func startGuard(dial func(ctx context.Context, network, addr string) (net.Conn, error)) (*guard, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	g := &guard{ln: ln, dial: dial, blocked: map[string]bool{}, conns: map[net.Conn]bool{}}
	g.plain = &http.Transport{
		Proxy:                 nil,
		DialContext:           g.dialChecked,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConnsPerHost:   4,
	}
	g.srv = &http.Server{Handler: g, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = g.srv.Serve(ln) }()
	return g, nil
}

// addr is the proxy's address, for --proxy-server.
func (g *guard) addr() string { return g.ln.Addr().String() }

// close stops the proxy and every connection through it.
func (g *guard) close() {
	_ = g.srv.Close()
	g.plain.CloseIdleConnections()
	g.mu.Lock()
	for c := range g.conns {
		_ = c.Close()
	}
	g.mu.Unlock()
}

// refused lists the addresses the page tried to reach and wasn't let, sorted.
func (g *guard) refused() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, 0, len(g.blocked))
	for a := range g.blocked {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func (g *guard) wasRefused(hostport string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.blocked[strings.ToLower(hostport)]
}

func (g *guard) dialChecked(ctx context.Context, network, addr string) (net.Conn, error) {
	if g.bytes.Load() > guardMaxBytes {
		return nil, fmt.Errorf("the page downloaded more than %d MB", guardMaxBytes>>20)
	}
	c, err := g.dial(ctx, network, addr)
	if errors.Is(err, ErrBlocked) {
		g.mu.Lock()
		g.blocked[strings.ToLower(addr)] = true
		g.mu.Unlock()
	}
	return c, err
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		g.tunnel(w, r)
		return
	}
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "not a proxy request", http.StatusBadRequest)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive", "Te", "Trailer", "Upgrade"} {
		out.Header.Del(h)
	}
	resp, err := g.plain.RoundTrip(out)
	if err != nil {
		g.fail(w, err)
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	n, _ := io.Copy(w, io.LimitReader(resp.Body, max(0, guardMaxBytes-g.bytes.Load())))
	g.bytes.Add(n)
}

// tunnel joins the browser to the address it asked for (https and
// WebSockets), once dial has allowed it.
func (g *guard) tunnel(w http.ResponseWriter, r *http.Request) {
	server, err := g.dialChecked(r.Context(), "tcp", r.Host)
	if err != nil {
		g.fail(w, err)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = server.Close()
		http.Error(w, "can't tunnel", http.StatusInternalServerError)
		return
	}
	client, buf, err := hj.Hijack()
	if err != nil {
		_ = server.Close()
		return
	}
	g.track(client, server)
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		g.untrack(client, server)
		return
	}
	if n := buf.Reader.Buffered(); n > 0 {
		pending, _ := buf.Reader.Peek(n)
		_, _ = server.Write(pending)
	}
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		n, _ := io.Copy(dst, io.LimitReader(src, guardMaxBytes))
		g.bytes.Add(n)
		done <- struct{}{}
	}
	go pipe(server, client)
	go pipe(client, server)
	<-done
	g.untrack(client, server)
	<-done
}

func (g *guard) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrBlocked) {
		http.Error(w, "SpinUI blocked this request: "+ErrBlocked.Error(), http.StatusForbidden)
		return
	}
	http.Error(w, err.Error(), http.StatusBadGateway)
}

func (g *guard) track(conns ...net.Conn) {
	g.mu.Lock()
	for _, c := range conns {
		g.conns[c] = true
	}
	g.mu.Unlock()
}

func (g *guard) untrack(conns ...net.Conn) {
	g.mu.Lock()
	for _, c := range conns {
		delete(g.conns, c)
		_ = c.Close()
	}
	g.mu.Unlock()
}
