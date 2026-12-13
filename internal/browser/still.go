package browser

import (
	"context"
	"encoding/json"
)

// captureBeyond takes a screenshot that may reach past the window.
//
// For one, Chrome lays the page out at 1×1 pixels for a moment and then at
// its own size again. An element a stylesheet hides on small screens goes
// and comes back, and its entrance animation starts over: one that waits a
// second before it fades in isn't in the picture, though a visitor has been
// looking at it all along. So entrances about to end are waited for, and
// those that have ended are kept ended while the picture is taken.
func captureBeyond(ctx context.Context, p *Page, params map[string]any) (json.RawMessage, error) {
	params["captureBeyondViewport"] = true
	_, _ = evaluate(ctx, p, holdEntrancesJS)
	shot, err := p.Call(ctx, "Page.captureScreenshot", params)
	_, _ = evaluate(ctx, p, releaseEntrancesJS)
	return shot, err
}

// holdEntrancesJS gives each CSS animation that has ended a delay so far in
// the past that starting over leaves it ended. It touches no other animation:
// not one that never ends, is paused, or follows the scroll.
const holdEntrancesJS = `(async () => {
  const left = (a) => {
    if (a.playState !== "running" || a.timeline !== document.timeline) return Infinity;
    return (Number(a.effect?.getComputedTiming?.().endTime ?? Infinity) - Number(a.currentTime || 0)) / (a.playbackRate || 1);
  };
  const deadline = Date.now() + 2000;
  while (Date.now() < deadline && document.getAnimations().some((a) => left(a) <= deadline - Date.now())) {
    await new Promise((r) => setTimeout(r, 50));
  }

  const going = new Map(); // element → "::before name" of each animation not over yet
  for (const a of document.getAnimations()) {
    const el = a.effect?.target;
    if (!el || !a.animationName || a.playState === "finished") continue;
    if (!going.has(el)) going.set(el, new Set());
    going.get(el).add((a.effect.pseudoElement || "") + " " + a.animationName);
  }
  const list = (v) => String(v || "").split(/,(?![^(]*\))/).map((s) => s.trim());
  const held = [], rules = [];
  for (const el of document.querySelectorAll("*")) {
    for (const pseudo of ["", "::before", "::after"]) {
      const cs = getComputedStyle(el, pseudo || null);
      if (!cs.animationName || cs.animationName === "none" || cs.display === "none") continue;
      const of = (v) => { const l = list(v); return (i) => l[i % l.length]; };
      const delay = of(cs.animationDelay), time = of(cs.animationDuration), times = of(cs.animationIterationCount);
      const state = of(cs.animationPlayState), line = of(cs.animationTimeline || "auto");
      const ended = [];
      const delays = list(cs.animationName).map((name, i) => {
        const total = parseFloat(time(i)) * parseFloat(times(i)); // NaN when it never ends
        if (name === "none" || going.get(el)?.has(pseudo + " " + name) || !isFinite(total) || state(i) === "paused" || line(i) !== "auto") return delay(i);
        ended.push(name);
        return -(total + 1) + "s";
      });
      if (!ended.length) continue;
      const h = { el, pseudo, ended };
      if (pseudo) {
        h.mark = "data-spinui-held" + pseudo.replace("::", "-");
        el.setAttribute(h.mark, rules.length);
        rules.push("[" + h.mark + '="' + rules.length + '"]' + pseudo + "{animation-delay:" + delays.join(",") + "!important}");
      } else {
        h.bare = !el.hasAttribute("style");
        h.was = [el.style.getPropertyValue("animation-delay"), el.style.getPropertyPriority("animation-delay")];
        el.style.setProperty("animation-delay", delays.join(","), "important");
      }
      held.push(h);
    }
  }
  let sheet = null;
  if (rules.length) {
    sheet = new CSSStyleSheet(); // a style element could be refused by the page's own policy
    sheet.replaceSync(rules.join("\n"));
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }
  window[Symbol.for("spinui.held")] = { held, sheet };
  return held.length;
})()`

// releaseEntrancesJS puts the delays back, and ends what started over, so
// that the page is as it was for the next picture.
const releaseEntrancesJS = `(() => {
  const key = Symbol.for("spinui.held"), { held, sheet } = window[key] || { held: [] };
  delete window[key];
  if (sheet) document.adoptedStyleSheets = document.adoptedStyleSheets.filter((s) => s !== sheet);
  for (const h of held) {
    if (h.mark) h.el.removeAttribute(h.mark);
    else if (h.was[0]) h.el.style.setProperty("animation-delay", h.was[0], h.was[1]);
    else h.el.style.removeProperty("animation-delay");
    // Read first: until then Chrome hasn't written the attribute, and leaves an empty one.
    if (h.bare && h.el.getAttribute("style") === "") h.el.removeAttribute("style");
  }
  for (const h of held) {
    for (const a of h.el.getAnimations({ subtree: !!h.pseudo })) {
      if (a.effect.target === h.el && (a.effect.pseudoElement || "") === h.pseudo && h.ended.includes(a.animationName)) a.finish();
    }
  }
  return held.length;
})()`
