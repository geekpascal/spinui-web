/**
 * preview.js — the Preview view: loading the project's page or dev server in the frame,
 * its loading and error states, and refreshing it when files change; its toolbar
 * (address, width, zoom) and the errors the page reports.
 * Moved from app.js; uses app.js globals at runtime.
 */
function showPreviewError(message, { canDevPreview = false, install = "" } = {}) {
  hidePreviewLoading();
  if (els.previewErrorMessage) {
    els.previewErrorMessage.textContent = message || "The preview could not be loaded.";
  }
  // An app without its packages ("python" or "node"): installing them is the
  // way on, and starting it again as it is would stop it again.
  const installButton = document.getElementById("previewInstallButton");
  if (installButton) {
    installButton.classList.toggle("hidden", !install);
    installButton.dataset.kind = install || "";
  }
  els.previewDevButton?.classList.toggle("hidden", !canDevPreview || Boolean(install));
  // The address names what runs: none, or not the last project's server.
  setPreviewRoute(previewRoute);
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
  startPreviewPage(url);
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
    devPreviewOwnUrl = null;
    devPreviewLive = false;
  }
  const params = new URLSearchParams({ session: sessionId, project });
  try {
    await fetch(`/api/project/dev?${params}`, { method: "DELETE" });
  } catch {
    // ignore cleanup errors
  }
}

let devPreviewUrl = null;
// The app's own address, for a tab of its own and the address bar. The frame
// may show it through SpinUI's frame proxy instead (preview_proxy.go), which
// lets an app that refuses to be framed show in the preview.
let devPreviewOwnUrl = null;
// Whether the frame shows a dev server's app rather than pages SpinUI serves
// itself, so a picked element's route isn't one of the project's files.
let devPreviewLive = false;

/**
 * The page a static preview opens: the open HTML file, unless it's in a
 * worktree inside the project (preview-worktrees.js), whose page isn't this
 * project's: the bar offers to open that worktree instead.
 */
function previewPagePath() {
  const file = window.PreviewWorktrees
    ? window.PreviewWorktrees.fileInPreview(currentProject, currentFilePath)
    : currentFilePath;
  return file?.endsWith(".html") || file?.endsWith(".htm") ? file : "index.html";
}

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
  // Another project opened while this one's server started, Open worktree
  // say, stops it: what it comes to is no longer the Preview's to show.
  const project = currentProject;
  const gone = () => currentProject !== project;

  const loadingMsg = reason
    ? reason
    : auto
      ? "Starting live preview server..."
      : "Starting live preview server...";
  showPreviewLoading(loadingMsg);

  try {
    const params = new URLSearchParams({
      session: currentSessionId,
      project,
    });
    const startRes = await fetch(`/api/project/dev?${params}`, { method: "POST" });
    const startData = await startRes.json().catch(() => ({}));
    if (gone()) return false;
    if (!startRes.ok && startRes.status !== 202) {
      if (setUpWorktreeOnce(startData)) return false;
      showPreviewError(startData.error || `Could not start preview server (${startRes.status})`, {
        canDevPreview: true,
        install: startData.install || "",
      });
      return false;
    }

    const deadline = Date.now() + 90000;
    while (Date.now() < deadline) {
      const statusRes = await fetch(`/api/project/dev?${params}`);
      const status = await statusRes.json().catch(() => ({}));
      if (gone()) return false;
      if (status.state === "ready" && status.url) {
        // Normalise once here so the iframe, the "open in new tab" button and
        // the debug labels all agree on one URL — and so a session started in
        // the preview is still valid in the new tab.
        devPreviewUrl = sameSitePreviewUrl(status.frameUrl || status.url);
        devPreviewOwnUrl = sameSitePreviewUrl(status.url);
        // Only an app SpinUI runs is framed through its proxy; a static
        // project's origin is SpinUI's own, its pages the project's files.
        devPreviewLive = Boolean(status.frameUrl);
        hidePreviewLoading();
        hidePreviewError();
        loadPreviewFrame(devPreviewUrl);
        void refreshPorts();
        return true;
      }
      if (status.state === "failed") {
        const message = status.error || "Preview server failed to start";
        showPreviewError(message, { canDevPreview: true, install: status.install || "" });
        addProblem({ severity: "error", message, source: "Dev Server" });
        void refreshPorts();
        return false;
      }
      // Stopped while starting: from the Ports panel, say. There's nothing
      // left to wait for.
      if (status.state === "stopped") {
        showPreviewError("The preview server stopped before it was ready.", { canDevPreview: true });
        void refreshPorts();
        return false;
      }
      await new Promise((resolve) => setTimeout(resolve, 1500));
      if (gone()) return false;
    }

    showPreviewError("Preview server is taking too long to start. Try again in a moment.", {
      canDevPreview: true,
    });
    return false;
  } catch (error) {
    if (gone()) return false;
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
    window.open(previewUrlForRoute(previewRoute, devPreviewOwnUrl || devPreviewUrl), "_blank", "noopener,noreferrer");
    return;
  }
  window.open(getPreviewDocUrl(currentSessionId, currentProject, previewPagePath()), "_blank", "noopener,noreferrer");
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
  window.PreviewWorktrees?.noteChange(project, filePath);
  if (currentProject !== project || editorView !== "preview") return;
  if (!isPreviewAffectingPath(filePath)) return;
  // A change in a worktree the Preview doesn't run leaves its page as it
  // was; the bar offers that worktree instead.
  if (window.PreviewWorktrees?.fileInPreview(project, filePath) === null) return;
  // Live preview servers (Vite/Next/Express) already hot-reload; just nudge
  // the iframe, on the page it is showing.
  if (devPreviewUrl) {
    // A static site that has become an app with a server of its own (npm
    // install made it a Vite app, say) starts as that app instead: its
    // static preview would only say the app needs a live server.
    if (!devPreviewLive && (await previewNeedsLiveServer())) {
      if (currentProject === project) await startDevPreview({ auto: true, source: "auto" });
      return;
    }
    loadPreviewFrame(previewUrlForRoute(previewRoute));
    return;
  }
  await refreshPreview({ source: "auto" });
}

