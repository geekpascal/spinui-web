package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"spinui/internal/steps"
)

// CompareOptions says how to reach the original site.
type CompareOptions struct {
	// Dial makes the original's connections; it must refuse this computer
	// and private networks. The copy, on this computer, is opened without it.
	Dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	Views []Viewport // default desktop and phone
}

// Comparison is how a copy of a site looks and loads next to the original.
type Comparison struct {
	Views   []CompareView
	Missing []string // what the copy asked for and didn't get: "/img/a.png (404)"
	Live    []string // other hosts the copy still loads from
	Errors  []string // script errors on the copy that the original doesn't have
}

// CompareView is the two pages at one screen size.
type CompareView struct {
	Viewport       Viewport
	OriginalHeight int
	CopyHeight     int
	Spots          []CompareSpot
}

// CompareSpot is one screenful of both pages, at the same place.
type CompareSpot struct {
	Label    string  // top, middle or bottom
	Y        int     // how far down the page
	Diff     float64 // the share of pixels that differ, 0 to 1
	Original []byte  // JPEG
	Copy     []byte  // JPEG
}

// Worst is the spot where the copy differs most.
func (c *Comparison) Worst() (view CompareView, spot CompareSpot) {
	best := -1.0
	for _, v := range c.Views {
		for _, s := range v.Spots {
			if s.Diff > best {
				best, view, spot = s.Diff, v, s
			}
		}
	}
	return view, spot
}

// CompareCopy opens a site and a copy of it side by side at each screen
// size, takes the same screenfuls of both (the top, the middle and the
// bottom) and measures how much they differ. It also lists what the copy
// failed to load, and what it still loads from other hosts.
func CompareCopy(ctx context.Context, originalURL, copyURL string, opts CompareOptions) (*Comparison, error) {
	if opts.Dial == nil {
		return nil, errors.New("CompareCopy needs a Dial")
	}
	views := opts.Views
	if len(views) == 0 {
		views = []Viewport{Desktop, Phone}
	}
	copyBase, err := url.Parse(copyURL)
	if err != nil {
		return nil, err
	}
	comparing := func(vp Viewport) *steps.Step {
		return steps.Start(ctx, "Taking pictures of the original at "+vp.Name+" size")
	}
	step := comparing(views[0])

	var (
		orig, local *Browser
		g           *guard
		localGuard  *guard
		origErr     error
		localErr    error
		wg          sync.WaitGroup
	)
	wg.Add(2)
	go func() { defer wg.Done(); orig, g, origErr = launchGuarded(ctx, opts.Dial) }()
	// The copy's scripts are the site's, not the project's: they reach the
	// copy's own server and public websites, and nothing else here.
	copyAddr := copyBase.Host
	go func() {
		defer wg.Done()
		local, localGuard, localErr = launchGuarded(ctx, func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr == copyAddr {
				var d net.Dialer
				return d.DialContext(ctx, network, addr)
			}
			return opts.Dial(ctx, network, addr)
		})
	}()
	wg.Wait()
	if orig != nil {
		defer g.close()
		defer orig.Close()
	}
	if local != nil {
		defer localGuard.close()
		defer local.Close()
	}
	if origErr != nil {
		return nil, origErr
	}
	if localErr != nil {
		return nil, localErr
	}

	out := &Comparison{}
	missing, live, errs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	origErrs := map[string]bool{}
	for i, vp := range views {
		if i > 0 {
			step = comparing(vp)
		}
		var (
			o, c       *shots
			oErr, cErr error
		)
		// The original first, so the copy is shot at the same places.
		o, oErr = shoot(ctx, orig, g, originalURL, vp, nil)
		if oErr != nil {
			return nil, fmt.Errorf("couldn't open the original: %w", oErr)
		}
		step.Now("Taking pictures of the copy at " + vp.Name + " size")
		c, cErr = shoot(ctx, local, localGuard, copyURL, vp, o.ys)
		if cErr != nil {
			return nil, fmt.Errorf("couldn't open the copy: %w", cErr)
		}
		view := CompareView{Viewport: vp, OriginalHeight: o.height, CopyHeight: c.height}
		for i := range o.pngs {
			spot := CompareSpot{Label: o.labels[i], Y: o.ys[i], Diff: 1}
			if i < len(c.pngs) {
				spot.Diff = pixelDiff(o.pngs[i], c.pngs[i])
				spot.Copy = toJPEG(c.pngs[i])
			}
			spot.Original = toJPEG(o.pngs[i])
			view.Spots = append(view.Spots, spot)
		}
		out.Views = append(out.Views, view)

		for _, e := range o.errors {
			origErrs[e] = true
		}
		// What the original lacks too (a favicon the browser asks for on
		// its own, say) isn't missing from the copy.
		origFailed := map[string]bool{}
		for _, r := range o.net {
			if u, err := url.Parse(r.url); err == nil && (r.status >= 400 || (r.failed && r.errText != "")) {
				origFailed[u.Path] = true
			}
		}
		for _, r := range c.net {
			u, err := url.Parse(r.url)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				continue
			}
			if !strings.EqualFold(u.Host, copyBase.Host) {
				live[u.Host] = true
				continue
			}
			if origFailed[u.Path] || (r.status < 400 && !r.failed) {
				continue
			}
			where := u.Path
			if u.RawQuery != "" {
				where += "?" + u.RawQuery
			}
			// The browser drops some answers without a status (a 404 page
			// sent for a stylesheet, say), so ask the copy's server itself.
			if status := probe(ctx, r.url); status >= 400 {
				missing[fmt.Sprintf("%s (%d)", where, status)] = true
			} else if r.status >= 400 {
				missing[fmt.Sprintf("%s (%d)", where, r.status)] = true
			} else if r.errText != "" && r.errText != "net::ERR_ABORTED" {
				missing[fmt.Sprintf("%s (%s)", where, r.errText)] = true
			}
		}
		for _, e := range c.errors {
			errs[e] = true
		}
		step.Done("Compared the copy with the original at "+vp.Name+" size", "")
	}
	for e := range errs {
		if !origErrs[e] {
			out.Errors = append(out.Errors, e)
		}
	}
	out.Missing, out.Live = sortedKeys(missing), sortedKeys(live)
	sort.Strings(out.Errors)
	return out, nil
}

