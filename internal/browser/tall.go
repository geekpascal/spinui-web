package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

//go:embed tall.js
var tallJS string

// tallHeight is the window height of the tall look at a desktop page: a big
// monitor's. A part that fades in once it's far enough into view may never
// get that far at the end of the page in a window like that, though it does
// in the 800px one the check looks at.
const tallHeight = 1300

// waitingPart is a part of the page still at opacity 0 in view.
type waitingPart struct {
	At    string `json:"at"`    // a selector for it
	Where string `json:"where"` // its tag, classes and text
	Name  string `json:"name"`  // its tag and classes
}

// lookTall loads pageURL in a window tallHeight tall at vp's width, scrolls to
// the end, and returns the parts in view there that still wait at opacity 0.
func lookTall(ctx context.Context, b *Browser, pageURL string, vp Viewport, dark bool) []waitingPart {
	p, err := b.NewPage(ctx)
	if err != nil {
		return nil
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
	if _, err := p.Call(ctx, "Page.enable", nil); err != nil {
		return nil
	}
	metrics := map[string]any{"width": vp.Width, "height": tallHeight, "deviceScaleFactor": 1, "mobile": false}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", metrics); err != nil {
		return nil
	}
	scheme := "light"
	if dark {
		scheme = "dark"
	}
	_, _ = p.Call(ctx, "Emulation.setEmulatedMedia", map[string]any{
		"features": []map[string]string{{"name": "prefers-color-scheme", "value": scheme}},
	})
	res, err := p.Call(ctx, "Page.navigate", map[string]any{"url": pageURL})
	if err != nil {
		return nil
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	if json.Unmarshal(res, &nav) != nil || nav.ErrorText != "" {
		return nil
	}
	select {
	case <-loaded:
	case <-time.After(20 * time.Second):
		return nil
	case <-ctx.Done():
		return nil
	}
	select {
	case <-time.After(600 * time.Millisecond): // what runs on load has run
	case <-ctx.Done():
		return nil
	}
	raw, err := evaluate(ctx, p, strings.TrimSpace(tallJS))
	if err != nil {
		return nil
	}
	var parts []waitingPart
	_ = json.Unmarshal(raw, &parts)
	return parts
}

// shownHere returns the parts that do show in p once scrolled into view: the
// ones only a taller window keeps hidden. Hidden in both, they're hidden on
// purpose, or the check reports them already.
func shownHere(ctx context.Context, p *Page, parts []waitingPart) []waitingPart {
	ats := make([]string, len(parts))
	for i, w := range parts {
		ats[i] = w.At
	}
	list, _ := json.Marshal(ats)
	raw, err := evaluate(ctx, p, fmt.Sprintf(shownJS, list))
	if err != nil {
		return nil
	}
	var idx []int
	_ = json.Unmarshal(raw, &idx)
	var out []waitingPart
	for _, i := range idx {
		if i >= 0 && i < len(parts) {
			out = append(out, parts[i])
		}
	}
	return out
}

const shownJS = `(async (ats) => {
	const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
	const frame = () => Promise.race([new Promise((r) => requestAnimationFrame(() => r())), sleep(100)]);
	const opacity = (el) => {
		let o = 1;
		for (let n = el; n && n.nodeType === 1; n = n.parentElement) o *= parseFloat(getComputedStyle(n).opacity || "1");
		return o;
	};
	const x = scrollX, y = scrollY, shown = [];
	for (let i = 0; i < ats.length; i++) {
		let el = null;
		try { el = document.querySelector(ats[i]); } catch {}
		if (!el) continue;
		el.scrollIntoView({ block: "center", behavior: "instant" });
		await frame();
		await frame();
		await sleep(400);
		if (opacity(el) >= 0.5) shown.push(i);
	}
	scrollTo({ left: x, top: y, behavior: "instant" });
	return shown;
})(%s)`

// tallProblem says that parts show in vp's window and never in a taller one.
func tallProblem(parts []waitingPart, vp Viewport) Problem {
	n := len(parts)
	tall := fmt.Sprintf("%d×%d", vp.Width, tallHeight)
	here := fmt.Sprintf("%d×%d", vp.Width, vp.Height)
	if n == 1 {
		return Problem{
			Kind: "hidden",
			Message: fmt.Sprintf("Part of the page never shows in a taller window: in a %s window, %s stays at opacity 0 even with the page scrolled to the end, though in a %s one it shows once scrolled to. "+
				"What shows it waits for it to come further into view than the page can scroll there: an IntersectionObserver with a negative bottom rootMargin or a high threshold, or a scroll event that never comes when the page fits the window. "+
				"Fix: show it as soon as any of it is in view (threshold: 0, no negative rootMargin), and show what's already in view when the page loads",
				tall, parts[0].Name, here),
			Where: parts[0].Where,
		}
	}
	return Problem{
		Kind: "hidden",
		Message: fmt.Sprintf("%d parts of the page never show in a taller window: in a %s window, %s and %d more stay at opacity 0 even with the page scrolled to the end, though in a %s one they show once scrolled to. "+
			"What shows them waits for them to come further into view than the page can scroll there: an IntersectionObserver with a negative bottom rootMargin or a high threshold, or a scroll event that never comes when the page fits the window. "+
			"Fix: show each as soon as any of it is in view (threshold: 0, no negative rootMargin), and show what's already in view when the page loads",
			n, tall, parts[0].Name, n-1, here),
		Where: fmt.Sprintf("%s, and %d more", parts[0].Where, n-1),
	}
}
