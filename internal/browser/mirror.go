package browser

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"spinui/internal/steps"
)

// MirrorOptions says how much of a site to copy and how to reach it.
type MirrorOptions struct {
	// Dial makes every connection, the browser's and the follow-up
	// downloads. It must refuse this computer and private networks.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// MaxPages is how many of the site's pages to copy, the first one
	// included, following its links. Default 1.
	MaxPages int
	// MaxFiles and MaxBytes cap the copy (defaults 1500 files, 300 MB).
	MaxFiles int
	MaxBytes int64

	// prepare runs on each page before it loads; inspect, after it has been
	// scrolled through, is back at the top and its files are kept (files is
	// the copy so far), on the first page only (first) or every page.
	// DesignKit reads the page with them.
	prepare func(ctx context.Context, p *Page) error
	inspect func(ctx context.Context, p *Page, vp Viewport, first bool, files []*MirrorFile)
	// visitTime is how long one page may take at one size (default 90s).
	visitTime time.Duration
}

// MirrorFile is one file of a copied site.
type MirrorFile struct {
	URL  string // where it came from
	Path string // where it goes in the copy: slash-separated, no leading slash
	Type string // its content type
	Data []byte
}

// MirrorSkip is something the copy left out, and why.
type MirrorSkip struct {
	URL    string
	Reason string
}

// Mirror is a copy of a site, ready to be written to a folder and served
// from that folder as the site's root.
type Mirror struct {
	URL      string   // the first page, after any redirect
	Pages    []string // the pages' paths in the copy, the first page first
	Files    []*MirrorFile
	Trackers []string // hosts of the analytics and tracking scripts left out
	Skipped  []MirrorSkip
	Blocked  []string // private addresses the site tried to reach

	paths map[string]string // each address kept, to its file's path
}

// Bytes is the copy's size.
func (m *Mirror) Bytes() int64 {
	var n int64
	for _, f := range m.Files {
		n += int64(len(f.Data))
	}
	return n
}

const (
	mirrorMaxFiles    = 1500
	mirrorMaxBytes    = 300 << 20
	mirrorMaxFileSize = 64 << 20
	mirrorMaxPages    = 30
	// mirrorFollowRounds is how many times references found in the copied
	// files are followed: a script that names a script that names an image.
	mirrorFollowRounds = 6
)

const desktopUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// MirrorSite copies a public site so it can be served from a folder and
// look and work as the original does. It opens each page in a private
// headless browser, scrolls through it at desktop and phone size so that
// lazy images and code load, and keeps every file the page loaded, exactly
// as the server sent it. Then it follows what those files name that the
// visit didn't load (code chunks loaded on demand, fonts in stylesheets,
// images in hidden parts), and points the files' links to other hosts at
// their copies. Analytics and tracking scripts are left out.
func MirrorSite(ctx context.Context, pageURL string, opts MirrorOptions) (*Mirror, error) {
	if opts.Dial == nil {
		return nil, errors.New("MirrorSite needs a Dial")
	}
	if opts.MaxPages <= 0 {
		opts.MaxPages = 1
	}
	opts.MaxPages = min(opts.MaxPages, mirrorMaxPages)
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = mirrorMaxFiles
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = mirrorMaxBytes
	}
	step := steps.Start(ctx, "Opening it at desktop size")
	b, g, err := launchGuarded(ctx, opts.Dial)
	if err != nil {
		return nil, err
	}
	defer g.close()
	defer b.Close()

	m := &mirrorer{
		opts:     opts,
		client:   dialClient(opts.Dial),
		byURL:    map[string]*MirrorFile{},
		byPath:   map[string]*MirrorFile{},
		skipped:  map[string]string{},
		trackers: map[string]bool{},
		pageSet:  map[string]bool{},
	}
	queue := []string{pageURL}
	queued := map[string]bool{}
	if u, err := url.Parse(pageURL); err == nil {
		queued[pageKey(u)] = true
	}
	var more *steps.Step // for the pages after the first
	for len(queue) > 0 && len(m.pages) < opts.MaxPages {
		next := queue[0]
		queue = queue[1:]
		first := m.origin == nil
		if !first && more == nil {
			more = steps.Start(ctx, "Opening its other pages")
		}
		views := []Viewport{Desktop}
		if first {
			views = append(views, Phone)
		}
		var page *MirrorFile
		for _, vp := range views {
			if first && vp.Mobile {
				step = steps.Start(ctx, "Opening it at phone size")
			} else if !first {
				step = nil
			}
			p, err := m.visit(ctx, b, g, next, vp, first, step)
			if err != nil {
				if first {
					return nil, err
				}
				m.skip(next, "the page didn't load: "+err.Error())
				break
			}
			if page == nil {
				page = p
			}
		}
		if page == nil {
			continue
		}
		if !m.pageSet[page.Path] {
			m.pageSet[page.Path] = true
			m.pages = append(m.pages, page.Path)
		}
		more.Count(m.pageCount())
		if opts.MaxPages > 1 {
			for _, link := range pageLinks(page) {
				if u, err := url.Parse(link); err == nil && m.sameSite(u) && !looksLikeAction(u) && !queued[pageKey(u)] {
					queued[pageKey(u)] = true
					queue = append(queue, link)
				}
			}
		}
	}
	if m.origin == nil {
		return nil, errors.New("the page didn't load")
	}
	more.Done("Opened its other pages", m.pageCount())
	m.follow(ctx)
	m.clearFolders()
	m.rewrite()

	out := &Mirror{URL: m.start, Pages: m.pages, Blocked: g.refused(), paths: map[string]string{}}
	for u, f := range m.byURL {
		out.paths[u] = f.Path
	}
	for _, f := range m.files {
		out.Files = append(out.Files, f)
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	for host := range m.trackers {
		out.Trackers = append(out.Trackers, host)
	}
	sort.Strings(out.Trackers)
	for u, why := range m.skipped {
		out.Skipped = append(out.Skipped, MirrorSkip{URL: u, Reason: why})
	}
	sort.Slice(out.Skipped, func(i, j int) bool { return out.Skipped[i].URL < out.Skipped[j].URL })
	return out, nil
}

