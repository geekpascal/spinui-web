package planview

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
)

// Pages serves many plans' pages from an app's own server, each under
// /p/<token>/: how the IDE shows each agent's plan. Hand it the paths it
// Serves. The app's own guard checks the Host header and the origin of
// requests; each page still checks its posts come from itself.
type Pages struct {
	mu    sync.Mutex
	byKey map[string]*Server
	used  map[*Server]uint64 // when each page was last asked for or served
	tick  uint64
}

// maxPages is how many pages stay open. Each watches its plan, so past
// this the least recently used one closes; asked for again, it opens anew.
const maxPages = 16

// NewPages makes an empty set of pages.
func NewPages() *Pages {
	return &Pages{byKey: map[string]*Server{}, used: map[*Server]uint64{}}
}

// Page is the page for key (one plan's owner, such as a chat's agent),
// made with host the first time it's asked for.
func (p *Pages) Page(key string, host func() Host) *Server {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.byKey[key]; ok {
		p.touch(s)
		return s
	}
	if len(p.byKey) >= maxPages {
		p.closeOldest()
	}
	s := New(host())
	s.mounted = true
	p.byKey[key] = s
	p.touch(s)
	go s.watch()
	return s
}

// touch marks s as just used. The caller holds p.mu.
func (p *Pages) touch(s *Server) {
	p.tick++
	p.used[s] = p.tick
}

// closeOldest closes the least recently used page. The caller holds p.mu.
func (p *Pages) closeOldest() {
	var oldKey string
	var old *Server
	for k, s := range p.byKey {
		if old == nil || p.used[s] < p.used[old] {
			oldKey, old = k, s
		}
	}
	if old != nil {
		delete(p.byKey, oldKey)
		delete(p.used, old)
		old.Close()
	}
}

// Lookup is the page for key, if it was made.
func (p *Pages) Lookup(key string) (*Server, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.byKey[key]
	return s, ok
}

// Close stops every page's watcher and stream.
func (p *Pages) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.byKey {
		s.Close()
	}
}

// Serves reports whether path is one of the pages', so an app can leave
// every other /p/ path to its own routes.
func (p *Pages) Serves(path string) bool {
	return p.find(path) != nil
}

// ServeHTTP hands /p/<token>/… to the page with that token.
func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	page := p.find(r.URL.Path)
	if page == nil {
		http.NotFound(w, r)
		return
	}
	page.ServeHTTP(w, r)
}

// find is the page path is for, if any.
func (p *Pages) find(path string) *Server {
	rest, ok := strings.CutPrefix(path, "/p/")
	if !ok {
		return nil
	}
	tok, _, _ := strings.Cut(rest, "/")
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.byKey {
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) == 1 {
			p.touch(s)
			return s
		}
	}
	return nil
}
