package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// The preview bridge is a small script a static preview origin adds to the
// pages it serves into SpinUI's preview frame. The frame is another origin,
// so SpinUI can't read its console or location; the page reports its errors
// (uncaught errors, unhandled rejections, console.error, failed requests and
// resources) and its route to SpinUI instead, with postMessage addressed to
// SpinUI's origin only. A page opened in a tab of its own, or by check_page,
// is not a frame and is served as it is.

type previewBridgeKey struct{}

// studioOriginOf is the origin of the SpinUI page that made r, from its
// Origin header, or "" when there is none (a client that isn't a browser).
func studioOriginOf(r *http.Request) string {
	u, err := url.Parse(strings.TrimSpace(r.Header.Get("Origin")))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// setStudioOrigin records the SpinUI origin a static preview origin's pages
// report to: the one that last started or reused the preview.
func (e *devServerEntry) setStudioOrigin(origin string) {
	if origin == "" {
		return
	}
	e.mu.Lock()
	e.studioOrigin = origin
	e.mu.Unlock()
}

func (e *devServerEntry) getStudioOrigin() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.studioOrigin
}

// previewBridgeRequest marks r for the bridge when it loads a page into a
// frame (Sec-Fetch-Dest: iframe) and SpinUI's origin is known.
func previewBridgeRequest(r *http.Request, studioOrigin string) *http.Request {
	if studioOrigin == "" || r.Header.Get("Sec-Fetch-Dest") != "iframe" {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), previewBridgeKey{}, studioOrigin))
}

// previewBridgeOrigin is the SpinUI origin the page r loads should report
// to, or "" when it gets no bridge.
func previewBridgeOrigin(r *http.Request) string {
	origin, _ := r.Context().Value(previewBridgeKey{}).(string)
	return origin
}

// injectPreviewBridge adds the bridge as the document's first script, so it
// sees the errors of every script after it.
func injectPreviewBridge(doc, studioOrigin string) string {
	origin, _ := json.Marshal(studioOrigin) // escapes <, > and & too
	tag := "<script data-spinui-preview-bridge>" + strings.Replace(previewBridgeScript, "STUDIO_ORIGIN", string(origin), 1) + "</script>"
	for _, open := range []string{"<head", "<html"} {
		if idx := indexOfTag(doc, open); idx >= 0 {
			if end := strings.Index(doc[idx:], ">"); end >= 0 {
				at := idx + end + 1
				return doc[:at] + tag + doc[at:]
			}
		}
	}
	// No <head> or <html>: after the doctype, which must stay first.
	if idx := strings.Index(strings.ToLower(doc), "<!doctype"); idx >= 0 {
		if end := strings.Index(doc[idx:], ">"); end >= 0 {
			at := idx + end + 1
			return doc[:at] + tag + doc[at:]
		}
	}
	return tag + doc
}

