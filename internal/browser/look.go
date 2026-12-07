package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed look.js
var lookJS string

// lookScreens is how many screens down the page the screenshots go.
const lookScreens = 2

// LookOptions says how LookAt opens a page and what it looks at closely.
type LookOptions struct {
	// Dial makes every connection the page opens, through a proxy LookAt
	// runs. It returns an error wrapping ErrBlocked for an address the page
	// may not reach. Required.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Views are the sizes to look at it, the first one closely. Default
	// Desktop and Phone.
	Views []Viewport
	// Selector or Text picks one element to look at closely: a CSS selector,
	// or the element's visible text such as "Get started".
	Selector string
	Text     string
}

// Look is what LookAt saw.
type Look struct {
	URL     string // where the page ended up, after any redirect
	Views   []View // a screenshot at each size: the first screens of the page
	Design  *Design
	Element *Element
	// Missing says why the element asked for wasn't looked at, if it wasn't.
	Missing string
	// Blocked lists the addresses (host:port) the page tried to reach on this
	// computer or a private network, which it wasn't let.
	Blocked []string
}

// Design is how the page is styled, at the first size.
type Design struct {
	Title       string     `json:"title"`
	Body        Type       `json:"body"`
	Headings    []Type     `json:"headings"`
	Fonts       []Share    `json:"fonts"`
	Text        []Share    `json:"text"`        // text colours, by how much of the text is in them
	Backgrounds []Share    `json:"backgrounds"` // by how much of the page they cover
	Borders     []Count    `json:"borders"`
	Radii       []Count    `json:"radii"`
	Shadows     []Count    `json:"shadows"`
	Parts       []Part     `json:"parts"`    // the page's main parts, top to bottom
	Buttons     []Button   `json:"buttons"`  // the first few that look like buttons
	Vars        [][]string `json:"vars"`     // CSS custom properties on :root, name and value, the brand, colour, type and shape ones first
	VarCount    int        `json:"varCount"` // how many custom properties :root has in all
	Height      int        `json:"height"`   // the page's full height in CSS pixels
}

// Type is how a piece of text is set.
type Type struct {
	Tag           string `json:"tag,omitempty"`
	Text          string `json:"text,omitempty"`
	Font          string `json:"font"`
	Size          string `json:"size"`
	Weight        string `json:"weight"`
	LineHeight    string `json:"lineHeight"`
	LetterSpacing string `json:"letterSpacing"`
	Color         string `json:"color"`
	Background    string `json:"background,omitempty"`
	Transform     string `json:"transform"`
}

// Share is a value and its share of the whole, in percent.
type Share struct {
	Value   string   `json:"value"`
	Share   int      `json:"share"`
	Weights []string `json:"weights,omitempty"` // fonts only
}

// Count is a value and how many elements use it.
type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Part is one of the page's main parts: its header, a section, its footer.
type Part struct {
	Selector   string `json:"selector"` // matches it and nothing else
	Top        int    `json:"top"`      // CSS pixels from the top of the page
	Height     int    `json:"height"`
	Position   string `json:"position"`   // sticky or fixed, if it is
	Background string `json:"background"` // its own background colour, if it has one
	Layout     string `json:"layout"`     // e.g. "grid of 3 columns" or "flex row"
	Inside     string `json:"inside"`     // what's directly in it, e.g. "3 × div.card"
	Heading    string `json:"heading"`    // its first heading, or its label
}

// Button is one of the page's buttons.
type Button struct {
	Tag    string            `json:"tag"`
	Text   string            `json:"text"`
	Styles map[string]string `json:"styles"`
}

// Element is the element LookAt looked at closely.
type Element struct {
	Tag    string            `json:"tag"`
	Text   string            `json:"text"`
	Path   string            `json:"path"`   // a selector that matches it and nothing else
	Inside string            `json:"inside"` // what's directly in it, e.g. "3 × div.card"
	Styles map[string]string `json:"styles"`
	// Hover holds the styles that change while the pointer is over it, old
	// value and new.
	Hover     map[string][2]string `json:"-"`
	Shot      []byte               `json:"-"` // JPEG, close up
	HoverShot []byte               `json:"-"` // JPEG, close up, on hover

	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Settle float64 `json:"settle"`
	Box    struct {
		X, Y, W, H float64
	} `json:"box"`
}

