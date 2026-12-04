/**
 * preview.js — the Preview view: loading the project's page or dev server in the frame,
 * its loading and error states, and refreshing it when files change.
 * Moved from app.js; uses app.js globals at runtime.
 */
function showPreviewError(message, { canDevPreview = false } = {}) {
  hidePreviewLoading();
  if (els.previewErrorMessage) {
    els.previewErrorMessage.textContent = message || "The preview could not be loaded.";
  }
  els.previewDevButton?.classList.toggle("hidden", !canDevPreview);
  els.previewError?.classList.remove("hidden");
  els.previewFrame.classList.add("hidden");
}

function hidePreviewError() {
  els.previewError?.classList.add("hidden");
}

function showPreviewLoading(message = "Starting dev server...") {
  hidePreviewError();
  if (els.previewLoadingMessage) {
    els.previewLoadingMessage.textContent = message;
  }
  els.previewLoading?.classList.remove("hidden");
  els.previewFrame.classList.add("hidden");
}

function hidePreviewLoading() {
  els.previewLoading?.classList.add("hidden");
}

/**
 * Point the preview iframe at a running dev server.
 *
 * The URL is used exactly as the server reported it — no cache-busting query
 * appended. That parameter is invisible to a bundler but not to an app that
 * routes on the raw path: a handler checking `path == "/"` sees `/?_=1712…`
 * instead and falls through to its 404, so the preview showed the error page
 * rather than the site. Reloading is forced by blanking the frame first,
 * which costs nothing and leaves the request the app receives untouched.
 */
// Loopback names that all reach this machine but are *different sites* to the
// browser.
const LOOPBACK_HOSTNAMES = new Set(["localhost", "127.0.0.1", "[::1]", "::1"]);

/**
 * Rewrite a dev-server URL to use the same hostname the page itself is on.
 *
 * The dev server reports http://127.0.0.1:<port>/ while SpinUI is typically
 * browsed at http://localhost:8080. Those are different *sites*, so every
 * request the preview iframe makes counts as cross-site and the browser
 * withholds the app's session cookie — SameSite=Lax is the default. The
 * symptom is that signing in inside the preview appears to work and then
 * bounces straight back to the login page, while the same app works in its own
 * tab. Matching the hostname makes the frame same-site (ports do not affect
 * same-site) so the cookie is sent.
 *
 * Only loopback aliases are swapped: if SpinUI is reached over the network, the
 * dev server may not be listening on that interface, and rewriting would point
 * the frame somewhere that does not answer.
 */
function sameSitePreviewUrl(rawUrl) {
  if (!rawUrl) return rawUrl;
  try {
    const url = new URL(rawUrl, window.location.href);
    if (
      url.hostname !== window.location.hostname &&
      LOOPBACK_HOSTNAMES.has(url.hostname) &&
      LOOPBACK_HOSTNAMES.has(window.location.hostname)
    ) {
      url.hostname = window.location.hostname;
    }
    return url.toString();
  } catch {
    return rawUrl;
  }
}

// Static /preview/… documents are same-origin with Studio, so they stay
// sandboxed. Live dev servers run on another origin (different port); the
// browser already blocks them from reading Studio. The sandbox was also
// blocking logout: SPA sign-out often does await fetch() then
// window.top.location = "/login", and user-activation has expired by then.
const PREVIEW_SANDBOX =
  "allow-scripts allow-same-origin allow-forms allow-popups allow-modals allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation allow-downloads";

function isLivePreviewUrl(url) {
  try {
    return new URL(url, window.location.href).origin !== window.location.origin;
  } catch {
    return false;
  }
}

function onPreviewFrameLoad() {
  debugConsoleHookedFrame = null;
  updateDebugTargetLabel();
}

function applyPreviewFrameSandbox(url) {
  const frame = els.previewFrame;
  if (!frame) return;
  const wantSandbox = !isLivePreviewUrl(url);
  const hasSandbox = frame.hasAttribute("sandbox");
  if (wantSandbox === hasSandbox) {
    if (wantSandbox) frame.setAttribute("sandbox", PREVIEW_SANDBOX);
    return;
  }
  // Toggling sandbox on an existing iframe is ignored until the node is
  // replaced. Live previews are another origin, so the browser already
  // isolates them; keeping sandbox there blocked logout after await fetch().
  const next = document.createElement("iframe");
  next.className = frame.className;
  next.id = frame.id;
  next.title = frame.title;
  if (wantSandbox) next.setAttribute("sandbox", PREVIEW_SANDBOX);
  frame.replaceWith(next);
  els.previewFrame = next;
  next.addEventListener("load", onPreviewFrameLoad);
}