// launchGuarded starts a private headless browser whose every connection
// is made by dial, through a guard proxy: the browser can't reach this
// computer or the local network, even through a redirect or a script.
func launchGuarded(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (*Browser, *guard, error) {
	g, err := startGuard(dial)
	if err != nil {
		return nil, nil, err
	}
	flags := []string{
		"--proxy-server=http://" + g.addr(),
		// Chrome goes straight to this computer unless told not to.
		"--proxy-bypass-list=<-loopback>",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--disable-quic",
	}
	b, err := launch(ctx, flags)
	if err != nil && ctx.Err() == nil {
		b, err = launch(ctx, flags) // a slow start is often a one-off
	}
	if err != nil {
		g.close()
		return nil, nil, err
	}
	_, _ = b.conn.call(ctx, "", "Browser.setDownloadBehavior", map[string]any{"behavior": "deny"})
	return b, g, nil
}

// dialClient downloads over dial, as the browser does through its guard.
func dialClient(dial func(ctx context.Context, network, addr string) (net.Conn, error)) *http.Client {
	return &http.Client{
		Timeout: 45 * time.Second,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dial,
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			MaxIdleConnsPerHost:   4,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

type mirrorer struct {
	opts     MirrorOptions
	client   *http.Client
	origin   *url.URL // the first page's, after redirects
	start    string
	files    []*MirrorFile
	byURL    map[string]*MirrorFile
	byPath   map[string]*MirrorFile
	scanned  int // files[:scanned] have had their references followed
	bytes    int64
	full     bool
	pages    []string
	pageSet  map[string]bool
	skipped  map[string]string
	trackers map[string]bool
}

func (m *mirrorer) skip(u, why string) {
	if _, done := m.byURL[u]; !done {
		if _, seen := m.skipped[u]; !seen {
			m.skipped[u] = why
		}
	}
}

// sameSite reports whether u is on the copied site's own host.
func (m *mirrorer) sameSite(u *url.URL) bool {
	return m.origin != nil && strings.EqualFold(u.Host, m.origin.Host) && (u.Scheme == "http" || u.Scheme == "https")
}

// netEntry is one request a page made, as the browser reported it.
type netEntry struct {
	url, method, kind, frame string
	status                   int
	mime                     string
	done, failed, canceled   bool
	errText                  string
}

// netWatch follows a tab's network: what it asked for, what came back, and
// when it went quiet.
type netWatch struct {
	mu       sync.Mutex
	entries  map[string]*netEntry
	order    []string
	inflight map[string]bool
	lastNet  time.Time
	loaded   chan struct{}
	offs     []func()
}

func watchNet(p *Page) *netWatch {
	w := &netWatch{entries: map[string]*netEntry{}, inflight: map[string]bool{}, lastNet: time.Now(), loaded: make(chan struct{}, 1)}
	w.offs = []func(){
		p.On("Page.loadEventFired", func(json.RawMessage) {
			select {
			case w.loaded <- struct{}{}:
			default:
			}
		}),
		p.On("Network.requestWillBeSent", func(raw json.RawMessage) {
			var ev struct {
				RequestID string `json:"requestId"`
				Type      string `json:"type"`
				FrameID   string `json:"frameId"`
				Request   struct {
					URL    string `json:"url"`
					Method string `json:"method"`
				} `json:"request"`
			}
			_ = json.Unmarshal(raw, &ev)
			w.mu.Lock()
			defer w.mu.Unlock()
			e := w.entries[ev.RequestID]
			if e == nil {
				e = &netEntry{}
				w.entries[ev.RequestID] = e
				w.order = append(w.order, ev.RequestID)
			}
			// A redirect reuses the request's id with the new address.
			e.url, e.method, e.kind, e.frame = ev.Request.URL, ev.Request.Method, ev.Type, ev.FrameID
			w.inflight[ev.RequestID], w.lastNet = true, time.Now()
		}),
		p.On("Network.responseReceived", func(raw json.RawMessage) {
			var ev struct {
				RequestID string `json:"requestId"`
				Type      string `json:"type"`
				Response  struct {
					URL      string `json:"url"`
					Status   int    `json:"status"`
					MimeType string `json:"mimeType"`
				} `json:"response"`
			}
			_ = json.Unmarshal(raw, &ev)
			w.mu.Lock()
			defer w.mu.Unlock()
			if e := w.entries[ev.RequestID]; e != nil {
				e.status, e.mime = ev.Response.Status, ev.Response.MimeType
				if ev.Response.URL != "" {
					e.url = ev.Response.URL
				}
				if ev.Type != "" {
					e.kind = ev.Type
				}
			}
		}),
		p.On("Network.loadingFinished", func(raw json.RawMessage) { w.finish(raw, false) }),
		p.On("Network.loadingFailed", func(raw json.RawMessage) { w.finish(raw, true) }),
	}
	return w
}

func (w *netWatch) finish(raw json.RawMessage, failed bool) {
	var ev struct {
		RequestID string `json:"requestId"`
		ErrorText string `json:"errorText"`
		Canceled  bool   `json:"canceled"`
	}
	_ = json.Unmarshal(raw, &ev)
	w.mu.Lock()
	defer w.mu.Unlock()
	if e := w.entries[ev.RequestID]; e != nil {
		e.done, e.failed, e.canceled = true, failed, ev.Canceled
		if failed && !ev.Canceled {
			e.errText = ev.ErrorText
		}
	}
	delete(w.inflight, ev.RequestID)
	w.lastNet = time.Now()
}

func (w *netWatch) stop() {
	for _, off := range w.offs {
		off()
	}
}

// waitQuiet waits until nothing has been loading for half a second, or for
// at most max.
func (w *netWatch) waitQuiet(ctx context.Context, max time.Duration) error {
	for deadline := time.Now().Add(max); time.Now().Before(deadline); {
		w.mu.Lock()
		quiet := len(w.inflight) == 0 && time.Since(w.lastNet) > 500*time.Millisecond
		w.mu.Unlock()
		if quiet {
			return nil
		}
		if err := sleepCtx(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

// list returns the requests in the order they were made.
func (w *netWatch) list() []struct {
	id string
	e  netEntry
} {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]struct {
		id string
		e  netEntry
	}, 0, len(w.order))
	for _, id := range w.order {
		out = append(out, struct {
			id string
			e  netEntry
		}{id, *w.entries[id]})
	}
	return out
}

// openPage loads pageURL in a new tab at the viewport's size and waits for
// it to finish loading. The caller closes the tab and stops the watch.
func openPage(ctx context.Context, b *Browser, g *guard, pageURL string, vp Viewport, cacheOff bool, prepare func(context.Context, *Page, *netWatch) error) (*Page, *netWatch, string, error) {
	p, err := b.NewPage(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	w := watchNet(p)
	fail := func(err error) (*Page, *netWatch, string, error) {
		w.stop()
		p.Close()
		return nil, nil, "", err
	}
	if _, err := p.Call(ctx, "Page.enable", nil); err != nil {
		return fail(err)
	}
	if _, err := p.Call(ctx, "Network.enable", map[string]any{
		"maxTotalBufferSize": 256 << 20, "maxResourceBufferSize": mirrorMaxFileSize,
	}); err != nil {
		return fail(err)
	}
	_, _ = p.Call(ctx, "Runtime.enable", nil)
	if cacheOff {
		_, _ = p.Call(ctx, "Network.setCacheDisabled", map[string]any{"cacheDisabled": true})
	}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": vp.Width, "height": vp.Height, "deviceScaleFactor": 1, "mobile": vp.Mobile,
	}); err != nil {
		return fail(err)
	}
	ua := desktopUA
	if vp.Mobile {
		ua = phoneUA
		_, _ = p.Call(ctx, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5})
	}
	_, _ = p.Call(ctx, "Emulation.setUserAgentOverride", map[string]any{"userAgent": ua})
	if prepare != nil {
		if err := prepare(ctx, p, w); err != nil {
			return fail(err)
		}
	}

	res, err := p.Call(ctx, "Page.navigate", map[string]any{"url": pageURL})
	if err != nil {
		return fail(err)
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(res, &nav)
	if nav.ErrorText != "" {
		if g != nil {
			if refused := g.refused(); len(refused) > 0 {
				return fail(fmt.Errorf("the page sent the browser to %s, which is on this computer or a private network, so SpinUI stopped it", refused[0]))
			}
		}
		return fail(fmt.Errorf("the page didn't load: %s", nav.ErrorText))
	}
	select {
	case <-w.loaded:
	case <-time.After(25 * time.Second):
	case <-ctx.Done():
		return fail(ctx.Err())
	}
	if err := w.waitQuiet(ctx, 8*time.Second); err != nil {
		return fail(err)
	}
	href := pageURL
	if raw, err := evaluate(ctx, p, "location.href"); err == nil {
		_ = json.Unmarshal(raw, &href)
	}
	if g != nil {
		if u, err := url.Parse(href); err == nil && u.Host != "" {
			port := u.Port()
			if port == "" {
				port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
			}
			if hp := net.JoinHostPort(u.Hostname(), port); g.wasRefused(hp) {
				return fail(fmt.Errorf("the page sent the browser to %s, which is on this computer or a private network, so SpinUI stopped it", hp))
			}
		}
	}
	return p, w, href, nil
}

// scrollThroughJS scrolls a page to the bottom a screen at a time and back,
// so what loads as it comes into view loads. It returns the page's height.
const scrollThroughJS = `(async () => {
  const se = document.scrollingElement || document.documentElement;
  const wait = ms => new Promise(r => setTimeout(r, ms));
  const step = Math.max(200, Math.floor(innerHeight * 0.8));
  let y = 0;
  for (let i = 0; i < 80; i++) {
    if (y + innerHeight >= se.scrollHeight) break;
    y += step;
    scrollTo(0, y);
    await wait(120);
  }
  await wait(400);
  scrollTo(0, 0);
  return se.scrollHeight;
})()`

func mainFrameID(ctx context.Context, p *Page) string {
	raw, err := p.Call(ctx, "Page.getFrameTree", nil)
	if err != nil {
		return ""
	}
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	_ = json.Unmarshal(raw, &tree)
	return tree.FrameTree.Frame.ID
}

// fileCount is how many files the copy has: "167 files".
func (m *mirrorer) fileCount() string { return countOf(len(m.files), "file", "files") }

// pageCount is how many pages the copy has, and files.
func (m *mirrorer) pageCount() string {
	return countOf(len(m.pages), "page", "pages") + ", " + m.fileCount()
}

// countLoaded tells step how many files the copy would have with those the
// page has loaded so far, until stop is called. The copy mustn't change
// before that. pageURL is the page's address, for a site not opened yet.
func (m *mirrorer) countLoaded(ctx context.Context, p *Page, w *netWatch, pageURL string, step *steps.Step) (stop func()) {
	if step == nil {
		return func() {}
	}
	frame := mainFrameID(ctx, p)
	names := &mirrorer{origin: m.origin}
	if names.origin == nil {
		names.origin, _ = url.Parse(pageURL)
	}
	quit, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			fresh := map[string]bool{}
			for _, r := range w.list() {
				e := r.e
				u, err := url.Parse(e.url)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || isTracker(u) || !e.done || e.failed ||
					e.status < 200 || e.status > 299 || (e.method != "" && e.method != "GET") || (frame != "" && e.frame != "" && e.frame != frame) {
					continue
				}
				u.Fragment = ""
				if m.byURL[u.String()] != nil {
					continue
				}
				// As add tells files apart, but for their contents.
				name := names.pathFor(u, e.mime, e.kind == "Document")
				if u.RawQuery != "" && queryPicks(e.mime) {
					name += "?" + u.RawQuery
				} else if m.byPath[name] != nil {
					continue
				}
				fresh[name] = true
			}
			if n := len(m.files) + len(fresh); n > 0 {
				step.Count(countOf(n, "file", "files"))
			}
			select {
			case <-quit:
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()
	return func() { close(quit); <-stopped }
}

// visit opens one page at one size, scrolls through it, and keeps every
// file it loaded. It returns the page's own file. step, if any, is told how
// it goes, and is over once the files are kept.
func (m *mirrorer) visit(parent context.Context, b *Browser, g *guard, pageURL string, vp Viewport, first bool, step *steps.Step) (*MirrorFile, error) {
	limit := m.opts.visitTime
	if limit <= 0 {
		limit = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	stopCounting := func() {}
	p, w, href, err := openPage(ctx, b, g, pageURL, vp, true, func(ctx context.Context, p *Page, w *netWatch) error {
		stopCounting = m.countLoaded(ctx, p, w, pageURL, step)
		if m.opts.prepare == nil {
			return nil
		}
		return m.opts.prepare(ctx, p)
	})
	stopCounting()
	if err != nil {
		return nil, err
	}
	defer p.Close()
	defer w.stop()

	if m.origin == nil {
		u, err := url.Parse(href)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("the page ended up at %q", href)
		}
		m.origin, m.start = &url.URL{Scheme: u.Scheme, Host: u.Host}, href
	}
	step.Now("Scrolling through it at " + vp.Name + " size")
	stopCounting = m.countLoaded(ctx, p, w, href, step)
	if world, err := isolatedWorld(ctx, p); err == nil {
		_, _ = evaluateIn(ctx, p, world, scrollThroughJS)
	}
	_ = w.waitQuiet(ctx, 8*time.Second)
	stopCounting()

	frame := mainFrameID(ctx, p)
	var page *MirrorFile
	for _, r := range w.list() {
		e := r.e
		u, err := url.Parse(e.url)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		u.Fragment = ""
		key := u.String()
		isDoc := e.kind == "Document"
		switch {
		case frame != "" && e.frame != "" && e.frame != frame:
			if isDoc {
				m.skip(key, "an embedded frame from "+u.Host+"; the copy still loads it from there")
			}
			continue
		case isTracker(u):
			m.trackers[u.Hostname()] = true
			continue
		case e.method != "" && e.method != "GET":
			continue
		case e.kind == "WebSocket" || e.kind == "EventSource" || e.kind == "Ping" || e.kind == "CSPViolationReport" || e.kind == "Preflight":
			continue
		case !e.done || e.failed:
			if e.errText != "" {
				m.skip(key, "didn't load: "+e.errText)
			}
			continue
		case e.status < 200 || e.status > 299:
			if e.status != 0 {
				m.skip(key, fmt.Sprintf("the server answered %d", e.status))
			}
			continue
		}
		if f := m.byURL[key]; f != nil {
			if isDoc && page == nil {
				page = f
			}
			continue
		}
		var data []byte
		if raw, err := p.Call(ctx, "Network.getResponseBody", map[string]any{"requestId": r.id}); err == nil {
			var body struct {
				Body          string `json:"body"`
				Base64Encoded bool   `json:"base64Encoded"`
			}
			if json.Unmarshal(raw, &body) == nil {
				if body.Base64Encoded {
					data, _ = base64.StdEncoding.DecodeString(body.Body)
				} else {
					data = []byte(body.Body)
				}
			}
		} else {
			// The browser dropped it (too big for its buffer): download it.
			var ctype string
			if data, ctype, err = m.download(ctx, key); err != nil {
				m.skip(key, err.Error())
				continue
			}
			e.mime = ctype
		}
		f := m.add(u, e.mime, data, isDoc && (e.frame == "" || e.frame == frame))
		if isDoc && page == nil && f != nil {
			page = f
		}
	}
	if page == nil {
		// The document itself may have come from the cache or been dropped:
		// download it.
		u, _ := url.Parse(href)
		if u != nil {
			u.Fragment = ""
			if f := m.byURL[u.String()]; f != nil {
				page = f
			} else if data, ctype, err := m.download(ctx, u.String()); err == nil {
				page = m.add(u, ctype, data, true)
			}
		}
	}
	if page == nil {
		return nil, errors.New("couldn't keep the page itself")
	}
	step.Done("Scrolled through it at "+vp.Name+" size", m.fileCount())
	if m.opts.inspect != nil {
		m.opts.inspect(ctx, p, vp, first, m.files)
	}
	return page, nil
}

// download gets one file over the guarded connection.
func (m *mirrorer) download(ctx context.Context, raw string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", desktopUA)
	req.Header.Set("Accept", "*/*")
	resp, err := m.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlocked) {
			return nil, "", errors.New("it's on this computer or a private network")
		}
		return nil, "", fmt.Errorf("didn't download: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, mirrorMaxFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("didn't download: %v", err)
	}
	if len(data) > mirrorMaxFileSize {
		return nil, "", fmt.Errorf("it's over %d MB", mirrorMaxFileSize>>20)
	}
	return data, resp.Header.Get("Content-Type"), nil
}

// add keeps a file, if there's room and a place for it.
func (m *mirrorer) add(u *url.URL, ctype string, data []byte, page bool) *MirrorFile {
	key := u.String()
	if f := m.byURL[key]; f != nil {
		return f
	}
	if m.full || len(m.files) >= m.opts.MaxFiles || m.bytes+int64(len(data)) > m.opts.MaxBytes {
		m.full = true
		m.skip(key, "the copy reached its size limit")
		return nil
	}
	mt, _, _ := mime.ParseMediaType(ctype)
	if mt == "" {
		mt = http.DetectContentType(data)
		mt, _, _ = mime.ParseMediaType(mt)
	}
	if mt == "text/html" && !m.sameSite(u) {
		page = false
	}
	p := m.pathFor(u, mt, page)
	if p == "" {
		m.skip(key, "its address can't be a file name")
		return nil
	}
	if other := m.byPath[p]; other != nil {
		if !m.sameSite(u) || page || u.RawQuery == "" || bytes.Equal(other.Data, data) || !queryPicks(mt) {
			// The same file with another query string: a static server
			// ignores the query, so the first one serves both.
			m.byURL[key] = other
			return other
		}
		// Another file at the same address, picked by the query: an image
		// service's (/_next/image?url=…), say. It gets a name of its own,
		// and the pages are pointed at it.
		ext := path.Ext(p)
		p = strings.TrimSuffix(p, ext) + "-" + queryHash(u) + ext
		if !extMatches(ext, mt) {
			p += extFor(mt)
		}
		if other := m.byPath[p]; other != nil {
			m.byURL[key] = other
			return other
		}
	}
	f := &MirrorFile{URL: key, Path: p, Type: mt, Data: data}
	m.files = append(m.files, f)
	m.byURL[key] = f
	m.byPath[p] = f
	m.bytes += int64(len(data))
	delete(m.skipped, key)
	return f
}

// queryPicks reports whether an address's query says which file of a type to
// send: an image service's does, where a script's only names its version.
func queryPicks(mt string) bool {
	return strings.HasPrefix(mt, "image/") || strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "audio/") || strings.HasPrefix(mt, "font/") || mt == "text/css"
}

func queryHash(u *url.URL) string {
	sum := sha256.Sum256([]byte(u.RawQuery))
	return hex.EncodeToString(sum[:4])
}

// clearFolders moves files that are where a folder has to be: a page's data
// at /library when there's also /library/books, or a stylesheet at /fonts
// when the fonts are in /fonts/. Two things can't have one name on a disk.
func (m *mirrorer) clearFolders() {
	folders := map[string]bool{}
	for _, f := range m.files {
		for d := path.Dir(f.Path); d != "." && d != "/"; d = path.Dir(d) {
			folders[d] = true
		}
	}
	for _, f := range m.files {
		if !folders[f.Path] {
			continue
		}
		to := f.Path + "/index" + extFor(f.Type)
		switch {
		case f.Type == "text/html":
			to = f.Path + "/index.html" // served at the same address
		case extFor(f.Type) == "":
			to = f.Path + "/index.txt"
		}
		if m.byPath[to] != nil {
			to = f.Path + "/_" + path.Base(to)
		}
		if m.byPath[to] != nil || folders[to] {
			continue
		}
		delete(m.byPath, f.Path)
		f.Path = to
		m.byPath[to] = f
	}
}

var unsafeNameChars = strings.NewReplacer(`\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")

// pathFor is where a file goes in the copy: the site's own files at their
// own paths, so the copy works when served as the site's root, and other
// hosts' files under _ext/<host>/.
func (m *mirrorer) pathFor(u *url.URL, mt string, page bool) string {
	var segs []string
	for _, seg := range strings.Split(u.Path, "/") {
		switch {
		case seg == "":
			continue
		case seg == "." || seg == "..":
			return ""
		case strings.HasPrefix(seg, "."):
			// Hidden names (.well-known) aren't served from a folder.
			seg = "_" + seg[1:]
		}
		segs = append(segs, unsafeNameChars.Replace(seg))
	}
	p := strings.Join(segs, "/")
	same := m.sameSite(u)
	if !same {
		host := unsafeNameChars.Replace(strings.ToLower(u.Host))
		p = strings.TrimSuffix("_ext/"+host+"/"+p, "/")
	}
	if strings.HasSuffix(u.Path, "/") || p == "" {
		p = strings.TrimPrefix(p+"/index.html", "/")
	} else if page && same {
		if ext := strings.ToLower(path.Ext(p)); ext != ".html" && ext != ".htm" {
			p += "/index.html"
		}
	}
	if !same {
		ext := path.Ext(p)
		if u.RawQuery != "" {
			p = strings.TrimSuffix(p, ext) + "-" + queryHash(u) + ext
		}
		// A stylesheet or a script is used only when it's served as one, and
		// a folder serves by extension.
		if want := extFor(mt); want != "" && !extMatches(path.Ext(p), mt) {
			p += want
		}
	} else if want := extFor(mt); want != "" && path.Ext(p) == "" && (mt == "text/css" || strings.HasSuffix(mt, "javascript")) {
		p += want // the same, for the site's own /fonts?family=… stylesheet
	}
	return p
}

var mimeExts = map[string][]string{
	"text/css":               {".css"},
	"text/javascript":        {".js", ".mjs"},
	"application/javascript": {".js", ".mjs"},
	"application/json":       {".json"},
	"text/html":              {".html", ".htm"},
	"image/png":              {".png"},
	"image/jpeg":             {".jpg", ".jpeg"},
	"image/gif":              {".gif"},
	"image/webp":             {".webp"},
	"image/avif":             {".avif"},
	"image/svg+xml":          {".svg"},
	"image/x-icon":           {".ico"},
	"font/woff2":             {".woff2"},
	"font/woff":              {".woff"},
	"font/ttf":               {".ttf"},
	"font/otf":               {".otf"},
	"audio/mpeg":             {".mp3"},
	"video/mp4":              {".mp4"},
	"video/webm":             {".webm"},
}

func extFor(mt string) string {
	if exts := mimeExts[mt]; len(exts) > 0 {
		return exts[0]
	}
	return ""
}

func extMatches(ext, mt string) bool {
	ext = strings.ToLower(ext)
	for _, e := range mimeExts[mt] {
		if e == ext {
			return true
		}
	}
	return false
}

// isText reports whether a file is text the copy may need to read or
// rewrite: a page, a stylesheet, a script, data or an SVG.
func isText(f *MirrorFile) bool {
	switch {
	case strings.HasPrefix(f.Type, "text/"), strings.HasSuffix(f.Type, "+xml"), strings.HasSuffix(f.Type, "+json"),
		f.Type == "application/javascript", f.Type == "application/x-javascript", f.Type == "application/json",
		f.Type == "application/manifest+json", f.Type == "application/xml":
		return true
	}
	switch strings.ToLower(path.Ext(f.Path)) {
	case ".html", ".htm", ".css", ".js", ".mjs", ".json", ".svg", ".webmanifest", ".xml", ".txt":
		return true
	}
	return false
}

func kindOf(f *MirrorFile) string {
	ext := strings.ToLower(path.Ext(f.Path))
	switch {
	case f.Type == "text/html" || ext == ".html" || ext == ".htm":
		return "html"
	case f.Type == "text/css" || ext == ".css":
		return "css"
	case strings.Contains(f.Type, "javascript") || ext == ".js" || ext == ".mjs":
		return "js"
	case strings.Contains(f.Type, "json") || ext == ".json" || ext == ".webmanifest":
		return "json"
	}
	return ""
}

// follow downloads what the copied files name that the visits didn't load.
func (m *mirrorer) follow(ctx context.Context) {
	var step *steps.Step
	defer func() { step.Done("Downloaded the rest", m.fileCount()) }()
	for round := 0; round < mirrorFollowRounds && !m.full; round++ {
		var want []string
		seen := map[string]bool{}
		for ; m.scanned < len(m.files); m.scanned++ {
			f := m.files[m.scanned]
			for _, ref := range m.refs(f) {
				if seen[ref] {
					continue
				}
				seen[ref] = true
				if _, have := m.byURL[ref]; have {
					continue
				}
				if _, skipped := m.skipped[ref]; skipped {
					continue
				}
				want = append(want, ref)
			}
		}
		if len(want) == 0 {
			return
		}
		if step == nil {
			step = steps.Start(ctx, "Downloading the rest")
		}
		type got struct {
			u     *url.URL
			data  []byte
			ctype string
			err   error
		}
		results := make([]got, len(want))
		// What has arrived so far, in a copy of its own to count by: the real
		// one takes them in the order they're named, whichever comes first.
		sofar := &mirrorer{opts: m.opts, origin: m.origin, bytes: m.bytes, files: slices.Clone(m.files),
			byURL: maps.Clone(m.byURL), byPath: maps.Clone(m.byPath), skipped: map[string]string{}}
		var arriving sync.Mutex
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for i, raw := range want {
			u, err := url.Parse(raw)
			if err != nil {
				continue
			}
			if isTracker(u) {
				m.trackers[u.Hostname()] = true
				continue
			}
			wg.Add(1)
			go func(i int, u *url.URL) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				data, ctype, err := m.download(ctx, u.String())
				// A page's own links to its pages aren't followed here, so an
				// HTML answer is a site's "not found" page standing in for a file.
				if mt, _, _ := mime.ParseMediaType(ctype); err == nil && mt == "text/html" && m.sameSite(u) && !isPage(u) {
					err = errors.New("the server sent a page instead of the file")
				}
				results[i] = got{u, data, ctype, err}
				if err == nil {
					arriving.Lock()
					sofar.add(u, ctype, data, false)
					step.Count(sofar.fileCount())
					arriving.Unlock()
				}
			}(i, u)
		}
		wg.Wait()
		for _, r := range results {
			if r.u == nil {
				continue
			}
			if r.err != nil {
				m.skip(r.u.String(), r.err.Error())
				continue
			}
			m.add(r.u, r.ctype, r.data, false)
		}
	}
}

var (
	cssURLRE    = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^)'"\s]+))\s*\)`)
	cssImportRE = regexp.MustCompile(`@import\s+(?:"([^"]+)"|'([^']+)')`)
	// A quoted path to a file, relative ("./x.js", "../a/b.png") or from the
	// root ("/img/x.png"), as a script names what it loads.
	jsPathRE = regexp.MustCompile("[\"'`]((?:\\.{1,2}/|/)[^\"'`\\s<>(){}*]+?\\.(?:m?js|css|json|woff2?|ttf|otf|eot|png|jpe?g|gif|webp|avif|svg|ico|mp4|webm|mp3|wav|ogg|wasm|webmanifest))(?:\\?[^\"'`\\s]*)?[\"'`]")
	// Build folders that bundlers name from the site's root without a slash.
	jsBareRE = regexp.MustCompile("[\"'`]((?:_app|assets|static|_next|build|dist|_nuxt|_astro)/[^\"'`\\s<>(){}*]+?\\.(?:m?js|css|json|woff2?|ttf|otf|png|jpe?g|gif|webp|avif|svg|wasm))[\"'`]")
	// An image, font or media file named by its full address, in data the
	// page renders (a CMS's JSON, say).
	absAssetRE = regexp.MustCompile(`https?:(?:\\?/){2}[A-Za-z0-9.-]+(?::\d+)?(?:\\?/[^"'\s<>()\\]*?)\.(?:png|jpe?g|gif|webp|avif|svg|ico|woff2?|ttf|otf|mp4|webm|mp3|wav|ogg)(?:\?[^"'\s<>()\\]*)?`)
)

// refs are the files a copied file names, as full addresses.
func (m *mirrorer) refs(f *MirrorFile) []string {
	if !isText(f) {
		return nil
	}
	base, err := url.Parse(f.URL)
	if err != nil {
		return nil
	}
	var out []string
	add := func(ref string, against *url.URL) {
		ref = strings.TrimSpace(html.UnescapeString(ref))
		if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "blob:") ||
			strings.HasPrefix(ref, "javascript:") || strings.HasPrefix(ref, "mailto:") || strings.Contains(ref, "${") {
			return
		}
		u, err := against.Parse(strings.ReplaceAll(ref, `\/`, "/"))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return
		}
		u.Fragment = ""
		out = append(out, u.String())
	}
	text := string(f.Data)
	switch kindOf(f) {
	case "html":
		pageRefs(text, base, add)
		for _, m := range absAssetRE.FindAllString(text, -1) {
			add(m, base)
		}
	case "css":
		cssRefs(text, base, add)
	case "js":
		root := m.origin
		if root == nil {
			root = base
		}
		for _, sm := range jsPathRE.FindAllStringSubmatch(text, -1) {
			if strings.HasPrefix(sm[1], "/") && !strings.HasPrefix(sm[1], "//") {
				// From the root: a script's "/x" is the page's, not the CDN's.
				add(sm[1], root)
			} else {
				add(sm[1], base)
			}
		}
		for _, sm := range jsBareRE.FindAllStringSubmatch(text, -1) {
			add("/"+sm[1], root)
		}
	case "json":
		if strings.Contains(f.Type, "manifest") || strings.HasSuffix(f.Path, ".webmanifest") || strings.HasSuffix(f.Path, "manifest.json") {
			var man struct {
				Icons []struct {
					Src string `json:"src"`
				} `json:"icons"`
				Screenshots []struct {
					Src string `json:"src"`
				} `json:"screenshots"`
			}
			if json.Unmarshal(f.Data, &man) == nil {
				for _, i := range append(man.Icons, man.Screenshots...) {
					add(i.Src, base)
				}
			}
		}
		for _, m := range absAssetRE.FindAllString(text, -1) {
			add(m, base)
		}
	}
	return out
}