/** The worktrees whose setup the Preview ran this time, which it doesn't run again unasked. */
const worktreesSetUp = new Set();

/**
 * A worktree's preview that answers it isn't set up (worktree_setup.go):
 * its packages are installed into it at once, as other coding agents set up
 * a worktree, the Preview saying so, and it starts. Once: if that doesn't
 * do, the Preview says why, and its button installs them again.
 */
function setUpWorktreeOnce(data) {
  const project = currentProject;
  if (!data?.setup || !data.install || !project || worktreesSetUp.has(project)) return false;
  worktreesSetUp.add(project);
  void installPreviewPackages(data.install, data.setup);
  return true;
}

/**
 * Install the project's packages in its folder (package_setup.go): Python's
 * into a .venv of its own, Node's into node_modules. Then start its preview
 * again.
 */
async function installPreviewPackages(kind, message = "") {
  const project = currentProject;
  if (!project || !kind) return;
  showPreviewLoading(message || (kind === "python" ? "Installing packages into .venv…" : "Installing packages…"));
  try {
    const params = new URLSearchParams({ session: currentSessionId, project, kind });
    const res = await fetch(`/api/project/install?${params}`, { method: "POST" });
    const data = await res.json().catch(() => ({}));
    if (currentProject !== project) return;
    if (!res.ok) {
      showPreviewError([data.error || `Couldn't install the packages (${res.status})`, data.output].filter(Boolean).join("\n"), {
        canDevPreview: true,
        install: res.status === 409 ? "" : kind,
      });
      return;
    }
    await refreshPreview({ source: "auto" });
  } catch (err) {
    if (currentProject === project) showPreviewError(err.message || "Couldn't install the packages", { canDevPreview: true, install: kind });
  }
}

/** Whether the project runs as an app with a server of its own now. */
async function previewNeedsLiveServer() {
  try {
    const res = await fetch(getPreviewUrl(currentSessionId, currentProject, "index.html"), {
      headers: { Accept: "application/json" },
    });
    if (!(res.headers.get("content-type") || "").includes("application/json")) return false;
    const data = await res.json().catch(() => ({}));
    return Boolean(data.canDevPreview) && data.mode !== "static" && data.mode !== "static-build";
  } catch {
    return false;
  }
}

function updatePreviewAvailability() {
  syncViewTabs();
  const canPreview = Boolean(currentProject);
  renderOpenPreviewButton();
  if (!canPreview) {
    if (editorView === "preview" || editorView === "terminal") {
      setEditorView("editor");
    }
  }
}

async function refreshPreview({ source = "candidate" } = {}) {
  if (!currentProject) return;

  updateEditorPanels();
  // Which worktree the open file is in decides the page, so the list comes first.
  await window.PreviewWorktrees?.ready();
  window.PreviewWorktrees?.render();

  const previewPath = previewPagePath();
  const url = getPreviewUrl(currentSessionId, currentProject, previewPath);
  hidePreviewError();
  hidePreviewLoading();
  devPreviewUrl = null;
  devPreviewOwnUrl = null;
  devPreviewLive = false;

  try {
    const res = await fetch(url, { headers: { Accept: "application/json" } });
    const contentType = res.headers.get("content-type") || "";
    if (!res.ok || contentType.includes("application/json")) {
      const data = await res.json().catch(() => ({}));
      if (data.canDevPreview) {
        // When it fails it says why (the error the server printed, say).
        await startDevPreview({
          auto: true,
          source,
          reason: data.reason || data.error || "Starting live preview server...",
        });
        return;
      }
      if (setUpWorktreeOnce(data)) return;
      showPreviewError(data.error || data.reason || `Preview failed (${res.status})`, {
        canDevPreview: Boolean(data.canDevPreview),
        install: data.install || "",
      });
      return;
    }
    // Static sites are served from their own loopback port, a different
    // origin from SpinUI, so the page cannot read SpinUI's storage or call its
    // API. The same-origin /preview/ URL (CSP-sandboxed) is only a fallback.
    const origin = await startStaticPreviewOrigin(previewPath);
    if (origin) {
      devPreviewUrl = origin.base;
      devPreviewOwnUrl = origin.base;
      devPreviewLive = false;
      loadPreviewFrame(origin.page);
      return;
    }
    els.previewFrame.classList.remove("hidden");
    const docUrl = getPreviewDocUrl(currentSessionId, currentProject, previewPath);
    startPreviewPage(docUrl);
    applyPreviewFrameSandbox(docUrl);
    els.previewFrame.src = `${docUrl}?_=${Date.now()}`;
  } catch (error) {
    markServerUnreachable();
    showPreviewError(error.message || "Could not reach the preview server");
  }
}

// ── Toolbar ──────────────────────────────────────────────────────────────────