// LookAt opens a page from the internet in a private headless browser to
// see how it's designed: a screenshot at each size, its type, colours and
// shapes, and one element up close with how it changes on hover. Every
// connection the page makes goes through opts.Dial. It doesn't click, type
// or submit anything.
func LookAt(ctx context.Context, pageURL string, opts LookOptions) (*Look, error) {
	if opts.Dial == nil {
		return nil, errors.New("LookAt needs a Dial")
	}
	views := opts.Views
	if len(views) == 0 {
		views = []Viewport{Desktop, Phone}
	}
	g, err := startGuard(opts.Dial)
	if err != nil {
		return nil, err
	}
	defer g.close()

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
		return nil, err
	}
	defer b.Close()
	_, _ = b.conn.call(ctx, "", "Browser.setDownloadBehavior", map[string]any{"behavior": "deny"})

	look := &Look{}
	for i, vp := range views {
		if err := lookView(ctx, b, g, pageURL, vp, i == 0, opts, look); err != nil {
			return nil, err
		}
	}
	look.Blocked = g.refused()
	return look, nil
}

// lookView opens the page at one size; at the first it also reads the
// design and looks at the element asked for.
func lookView(parent context.Context, b *Browser, g *guard, pageURL string, vp Viewport, first bool, opts LookOptions, look *Look) error {
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	p, err := b.NewPage(ctx)
	if err != nil {
		return err
	}
	defer p.Close()

	var (
		mu       sync.Mutex
		inflight = map[string]bool{}
		lastNet  = time.Now()
		loaded   = make(chan struct{}, 1)
	)
	offs := []func(){
		p.On("Page.loadEventFired", func(json.RawMessage) {
			select {
			case loaded <- struct{}{}:
			default:
			}
		}),
		p.On("Network.requestWillBeSent", func(raw json.RawMessage) {
			var ev struct{ RequestID string }
			_ = json.Unmarshal(raw, &ev)
			mu.Lock()
			inflight[ev.RequestID], lastNet = true, time.Now()
			mu.Unlock()
		}),
	}
	done := func(raw json.RawMessage) {
		var ev struct{ RequestID string }
		_ = json.Unmarshal(raw, &ev)
		mu.Lock()
		delete(inflight, ev.RequestID)
		lastNet = time.Now()
		mu.Unlock()
	}
	offs = append(offs, p.On("Network.loadingFinished", done), p.On("Network.loadingFailed", done))
	defer func() {
		for _, off := range offs {
			off()
		}
	}()

	for _, m := range []string{"Page.enable", "Network.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return err
		}
	}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": vp.Width, "height": vp.Height, "deviceScaleFactor": 1, "mobile": vp.Mobile,
	}); err != nil {
		return err
	}
	if vp.Mobile {
		_, _ = p.Call(ctx, "Emulation.setUserAgentOverride", map[string]any{"userAgent": phoneUA})
		_, _ = p.Call(ctx, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5})
	}

	res, err := p.Call(ctx, "Page.navigate", map[string]any{"url": pageURL})
	if err != nil {
		return err
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(res, &nav)
	if nav.ErrorText != "" {
		if refused := g.refused(); len(refused) > 0 {
			return fmt.Errorf("the page sent the browser to %s, which is on this computer or a private network, so SpinUI stopped it", refused[0])
		}
		return fmt.Errorf("the page didn't load: %s", nav.ErrorText)
	}
	select {
	case <-loaded:
	case <-time.After(20 * time.Second):
	case <-ctx.Done():
		return ctx.Err()
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		mu.Lock()
		quiet := len(inflight) == 0 && time.Since(lastNet) > 500*time.Millisecond
		mu.Unlock()
		if quiet {
			break
		}
		if sleepCtx(ctx, 100*time.Millisecond) != nil {
			return ctx.Err()
		}
	}

	// Where it ended up: a redirect to this computer or a private network
	// shows SpinUI's refusal, not the page.
	if raw, err := evaluate(ctx, p, "location.href"); err == nil {
		var href string
		_ = json.Unmarshal(raw, &href)
		if u, err := url.Parse(href); err == nil && u.Host != "" {
			port := u.Port()
			if port == "" {
				port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
			}
			if hp := net.JoinHostPort(u.Hostname(), port); g.wasRefused(hp) {
				return fmt.Errorf("the page sent the browser to %s, which is on this computer or a private network, so SpinUI stopped it", hp)
			}
			if first {
				look.URL = href
			}
		}
	}

	world, err := isolatedWorld(ctx, p)
	if err != nil {
		return err
	}
	if _, err := evaluateIn(ctx, p, world, "globalThis.__spinui = "+strings.TrimSpace(lookJS)+"; document.fonts ? document.fonts.ready.then(() => true) : true"); err != nil {
		return fmt.Errorf("reading the page: %w", err)
	}

	view := View{Viewport: vp}
	if first {
		raw, err := evaluateIn(ctx, p, world, "__spinui.design()")
		if err != nil {
			return fmt.Errorf("reading the page's design: %w", err)
		}
		look.Design = &Design{}
		if err := json.Unmarshal(raw, look.Design); err != nil {
			return err
		}
	}
	height := vp.Height * lookScreens
	if look.Design != nil && look.Design.Height > 0 && look.Design.Height < height {
		height = look.Design.Height
	}
	view.Screenshot = screenshot(ctx, p, map[string]any{"x": 0, "y": 0, "width": vp.Width, "height": height, "scale": 1}, 75)
	look.Views = append(look.Views, view)

	if first && (opts.Selector != "" || opts.Text != "") {
		look.Element, look.Missing = lookAtElement(ctx, p, world, vp, opts)
	}
	return nil
}

