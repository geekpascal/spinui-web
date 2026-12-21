package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed audit.js
var auditJS string

// Viewport is a screen size to check a page at.
type Viewport struct {
	Name   string
	Width  int
	Height int
	Mobile bool
}

var (
	// Desktop is a common laptop window.
	Desktop = Viewport{Name: "desktop", Width: 1280, Height: 800}
	// Phone is a common phone screen (iPhone 14/15 size).
	Phone = Viewport{Name: "phone", Width: 390, Height: 844, Mobile: true}
)

// Problem is one thing wrong with the page.
type Problem struct {
	Kind    string `json:"kind"` // js-error, failed-request, broken-image, hidden, icon, font, contrast, overflow, viewport, repeat, blank, load
	Message string `json:"message"`
	Where   string `json:"where,omitempty"`
	// Views lists the screen sizes it was seen at, filled in by Check.
	Views []string `json:"views,omitempty"`
}

// View is what one screen size showed.
type View struct {
	Viewport   Viewport
	Title      string
	Outline    string
	Problems   []Problem
	Screenshot []byte   // JPEG
	Loaded     []string // files from the page's own site that loaded, e.g. "/css/style.css"
	Links      []Link   // links on the page to pages of the same site
	After      string   // the page's address after the steps, when they led somewhere else
	HasDark    bool     // the page has styles for dark mode (prefers-color-scheme: dark)
	Dialogs    []Dialog // the alerts, confirms and prompts it opened, oldest first
}

// Link is a link from a page to another page of the same site.
type Link struct {
	URL  string `json:"url"` // absolute, without the #part
	Text string `json:"text"`
}

// Report is the result of checking a page.
type Report struct {
	URL      string
	Views    []View
	Problems []Problem // merged across views, most serious first
	Loaded   []string  // files from the page's own site that loaded, in any view
	Links    []Link    // links to pages of the same site
}

// screenshotMaxScreens caps a full-page screenshot at this many screens tall.
const screenshotMaxScreens = 3

const phoneUA = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

