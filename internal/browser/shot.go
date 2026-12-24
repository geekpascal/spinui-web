package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

// elementShotPad is the margin kept around an element's screenshot, in CSS
// pixels, so its edges show.
const elementShotPad = 8

// elementShotMaxPixels caps an element screenshot's longest side, in image
// pixels; a bigger element is drawn smaller.
const elementShotMaxPixels = 2400

// elementShotMaxPNG is the most a PNG shot may weigh; a heavier one (a big
// photo, say) is taken again as a JPEG, so it stays light enough to send to
// a model.
const elementShotMaxPNG = 1500 << 10

// ElementMissingError is ElementShot's error for an element that isn't on
// the page, or isn't shown, when the page first loads.
type ElementMissingError struct{ Reason string }

func (e *ElementMissingError) Error() string { return e.Reason }

// PageLook is what a page chose its look from where the user saw it, so a
// fresh load looks the same: the colour scheme it was offered ("light" or
// "dark"; "" keeps the browser's own), what it had saved in its storage (a
// theme toggle's choice, say), and the cookies it was sent, as a Cookie
// header (a sign-in, say), which go to the page's own address only.
type PageLook struct {
	ColorScheme    string
	LocalStorage   map[string]string
	SessionStorage map[string]string
	Cookies        string
}

// ElementShot loads pageURL at vp's size in a private headless browser, as
// look says the user saw it, and returns a picture of the element selector
// picks, with a small margin, at scale (1 to 2; 2 is sharp on a high-density
// screen), and its MIME type: a PNG, or a JPEG when a PNG would be heavy. An
// element that isn't on the page, or isn't shown at that size, is an
// *ElementMissingError.
func ElementShot(ctx context.Context, pageURL string, vp Viewport, selector string, scale float64, look PageLook) ([]byte, string, error) {
	b, err := launchForCheck(ctx)
	if err != nil {
		return nil, "", err
	}
	defer b.Close()
	return elementShot(ctx, b, pageURL, vp, selector, scale, look)
}