/**
 * The page the frame shows, as a route on its origin ("/pricing?plan=pro").
 * A static preview's pages report their own navigation (the bridge the
 * preview server adds to them, preview_bridge.go); a dev server's don't, so
 * there it is the route last loaded.
 */
let previewRoute = "/";
const PREVIEW_DEVICE_WIDTHS = { desktop: 0, tablet: 768, mobile: 375 };
const PREVIEW_ZOOMS = [0.5, 0.75, 1, 1.25];
const previewStorageKeys = { device: "spinui.previewDevice", zoom: "spinui.previewZoom" };
let previewDevice = "desktop";
let previewZoom = 1;
/** The origin of the page in the frame, once its bridge has said "page" (so it can be picked from); else "". */
let previewBridgeOrigin = "";
let previewPicking = false;

/** The route a frame URL shows: its path on its origin, or in /preview/<session>/<project>/. */
function previewRouteOf(url) {
  try {
    const u = new URL(url, window.location.href);
    if (u.origin === window.location.origin) {
      const m = u.pathname.match(/^\/preview\/[^/]+\/[^/]+(\/.*)?$/);
      if (m) {
        u.searchParams.delete("_");
        return (m[1] || "/") + u.search + u.hash;
      }
    }
    return u.pathname + u.search + u.hash;
  } catch {
    return "/";
  }
}

/** The URL that shows route in the frame, or on base (the app's own address, for a tab). */
function previewUrlForRoute(route, base = devPreviewUrl) {
  // A path on the preview's own site: "//about.html" isn't another host.
  const path = "/" + String(route || "").trim().replace(/^\/+/, "");
  if (base) return new URL(path, base).toString();
  return getPreviewDocUrl(currentSessionId, currentProject, "") + path.slice(1);
}

/**
 * A new page is loading in the frame: show its route, drop the last page's
 * errors, and wait for the new page to say it can be picked from.
 */
function startPreviewPage(url) {
  setPreviewRoute(previewRouteOf(url));
  clearPreviewErrors();
  previewBridgeOrigin = "";
  previewPicking = false;
  renderPreviewPickButton();
}

function setPreviewRoute(route) {
  previewRoute = route || "/";
  const input = document.getElementById("previewAddressInput");
  // Typing in the address isn't overwritten by the page.
  if (input && document.activeElement !== input) input.value = previewRoute;
  const origin = document.getElementById("previewAddressOrigin");
  if (origin) {
    let host = "";
    try {
      const own = devPreviewOwnUrl || devPreviewUrl;
      host = own ? new URL(own).host : "";
    } catch {
      host = "";
    }
    origin.textContent = host;
  }
}

function navigatePreview(route) {
  if (!currentProject) return;
  hidePreviewError();
  hidePreviewLoading();
  loadPreviewFrame(previewUrlForRoute(route));
}

/** Reload the page the frame shows; with nothing shown, start the preview again. */
function reloadPreview() {
  if (!currentProject) return;
  const src = els.previewFrame?.getAttribute("src") || "";
  const shown = src && src !== "about:blank" && els.previewError?.classList.contains("hidden");
  if (!shown) {
    void refreshPreview();
    return;
  }
  loadPreviewFrame(previewUrlForRoute(previewRoute));
}

/**
 * The largest scale at which the chosen device fits across the pane, with
 * the canvas's margin each side; Infinity for Desktop, which always fills it.
 */
function previewFitScale(shell) {
  const width = PREVIEW_DEVICE_WIDTHS[previewDevice] || 0;
  const pane = shell?.clientWidth || 0;
  if (!width || !pane) return Infinity;
  const gap = parseFloat(getComputedStyle(shell).getPropertyValue("--preview-canvas-gap")) || 0;
  return Math.max(0.1, (pane - 2 * gap) / width);
}

/** The scale the page is drawn at: the zoom, or less when the device wouldn't fit. */
function previewScale(shell = document.getElementById("editorShell")) {
  return Math.min(previewZoom, previewFitScale(shell));
}

function applyPreviewLayout() {
  const shell = document.getElementById("editorShell");
  const width = PREVIEW_DEVICE_WIDTHS[previewDevice] || 0;
  // A device wider than the pane is shrunk to fit; the page still gets its
  // full width (768 or 375 pixels) to lay out in.
  const fit = previewFitScale(shell);
  const scale = Math.min(previewZoom, fit);
  const fitted = previewZoom > fit;
  shell?.style.setProperty("--preview-zoom", String(scale));
  // The frame is scaled by the zoom, so at full width it is laid out wider
  // (or narrower) and scaled back to fill the pane.
  shell?.style.setProperty("--preview-frame-width", width ? `${width}px` : `calc(100% / ${scale})`);
  if (shell) shell.dataset.previewDevice = previewDevice; // Tablet and Mobile sit on a canvas
  document.querySelectorAll("[data-preview-device]").forEach((button) => {
    button.setAttribute("aria-pressed", String(button.dataset.previewDevice === previewDevice));
  });
  const percent = `${Math.round(scale * 100)}%`;
  const value = document.getElementById("previewZoomResetButton");
  if (value) {
    const parts = [percent];
    if (fitted) {
      const icon = document.createElement("span");
      icon.className = "codicon codicon-screen-normal";
      icon.setAttribute("aria-hidden", "true");
      parts.unshift(icon);
    }
    value.replaceChildren(...parts);
    value.classList.toggle("is-zoomed", scale !== 1);
    value.classList.toggle("is-fitted", fitted);
    value.title = fitted
      ? `Shrunk to ${percent} so its ${width} pixels fit the pane; click for 100%`
      : "Back to 100%";
    value.setAttribute(
      "aria-label",
      fitted ? `Zoom ${percent}, shrunk to fit the pane: back to 100%` : scale === 1 ? `Zoom ${percent}` : `Zoom ${percent}: back to 100%`
    );
  }
  // Steps go from the scale shown; zooming in stops where the device fits.
  const zoomOut = document.getElementById("previewZoomOutButton");
  if (zoomOut) zoomOut.disabled = !PREVIEW_ZOOMS.some((z) => z < scale - 0.001);
  const zoomIn = document.getElementById("previewZoomInButton");
  if (zoomIn) zoomIn.disabled = !PREVIEW_ZOOMS.some((z) => z > scale + 0.001) || fit <= scale + 0.001;
}

