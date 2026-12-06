package server

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

// A preview notice is the page the Preview tab shows in place of an app it
// can't show: why, and, when SpinUI can run the app's dev server, a button
// that starts it. It is drawn like the Plan tab's empty state (the plan
// page's fonts, colours, heading and brand button) with a line icon above.

// previewIcons are the notices' icons, on a 24-unit grid, drawn with lines
// like the plan page's own.
var previewIcons = map[string]string{
	// Two server racks: the app runs its own server.
	"server": `<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01M11 7.5h6M11 16.5h6"/>`,
	// A page with a question mark: no page to show.
	"file": `<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M10 12.5a2 2 0 1 1 2.8 1.8c-.5.3-.8.7-.8 1.2M12 18h.01"/>`,
	// A padlock: the path isn't the project's.
	"blocked": `<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`,
	// A circle struck through: nothing the preview can serve.
	"unavailable": `<circle cx="12" cy="12" r="9"/><path d="M5.6 5.6l12.8 12.8"/>`,
}

type previewNotice struct {
	Icon  string // a key of previewIcons
	Title string
	// Message is the line under the title, as HTML: callers escape what
	// they put in it.
	Message string
	// Live offers Start live preview, which asks the IDE to start the app's
	// dev server.
	Live bool
}

// The plan page's dark theme (internal/planview/web/plan.css), cut to what a
// notice uses.
const previewNoticeCSS = `:root{color-scheme:dark;--bg:#1b1b1f;--text-1:rgba(255,255,245,.86);--text-2:rgba(235,235,245,.6);--text-3:rgba(235,235,245,.38);--brand-1:#a8b1ff;--brand-2:#5c73e7;--brand-3:#3e63dd;--default-soft:rgba(101,117,133,.16);--font:"Inter",ui-sans-serif,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Helvetica,Arial,sans-serif;--mono:ui-monospace,"Menlo","Monaco","Consolas","Liberation Mono","Courier New",monospace}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text-1);font:16px/1.5 var(--font);-webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale}
.notice{max-width:752px;margin:0 auto;padding:48px 32px 128px}
.empty{padding:48px 0}
.empty-icon{color:var(--text-3);margin-bottom:20px}
.empty-icon svg{display:block;width:40px;height:40px;fill:none;stroke:currentColor;stroke-width:1.5;stroke-linecap:round;stroke-linejoin:round}
h1{margin:0;font-size:32px;line-height:40px;font-weight:600;letter-spacing:-.02em;text-wrap:balance}
p{margin:16px 0 0;color:var(--text-2);max-width:56ch}
code{font:13px var(--mono);background:var(--default-soft);border-radius:4px;padding:2px 6px;color:var(--text-1)}
.button{display:inline-flex;align-items:center;justify-content:center;height:36px;margin-top:24px;padding:0 18px;border:1px solid transparent;border-radius:18px;background:var(--brand-3);color:#fff;font:600 14px/1 var(--font);white-space:nowrap;cursor:pointer;transition:background-color .25s}
.button:hover{background:var(--brand-2)}
.button:focus-visible{outline:2px solid var(--brand-1);outline-offset:2px}
.button:disabled{opacity:.5;cursor:default}
[hidden]{display:none!important}`

// The button asks the IDE, the page's parent, to start the dev server. A
// notice opened in a tab of its own has no IDE to ask, so it says where to go.
const previewNoticeLiveHTML = `<button class="button" id="start" type="button">Start live preview</button>
<p id="elsewhere" hidden>Open this project's Preview tab in SpinUI to start it.</p>
<script>
(function () {
  var button = document.getElementById("start");
  if (window.parent === window) {
    button.hidden = true;
    document.getElementById("elsewhere").hidden = false;
    return;
  }
  button.addEventListener("click", function () {
    button.disabled = true;
    button.textContent = "Starting…";
    window.parent.postMessage({ spinuiPreview: true, type: "start-live-preview" }, "*");
  });
})();
</script>`

// writePreviewErrorPage renders a notice. Preview responses are top-level
// documents in the frame, so an error must never be raw JSON.
func writePreviewErrorPage(w http.ResponseWriter, status int, icon, title, message string) {
	writePreviewNotice(w, status, previewNotice{Icon: icon, Title: title, Message: html.EscapeString(message)})
}

func writePreviewNotice(w http.ResponseWriter, status int, n previewNotice) {
	icon := previewIcons[n.Icon]
	if icon == "" {
		icon = previewIcons["unavailable"]
	}
	live := ""
	if n.Live {
		live = previewNoticeLiveHTML
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", previewDocumentCSP(false))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title><style>%s</style></head>
<body><main class="notice"><div class="empty">
<div class="empty-icon"><svg viewBox="0 0 24 24" aria-hidden="true">%s</svg></div>
<h1>%s</h1>
<p>%s</p>
%s
</div></main></body></html>`,
		html.EscapeString(n.Title), previewNoticeCSS, icon, html.EscapeString(n.Title), n.Message, live)
}

// liveServerMessage says, as HTML, what SpinUI runs to show an app that
// needs its own server.
func liveServerMessage(plan PreviewPlan) string {
	switch {
	case plan.DevKind == "npm" && plan.DevScript != "":
		return "It runs with <code>npm run " + html.EscapeString(plan.DevScript) + "</code>, so SpinUI starts that server to show it."
	case plan.DevKind == "go":
		return "It's a Go app, so SpinUI starts it to show it."
	case plan.DevKind == "python":
		return "It's a Python app, so SpinUI starts it to show it."
	case plan.Framework != "":
		return "It's a " + html.EscapeString(frameworkName(plan.Framework)) + " app, so SpinUI starts its dev server to show it."
	}
	return "SpinUI starts its dev server to show it."
}

// frameworkName is a framework id as people write it: "vite" is Vite.
func frameworkName(id string) string {
	names := map[string]string{"next": "Next.js", "nuxt": "Nuxt", "sveltekit": "SvelteKit", "node": "Node"}
	if name, ok := names[id]; ok {
		return name
	}
	if id == "" {
		return id
	}
	return strings.ToUpper(id[:1]) + id[1:]
}