func cssRefs(text string, base *url.URL, add func(string, *url.URL)) {
	for _, sm := range cssURLRE.FindAllStringSubmatch(text, -1) {
		add(sm[1]+sm[2]+sm[3], base)
	}
	for _, sm := range cssImportRE.FindAllStringSubmatch(text, -1) {
		add(sm[1]+sm[2], base)
	}
}

// skipRels are <link> kinds that name a page or a host, not a file the
// page uses.
var skipRels = []string{"canonical", "alternate", "dns-prefetch", "preconnect", "author", "me", "next", "prev", "search", "pingback", "shortlink", "help", "license", "external"}

// pageRefs reads the files an HTML page uses: its stylesheets, scripts,
// images, media, icons and social images, including ones in parts that
// aren't shown yet.
func pageRefs(text string, base *url.URL, add func(string, *url.URL)) {
	z := html.NewTokenizer(strings.NewReader(text))
	var inStyle, inScript bool
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.TextToken:
			if inStyle {
				cssRefs(string(z.Text()), base, add)
			} else if inScript {
				for _, sm := range jsPathRE.FindAllStringSubmatch(string(z.Text()), -1) {
					add(sm[1], base)
				}
			}
		case html.EndTagToken:
			inStyle, inScript = false, false
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := string(tn)
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				attrs[string(k)] = string(v)
			}
			if s := attrs["style"]; s != "" {
				cssRefs(s, base, add)
			}
			srcset := func(v string) {
				for _, part := range strings.Split(v, ",") {
					if fields := strings.Fields(part); len(fields) > 0 {
						add(fields[0], base)
					}
				}
			}
			switch tag {
			case "base":
				if h := attrs["href"]; h != "" {
					if u, err := base.Parse(h); err == nil {
						base = u
					}
				}
			case "link":
				rel := " " + strings.ToLower(attrs["rel"]) + " "
				skip := false
				for _, r := range skipRels {
					if strings.Contains(rel, " "+r+" ") {
						skip = true
					}
				}
				if !skip {
					add(attrs["href"], base)
					srcset(attrs["imagesrcset"])
				}
			case "script":
				inScript = attrs["src"] == ""
				add(attrs["src"], base)
			case "style":
				inStyle = true
			case "img", "source", "input":
				add(attrs["src"], base)
				add(attrs["data-src"], base)
				srcset(attrs["srcset"])
				srcset(attrs["data-srcset"])
			case "video":
				add(attrs["src"], base)
				add(attrs["poster"], base)
			case "audio", "track", "embed":
				add(attrs["src"], base)
			case "object":
				add(attrs["data"], base)
			case "image", "use", "feimage":
				for _, k := range []string{"href", "xlink:href"} {
					if v := attrs[k]; v != "" && !strings.HasPrefix(v, "#") {
						add(v, base)
					}
				}
			case "meta":
				switch strings.ToLower(attrs["property"] + attrs["name"]) {
				case "og:image", "og:image:url", "og:image:secure_url", "twitter:image", "twitter:image:src", "msapplication-tileimage":
					add(attrs["content"], base)
				}
			}
		}
	}
}