function loadPreviewFrame(url) {
  if (!els.previewFrame) return;
  els.previewFrame.classList.remove("hidden");
  applyPreviewFrameSandbox(url);
  const frame = els.previewFrame;
  frame.src = "about:blank";
  // Let the blank document commit, or assigning the same URL is a no-op.
  // This has to be a timer rather than requestAnimationFrame: rAF does not run
  // while the tab is in the background, which would strand the preview on the
  // blank page until the user came back to it.
  setTimeout(() => {
    applyPreviewFrameSandbox(url);
    if (els.previewFrame) els.previewFrame.src = url;
  }, 0);
}

async function stopDevPreview(sessionId = currentSessionId, project = currentProject) {
  if (!project) return;
  if (project === currentProject) {
    devPreviewUrl = null;
  }
  const params = new URLSearchParams({ session: sessionId, project });
  try {
    await fetch(`/api/project/dev?${params}`, { method: "DELETE" });
  } catch {
    // ignore cleanup errors
  }
}

let devPreviewUrl = null;

/**
 * Serve a static project from its own loopback origin. Returns the origin's
 * root URL and the URL for previewPath, or null when the server will not (it
 * never starts a dev server for this: `static=1` refuses non-static projects).
 */
async function startStaticPreviewOrigin(previewPath) {
  if (!currentProject) return null;
  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject, static: "1" });
    const res = await fetch(`/api/project/dev?${params}`, { method: "POST" });
    const data = await res.json().catch(() => ({}));
    if ((!res.ok && res.status !== 202) || data.state !== "ready" || !data.url) return null;
    const base = sameSitePreviewUrl(data.url);
    if (!previewPath || previewPath === "index.html") return { base, page: base };
    const rel = previewPath.split("/").map(encodeURIComponent).join("/");
    return { base, page: new URL(rel, base).toString() };
  } catch {
    return null;
  }
}

async function startDevPreview({ auto = false, source = "candidate", reason = "" } = {}) {
  if (!currentProject) return false;

  const loadingMsg = reason
    ? reason
    : auto
      ? "Starting live preview server..."
      : "Starting live preview server...";
  showPreviewLoading(loadingMsg);

  try {
    const params = new URLSearchParams({
      session: currentSessionId,
      project: currentProject,
    });
    const startRes = await fetch(`/api/project/dev?${params}`, { method: "POST" });
    const startData = await startRes.json().catch(() => ({}));
    if (!startRes.ok && startRes.status !== 202) {
      showPreviewError(startData.error || `Could not start preview server (${startRes.status})`, {
        canDevPreview: true,
      });
      return false;
    }

    const deadline = Date.now() + 90000;
    while (Date.now() < deadline) {
      const statusRes = await fetch(`/api/project/dev?${params}`);
      const status = await statusRes.json().catch(() => ({}));
      if (status.state === "ready" && status.url) {
        // Normalise once here so the iframe, the "open in new tab" button and
        // the debug labels all agree on one URL — and so a session started in
        // the preview is still valid in the new tab.
        devPreviewUrl = sameSitePreviewUrl(status.url);
        hidePreviewLoading();
        hidePreviewError();
        loadPreviewFrame(devPreviewUrl);
        void refreshPorts();
        return true;
      }
      if (status.state === "failed") {
        const message = status.error || "Preview server failed to start";
        showPreviewError(message, { canDevPreview: true });
        addProblem({ severity: "error", message, source: "Dev Server" });
        void refreshPorts();
        return false;
      }
      await new Promise((resolve) => setTimeout(resolve, 1500));
    }

    showPreviewError("Preview server is taking too long to start. Try again in a moment.", {
      canDevPreview: true,
    });
    return false;
  } catch (error) {
    markServerUnreachable();
    showPreviewError(error.message || "Could not reach the preview server API", { canDevPreview: true });
    return false;
  }
}

// Probe endpoint: returns a JSON plan describing how this project should be
// previewed (static, or which dev server to start).
function getPreviewUrl(sessionId, project, path = "index.html") {
  return `/api/project/preview?session=${encodeURIComponent(sessionId)}&project=${encodeURIComponent(project)}&path=${encodeURIComponent(path)}`;
}