// Options change how a page is checked.
type Options struct {
	// Actions are done on the page, in order, after it loads and before it's
	// checked, so the check sees that state: an open menu, a filled form.
	Actions []Action
	// Dark asks for the page's dark mode (prefers-color-scheme: dark).
	Dark bool
	// Selector crops the screenshots to one element.
	Selector string
	// Dial, when set, makes every connection the page opens, through a guard
	// proxy as for a public website. A page whose code isn't the project's
	// own, such as a copy of a website, is checked this way, so its scripts
	// reach the server it's served from and public websites, and nothing
	// else on this computer or the local network.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Check opens pageURL at each viewport in a private headless browser and
// reports what is wrong with it, with a screenshot per viewport.
func Check(ctx context.Context, pageURL string, views []Viewport) (*Report, error) {
	return CheckWith(ctx, pageURL, views, Options{})
}

// CheckWith is Check with options.
func CheckWith(ctx context.Context, pageURL string, views []Viewport, opts Options) (*Report, error) {
	if len(views) == 0 {
		views = []Viewport{Desktop, Phone}
	}
	b, done, err := launchFor(ctx, opts)
	if err != nil {
		return nil, err
	}
	defer done()
	return checkPage(ctx, b, pageURL, views, opts)
}

// launchFor starts the browser a check needs: behind a guard when
// opts.Dial is set.
func launchFor(ctx context.Context, opts Options) (*Browser, func(), error) {
	if opts.Dial != nil {
		b, g, err := launchGuarded(ctx, opts.Dial)
		if err != nil {
			return nil, nil, err
		}
		return b, func() { b.Close(); g.close() }, nil
	}
	b, err := launchForCheck(ctx)
	if err != nil {
		return nil, nil, err
	}
	return b, b.Close, nil
}

func launchForCheck(ctx context.Context) (*Browser, error) {
	b, err := Launch(ctx)
	if err != nil && ctx.Err() == nil {
		b, err = Launch(ctx) // a slow start is often a one-off: try once more
	}
	return b, err
}

// checkPage checks one page at each viewport in an open browser.
func checkPage(ctx context.Context, b *Browser, pageURL string, views []Viewport, opts Options) (*Report, error) {
	rep := &Report{URL: pageURL}
	for _, vp := range views {
		v, err := checkView(ctx, b, pageURL, vp, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", vp.Name, err)
		}
		rep.Views = append(rep.Views, v)
	}
	rep.Problems = mergeProblems(rep.Views)
	seen := map[string]bool{}
	for _, v := range rep.Views {
		if rep.Links == nil {
			rep.Links = v.Links
		}
		for _, f := range v.Loaded {
			if !seen[f] {
				seen[f] = true
				rep.Loaded = append(rep.Loaded, f)
			}
		}
	}
	sort.Strings(rep.Loaded)
	return rep, nil
}

type request struct {
	url  string
	kind string
}

func checkView(parent context.Context, b *Browser, pageURL string, vp Viewport, opts Options) (View, error) {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()

	view := View{Viewport: vp}
	p, err := b.NewPage(ctx)
	if err != nil {
		return view, err
	}
	defer p.Close()

	// Meanwhile, a desktop page in a taller window too: what shows at the
	// end of the page here may never show there.
	var tall chan []waitingPart
	if !vp.Mobile && vp.Height < tallHeight && len(opts.Actions) == 0 {
		tall = make(chan []waitingPart, 1)
		go func() { tall <- lookTall(ctx, b, pageURL, vp, opts.Dark) }()
	}

	var (
		mu          sync.Mutex
		problems    []Problem
		loadedFiles []string
		requests    = map[string]request{}
		inflight    = map[string]bool{}
		lastNet     = time.Now()
		loaded      = make(chan struct{}, 1)
	)
	addProblem := func(pr Problem) {
		mu.Lock()
		defer mu.Unlock()
		if len(problems) < 60 {
			problems = append(problems, pr)
		}
	}
	host := ""
	if u, err := url.Parse(pageURL); err == nil {
		host = u.Host
	}
	shortURL := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return clip(raw, 160)
		}
		if u.Host == host {
			s := u.Path
			if u.RawQuery != "" {
				s += "?" + u.RawQuery
			}
			return clip(s, 160)
		}
		return clip(u.Host+u.Path, 160)
	}
	ignoreURL := func(raw string) bool {
		return strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "blob:") ||
			path.Base(strings.SplitN(raw, "?", 2)[0]) == "favicon.ico"
	}

	var offs []func()
	on := func(method string, fn func(json.RawMessage)) { offs = append(offs, p.On(method, fn)) }
	defer func() {
		for _, off := range offs {
			off()
		}
	}()

	on("Page.loadEventFired", func(json.RawMessage) {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	on("Network.requestWillBeSent", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(raw, &ev) != nil {
			return
		}
		mu.Lock()
		requests[ev.RequestID] = request{url: ev.Request.URL, kind: ev.Type}
		inflight[ev.RequestID] = true
		lastNet = time.Now()
		mu.Unlock()
	})
	done := func(id string) {
		mu.Lock()
		delete(inflight, id)
		lastNet = time.Now()
		mu.Unlock()
	}
	on("Network.loadingFinished", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(raw, &ev) == nil {
			done(ev.RequestID)
		}
	})
	on("Network.responseReceived", func(raw json.RawMessage) {
		var ev struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
			Response  struct {
				URL        string `json:"url"`
				Status     int    `json:"status"`
				StatusText string `json:"statusText"`
			} `json:"response"`
		}
		if json.Unmarshal(raw, &ev) != nil || ignoreURL(ev.Response.URL) {
			return
		}
		if ev.Response.Status < 400 {
			if u, err := url.Parse(ev.Response.URL); err == nil && u.Host == host && u.Path != "" {
				mu.Lock()
				if !slices.Contains(loadedFiles, u.Path) {
					loadedFiles = append(loadedFiles, u.Path)
				}
				mu.Unlock()
			}
			return
		}
		addProblem(Problem{
			Kind:    "failed-request",
			Message: fmt.Sprintf("%s %s returned %d %s", kindName(ev.Type), shortURL(ev.Response.URL), ev.Response.Status, ev.Response.StatusText),
		})
	})
	on("Network.loadingFailed", func(raw json.RawMessage) {
		var ev struct {
			RequestID     string `json:"requestId"`
			Type          string `json:"type"`
			ErrorText     string `json:"errorText"`
			Canceled      bool   `json:"canceled"`
			BlockedReason string `json:"blockedReason"`
		}
		if json.Unmarshal(raw, &ev) != nil {
			return
		}
		done(ev.RequestID)
		mu.Lock()
		req := requests[ev.RequestID]
		mu.Unlock()
		if ev.Canceled || req.url == "" || ignoreURL(req.url) {
			return
		}
		reason := ev.ErrorText
		switch {
		case strings.Contains(reason, "BLOCKED_BY_ORB"), strings.Contains(reason, "BLOCKED_BY_RESPONSE"):
			// Chrome blocks a cross-site "script" or "style" that comes back
			// as a 404 page or text: almost always a wrong URL.
			reason = "the server sent back no " + strings.ToLower(kindName(firstNonEmpty(ev.Type, req.kind))) + " (usually a 404 page: check the URL)"
		case ev.BlockedReason != "":
			reason = "blocked (" + ev.BlockedReason + ")"
		}
		addProblem(Problem{
			Kind:    "failed-request",
			Message: fmt.Sprintf("%s %s failed: %s", kindName(firstNonEmpty(ev.Type, req.kind)), shortURL(req.url), reason),
		})
	})
	on("Runtime.exceptionThrown", func(raw json.RawMessage) {
		var ev struct {
			ExceptionDetails struct {
				Text       string `json:"text"`
				URL        string `json:"url"`
				LineNumber int    `json:"lineNumber"`
				Exception  struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(raw, &ev) != nil {
			return
		}
		d := ev.ExceptionDetails
		msg := firstNonEmpty(firstLine(d.Exception.Description), d.Text)
		where := ""
		if d.URL != "" {
			where = fmt.Sprintf("%s:%d", shortURL(d.URL), d.LineNumber+1)
		}
		addProblem(Problem{Kind: "js-error", Message: clip(msg, 300), Where: where})
	})
	on("Runtime.consoleAPICalled", func(raw json.RawMessage) {
		var ev struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if json.Unmarshal(raw, &ev) != nil || (ev.Type != "error" && ev.Type != "assert") {
			return
		}
		var parts []string
		for _, a := range ev.Args {
			if a.Description != "" {
				parts = append(parts, firstLine(a.Description))
			} else if a.Value != nil {
				parts = append(parts, fmt.Sprint(a.Value))
			}
		}
		addProblem(Problem{Kind: "js-error", Message: clip("console.error: "+strings.Join(parts, " "), 300)})
	})
	on("Log.entryAdded", func(raw json.RawMessage) {
		var ev struct {
			Entry struct {
				Source string `json:"source"`
				Level  string `json:"level"`
				Text   string `json:"text"`
				URL    string `json:"url"`
			} `json:"entry"`
		}
		if json.Unmarshal(raw, &ev) != nil || ev.Entry.Level != "error" || ev.Entry.Source == "network" {
			return
		}
		addProblem(Problem{Kind: "js-error", Message: clip(ev.Entry.Text, 300)})
	})

	for _, m := range []string{"Page.enable", "Runtime.enable", "Network.enable", "Log.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return view, err
		}
	}
	metrics := map[string]any{
		"width": vp.Width, "height": vp.Height, "deviceScaleFactor": 1, "mobile": vp.Mobile,
	}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", metrics); err != nil {
		return view, err
	}
	if vp.Mobile {
		_, _ = p.Call(ctx, "Emulation.setUserAgentOverride", map[string]any{"userAgent": phoneUA})
		_, _ = p.Call(ctx, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5})
	}
	// Headless Chrome follows the computer's appearance, so on a Mac in Dark
	// mode every page would be checked dark. Ask for light unless dark is wanted.
	scheme := "light"
	if opts.Dark {
		scheme = "dark"
	}
	_, _ = p.Call(ctx, "Emulation.setEmulatedMedia", map[string]any{
		"features": []map[string]string{{"name": "prefers-color-scheme", "value": scheme}},
	})

	res, err := p.Call(ctx, "Page.navigate", map[string]any{"url": pageURL})
	if err != nil {
		return view, err
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(res, &nav)
	if nav.ErrorText != "" {
		view.Problems = []Problem{{Kind: "load", Message: "The page didn't load: " + nav.ErrorText, Where: pageURL}}
		return view, nil
	}

	select {
	case <-loaded:
	case <-time.After(20 * time.Second):
		addProblem(Problem{Kind: "load", Message: "The page was still loading after 20 seconds"})
	case <-ctx.Done():
		return view, ctx.Err()
	}

	waitIdle := func(max time.Duration) {
		deadline := time.Now().Add(max)
		for time.Now().Before(deadline) {
			mu.Lock()
			quiet := len(inflight) == 0 && time.Since(lastNet) > 400*time.Millisecond
			mu.Unlock()
			if quiet {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	waitIdle(4 * time.Second)

	// Scroll through once so lazy images load and reveal-on-scroll sections
	// show, then go back to the top for the screenshot. Each jump is
	// instant: on a page with scroll-behavior: smooth, scrollTo glides, and
	// the screenshot was taken mid-glide, its sticky navbar not at the top.
	_, _ = evaluate(ctx, p, `(async () => {
		const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
		const to = (top) => scrollTo({ top, behavior: "instant" });
		const step = Math.max(200, Math.floor(innerHeight * 0.8));
		const end = Math.min(document.documentElement.scrollHeight, innerHeight * 12);
		for (let y = 0; y < end; y += step) { to(y); await sleep(90); }
		to(document.documentElement.scrollHeight);
		await sleep(250);
		to(0);
		await sleep(250);
		return true;
	})()`)
	waitIdle(3 * time.Second)

	if len(opts.Actions) > 0 {
		before := settledURL(ctx, p) // not pageURL: the server may have redirected it
		for _, pr := range runActions(ctx, p, opts.Actions) {
			addProblem(pr)
		}
		waitIdle(3 * time.Second)
		if after := settledURL(ctx, p); after != "" && withoutHash(after) != withoutHash(before) {
			view.After = after
		}
	}

	raw, err := evaluate(ctx, p, fmt.Sprintf("(%s\n)(%t, %d)", strings.TrimSpace(auditJS), vp.Mobile, vp.Width))
	if err != nil {
		return view, fmt.Errorf("audit: %w", err)
	}
	var audit struct {
		Title    string         `json:"title"`
		Outline  string         `json:"outline"`
		Problems []auditProblem `json:"problems"`
		Height   float64        `json:"height"`
		Dark     bool           `json:"dark"`
	}
	if err := json.Unmarshal(raw, &audit); err != nil {
		return view, fmt.Errorf("audit result: %w", err)
	}
	view.Title, view.Outline, view.HasDark = audit.Title, audit.Outline, audit.Dark
	if raw, err := evaluate(ctx, p, linksJS); err == nil {
		_ = json.Unmarshal(raw, &view.Links)
	}

	height := int(audit.Height)
	if height < vp.Height {
		height = vp.Height
	}
	if max := vp.Height * screenshotMaxScreens; height > max {
		height = max
	}
	clip := map[string]any{"x": 0, "y": 0, "width": vp.Width, "height": height, "scale": 1}
	if opts.Selector != "" {
		if box, problem := cropTo(ctx, p, opts.Selector, vp, vp.Height*screenshotMaxScreens); problem != nil {
			addProblem(*problem)
		} else {
			clip = box
		}
	}
	shot, err := captureBeyond(ctx, p, map[string]any{"format": "jpeg", "quality": 80, "clip": clip})
	if err == nil {
		var img struct {
			Data string `json:"data"`
		}
		if json.Unmarshal(shot, &img) == nil {
			view.Screenshot, _ = base64.StdEncoding.DecodeString(img.Data)
		}
	}

	if tall != nil {
		select {
		case waiting := <-tall:
			if only := shownHere(ctx, p, waiting); len(waiting) > 0 && len(only) > 0 {
				addProblem(tallProblem(only, vp))
			}
		case <-ctx.Done():
		}
	}

	fixed := locateFixes(ctx, p, host, audit.Problems)
	mu.Lock()
	view.Problems = append(append([]Problem{}, problems...), fixed...)
	view.Loaded = append([]string(nil), loadedFiles...)
	mu.Unlock()
	view.Dialogs = p.Dialogs()
	return view, nil
}

// linksJS lists the page's links to pages of its own site, once each.
const linksJS = `(() => {
	const out = [], seen = new Set();
	for (const a of document.querySelectorAll("a[href]:not([download])")) {
		let u;
		try { u = new URL(a.getAttribute("href"), location.href); } catch { continue; }
		if (u.origin !== location.origin) continue;
		u.hash = "";
		if (seen.has(u.href)) continue;
		seen.add(u.href);
		const text = (a.innerText || a.getAttribute("aria-label") || a.title || "").trim().replace(/\s+/g, " ").slice(0, 60);
		out.push({ url: u.href, text });
		if (out.length >= 200) break;
	}
	return out;
})()`

// evaluate runs an expression in the page and returns its JSON value.
func evaluate(ctx context.Context, p *Page, expr string) (json.RawMessage, error) {
	res, err := p.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
		"timeout":       20000,
	})
	if err != nil {
		return nil, err
	}
	var out struct {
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
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, err
	}
	if out.ExceptionDetails != nil {
		return nil, fmt.Errorf("%s", firstNonEmpty(firstLine(out.ExceptionDetails.Exception.Description), out.ExceptionDetails.Text))
	}
	return out.Result.Value, nil
}

// severity orders problem kinds, most serious first.
var severity = map[string]int{
	"load": 0, "blank": 1, "js-error": 2, "broken-image": 3, "hidden": 4, "icon": 5, "failed-request": 6,
	"viewport": 7, "overflow": 8, "repeat": 9, "font": 10, "contrast": 11,
	"overlap": 12, "clipped": 13, "stretched": 14, "low-contrast": 15, "tap-target": 16, "small-text": 17,
}

// mergeProblems folds the same problem seen at several sizes into one entry
// that lists the sizes.
func mergeProblems(views []View) []Problem {
	var out []Problem
	index := map[string]int{}
	for _, v := range views {
		for _, pr := range v.Problems {
			key := pr.Kind + "|" + pr.Message + "|" + pr.Where
			if i, ok := index[key]; ok {
				out[i].Views = append(out[i].Views, v.Viewport.Name)
				continue
			}
			pr.Views = []string{v.Viewport.Name}
			index[key] = len(out)
			out = append(out, pr)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return severity[out[i].Kind] < severity[out[j].Kind] })
	return out
}

func kindName(t string) string {
	switch strings.ToLower(t) {
	case "image":
		return "Image"
	case "stylesheet":
		return "Stylesheet"
	case "script":
		return "Script"
	case "font":
		return "Font"
	case "fetch", "xhr":
		return "Request"
	case "document":
		return "Page"
	case "media":
		return "Media"
	}
	return "File"
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