// pageLinks are the pages a page links to.
func pageLinks(f *MirrorFile) []string {
	base, err := url.Parse(f.URL)
	if err != nil {
		return nil
	}
	var out []string
	z := html.NewTokenizer(bytes.NewReader(f.Data))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		if tt != html.StartTagToken {
			continue
		}
		tn, hasAttr := z.TagName()
		if string(tn) != "a" {
			continue
		}
		for hasAttr {
			var k, v []byte
			k, v, hasAttr = z.TagAttr()
			if string(k) == "href" {
				if u, err := base.Parse(strings.TrimSpace(string(v))); err == nil && isPage(u) {
					u.Fragment = ""
					out = append(out, u.String())
				}
			}
		}
	}
}

// rewrite points the copied files' links to other hosts' files at their
// copies, and the site's own absolute links to files at the copy's root,
// and takes out analytics and tracking scripts.
func (m *mirrorer) rewrite() {
	type swap struct{ from, to string }
	byHost := map[string][]swap{}
	for _, f := range m.files {
		u, err := url.Parse(f.URL)
		if err != nil {
			continue
		}
		local := (&url.URL{Path: "/" + f.Path}).EscapedPath()
		if m.sameSite(u) {
			if m.pageSet[f.Path] || f.Type == "text/html" {
				continue // links to pages stay as they are
			}
		}
		withQuery := u.String()
		noScheme := strings.TrimPrefix(strings.TrimPrefix(withQuery, "https:"), "http:")
		host := strings.ToLower(u.Host)
		byHost[host] = append(byHost[host], swap{withQuery, local}, swap{noScheme, local})
		for otherURL, other := range m.byURL {
			if other == f && otherURL != withQuery {
				byHost[host] = append(byHost[host], swap{otherURL, local})
			}
		}
	}
	// The site's own files kept under another name than their address: what
	// names them from the site's root ("/_next/image?url=…") is pointed there.
	var moved []swap
	for raw, f := range m.byURL {
		u, err := url.Parse(raw)
		if err != nil || !m.sameSite(u) || m.pageSet[f.Path] || !queryPicks(f.Type) && !strings.HasSuffix(f.Type, "javascript") {
			continue // what's left names pages, or a page's data
		}
		from := u.EscapedPath()
		if strings.TrimPrefix(u.Path, "/") == f.Path || from == "" || from == "/" {
			continue
		}
		if u.RawQuery != "" {
			from += "?" + u.RawQuery
		}
		moved = append(moved, swap{from, (&url.URL{Path: "/" + f.Path}).EscapedPath()})
	}
	sort.Slice(moved, func(i, j int) bool {
		if len(moved[i].from) != len(moved[j].from) {
			return len(moved[i].from) > len(moved[j].from)
		}
		return moved[i].from < moved[j].from
	})
	for host := range byHost {
		sort.Slice(byHost[host], func(i, j int) bool { return len(byHost[host][i].from) > len(byHost[host][j].from) })
	}
	for _, f := range m.files {
		if !isText(f) {
			continue
		}
		text := string(f.Data)
		lower := strings.ToLower(text)
		changed := false
		for host, swaps := range byHost {
			if !strings.Contains(lower, host) {
				continue
			}
			for _, s := range swaps {
				for _, form := range urlForms(s.from, s.to) {
					if strings.Contains(text, form[0]) {
						text = replaceURL(text, form[0], form[1])
						changed = true
					}
				}
			}
		}
		for _, s := range moved {
			for _, form := range urlForms(s.from, s.to) {
				if strings.Contains(text, form[0]) {
					if t := replaceURL(text, form[0], form[1]); t != text {
						text, changed = t, true
					}
				}
			}
		}
		if kindOf(f) == "html" {
			if t, n := stripTrackers(text, m.trackers); n > 0 {
				text, changed = t, true
			}
		}
		if changed {
			f.Data = []byte(text)
		}
	}
}