// Document URL for the static preview. The session/project live in the path so
// the previewed app can navigate, submit forms and build URLs at runtime
// without falling out of its own origin.
function getPreviewDocUrl(sessionId, project, path = "") {
  const base = `/preview/${encodeURIComponent(sessionId)}/${encodeURIComponent(project)}/`;
  if (!path || path === "index.html" || path === "auto") return base;
  return base + path.split("/").map(encodeURIComponent).join("/");
}

function openPreviewInNewTab() {
  if (!currentProject) return;
  if (devPreviewUrl) {
    window.open(devPreviewUrl, "_blank", "noopener,noreferrer");
    return;
  }
  const previewPath = currentFilePath?.endsWith(".html") ? currentFilePath : "index.html";
  window.open(getPreviewDocUrl(currentSessionId, currentProject, previewPath), "_blank", "noopener,noreferrer");
}

function isIndexPath(filePath) {
  return filePath === "index.html" || filePath === "index.htm" || filePath.endsWith("/index.html") || filePath.endsWith("/index.htm");
}

function isPreviewAffectingPath(filePath) {
  if (!filePath) return false;
  const lower = filePath.toLowerCase();
  return (
    isIndexPath(filePath) ||
    lower.endsWith(".html") ||
    lower.endsWith(".htm") ||
    lower.endsWith(".css") ||
    lower.endsWith(".scss") ||
    lower.endsWith(".sass") ||
    lower.endsWith(".less") ||
    lower.endsWith(".js") ||
    lower.endsWith(".mjs") ||
    lower.endsWith(".cjs") ||
    lower.endsWith(".jsx") ||
    lower.endsWith(".ts") ||
    lower.endsWith(".tsx") ||
    lower.endsWith(".vue") ||
    lower.endsWith(".svelte") ||
    lower.endsWith(".json")
  );
}

async function maybeRefreshPreview(project, filePath) {
  if (currentProject !== project || editorView !== "preview") return;
  if (!isPreviewAffectingPath(filePath)) return;
  // Live preview servers (Vite/Next/Express) already hot-reload; just nudge the iframe.
  if (devPreviewUrl) {
    loadPreviewFrame(devPreviewUrl);
    return;
  }
  await refreshPreview({ source: "auto" });
}

function updatePreviewAvailability() {
  syncViewTabs();
  const canPreview = Boolean(currentProject);
  els.openPreviewButton?.classList.toggle("hidden", !canPreview);
  if (!canPreview) {
    if (editorView === "preview" || editorView === "terminal") {
      setEditorView("editor");
    }
  }
}

async function refreshPreview({ source = "candidate" } = {}) {
  if (!currentProject) return;

  updateEditorPanels();

  const previewPath =
    currentFilePath?.endsWith(".html") || currentFilePath?.endsWith(".htm")
      ? currentFilePath
      : "index.html";
  const url = getPreviewUrl(currentSessionId, currentProject, previewPath);
  hidePreviewError();
  hidePreviewLoading();
  devPreviewUrl = null;

  try {
    const res = await fetch(url, { headers: { Accept: "application/json" } });
    const contentType = res.headers.get("content-type") || "";
    if (!res.ok || contentType.includes("application/json")) {
      const data = await res.json().catch(() => ({}));
      if (data.canDevPreview) {
        const started = await startDevPreview({
          auto: true,
          source,
          reason: data.reason || data.error || "Starting live preview server...",
        });
        if (!started) {
          showPreviewError(data.error || data.reason || `Preview failed (${res.status})`, {
            canDevPreview: true,
          });
        }
        return;
      }
      showPreviewError(data.error || data.reason || `Preview failed (${res.status})`, {
        canDevPreview: Boolean(data.canDevPreview),
      });
      return;
    }
    // Static sites are served from their own loopback port, a different
    // origin from SpinUI, so the page cannot read SpinUI's storage or call its
    // API. The same-origin /preview/ URL (CSP-sandboxed) is only a fallback.
    const origin = await startStaticPreviewOrigin(previewPath);
    if (origin) {
      devPreviewUrl = origin.base;
      loadPreviewFrame(origin.page);
      return;
    }
    els.previewFrame.classList.remove("hidden");
    const docUrl = getPreviewDocUrl(currentSessionId, currentProject, previewPath);
    applyPreviewFrameSandbox(docUrl);
    els.previewFrame.src = `${docUrl}?_=${Date.now()}`;
  } catch (error) {
    markServerUnreachable();
    showPreviewError(error.message || "Could not reach the preview server");
  }
}