// lookLikeTheUsers sets up p, before it loads pageURL, to load it as look
// says: offered the same colour scheme, with the same cookies, and with the
// same storage in place before the page's own scripts run, for pageURL's
// origin only.
func lookLikeTheUsers(ctx context.Context, p *Page, pageURL string, look PageLook) error {
	u, err := url.Parse(pageURL)
	if err != nil {
		return err
	}
	for _, pair := range strings.Split(look.Cookies, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || name == "" {
			continue
		}
		// One at a time, so a cookie the browser won't take (a __Host-
		// one over http, say) leaves the rest set.
		_, _ = p.Call(ctx, "Network.setCookies", map[string]any{"cookies": []map[string]any{{
			"name": name, "value": value, "url": u.Scheme + "://" + u.Host + "/", "path": "/",
		}}})
	}
	if look.ColorScheme != "" {
		if _, err := p.Call(ctx, "Emulation.setEmulatedMedia", map[string]any{
			"features": []map[string]string{{"name": "prefers-color-scheme", "value": look.ColorScheme}},
		}); err != nil {
			return err
		}
	}
	if len(look.LocalStorage)+len(look.SessionStorage) == 0 {
		return nil
	}
	origin, _ := json.Marshal(u.Scheme + "://" + u.Host)
	local, _ := json.Marshal(look.LocalStorage)
	session, _ := json.Marshal(look.SessionStorage)
	_, err = p.Call(ctx, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": fmt.Sprintf(`(() => {
		if (window !== top || location.origin !== %s) return;
		const put = (storage, items) => {
			try { const s = storage(); for (const k of Object.keys(items)) s.setItem(k, items[k]); } catch (e) {}
		};
		put(() => localStorage, %s);
		put(() => sessionStorage, %s);
	})()`, origin, local, session)})
	return err
}

func elementShot(parent context.Context, b *Browser, pageURL string, vp Viewport, selector string, scale float64, look PageLook) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	p, err := b.NewPage(ctx)
	if err != nil {
		return nil, "", err
	}
	defer p.Close()

	loaded := make(chan struct{}, 1)
	off := p.On("Page.loadEventFired", func(json.RawMessage) {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	defer off()
	for _, m := range []string{"Page.enable", "Runtime.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return nil, "", err
		}
	}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": vp.Width, "height": vp.Height, "deviceScaleFactor": 1, "mobile": vp.Mobile,
	}); err != nil {
		return nil, "", err
	}
	if vp.Mobile {
		_, _ = p.Call(ctx, "Emulation.setUserAgentOverride", map[string]any{"userAgent": phoneUA})
		_, _ = p.Call(ctx, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5})
	}
	if err := lookLikeTheUsers(ctx, p, pageURL, look); err != nil {
		return nil, "", err
	}

	res, err := p.Call(ctx, "Page.navigate", map[string]any{"url": pageURL})
	if err != nil {
		return nil, "", err
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(res, &nav)
	if nav.ErrorText != "" {
		return nil, "", fmt.Errorf("the page didn't load: %s", nav.ErrorText)
	}
	select {
	case <-loaded:
	case <-time.After(15 * time.Second):
		// Still loading something: shoot what's there.
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}

	sel, _ := json.Marshal(selector)
	raw, err := evaluate(ctx, p, "("+bringToElementJS+")("+string(sel)+")")
	if err != nil {
		return nil, "", err
	}
	var box struct {
		Why        string
		X, Y, W, H float64
		DocW       float64 `json:"docW"`
		DocH       float64 `json:"docH"`
	}
	if err := json.Unmarshal(raw, &box); err != nil {
		return nil, "", err
	}
	switch box.Why {
	case "bad":
		return nil, "", &ElementMissingError{fmt.Sprintf("%s isn't a CSS selector the browser understands", selector)}
	case "missing":
		return nil, "", &ElementMissingError{fmt.Sprintf("nothing on the page matches %s when it first loads", selector)}
	case "hidden":
		return nil, "", &ElementMissingError{fmt.Sprintf("%s isn't shown when the page first loads at this size", selector)}
	}

	x, y := math.Max(0, box.X-elementShotPad), math.Max(0, box.Y-elementShotPad)
	w := math.Min(box.W+2*elementShotPad, box.DocW-x)
	h := math.Min(box.H+2*elementShotPad, box.DocH-y)
	if w < 1 || h < 1 {
		return nil, "", &ElementMissingError{"the element has no area to show"}
	}
	scale = math.Min(math.Max(scale, 1), 2)
	if longest := math.Max(w, h) * scale; longest > elementShotMaxPixels {
		scale *= elementShotMaxPixels / longest
	}
	// Drawing beyond the viewport lays the page out at its full height,
	// which stretches anything sized to the screen, so it's only for an
	// element taller or wider than the screen.
	beyond := h > float64(vp.Height) || w > float64(vp.Width)
	capture := func(format string) ([]byte, error) {
		params := map[string]any{
			"format": format,
			"clip":   map[string]any{"x": x, "y": y, "width": w, "height": h, "scale": scale},
		}
		if format == "jpeg" {
			params["quality"] = 85
		}
		var shot json.RawMessage
		var err error
		if beyond {
			shot, err = captureBeyond(ctx, p, params)
		} else {
			shot, err = p.Call(ctx, "Page.captureScreenshot", params)
		}
		if err != nil {
			return nil, err
		}
		var img struct {
			Data string `json:"data"`
		}
		if err := json.Unmarshal(shot, &img); err != nil {
			return nil, err
		}
		return base64.StdEncoding.DecodeString(img.Data)
	}
	data, err := capture("png")
	if err != nil {
		return nil, "", err
	}
	if len(data) <= elementShotMaxPNG {
		return data, "image/png", nil
	}
	if data, err = capture("jpeg"); err != nil {
		return nil, "", err
	}
	return data, "image/jpeg", nil
}

// bringToElementJS brings the element sel picks into view the way a visitor
// would see it, waits for it to show, and returns where it is, or why there's
// nothing to picture: {why: "bad", "missing" or "hidden"}.
//
// What a page holds back until it's scrolled to (lazy images, parts that
// fade in) only starts then, so a fixed wait pictures a slow one blank. It
// waits for the pictures in the element to load and for the element to stop
// fading, each for a limited time: some never load, and some never stop.
const bringToElementJS = `async (sel) => {
  let el;
  try { el = document.querySelector(sel); } catch (e) { return { why: "bad" }; }
  if (!el) return { why: "missing" };
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  // At once: a page that scrolls smoothly would still be on its way.
  const center = () => el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
  center();
  const at = el.getBoundingClientRect();
  if (at.height > innerHeight) {
    // Taller than the screen: go down it, so each part of it is scrolled to.
    const top = at.top + scrollY;
    for (let y = 0; y < at.height; y += Math.max(innerHeight * 0.8, at.height / 15)) {
      scrollTo({ top: top + y, behavior: "instant" });
      await wait(80);
    }
    center();
  }
  const pictures = [el, ...el.querySelectorAll("img")].filter((i) => i instanceof HTMLImageElement && i.getClientRects().length);
  for (const i of pictures) i.loading = "eager"; // the far end of a tall element counts as in view
  if (document.fonts) await document.fonts.ready;
  await wait(400);

  const around = [];
  for (let n = el; n; n = n.parentElement) around.push(n);
  const opacity = () => around.reduce((o, n) => o * Number(getComputedStyle(n).opacity), 1);
  const ending = (a) => a.playState === "running" && a.timeline === document.timeline && isFinite(a.effect?.getComputedTiming().endTime);
  const from = Date.now();
  for (let was = -1, since = from; ; await wait(100)) {
    const now = opacity(), spent = Date.now() - from;
    if (now !== was) since = Date.now();
    // Half see-through for a moment is a fade a busy page is slow to draw;
    // for longer, it's how the element looks.
    const halfway = now > 0 && now < 1 && Date.now() - since < 700;
    const moving = now !== was || halfway || [...around.flatMap((n) => n.getAnimations()), ...el.getAnimations({ subtree: true })].some(ending);
    was = now;
    if (!(moving && spent < 3000) && !(now === 0 && spent < 2000) && !(pictures.some((i) => !i.complete) && spent < 8000)) break;
  }
  await Promise.race([Promise.all(pictures.map((i) => i.decode().catch(() => {}))), wait(1000)]);

  center(); // pictures that came in may have moved it
  await wait(50);
  const r = el.getBoundingClientRect();
  // A form's own field is often see-through, over the one that's drawn for it.
  const checkOpacity = !el.matches("input, select, textarea");
  if (r.width < 1 || r.height < 1 || (el.checkVisibility && !el.checkVisibility({ checkVisibilityCSS: true, checkOpacity }))) return { why: "hidden" };
  return { x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height,
    docW: Math.max(document.documentElement.scrollWidth, innerWidth),
    docH: Math.max(document.documentElement.scrollHeight, innerHeight) };
}`