// urlForms are the ways an address is written in a file: as it is, escaped
// in HTML (&amp;) and escaped in JSON (\/).
func urlForms(from, to string) [][2]string {
	forms := [][2]string{{from, to}}
	if strings.Contains(from, "&") {
		forms = append(forms, [2]string{strings.ReplaceAll(from, "&", "&amp;"), strings.ReplaceAll(to, "&", "&amp;")},
			[2]string{strings.ReplaceAll(from, "&", `\u0026`), strings.ReplaceAll(to, "&", `\u0026`)})
	}
	if strings.Contains(from, "/") {
		forms = append(forms, [2]string{strings.ReplaceAll(from, "/", `\/`), strings.ReplaceAll(to, "/", `\/`)})
	}
	return forms
}

// replaceURL replaces whole addresses only: "…/a.js" but not the start of
// "…/a.jsx".
func replaceURL(text, from, to string) string {
	var b strings.Builder
	for {
		i := strings.Index(text, from)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		end := i + len(from)
		if end < len(text) && isURLChar(text[end]) {
			b.WriteString(text[:end])
			text = text[end:]
			continue
		}
		// Not inside a longer address either ("x.com/a" in "cdn.x.com/a").
		if i > 0 && (strings.HasPrefix(from, "//") && isHostChar(text[i-1]) ||
			strings.HasPrefix(from, "/") && !strings.HasPrefix(from, "//") && isURLChar(text[i-1])) {
			b.WriteString(text[:end])
			text = text[end:]
			continue
		}
		b.WriteString(text[:i])
		b.WriteString(to)
		text = text[end:]
	}
}

func isURLChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~%/", c) >= 0
}

func isHostChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == ':'
}

// trackerHosts are analytics, tracking and error-reporting services. A copy
// keeps none of their scripts: run from a copy, they would report its
// visitors to the original site's owner.
var trackerHosts = []string{
	"google-analytics.com", "googletagmanager.com", "analytics.google.com", "doubleclick.net", "googleadservices.com",
	"cloudflareinsights.com", "plausible.io", "usefathom.com", "simpleanalyticscdn.com", "umami.is",
	"posthog.com", "segment.com", "segment.io", "mixpanel.com", "mxpnl.com", "hotjar.com", "hotjar.io", "clarity.ms",
	"connect.facebook.net", "snap.licdn.com", "px.ads.linkedin.com", "analytics.tiktok.com", "static.ads-twitter.com",
	"va.vercel-scripts.com", "vitals.vercel-insights.com", "heapanalytics.com", "cdn.amplitude.com", "api2.amplitude.com",
	"fullstory.com", "cdn.lr-ingest.com", "cdn.logrocket.io", "sentry-cdn.com", "ingest.sentry.io",
	"browser-intake-datadoghq.com", "js-agent.newrelic.com", "bam.nr-data.net", "quantserve.com", "scorecardresearch.com",
	"stats.wp.com", "pixel.wp.com", "cdn.mxpnl.com", "static.cloudflareinsights.com", "counter.dev", "gc.zgo.at",
}