// probe asks the copy's server, on this computer, for a file, and returns
// its status (0 if it couldn't).
func probe(ctx context.Context, raw string) int {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return 0
	}
	resp, err := localClient.Do(req)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

// localClient reaches only the copy's own server: it is given addresses
// from the copy's host alone.
var localClient = &http.Client{Timeout: 5 * time.Second}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// shots are the screenfuls taken of one page at one size.
type shots struct {
	height int
	labels []string
	ys     []int
	pngs   [][]byte
	net    []netEntry
	errors []string
}

// shoot opens a page and takes a screenful at the top, middle and bottom,
// or at ys when given.
func shoot(parent context.Context, b *Browser, g *guard, pageURL string, vp Viewport, ys []int) (*shots, error) {
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	defer cancel()
	p, w, _, err := openPage(ctx, b, g, pageURL, vp, true, nil)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	defer w.stop()

	var (
		mu     sync.Mutex
		thrown []string
	)
	off := p.On("Runtime.exceptionThrown", func(raw json.RawMessage) {
		var ev struct {
			ExceptionDetails struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		_ = json.Unmarshal(raw, &ev)
		msg := firstLine(firstNonEmpty(ev.ExceptionDetails.Exception.Description, ev.ExceptionDetails.Text))
		mu.Lock()
		thrown = append(thrown, clip(msg, 200))
		mu.Unlock()
	})
	defer off()

	world, err := isolatedWorld(ctx, p)
	if err != nil {
		return nil, err
	}
	// Let fonts load and entrance animations finish.
	_, _ = evaluateIn(ctx, p, world, "document.fonts ? document.fonts.ready.then(() => true) : true")
	_ = sleepCtx(ctx, 1200*time.Millisecond)

	s := &shots{}
	if raw, err := evaluateIn(ctx, p, world, "(document.scrollingElement || document.documentElement).scrollHeight"); err == nil {
		_ = json.Unmarshal(raw, &s.height)
	}
	if ys == nil {
		ys = []int{0}
		if s.height > vp.Height*6/5 {
			ys = append(ys, (s.height-vp.Height)/2, s.height-vp.Height)
		}
	}
	labels := []string{"top", "middle", "bottom"}
	for i, y := range ys {
		if _, err := evaluateIn(ctx, p, world, fmt.Sprintf("scrollTo(0, %d); true", y)); err != nil {
			return nil, err
		}
		if _, err := evaluateIn(ctx, p, world, settleJS); err != nil {
			_ = sleepCtx(ctx, 700*time.Millisecond)
		}
		raw, err := p.Call(ctx, "Page.captureScreenshot", map[string]any{"format": "png"})
		if err != nil {
			return nil, err
		}
		var img struct {
			Data string `json:"data"`
		}
		_ = json.Unmarshal(raw, &img)
		data, _ := base64.StdEncoding.DecodeString(img.Data)
		label := fmt.Sprintf("%dpx down", y)
		if i < len(labels) {
			label = labels[i]
		}
		s.labels, s.ys, s.pngs = append(s.labels, label), append(s.ys, y), append(s.pngs, data)
	}
	_ = w.waitQuiet(ctx, 2*time.Second)
	for _, r := range w.list() {
		s.net = append(s.net, r.e)
	}
	mu.Lock()
	s.errors = append(s.errors, thrown...)
	mu.Unlock()
	return s, nil
}

// settleJS waits, after a scroll, for the animations it set off (a section
// sliding or fading in) to finish, for at most three seconds. Ones that never
// end (a spinner, a marquee) and ones tied to the scroll aren't waited for.
const settleJS = `(async () => {
  const wait = ms => new Promise(r => setTimeout(r, ms));
  await wait(150);
  const ending = () => document.getAnimations().filter(a => {
    if (a.playState !== 'running') return false;
    const end = a.effect && a.effect.getComputedTiming ? a.effect.getComputedTiming().endTime : Infinity;
    return typeof end === 'number' && isFinite(end);
  });
  const deadline = Date.now() + 3000;
  while (Date.now() < deadline && ending().length > 0) await wait(100);
  await wait(150);
  return true;
})()`

// pixelDiff is the share of pixels that differ by more than a small amount
// (so text smoothing doesn't count), counting any size difference as
// different.
func pixelDiff(a, b []byte) float64 {
	ia, err1 := png.Decode(bytes.NewReader(a))
	ib, err2 := png.Decode(bytes.NewReader(b))
	if err1 != nil || err2 != nil {
		return 1
	}
	ra, rb := ia.Bounds(), ib.Bounds()
	w, h := max(ra.Dx(), rb.Dx()), max(ra.Dy(), rb.Dy())
	if w == 0 || h == 0 {
		return 0
	}
	const tolerance = 48 << 8 // per channel, in 16-bit colour
	differ := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pa, pb := image.Pt(ra.Min.X+x, ra.Min.Y+y), image.Pt(rb.Min.X+x, rb.Min.Y+y)
			if !pa.In(ra) || !pb.In(rb) {
				differ++
				continue
			}
			r1, g1, b1, _ := ia.At(pa.X, pa.Y).RGBA()
			r2, g2, b2, _ := ib.At(pb.X, pb.Y).RGBA()
			if absDiff(r1, r2) > tolerance || absDiff(g1, g2) > tolerance || absDiff(b1, b2) > tolerance {
				differ++
			}
		}
	}
	return float64(differ) / float64(w*h)
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func toJPEG(pngData []byte) []byte {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, img, &jpeg.Options{Quality: 72}) != nil {
		return nil
	}
	return buf.Bytes()
}
