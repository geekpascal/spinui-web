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
})();`