function setPreviewDevice(device) {
  if (!(device in PREVIEW_DEVICE_WIDTHS)) return;
  previewDevice = device;
  localStorage.setItem(previewStorageKeys.device, device);
  applyPreviewLayout();
}

function setPreviewZoom(value) {
  const zoom = Number(value);
  if (!PREVIEW_ZOOMS.includes(zoom)) return;
  previewZoom = zoom;
  localStorage.setItem(previewStorageKeys.zoom, String(zoom));
  applyPreviewLayout();
}

/** One zoom step in or out (+1 or -1) from the scale shown, up to the largest or smallest. */
function stepPreviewZoom(direction) {
  const scale = previewScale();
  const next =
    direction < 0 ? PREVIEW_ZOOMS.findLast((z) => z < scale - 0.001) : PREVIEW_ZOOMS.find((z) => z > scale + 0.001);
  if (next !== undefined) setPreviewZoom(next);
}

/** The header's open-in-a-tab button: hidden while the Preview view, which has its own, is up. */
function renderOpenPreviewButton() {
  const toolbarShown = !document.getElementById("previewToolbar")?.classList.contains("hidden");
  els.openPreviewButton?.classList.toggle("hidden", !currentProject || toolbarShown);
}

/** Show the toolbar, and fit the frame under it, while the Preview view is up. */
function syncPreviewToolbar(show) {
  document.getElementById("editorShell")?.classList.toggle("has-preview-toolbar", show);
  document.getElementById("previewToolbar")?.classList.toggle("hidden", !show);
  renderOpenPreviewButton();
  if (!show) setPreviewPicking(false);
  renderPreviewErrorBar();
  window.PreviewWorktrees?.render();
}

// ── Errors the page reports ──────────────────────────────────────────────────

/** The errors the page in the frame reported, newest last. */
let previewErrors = [];
let previewErrorsDismissed = false;

function clearPreviewErrors() {
  previewErrors = [];
  previewErrorsDismissed = false;
  renderPreviewErrorBar();
}

/**
 * Note an error the previewed page reported, for its error bar and, unless
 * the caller already added it, the Problems panel.
 */
function notePreviewError(text, { problem = true } = {}) {
  const message = String(text || "").trim();
  if (!message) return;
  if (problem) addProblem({ severity: "error", message, source: "Preview" });
  if (!previewErrors.includes(message)) {
    previewErrors.push(message);
    if (previewErrors.length > 50) previewErrors.shift();
  }
  previewErrorsDismissed = false;
  renderPreviewErrorBar();
}

function renderPreviewErrorBar() {
  const bar = document.getElementById("previewErrorBar");
  if (!bar) return;
  const show =
    previewErrors.length > 0 && !previewErrorsDismissed && editorView === "preview" && Boolean(currentProject);
  bar.classList.toggle("hidden", !show);
  const text = document.getElementById("previewErrorBarText");
  if (text) {
    const last = previewErrors[previewErrors.length - 1] || "";
    text.textContent = previewErrors.length > 1 ? `${previewErrors.length} errors · ${last}` : last;
    text.title = previewErrors.join("\n");
  }
}

function previewFixMessage() {
  const listed = previewErrors.slice(0, 10).map((error) => `- ${error}`);
  if (previewErrors.length > 10) listed.push(`- …and ${previewErrors.length - 10} more`);
  return `Fix these errors in the preview, on ${previewRoute}:\n${listed.join("\n")}`;
}

/** A message from the page in the frame (preview_bridge.go); any other is ignored. */
function onPreviewMessage(event) {
  const data = event.data;
  if (!data || data.spinuiPreview !== true) return;
  if (!els.previewFrame || event.source !== els.previewFrame.contentWindow) return;
  if (typeof data.route === "string") setPreviewRoute(data.route);
  if (data.type === "page") {
    clearPreviewErrors();
    // Only a page with the bridge says "page", so this one can be picked from.
    previewBridgeOrigin = event.origin;
    previewPicking = false;
    renderPreviewPickButton();
  } else if (data.type === "start-live-preview") {
    // The button on SpinUI's "This app needs a live server" page, which
    // disables itself once clicked.
    void startDevPreview();
  } else if (data.type === "error" && typeof data.text === "string") {
    appendDebugLine(data.text, "error");
    notePreviewError(data.text);
  } else if (data.type === "picked" || data.type === "pick-end") {
    // Only a pick SpinUI asked for: the page can't put things on the chat by itself.
    const asked = previewPicking;
    previewPicking = false;
    renderPreviewPickButton();
    if (data.type === "picked" && asked) void addPickedElementToChat(data.element, data.look);
  }
}

// ── Picking an element ───────────────────────────────────────────────────────