// lookAtElement finds the element, reads its styles, takes a close-up, then
// hovers it and reads what changed.
func lookAtElement(ctx context.Context, p *Page, world int, vp Viewport, opts LookOptions) (*Element, string) {
	sel, _ := json.Marshal(opts.Selector)
	text, _ := json.Marshal(opts.Text)
	raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinui.find(%s, %s)", sel, text))
	if err != nil {
		return nil, err.Error()
	}
	var found struct {
		Why string `json:"why"`
		Element
	}
	if err := json.Unmarshal(raw, &found); err != nil {
		return nil, err.Error()
	}
	what := opts.Selector
	if what == "" {
		what = fmt.Sprintf("an element with the text %q", opts.Text)
	}
	switch found.Why {
	case "bad":
		return nil, opts.Selector + " isn't a CSS selector the browser understands"
	case "missing":
		return nil, "nothing on the page matches " + what
	case "hidden":
		return nil, what + " is on the page but not shown"
	}
	el := found.Element
	_ = sleepCtx(ctx, 150*time.Millisecond) // after scrolling it into view

	const pad = 16
	scale := 2.0
	if el.Box.W+2*pad > 640 {
		scale = 1
	}
	clip := map[string]any{
		"x": max(0, el.Box.X-pad), "y": max(0, el.Box.Y-pad),
		"width": min(el.Box.W+2*pad, float64(vp.Width)), "height": min(el.Box.H+2*pad, float64(vp.Height*lookScreens)),
		"scale": scale,
	}
	el.Shot = screenshot(ctx, p, clip, 85)

	if _, err := p.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": el.X, "y": el.Y}); err == nil {
		_ = sleepCtx(ctx, time.Duration(el.Settle)*time.Millisecond+200*time.Millisecond)
		if raw, err := evaluateIn(ctx, p, world, "__spinui.restyle()"); err == nil {
			var after map[string]string
			if json.Unmarshal(raw, &after) == nil {
				el.Hover = map[string][2]string{}
				for k, v := range after {
					if k == "transition" || k == "cursor" {
						continue
					}
					if old := el.Styles[k]; old != v {
						el.Hover[k] = [2]string{old, v}
					}
				}
			}
		}
		el.HoverShot = screenshot(ctx, p, clip, 85)
		_, _ = p.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": 0, "y": 0})
	}
	return &el, ""
}

func screenshot(ctx context.Context, p *Page, clip map[string]any, quality int) []byte {
	shot, err := p.Call(ctx, "Page.captureScreenshot", map[string]any{
		"format": "jpeg", "quality": quality, "captureBeyondViewport": true, "clip": clip,
	})
	if err != nil {
		return nil
	}
	var img struct {
		Data string `json:"data"`
	}
	if json.Unmarshal(shot, &img) != nil {
		return nil
	}
	data, _ := base64.StdEncoding.DecodeString(img.Data)
	return data
}

// isolatedWorld makes a JavaScript world in the page's main frame that
// shares its DOM but not its scripts.
func isolatedWorld(ctx context.Context, p *Page) (int, error) {
	raw, err := p.Call(ctx, "Page.getFrameTree", nil)
	if err != nil {
		return 0, err
	}
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		return 0, err
	}
	raw, err = p.Call(ctx, "Page.createIsolatedWorld", map[string]any{"frameId": tree.FrameTree.Frame.ID, "worldName": "spinui-look"})
	if err != nil {
		return 0, err
	}
	var world struct {
		ID int `json:"executionContextId"`
	}
	err = json.Unmarshal(raw, &world)
	return world.ID, err
}

// evaluateIn runs an expression in a world made by isolatedWorld.
func evaluateIn(ctx context.Context, p *Page, world int, expr string) (json.RawMessage, error) {
	res, err := p.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression": expr, "contextId": world, "awaitPromise": true, "returnByValue": true, "timeout": 20000,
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