// isTracker reports whether a file is an analytics or tracking script, or
// what such a script sends.
func isTracker(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	for _, t := range trackerHosts {
		if host == t || strings.HasSuffix(host, "."+t) {
			return true
		}
	}
	p := strings.ToLower(u.Path)
	if strings.HasPrefix(p, "/cdn-cgi/rum") || strings.Contains(p, "/_vercel/insights/") || strings.Contains(p, "/_vercel/speed-insights/") {
		return true
	}
	if strings.HasSuffix(p, ".js") {
		base := path.Base(p)
		// web-vitals only measures the page for a report.
		if strings.Contains(p, "/web-vitals") {
			return true
		}
		if base == "gtag.js" || base == "gtm.js" || base == "matomo.js" || base == "piwik.js" || base == "analytics.js" ||
			strings.Contains(p, "/analytics/") || strings.Contains(p, "/gtag/") {
			return true
		}
	}
	return false
}

var (
	scriptTagRE = regexp.MustCompile(`(?is)[ \t]*<script\b([^>]*)>(.*?)</script\s*>[ \t]*\n?`)
	srcAttrRE   = regexp.MustCompile(`(?is)\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	// trackerSnippets are what an inline analytics snippet contains.
	trackerSnippets = []string{"googletagmanager.com", "google-analytics.com", "gtag(", "fbq(", "posthog.init", "plausible.io",
		"clarity.ms", "hotjar", "cdn.segment.com", "mixpanel.init", "_paq.push", "cloudflareinsights.com", "amplitude.getInstance"}
)

// stripTrackers takes analytics and tracking scripts out of a page, both
// ones loaded from a tracker and inline snippets that load one.
func stripTrackers(text string, seen map[string]bool) (string, int) {
	n := 0
	out := scriptTagRE.ReplaceAllStringFunc(text, func(tag string) string {
		sm := scriptTagRE.FindStringSubmatch(tag)
		attrs, body := sm[1], sm[2]
		if src := srcAttrRE.FindStringSubmatch(attrs); src != nil {
			raw := html.UnescapeString(src[1] + src[2] + src[3])
			if strings.HasPrefix(raw, "//") {
				raw = "https:" + raw
			}
			if u, err := url.Parse(raw); err == nil && isTracker(u) {
				if u.Hostname() != "" {
					seen[u.Hostname()] = true
				}
				n++
				return ""
			}
			return tag
		}
		lower := strings.ToLower(body)
		for _, s := range trackerSnippets {
			if strings.Contains(lower, s) {
				n++
				return ""
			}
		}
		return tag
	})
	return out, n
}