function renderPreviewPickButton() {
  const button = document.getElementById("previewPickButton");
  if (!button) return;
  button.disabled = !previewBridgeOrigin;
  button.setAttribute("aria-pressed", String(previewPicking));
  button.title = !previewBridgeOrigin
    ? "Pick an element: works once the page has loaded, not on a server started outside SpinUI"
    : previewPicking
      ? "Click an element in the preview to add it to the chat (Esc to stop)"
      : "Pick an element to add to the chat";
}

/** Start or stop picking in the page in the frame. */
function setPreviewPicking(on) {
  const want = Boolean(on) && Boolean(previewBridgeOrigin);
  if (want !== previewPicking && previewBridgeOrigin) {
    try {
      els.previewFrame?.contentWindow?.postMessage({ spinuiPreview: true, type: "pick", on: want }, previewBridgeOrigin);
    } catch {
      // the frame has moved on; its next "page" resets this
    }
  }
  previewPicking = want;
  renderPreviewPickButton();
}

/** The project file a static preview route shows, e.g. "/" → index.html; "" when it isn't one. */
function previewFileForRoute(route) {
  let path = String(route || "/").split(/[?#]/)[0];
  try {
    path = decodeURIComponent(path);
  } catch {
    // keep it as it is
  }
  path = path.replace(/^\/+/, "");
  if (path === "" || path.endsWith("/")) path += "index.html";
  return /\.html?$/i.test(path) ? path : "";
}

/**
 * Where the element whose HTML is html starts in the file's source: by its
 * exact opening tag, else its id, else its class attribute, each only when
 * it occurs once. -1 when it can't tell (a script may have made it).
 */
function locateElementInSource(source, html) {
  const escapeRe = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const once = (re) => {
    const found = [...source.matchAll(re)];
    return found.length === 1 ? found[0].index : -1;
  };
  const openTag = html.slice(0, html.indexOf(">") + 1);
  if (openTag) {
    const at = once(new RegExp(escapeRe(openTag), "g"));
    if (at >= 0) return at;
  }
  // A <template>'s content is inert: nothing in it runs or loads.
  const template = document.createElement("template");
  template.innerHTML = html;
  const el = template.content.firstElementChild;
  if (!el) return -1;
  const tag = escapeRe(el.tagName.toLowerCase());
  if (el.id) {
    const at = once(new RegExp(`<${tag}\\b[^>]*\\bid\\s*=\\s*["']?${escapeRe(el.id)}["'\\s>/]`, "gi"));
    if (at >= 0) return at;
  }
  const classes = el.getAttribute("class");
  if (classes) {
    const at = once(new RegExp(`<${tag}\\b[^>]*\\bclass\\s*=\\s*["']${escapeRe(classes)}["']`, "gi"));
    if (at >= 0) return at;
  }
  return -1;
}

/** The line the element starts on in file, or 0 when it can't tell. */
async function findPickedElementLine(file, html) {
  try {
    const params = new URLSearchParams({
      session: currentSessionId,
      project: currentProject,
      path: file,
      agent: currentAgentId,
    });
    const res = await fetch(`/api/project/file?${params}`);
    if (!res.ok) return 0;
    const source = String((await res.json()).content || "");
    const at = locateElementInSource(source, html);
    return at < 0 ? 0 : source.slice(0, at).split("\n").length;
  } catch {
    return 0;
  }
}

/**
 * How the page chose its look in the preview, as it sent it with a pick, for
 * the element's picture: the colour scheme and its storage. The page is the
 * project's, so only strings within the server's limits go.
 */
function pickedPageLook(look) {
  const storage = (items) => {
    const out = {};
    let size = 0;
    for (const [k, v] of Object.entries(items && typeof items === "object" ? items : {}).slice(0, 200)) {
      if (typeof v !== "string" || (size += k.length + v.length) > 65536) break;
      out[k] = v;
    }
    return out;
  };
  return {
    colorScheme: look?.colorScheme === "dark" || look?.colorScheme === "light" ? look.colorScheme : "",
    localStorage: storage(look?.localStorage),
    sessionStorage: storage(look?.sessionStorage),
  };
}

/** Put an element the page sent back on the chat as a chip. The page is the project's, so nothing in it is trusted. */
async function addPickedElementToChat(picked, look) {
  if (!picked || typeof picked !== "object" || !currentProject) return;
  const clip = (value, max) => String(value ?? "").slice(0, max);
  const element = {
    name: clip(picked.name, 120) || "element",
    selector: clip(picked.selector, 400),
    width: Math.max(0, Math.round(Number(picked.width) || 0)),
    height: Math.max(0, Math.round(Number(picked.height) || 0)),
    text: clip(picked.text, 200),
    styles: {},
    route: previewRoute,
  };
  if (picked.styles && typeof picked.styles === "object") {
    for (const [name, value] of Object.entries(picked.styles).slice(0, 16)) {
      element.styles[clip(name, 40)] = clip(value, 160);
    }
  }
  const html = clip(picked.html, 2000);
  if (!html.trim()) return;
  // The chip shows at once; its picture follows when it's taken.
  void loadPickedElementShot(element, pickedPageLook(look));
  // An app's page is made by its code, so the chip names its route.
  const file = devPreviewLive ? "" : previewFileForRoute(previewRoute);
  const line = file ? await findPickedElementLine(file, html) : 0;
  attachSelectionToChat({
    path: file || previewRoute,
    text: html,
    startLine: line,
    endLine: line,
    language: "html",
    source: "preview",
    element,
  });
}

/**
 * Ask SpinUI for a picture of a picked element (preview_shot.go), taken
 * afresh at the frame's size and as the page looked in the preview (look:
 * its colour scheme and storage), and put it on the element's chip when it
 * comes.
 * element.shot is {state: "loading"}, then "ready" with a dataUrl, or
 * "failed" with the reason (the element only shows after the page is used,
 * say).
 */
async function loadPickedElementShot(element, look = {}) {
  const frame = els.previewFrame;
  element.shot = { state: "loading" };
  let shot;
  try {
    const res = await fetch("/api/preview/element-shot", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        route: element.route,
        selector: element.selector,
        width: Math.round(frame?.clientWidth || 0),
        height: Math.round(frame?.clientHeight || 0),
        ...look,
      }),
    });
    const data = await res.json().catch(() => ({}));
    const dataUrl = String(data.dataUrl || "");
    const type = dataUrl.match(/^data:(image\/(?:png|jpeg));base64,/)?.[1];
    shot =
      res.ok && type
        ? { state: "ready", dataUrl, mimeType: type }
        : { state: "failed", reason: String(data.error || `the picture failed (${res.status})`).slice(0, 300) };
  } catch {
    shot = { state: "failed", reason: "SpinUI couldn't be reached for the picture" };
  }
  element.shot = shot;
  showPickedElementShot(element);
}