// previewBridgeScript reports to SpinUI ({spinuiPreview: true, ...}):
// "page" when a page loads, "route" when it changes its URL itself, and
// "error" with one line of text for each error.
//
// It also picks elements. When SpinUI asks ({type: "pick", on: true}, from
// SpinUI's origin only), it outlines the element under the pointer with its
// name and size, and a click sends that element back ("picked": its
// selector, size, HTML, text and main styles, and the page's look: the
// colour scheme it is offered here and what it saved in its storage, for
// the element's picture) instead of acting on the page.
// Escape stops it ("pick-end").
const previewBridgeScript = `(() => {
  if (window.parent === window) return;
  const studio = STUDIO_ORIGIN;
  const route = () => location.pathname + location.search + location.hash;
  const post = (msg) => {
    try { window.parent.postMessage(Object.assign({ spinuiPreview: true, route: route() }, msg), studio); } catch (e) {}
  };
  const text = (v) => {
    if (v instanceof Error) return v.name + ": " + v.message;
    if (typeof v === "string") return v;
    try { return JSON.stringify(v); } catch (e) { return String(v); }
  };
  const report = (message) => post({ type: "error", text: String(message).slice(0, 2000) });
  // 401 and 403 are how many apps ask "am I signed in?", not failures.
  const failed = (status) => status >= 400 && status !== 401 && status !== 403;
  post({ type: "page" });
  addEventListener("error", (e) => {
    const el = e.target;
    if (el && el !== window && (el.src || el.href)) {
      report("Failed to load " + (el.src || el.href));
      return;
    }
    // The file's name, as the Problems panel shows it; a page at a folder's
    // URL ("/") is that folder's index.html.
    const file = e.filename ? e.filename.split(/[?#]/)[0].split("/").pop() || "index.html" : "";
    const where = file ? " (" + file + ":" + e.lineno + ")" : "";
    report((e.message || text(e.error)) + where);
  }, true);
  addEventListener("unhandledrejection", (e) => report("Unhandled rejection: " + text(e.reason)));
  const consoleError = console.error;
  console.error = function (...args) {
    report(args.map(text).join(" "));
    return consoleError.apply(this, args);
  };
  const fetch0 = window.fetch;
  if (fetch0) {
    window.fetch = function (input, init) {
      const method = String((init && init.method) || (input && input.method) || "GET").toUpperCase();
      const url = typeof input === "string" ? input : (input && input.url) || String(input);
      return fetch0.apply(this, arguments).then((res) => {
        if (failed(res.status)) report(method + " " + url + " → " + res.status);
        return res;
      }, (err) => {
        report(method + " " + url + " failed: " + text(err));
        throw err;
      });
    };
  }
  const open = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url) {
    const call = String(method || "GET").toUpperCase() + " " + url;
    this.addEventListener("load", () => { if (failed(this.status)) report(call + " → " + this.status); });
    this.addEventListener("error", () => report(call + " failed"));
    return open.apply(this, arguments);
  };
  for (const name of ["pushState", "replaceState"]) {
    const original = history[name];
    history[name] = function () {
      const result = original.apply(this, arguments);
      post({ type: "route" });
      return result;
    };
  }
  addEventListener("popstate", () => post({ type: "route" }));
  addEventListener("hashchange", () => post({ type: "route" }));

  // ── Picking an element ──
  let picking = false, hovered = null, host = null, box = null, label = null, cursor = null;
  const plainClass = (c) => /^[A-Za-z_-][\w-]*$/.test(c);
  const esc = (s) => (window.CSS && CSS.escape ? CSS.escape(s) : String(s).replace(/[^\w-]/g, "\\$&"));
  const pickable = (el) => el instanceof Element && el !== document.documentElement && el !== host;
  const nameOf = (el) => {
    const first = [...el.classList].find(plainClass);
    return el.tagName.toLowerCase() + (el.id ? "#" + el.id : first ? "." + first : "");
  };
  // The shortest path of tags, ids and classes from the top that picks
  // only el, with :nth-of-type where siblings look the same.
  const selectorOf = (el) => {
    const parts = [];
    try {
      for (let n = el; n && n.nodeType === 1 && n !== document.documentElement; n = n.parentElement) {
        if (n.id && document.querySelectorAll("#" + esc(n.id)).length === 1) {
          parts.unshift("#" + esc(n.id));
          break;
        }
        let part = n.tagName.toLowerCase();
        const classes = [...n.classList].filter(plainClass).slice(0, 2);
        if (classes.length) part += "." + classes.map(esc).join(".");
        const parent = n.parentElement;
        if (parent && [...parent.children].filter((c) => c.matches(part)).length > 1) {
          part += ":nth-of-type(" + ([...parent.children].filter((c) => c.tagName === n.tagName).indexOf(n) + 1) + ")";
        }
        parts.unshift(part);
        if (document.querySelectorAll(parts.join(" > ")).length === 1) break;
      }
    } catch (e) {}
    return parts.join(" > ");
  };
  // Its HTML, at most about 1,500 characters: a longer element keeps its
  // opening tag, the start of its content and its closing tag.
  const htmlOf = (el) => {
    const html = el.outerHTML;
    if (html.length <= 1500) return html;
    const open = html.slice(0, html.indexOf(">") + 1).slice(0, 1000);
    const close = "</" + el.tagName.toLowerCase() + ">";
    return open + el.innerHTML.slice(0, Math.max(0, 1500 - open.length - close.length)) + "\n…" + close;
  };
  const STYLES = ["color", "background-color", "font-family", "font-size", "font-weight", "line-height",
    "padding", "margin", "border", "border-radius", "display"];
  const stylesOf = (el) => {
    const computed = getComputedStyle(el), out = {};
    for (const p of STYLES) out[p] = computed.getPropertyValue(p);
    return out;
  };
  const outline = (el) => {
    if (!host) {
      host = document.createElement("spinui-picker");
      host.setAttribute("style", "position:fixed;top:0;left:0;width:0;height:0;pointer-events:none;z-index:2147483647");
      const root = host.attachShadow({ mode: "open" });
      const fixed = "position:fixed;pointer-events:none;z-index:2147483647;display:none;";
      root.innerHTML = '<div data-box style="' + fixed + 'box-sizing:border-box;border:2px solid #3b82f6;background:rgba(59,130,246,.15);border-radius:2px"></div>' +
        '<div data-label style="' + fixed + 'padding:2px 6px;border-radius:3px;background:#1e3a8a;color:#fff;font:12px/1.5 system-ui,sans-serif;white-space:nowrap"></div>';
      box = root.querySelector("[data-box]");
      label = root.querySelector("[data-label]");
      document.documentElement.appendChild(host);
    }
    const r = el.getBoundingClientRect();
    Object.assign(box.style, { display: "block", left: r.left + "px", top: r.top + "px", width: r.width + "px", height: r.height + "px" });
    label.textContent = nameOf(el) + " · " + Math.round(r.width) + "×" + Math.round(r.height);
    Object.assign(label.style, { display: "block", left: Math.max(0, r.left) + "px", top: (r.top >= 24 ? r.top - 22 : r.bottom + 4) + "px" });
  };
  const onMove = (e) => {
    if (pickable(e.target)) {
      hovered = e.target;
      outline(hovered);
    }
  };
  const onScroll = () => { if (hovered) outline(hovered); };
  // While picking, the page doesn't see the pointer's presses and clicks.
  const swallow = (e) => {
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  const SWALLOWED = ["pointerdown", "pointerup", "mousedown", "mouseup", "dblclick", "auxclick", "contextmenu", "submit"];
  // Each storage, up to the limits SpinUI takes (preview_shot.go): whole
  // items only, none over 16 KB.
  const stored = (storage) => {
    const out = {};
    let size = 0;
    try {
      const s = storage();
      for (let i = 0; i < s.length && i < 200; i++) {
        const k = s.key(i), v = s.getItem(k);
        if (k === null || v === null || k.length + v.length > 16384) continue;
        if ((size += k.length + v.length) > 65536) break;
        out[k] = v;
      }
    } catch (e) {}
    return out;
  };
  const lookOf = () => ({
    colorScheme: matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light",
    localStorage: stored(() => localStorage),
    sessionStorage: stored(() => sessionStorage),
  });
  const onClick = (e) => {
    swallow(e);
    const el = pickable(e.target) ? e.target : hovered;
    if (!el) return;
    const r = el.getBoundingClientRect();
    post({ type: "picked", element: {
      name: nameOf(el), selector: selectorOf(el), width: Math.round(r.width), height: Math.round(r.height),
      html: htmlOf(el), text: (el.innerText || el.textContent || "").trim().slice(0, 200), styles: stylesOf(el),
    }, look: lookOf() });
    setPicking(false, false);
  };
  const onKey = (e) => {
    if (e.key !== "Escape") return;
    swallow(e);
    setPicking(false, true);
  };
  const setPicking = (on, tell) => {
    if (on === picking) return;
    picking = on;
    const listen = on ? "addEventListener" : "removeEventListener";
    window[listen]("mousemove", onMove, true);
    window[listen]("scroll", onScroll, true);
    window[listen]("click", onClick, true);
    window[listen]("keydown", onKey, true);
    for (const type of SWALLOWED) window[listen](type, swallow, true);
    if (on) {
      cursor = document.createElement("style");
      cursor.textContent = "*{cursor:crosshair!important}";
      (document.head || document.documentElement).appendChild(cursor);
    } else {
      if (cursor) cursor.remove();
      if (host) host.remove();
      cursor = host = box = label = hovered = null;
      if (tell) post({ type: "pick-end" });
    }
  };
  addEventListener("message", (e) => {
    if (e.source !== window.parent || e.origin !== studio) return;
    const d = e.data;
    if (d && d.spinuiPreview === true && d.type === "pick") setPicking(Boolean(d.on), false);
  });
})();`