/**
 * Put a picture that has just come (or failed) on its element's chip, in
 * place. Drawing every chip again would close a card that's open, and lose
 * a click on it, whichever chip the picture is for.
 */
function showPickedElementShot(element) {
  const index = attachedContext.findIndex((item) => item.element === element);
  // Not on the composer: not attached yet (it will be drawn with its picture), or removed.
  const chip =
    index < 0
      ? null
      : els.composerImageChips?.querySelector(`.image-chip-remove[data-index="${index}"]`)?.closest(".element-chip");
  if (!chip) return;
  const item = attachedContext[index];
  const fresh = document.createElement("template");
  fresh.innerHTML = previewElementThumbHTML(item) + previewElementCardHTML(item);
  const [thumb, card] = fresh.content.children;
  chip.querySelector(".element-chip-thumb")?.replaceWith(thumb);
  // Only the card's middle changes; its name, size, file and selector stay.
  const middle = ":scope > :not(.element-card-head, .element-card-foot)";
  const open = chip.querySelector(".element-card");
  open.querySelectorAll(middle).forEach((node) => node.remove());
  open.querySelector(".element-card-foot").before(...card.querySelectorAll(middle));
  open.querySelectorAll(".element-card-picture").forEach(wireElementCardPicture);
  // The new thumbnail can move the chips after it.
  placeElementCards(els.composerImageChips);
}

/** The pictures of picked elements to send with a message, as images; only a model that can see gets them. */
function pickedElementShots(selections) {
  return (selections || [])
    .filter((sel) => sel.source === "preview" && sel.element?.shot?.state === "ready")
    .map((sel) => ({
      dataUrl: sel.element.shot.dataUrl,
      mimeType: sel.element.shot.mimeType,
      marksAt: sel.element.shot.marksAt,
      filename: `${sel.element.name || "element"}.${sel.element.shot.mimeType === "image/jpeg" ? "jpg" : "png"}`,
    }));
}

/** An element's name ("a.cta", "div#app"), coloured as the editor colours code: its tag, then its id or class. */
function previewElementNameHTML(name) {
  const text = String(name || "element");
  const at = text.search(/[#.]/);
  const tag = at < 0 ? text : text.slice(0, at);
  const rest = at < 0 ? "" : `<span class="element-name-attr">${escapeHTML(text.slice(at))}</span>`;
  return `<span class="element-name"><span class="element-name-tag">${escapeHTML(tag)}</span>${rest}</span>`;
}

/** A picked element's size, "134 × 43". */
function previewElementSize(el) {
  return `${el?.width || 0} × ${el?.height || 0}`;
}

/** A picked element's chip label: its coloured name and its size. */
function previewElementLabelHTML(item) {
  const el = item.element || {};
  return `<span class="image-chip-name element-chip-label">${previewElementNameHTML(el.name)}<span class="element-size">${previewElementSize(el)}</span></span>`;
}

/** The thumbnail for a picked element's chip: its picture, a shimmer while it's taken, or the page's icon. */
function previewElementThumbHTML(item) {
  const el = item.element || {};
  const shot = el.shot || {};
  if (shot.state === "ready") {
    const src = escapeHTML(shot.dataUrl);
    const caption = escapeHTML(selectionChipLabel(item));
    return `<button type="button" class="image-preview-trigger image-chip-thumb element-chip-thumb" data-image-src="${src}" aria-label="Preview ${caption}">
      <img src="${src}" alt="" width="30" height="22" />
    </button>`;
  }
  if (shot.state === "loading") {
    return `<span class="image-chip-thumb element-chip-thumb is-loading" role="img" aria-label="Taking a picture of ${escapeHTML(el.name || "the element")}"></span>`;
  }
  const icon = fileIconSrc(item.path ? item.path.split("/").pop() : "index.html", false, false);
  return `<span class="image-chip-fallback element-chip-thumb"><img src="${icon}" alt="" width="16" height="16" decoding="async" /></span>`;
}

/**
 * The card a picked element's chip shows on hover: its name and size, its
 * picture on a canvas (a shimmer the element's shape while it's taken), or,
 * when there's none, why and its HTML; then the file and line it's on, which
 * opens it, and its selector when that says more than its name.
 */
function previewElementCardHTML(item) {
  const el = item.element || {};
  const shot = el.shot || {};
  const head = `<span class="element-card-head">${previewElementNameHTML(el.name)}<span class="element-card-size">${previewElementSize(el)}</span></span>`;
  let body;
  if (shot.state === "ready" || shot.state === "loading") {
    // The picture's shape is known before it comes: the element and its margin.
    const ratio = ((el.width || 1) + 16) / ((el.height || 1) + 16);
    const picture =
      shot.state === "ready"
        ? `<button type="button" class="element-card-picture" tabindex="-1" aria-hidden="true"><img src="${escapeHTML(shot.dataUrl)}" alt="" /></button>`
        : `<span class="element-card-picture is-loading"></span>`;
    const width = ((el.width || 1) + 16) * 2;
    body = `<span class="element-card-stage" style="--element-ratio: ${ratio.toFixed(4)}; --element-width: ${width}px">${picture}</span>`;
  } else {
    const reason = String(shot.reason || "");
    const kind = /^nothing on the page matches/.test(reason) ? "missing" : /isn't shown/.test(reason) ? "hidden" : "";
    const title =
      kind === "missing" ? "Not on the page when it first loads" : kind === "hidden" ? "Hidden when the page first loads" : "No picture";
    const why = kind
      ? "Pictures come from a fresh load, before anything is clicked or opened."
      : reason
        ? reason.charAt(0).toUpperCase() + reason.slice(1)
        : "";
    body = `<span class="element-card-missing">
        <span class="codicon codicon-eye-closed" aria-hidden="true"></span>
        <span class="element-card-missing-text"><span class="element-card-missing-title">${title}</span>${why ? `<span class="element-card-missing-why">${escapeHTML(why)}</span>` : ""}</span>
      </span>
      <code class="element-card-html">${highlightHTMLSnippet(String(item.text || "").slice(0, 800))}</code>`;
  }
  const selector =
    el.selector && el.selector !== el.name
      ? `<code class="element-card-selector" title="${escapeHTML(el.selector)}">${escapeHTML(el.selector)}</code>`
      : "";
  return `<span class="element-card" role="tooltip">${head}${body}<span class="element-card-foot">${previewElementSourceHTML(item)}${selector}</span></span>`;
}

/** Where a picked element is: a button that opens its file at its line, or the route it was picked on. */
function previewElementSourceHTML(item) {
  const path = String(item.path || "");
  if (!path || path.startsWith("/")) {
    return `<span class="element-card-source is-route"><span class="codicon codicon-globe" aria-hidden="true"></span>${escapeHTML(path || "/")}</span>`;
  }
  const name = path.split("/").pop();
  const line = Number(item.startLine) || 0;
  const title = line ? `Open ${path} at line ${line}` : `Open ${path}`;
  return `<button type="button" class="element-card-source" data-path="${escapeHTML(path)}" data-line="${line}" title="${escapeHTML(title)}">
      <img src="${fileIconSrc(name, false, false)}" alt="" width="14" height="14" />
      <span class="element-card-where"><span class="element-card-file">${escapeHTML(name)}</span>${line ? `<span class="element-card-line">:${line}</span>` : ""}</span>
    </button>`;
}

/** HTML source, escaped, with its tags, attributes, values and comments coloured as the editor colours them. */
function highlightHTMLSnippet(html) {
  const out = [];
  const tags = /<!--[\s\S]*?(?:-->|$)|<\/?[a-zA-Z][^>]*>?/g;
  let last = 0;
  for (let m = tags.exec(html); m; m = tags.exec(html)) {
    out.push(escapeHTML(html.slice(last, m.index)));
    out.push(highlightHTMLTag(m[0]));
    last = m.index + m[0].length;
  }
  out.push(escapeHTML(html.slice(last)));
  return out.join("");
}

function highlightHTMLTag(tag) {
  if (tag.startsWith("<!--")) return `<span class="hl-comment">${escapeHTML(tag)}</span>`;
  const m = tag.match(/^<(\/?)([a-zA-Z][\w:-]*)([\s\S]*?)(\/?>)?$/);
  if (!m) return escapeHTML(tag);
  const punct = (text) => `<span class="hl-punct">${escapeHTML(text)}</span>`;
  const attrs = [];
  const attr = /(\s+)([^\s=/>]+)(?:(\s*=\s*)("[^"]*"?|'[^']*'?|[^\s>]+))?|([\s\S])/g;
  for (let a = attr.exec(m[3]); a; a = attr.exec(m[3])) {
    if (a[5] !== undefined) {
      attrs.push(escapeHTML(a[5]));
      continue;
    }
    attrs.push(escapeHTML(a[1]), `<span class="hl-attr">${escapeHTML(a[2])}</span>`);
    if (a[3]) attrs.push(punct(a[3]), `<span class="hl-value">${escapeHTML(a[4])}</span>`);
  }
  return `${punct(`<${m[1]}`)}<span class="hl-tag">${escapeHTML(m[2])}</span>${attrs.join("")}${m[4] ? punct(m[4]) : ""}`;
}

/** Put a chip's card over the chip, inside the chip bar, with its pointer at the chip's thumbnail. */
function placeElementCard(chip) {
  const card = chip.querySelector(".element-card");
  const bar = chip.closest(".composer-image-chips");
  // A bar not on the screen (the chat panel closed) has no place to give.
  if (!card || !bar?.offsetWidth) return;
  const inset = 12;
  const barBox = bar.getBoundingClientRect();
  const chipBox = chip.getBoundingClientRect();
  const thumbBox = (chip.querySelector(".element-chip-thumb") || chip).getBoundingClientRect();
  const width = card.offsetWidth;
  const left = Math.min(Math.max(chipBox.left - barBox.left, inset), Math.max(inset, barBox.width - width - inset));
  const pointer = thumbBox.left + thumbBox.width / 2 - barBox.left - left;
  card.style.setProperty("--element-card-left", `${Math.round(left)}px`);
  card.style.setProperty("--element-card-pointer", `${Math.round(Math.min(Math.max(pointer, 16), width - 16))}px`);
}

/**
 * Place every chip's card on the next frame, once the chips (and the chat
 * panel a pick opens) are laid out. The mouse entering a chip places its
 * card again, but a card mustn't rely on that: on a slow Mac in CI one
 * opened that hadn't been placed, its pointer nowhere.
 */
function placeElementCards(chipBar) {
  requestAnimationFrame(() => chipBar?.querySelectorAll(".element-chip").forEach(placeElementCard));
}

/** Wire the picked-element chips renderImageChips drew: their cards' placement, pictures and file links. */
function wirePreviewElementChips(chipBar) {
  chipBar.querySelectorAll(".element-chip").forEach((chip) => {
    const place = () => placeElementCard(chip);
    chip.addEventListener("mouseenter", place);
    chip.addEventListener("focusin", place);
  });
  placeElementCards(chipBar);
  chipBar.querySelectorAll(".element-card-picture").forEach(wireElementCardPicture);
  chipBar.querySelectorAll(".element-card-source[data-path]").forEach((btn) => {
    btn.addEventListener("click", (event) => {
      event.stopPropagation();
      void openPickedElementSource(btn.dataset.path, Number(btn.dataset.line) || 0);
    });
  });
}

/** The card's picture opens full size, as the chip's thumbnail does. */
function wireElementCardPicture(btn) {
  btn.addEventListener("click", (event) => {
    event.stopPropagation();
    btn.closest(".element-chip")?.querySelector(".image-preview-trigger")?.click();
  });
}

/** Open the file a picked element is in, at its line, as the Problems panel does. */
async function openPickedElementSource(path, line) {
  try {
    const opened = await openFile(path, false, { source: "preview" });
    setEditorView("editor");
    if (opened && line) SpinEditor.goToLine(line);
  } catch {
    showToast(`Could not open ${path}`, "error");
  }
}

function initPreviewToolbar() {
  const device = localStorage.getItem(previewStorageKeys.device);
  if (device in PREVIEW_DEVICE_WIDTHS) previewDevice = device;
  const zoom = Number(localStorage.getItem(previewStorageKeys.zoom));
  if (PREVIEW_ZOOMS.includes(zoom)) previewZoom = zoom;
  applyPreviewLayout();
  setPreviewRoute(previewRoute);
  // Refit Tablet and Mobile when the pane changes width.
  const shell = document.getElementById("editorShell");
  if (shell && "ResizeObserver" in window) {
    let paneWidth = -1;
    new ResizeObserver(() => {
      if (shell.clientWidth === paneWidth) return;
      paneWidth = shell.clientWidth;
      applyPreviewLayout();
    }).observe(shell);
  }

  window.addEventListener("message", onPreviewMessage);
  document.getElementById("previewReloadButton")?.addEventListener("click", reloadPreview);
  document.getElementById("previewPickButton")?.addEventListener("click", () => setPreviewPicking(!previewPicking));
  // Escape stops picking wherever the focus is in SpinUI; in the page, the
  // bridge stops it itself.
  document.addEventListener(
    "keydown",
    (event) => {
      if (event.key !== "Escape" || !previewPicking) return;
      event.preventDefault();
      setPreviewPicking(false);
    },
    true
  );
  document.getElementById("previewOpenTabButton")?.addEventListener("click", openPreviewInNewTab);
  document.getElementById("previewAddressForm")?.addEventListener("submit", (event) => {
    event.preventDefault();
    const input = document.getElementById("previewAddressInput");
    navigatePreview(input?.value || "/");
    input?.blur();
  });
  document.getElementById("previewAddressInput")?.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.target.value = previewRoute;
      event.target.blur();
    }
  });
  document.querySelectorAll("[data-preview-device]").forEach((button) => {
    button.addEventListener("click", () => setPreviewDevice(button.dataset.previewDevice));
  });
  document.getElementById("previewZoomOutButton")?.addEventListener("click", () => stepPreviewZoom(-1));
  document.getElementById("previewZoomInButton")?.addEventListener("click", () => stepPreviewZoom(1));
  document.getElementById("previewZoomResetButton")?.addEventListener("click", () => setPreviewZoom(1));
  document.getElementById("previewInstallButton")?.addEventListener("click", (event) => {
    void installPreviewPackages(event.currentTarget.dataset.kind);
  });
  // A click anywhere in the address field (its icon, the origin) edits the path.
  document.getElementById("previewAddressForm")?.addEventListener("mousedown", (event) => {
    const input = document.getElementById("previewAddressInput");
    if (!input || event.target === input) return;
    event.preventDefault();
    input.focus();
  });
  document.getElementById("previewFixButton")?.addEventListener("click", () => {
    if (askAgentToFix(previewFixMessage())) {
      previewErrorsDismissed = true;
      renderPreviewErrorBar();
    }
  });
  document.getElementById("previewErrorBarClose")?.addEventListener("click", () => {
    previewErrorsDismissed = true;
    renderPreviewErrorBar();
  });
}
