/**
 * panel.js — the bottom panel: its tabs and actions, Problems, Output, Debug Console and Ports.
 * Moved from app.js; uses app.js globals at runtime. app.js calls initPanel() last.
 */
// ?????????????????????????????????????????????????????????????????????????????
// PANEL ... Problems / Output / Debug Console / Terminal / Ports
//
// The bottom panel is a single view (#terminalContainerView) with a tab bar and
// one pane per tab. Terminal keeps its own vertical rail of terminals on the
// right, the way VS Code and Cursor lay it out.
// ?????????????????????????????????????????????????????????????????????????????

const PANEL_TABS = ["problems", "output", "debug", "terminal", "ports", "brain", "memory", "usage"];
let activePanelTab = "terminal";
let panelPollTimer = null;

/**
 * Per-tab action buttons rendered at the right edge of the panel tab bar.
 *
 * This bar is the only place panel actions live ... panes carry their own
 * filter/channel controls but never a second copy of these buttons.
 */
const PANEL_ACTIONS = {
  problems: [
    { icon: "codicon-refresh", title: "Re-check problems", run: () => void refreshPanelData({ force: true }) },
    {
      icon: "codicon-collapse-all",
      title: "Collapse all",
      run: () => {
        problemsGroupsCollapsed = !problemsGroupsCollapsed;
        renderProblems();
      },
    },
    { icon: "codicon-clear-all", title: "Clear all problems", run: () => clearProblems() },
  ],
  output: [
    { icon: "codicon-clear-all", title: "Clear output", run: () => clearActiveOutputChannel() },
  ],
  debug: [
    { icon: "codicon-clear-all", title: "Clear console", run: () => clearDebugConsole() },
  ],
  terminal: [
    {
      icon: "codicon-debug-stop",
      title: "Stop running command (Ctrl+C)",
      // Only meaningful while something is running, so it appears then.
      visible: () => Boolean(getActiveTerminal()?.busy),
      run: () => void stopTerminalRun(getActiveTerminal()),
    },
    { icon: "codicon-add", title: "New terminal (Ctrl+Shift+`)", run: () => createNewTerminal() },
    { icon: "codicon-clear-all", title: "Clear terminal (Ctrl+L)", run: () => clearActiveTerminal() },
    { icon: "codicon-trash", title: "Kill active terminal", run: () => killActiveTerminal() },
  ],
  ports: [
    { icon: "codicon-refresh", title: "Refresh ports", run: () => void refreshPorts() },
  ],
  brain: [
    { icon: "codicon-refresh", title: "Reload project brain", run: () => void refreshBrain() },
  ],
  memory: [
    { icon: "codicon-refresh", title: "Reload memory", run: () => void refreshMemory() },
    { icon: "codicon-clear-all", title: "Forget everything in this project", run: () => void clearProjectMemory() },
  ],
  usage: [
    { icon: "codicon-refresh", title: "Refresh usage", run: () => void refreshUsage() },
  ],
};

function setPanelTab(name) {
  if (!PANEL_TABS.includes(name)) return;
  activePanelTab = name;

  els.panelTabs?.querySelectorAll(".panel-tab").forEach((tab) => {
    const active = tab.dataset.panel === name;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", active ? "true" : "false");
  });
  els.terminalContainerView?.querySelectorAll(".panel-pane").forEach((pane) => {
    pane.classList.toggle("active", pane.dataset.panel === name);
  });

  renderPanelBarActions();
  updatePanelLabel();

  if (name === "terminal") {
    renderActiveTerminal();
  } else if (name === "problems") {
    renderProblems();
  } else if (name === "output") {
    void refreshOutputChannels();
  } else if (name === "debug") {
    updateDebugTargetLabel();
    renderDebugLog();
    els.debugInput?.focus();
  } else if (name === "ports") {
    void refreshPorts();
  } else if (name === "brain") {
    void refreshBrain();
  } else if (name === "memory") {
    void refreshMemory();
  } else if (name === "usage") {
    void refreshUsage();
  }
}

const PANEL_LABELS = {
  problems: "Problems",
  output: "Output",
  debug: "Debug Console",
  terminal: "Terminal",
  ports: "Ports",
  brain: "Project brain (.spinui)",
  memory: "Agent memory",
  usage: "Token usage",
};

/** The breadcrumb above the panel names whatever the panel is currently showing. */
function updatePanelLabel() {
  if (editorView !== "terminal") return;
  const term = activePanelTab === "terminal" ? getActiveTerminal() : null;
  setOpenFileLabel(term ? term.title : PANEL_LABELS[activePanelTab] || "Panel");
}

function renderPanelBarActions() {
  const host = els.panelBarActions;
  if (!host) return;
  host.innerHTML = "";
  for (const action of PANEL_ACTIONS[activePanelTab] || []) {
    if (action.visible && !action.visible()) continue;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "panel-icon-btn";
    btn.title = action.title;
    btn.innerHTML = `<span class="codicon ${action.icon}" aria-hidden="true"></span>`;
    btn.addEventListener("click", action.run);
    host.appendChild(btn);
  }
}

// ?? Problems ????????????????????????????????????????????????????????????????
// Diagnostics collected from what the IDE actually observes: failed terminal
// commands, dev-server failures and preview runtime errors.

const problems = [];
let problemsFilterText = "";

let problemsGroupsCollapsed = false;

/** Severity/scope toggles behind the funnel button, mirroring VS Code's menu. */
const problemsFilters = {
  error: true,
  warning: true,
  info: true,
  activeFileOnly: false,
};

/**
 * Compile one filter term into a matcher.
 *
 * Terms containing glob syntax or a path separator are matched against the
 * problem's file path (so `**?/*.js` and `!**?/node_modules/**` behave as the
 * placeholder promises); anything else is a plain substring match over the
 * message, source and file.
 */
function globToRegExp(glob) {
  let out = "";
  for (let i = 0; i < glob.length; i++) {
    const char = glob[i];
    if (char === "*") {
      if (glob[i + 1] === "*") {
        i++;
        if (glob[i + 1] === "/") {
          i++;
          out += "(?:.*\\/)?"; // **/ may match zero directories
        } else {
          out += ".*";
        }
      } else {
        out += "[^/]*";
      }
    } else if (char === "?") {
      out += "[^/]";
    } else {
      out += char.replace(/[.+^${}()|[\]\\]/g, "\\$&");
    }
  }
  return new RegExp(`^${out}$`, "i");
}

function problemMatchesTerm(problem, term) {
  if (/[*?]/.test(term) || term.includes("/")) {
    return Boolean(problem.file) && globToRegExp(term).test(problem.file);
  }
  const needle = term.toLowerCase();
  return (
    problem.message.toLowerCase().includes(needle) ||
    problem.source.toLowerCase().includes(needle) ||
    (problem.file || "").toLowerCase().includes(needle)
  );
}

/** Comma-separated terms; a leading "!" excludes. */
function problemMatchesFilterText(problem) {
  const terms = problemsFilterText
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);
  if (terms.length === 0) return true;

  const includes = terms.filter((t) => !t.startsWith("!"));
  const excludes = terms.filter((t) => t.startsWith("!")).map((t) => t.slice(1)).filter(Boolean);

  if (excludes.some((term) => problemMatchesTerm(problem, term))) return false;
  if (includes.length === 0) return true;
  return includes.some((term) => problemMatchesTerm(problem, term));
}

/** True when the problem points at the file currently open in the editor. */
function problemIsInActiveFile(problem) {
  if (!problem.file || !currentFilePath) return false;
  const open = currentFilePath.replace(/\\/g, "/");
  const target = problem.file.replace(/\\/g, "/");
  return open === target || open.endsWith(`/${target}`) || target.endsWith(`/${open}`);
}

function problemPassesFilters(problem) {
  if (!problemsFilters[problem.severity]) return false;
  if (problemsFilters.activeFileOnly && !problemIsInActiveFile(problem)) return false;
  return problemMatchesFilterText(problem);
}

/** Any setting that hides rows lights up the funnel button. */
function problemsFiltersAreNarrowing() {
  return (
    !problemsFilters.error ||
    !problemsFilters.warning ||
    !problemsFilters.info ||
    problemsFilters.activeFileOnly ||
    problemsFilterText.trim() !== ""
  );
}

const PROBLEMS_FILTER_MENU = [
  { key: "error", label: "Show Errors" },
  { key: "warning", label: "Show Warnings" },
  { key: "info", label: "Show Infos" },
  { separator: true },
  { key: "activeFileOnly", label: "Show Active File Only" },
];

function renderProblemsFilterMenu() {
  const menu = els.problemsFilterMenu;
  if (!menu) return;
  menu.innerHTML = "";
  for (const entry of PROBLEMS_FILTER_MENU) {
    if (entry.separator) {
      const sep = document.createElement("div");
      sep.className = "filter-menu-separator";
      menu.appendChild(sep);
      continue;
    }
    const item = document.createElement("button");
    item.type = "button";
    item.className = "filter-menu-item";
    item.setAttribute("role", "menuitemcheckbox");
    item.setAttribute("aria-checked", String(Boolean(problemsFilters[entry.key])));
    item.innerHTML = `
      <span class="filter-menu-check codicon codicon-check" aria-hidden="true"></span>
      <span>${escapeHTML(entry.label)}</span>
    `;
    item.addEventListener("click", () => {
      problemsFilters[entry.key] = !problemsFilters[entry.key];
      renderProblemsFilterMenu();
      renderProblems();
    });
    menu.appendChild(item);
  }
  els.problemsFilterMenuButton?.classList.toggle("is-active", problemsFiltersAreNarrowing());
}

function toggleProblemsFilterMenu(force) {
  const menu = els.problemsFilterMenu;
  const button = els.problemsFilterMenuButton;
  if (!menu || !button) return;
  const open = force !== undefined ? force : menu.classList.contains("hidden");
  menu.classList.toggle("hidden", !open);
  button.setAttribute("aria-expanded", String(open));
  if (open) renderProblemsFilterMenu();
}

/** file.ext:line[:col] anywhere in a compiler/runtime message. */
const PROBLEM_LOCATION_RE = /([\w./\\@-]+\.[A-Za-z]\w*):(\d+)(?::(\d+))?/;

function parseProblemLocation(message) {
  // Runtime-internal frames (node:internal/..., webpack://) aren't openable
  // files in the project, so they must not become clickable locations.
  const cleaned = String(message || "").replace(/\b\w+:(?:\/\/)?internal\/\S+/g, "");
  const match = PROBLEM_LOCATION_RE.exec(cleaned);
  if (!match) return null;
  return {
    file: match[1].replace(/\\/g, "/").replace(/^\.\//, ""),
    line: Number(match[2]),
    col: match[3] ? Number(match[3]) : null,
  };
}

/**
 * Record a diagnostic. Repeats of the same message from the same source only
 * bump a counter, so a dev server looping on one error can't flood the list.
 */
function addProblem({ severity = "error", message, source = "spinui", file = null, line = null, col = null }) {
  const text = String(message || "").trim();
  if (!text) return;

  const location = file ? { file, line, col } : parseProblemLocation(text);
  const key = `${source}::${severity}::${text}`;
  const existing = problems.find((p) => p.key === key);
  if (existing) {
    existing.count += 1;
    existing.time = Date.now();
  } else {
    problems.push({
      key,
      severity,
      message: text,
      source,
      count: 1,
      time: Date.now(),
      file: location?.file || null,
      line: location?.line || null,
      col: location?.col ?? null,
    });
    // Keep the list bounded; oldest entries fall off first.
    if (problems.length > 200) problems.splice(0, problems.length - 200);
  }
  updateProblemsBadge();
  if (activePanelTab === "problems") renderProblems();
}

function clearProblems(source = null) {
  if (source) {
    for (let i = problems.length - 1; i >= 0; i--) {
      if (problems[i].source === source) problems.splice(i, 1);
    }
  } else {
    problems.length = 0;
  }
  updateProblemsBadge();
  renderProblems();
}

function updateProblemsBadge() {
  const badge = els.problemsBadge;
  if (!badge) return;
  const total = problems.reduce((sum, p) => sum + p.count, 0);
  const hasErrors = problems.some((p) => p.severity === "error");
  badge.textContent = String(total);
  badge.classList.toggle("hidden", total === 0);
  badge.closest(".panel-tab")?.classList.toggle("has-errors", hasErrors);
}

/** A failed terminal command becomes a problem, tagged with its terminal. */
function reportTerminalProblem(term, commandStr, message, exitCode) {
  const text = stripANSI(String(message || "")).trim();
  if (!text) return;
  // Prefer the line that names the failure; runtimes like Node print several
  // lines of stack framing first. Otherwise a command's last line, not its
  // first, which can be the echo of the next command typed while it ran.
  // Full output stays in the terminal either way.
  const lines = text.split("\n").map((l) => l.trim()).filter(Boolean);
  const summary =
    lines.find((l) => /(^|\s)(error|fatal|exception|failed|cannot|not found|no such file)\b/i.test(l)) ||
    lines[lines.length - 1];
  const status = typeof exitCode === "number" && exitCode > 0 ? ` (exit ${exitCode})` : "";
  addProblem({
    severity: "error",
    message: summary,
    source: `${term?.title || "Terminal"}: ${commandStr}${status}`,
  });
}

/** Problems render as plain text, so escape codes have to come off first. */
function stripANSI(text) {
  return String(text).replace(/\[[0-9;]*[A-Za-z]/g, "");
}

function renderProblems() {
  const host = els.problemsList;
  if (!host) return;

  const visible = problems.filter(problemPassesFilters);
  const fixButton = document.getElementById("problemsFixButton");
  if (fixButton) fixButton.disabled = !visible.some((p) => p.severity === "error" || p.severity === "warning");

  els.problemsFilterMenuButton?.classList.toggle("is-active", problemsFiltersAreNarrowing());

  host.innerHTML = "";
  if (visible.length === 0) {
    host.innerHTML = `<div class="panel-empty">${
      problems.length === 0
        ? "No problems have been detected in the workspace."
        : "No results found with the provided filter criteria."
    }</div>`;
    return;
  }

  // Group by source (the command or subsystem that produced the diagnostic).
  const groups = new Map();
  for (const problem of visible) {
    if (!groups.has(problem.source)) groups.set(problem.source, []);
    groups.get(problem.source).push(problem);
  }

  for (const [source, items] of groups) {
    const group = document.createElement("div");
    group.className = "problem-group";

    const head = document.createElement("button");
    head.type = "button";
    head.className = "problem-group-head";
    head.innerHTML = `
      <span class="codicon codicon-chevron-${problemsGroupsCollapsed ? "right" : "down"}" aria-hidden="true"></span>
      <span class="problem-group-source">${escapeHTML(source)}</span>
      <span class="problem-group-count">${items.reduce((n, p) => n + p.count, 0)}</span>
    `;
    const body = document.createElement("div");
    body.toggleAttribute("hidden", problemsGroupsCollapsed);
    head.addEventListener("click", () => {
      const collapsed = body.hasAttribute("hidden");
      body.toggleAttribute("hidden", !collapsed);
      head.querySelector(".codicon").className =
        `codicon codicon-chevron-${collapsed ? "down" : "right"}`;
    });
    group.appendChild(head);

    for (const problem of items) {
      const row = document.createElement("button");
      row.type = "button";
      row.className = `problem-row severity-${problem.severity}`;
      const iconName =
        problem.severity === "error" ? "error" : problem.severity === "warning" ? "warning" : "info";
      const location = problem.file
        ? `${problem.file}${problem.line ? `:${problem.line}` : ""}`
        : "";
      row.innerHTML = `
        <span class="codicon codicon-${iconName}" aria-hidden="true"></span>
        <span class="problem-message">${escapeHTML(problem.message)}${
          problem.count > 1 ? ` <span class="problem-location">(×${problem.count})</span>` : ""
        }</span>
        ${location ? `<span class="problem-location">${escapeHTML(location)}</span>` : ""}
      `;
      if (problem.file) {
        row.title = `Open ${location}`;
        row.addEventListener("click", () => void openProblemLocation(problem));
      }
      body.appendChild(row);
    }

    group.appendChild(body);
    host.appendChild(group);
  }
}

/** Jump to the file a problem points at, scrolling the editor to its line. */
async function openProblemLocation(problem) {
  if (!problem.file || !currentProject) return;
  const path = problem.file.startsWith(`${currentProject}/`)
    ? problem.file.slice(currentProject.length + 1)
    : problem.file;
  try {
    await openFile(path, false, { source: "problems" });
    setEditorView("editor");
    if (problem.line && els.codeEditor) {
      const lines = els.codeEditor.value.split("\n");
      const offset = lines.slice(0, problem.line - 1).join("\n").length + (problem.line > 1 ? 1 : 0);
      els.codeEditor.focus();
      els.codeEditor.setSelectionRange(offset, offset);
      // Approximate scroll: line height ... line index, centred in the viewport.
      const lineHeight = parseFloat(getComputedStyle(els.codeEditor).lineHeight) || 20;
      els.codeEditor.scrollTop = Math.max(
        0,
        (problem.line - 1) * lineHeight - els.codeEditor.clientHeight / 2
      );
    }
  } catch {
    showToast(`Could not open ${problem.file}`, "error");
  }
}

// ?? Output ??????????????????????????????????????????????????????????????????
// Channels: "Dev Server" (streamed from the Go backend's log buffer) and
// "Terminal" (everything the panel's terminals produced this session).

const outputChannels = {
  dev: { label: "Dev Server", lines: [], nextSeq: 0 },
  terminal: { label: "Terminal", lines: [], nextSeq: 0 },
};
let activeOutputChannel = "dev";
const OUTPUT_MAX_LINES = 2000;

function appendOutputChannelLines(channelId, text, stream = "stdout") {
  const channel = outputChannels[channelId];
  if (!channel || text === undefined || text === null || text === "") return;
  for (const line of String(text).split("\n")) {
    channel.lines.push({ stream, text: line.replace(/\r$/, "") });
  }
  if (channel.lines.length > OUTPUT_MAX_LINES) {
    channel.lines.splice(0, channel.lines.length - OUTPUT_MAX_LINES);
  }
  if (activePanelTab === "output" && activeOutputChannel === channelId) renderOutputLog();
}

function clearActiveOutputChannel() {
  const channel = outputChannels[activeOutputChannel];
  if (!channel) return;
  channel.lines = [];
  renderOutputLog();
}

function renderOutputChannelSelect() {
  const select = els.outputChannelSelect;
  if (!select) return;
  const current = activeOutputChannel;
  select.innerHTML = "";
  for (const [id, channel] of Object.entries(outputChannels)) {
    const option = document.createElement("option");
    option.value = id;
    option.textContent = channel.label;
    select.appendChild(option);
  }
  select.value = current;
}

function renderOutputLog() {
  const host = els.outputLog;
  if (!host) return;
  const channel = outputChannels[activeOutputChannel];
  const atBottom = host.scrollHeight - host.scrollTop - host.clientHeight < 40;

  host.innerHTML = "";
  if (!channel || channel.lines.length === 0) {
    host.innerHTML = `<div class="panel-empty">${
      activeOutputChannel === "dev"
        ? "No dev server output yet. Start the preview to see the server log here."
        : "No terminal output yet."
    }</div>`;
    return;
  }

  const frag = document.createDocumentFragment();
  for (const line of channel.lines) {
    const el = document.createElement("div");
    el.className = `panel-log-line stream-${line.stream}`;
    if (typeof hasANSI === "function" && hasANSI(line.text)) {
      el.innerHTML = ansiToHTML(line.text);
    } else {
      el.textContent = line.text;
    }
    frag.appendChild(el);
  }
  host.appendChild(frag);
  if (atBottom) host.scrollTop = host.scrollHeight;
}

// Two overlapping polls would both fetch from the same `since` cursor and
// append the same lines twice, so only one request is ever in flight.
let outputFetchInFlight = false;

/** Pull new dev-server log lines for the open project. */
async function refreshOutputChannels() {
  renderOutputChannelSelect();
  const channel = outputChannels.dev;
  if (currentProject && !outputFetchInFlight) {
    outputFetchInFlight = true;
    try {
      const params = new URLSearchParams({
        session: currentSessionId,
        project: currentProject,
        since: String(channel.nextSeq),
      });
      const res = await fetch(`/api/project/dev/logs?${params}`);
      if (res.ok) {
        const data = await res.json();
        // A restarted server resets the sequence ... drop the stale tail.
        if (typeof data.nextSeq === "number" && data.nextSeq < channel.nextSeq) {
          channel.lines = [];
          channel.nextSeq = 0;
        }
        for (const line of data.lines || []) {
          channel.lines.push({ stream: line.stream, text: line.text });
          if (line.stream === "stderr" && /\berror\b|\bfailed\b|cannot find|not found/i.test(line.text)) {
            addProblem({ severity: "error", message: line.text, source: "Dev Server" });
          }
        }
        if (typeof data.nextSeq === "number") channel.nextSeq = data.nextSeq;
        if (channel.lines.length > OUTPUT_MAX_LINES) {
          channel.lines.splice(0, channel.lines.length - OUTPUT_MAX_LINES);
        }
        if (data.state === "failed" && data.error) {
          addProblem({ severity: "error", message: data.error, source: "Dev Server" });
        }
      }
    } catch {
      /* polling is best-effort */
    } finally {
      outputFetchInFlight = false;
    }
  }
  if (activePanelTab === "output") renderOutputLog();
}

/**
 * Send the agent a message asking it to fix something, as if typed in the
 * composer: it runs now, or queues behind a run. A draft the user was typing
 * stays in the composer. Returns false, with a toast, while the composer is
 * busy with a plan review or a queued message's edit.
 */
function askAgentToFix(message) {
  if (pendingPlanApproval || editingQueueId) {
    showToast("Finish the plan review or the queued message first.", "warning");
    return false;
  }
  const draft = els.taskInput.value;
  els.taskInput.value = message;
  els.composer.requestSubmit();
  if (draft.trim()) els.taskInput.value = draft;
  updateComposerSendState();
  resizeTextarea();
  return true;
}

function problemsFixMessage(list) {
  const shown = list.filter((p) => p.severity === "error" || p.severity === "warning");
  const lines = shown.slice(0, 20).map((p) => {
    const where = p.file ? ` (${p.file}${p.line ? `:${p.line}` : ""})` : "";
    return `- ${p.severity === "warning" ? "Warning" : "Error"} from ${p.source}: ${p.message}${where}`;
  });
  if (shown.length > 20) lines.push(`- …and ${shown.length - 20} more`);
  return `Fix these problems:\n${lines.join("\n")}`;
}

// ?? Debug Console ???????????????????????????????????????????????????????????
// Evaluates expressions inside the running preview iframe (same-origin) and
// mirrors its console output.

const debugLogLines = [];
const debugHistory = [];
let debugHistoryIndex = -1;
let debugConsoleHookedFrame = null;

/**
 * The preview window, when the browser lets us reach into it.
 *
 * Static previews are served from this origin, so they can be inspected. A dev
 * server runs on its own port, which makes the iframe cross-origin ... the
 * browser blocks both console mirroring and eval there, and no amount of
 * client-side code can work around that.
 */
function debugPreviewWindow() {
  const frame = els.previewFrame;
  // The frame keeps its loaded page while the panel is on screen, so being
  // hidden doesn't detach it ... only a blank/unloaded frame does.
  if (!frame || !frame.src || frame.src === "about:blank") return null;
  try {
    return frame.contentWindow?.document ? frame.contentWindow : null;
  } catch {
    return null;
  }
}

function debugAttachState() {
  const frame = els.previewFrame;
  if (!frame || !frame.src || frame.src === "about:blank") return "none";
  return debugPreviewWindow() ? "attached" : "cross-origin";
}

function updateDebugTargetLabel() {
  const label = els.debugTarget;
  if (!label) return;
  switch (debugAttachState()) {
    case "attached":
      label.textContent = `Attached to preview · ${devPreviewUrl || "loaded page"}`;
      break;
    case "cross-origin":
      label.textContent = `Dev server preview (${devPreviewUrl || "another origin"}) runs on its own origin ... the browser blocks console access`;
      break;
    default:
      label.textContent = "Preview not running ... open the Preview tab to attach";
  }
  hookDebugConsole();
}

/** Mirror the preview's console into the Debug Console pane. */
function hookDebugConsole() {
  const win = debugPreviewWindow();
  if (!win || debugConsoleHookedFrame === win) return;
  debugConsoleHookedFrame = win;

  for (const level of ["log", "info", "warn", "error"]) {
    const original = win.console[level].bind(win.console);
    win.console[level] = (...args) => {
      const text = args.map(formatDebugValue).join(" ");
      appendDebugLine(text, level === "log" || level === "info" ? "output" : level);
      if (level === "error" || level === "warn") {
        addProblem({
          severity: level === "warn" ? "warning" : "error",
          message: text,
          source: "Preview",
        });
      }
      if (level === "error") notePreviewError(text, { problem: false });
      original(...args);
    };
  }
  win.addEventListener("error", (event) => {
    const where = event.filename ? ` (${event.filename}:${event.lineno})` : "";
    appendDebugLine(`${event.message}${where}`, "error");
    addProblem({
      severity: "error",
      message: `${event.message}${where}`,
      source: "Preview",
      file: event.filename ? String(event.filename).split("/").pop() : null,
      line: event.lineno || null,
    });
    notePreviewError(`${event.message}${where}`, { problem: false });
  });
  win.addEventListener("unhandledrejection", (event) => {
    appendDebugLine(`Unhandled rejection: ${formatDebugValue(event.reason)}`, "error");
    notePreviewError(`Unhandled rejection: ${formatDebugValue(event.reason)}`);
  });
}

function formatDebugValue(value) {
  if (typeof value === "string") return value;
  if (value instanceof Error) return `${value.name}: ${value.message}`;
  try {
    return JSON.stringify(value) ?? String(value);
  } catch {
    return String(value);
  }
}

function appendDebugLine(text, level = "output") {
  debugLogLines.push({ text: String(text), level });
  if (debugLogLines.length > 1000) debugLogLines.splice(0, debugLogLines.length - 1000);
  if (activePanelTab === "debug") renderDebugLog();
}

function clearDebugConsole() {
  debugLogLines.length = 0;
  renderDebugLog();
}

function renderDebugLog() {
  const host = els.debugLog;
  if (!host) return;
  host.innerHTML = "";
  if (debugLogLines.length === 0) {
    host.innerHTML = `<div class="panel-empty">Console output from the preview appears here. Type an expression below to evaluate it in the page.</div>`;
    return;
  }
  const frag = document.createDocumentFragment();
  for (const line of debugLogLines) {
    const el = document.createElement("div");
    el.className = `panel-log-line level-${line.level}`;
    el.textContent = line.text;
    frag.appendChild(el);
  }
  host.appendChild(frag);
  host.scrollTop = host.scrollHeight;
}

function evaluateDebugExpression(expression) {
  const code = String(expression || "").trim();
  if (!code) return;
  debugHistory.push(code);
  debugHistoryIndex = debugHistory.length;
  appendDebugLine(`> ${code}`, "input");

  const win = debugPreviewWindow();
  if (!win) {
    appendDebugLine(
      debugAttachState() === "cross-origin"
        ? "The dev server preview runs on its own origin, so the browser blocks evaluation here. Use the browser devtools on that tab instead."
        : "No preview attached. Open the Preview tab and start the app first.",
      "error"
    );
    return;
  }
  try {
    // Evaluate in the preview's realm so the expression sees the page's globals.
    const result = win.eval(code);
    if (result && typeof result.then === "function") {
      result.then(
        (value) => appendDebugLine(formatDebugValue(value), "result"),
        (err) => appendDebugLine(formatDebugValue(err), "error")
      );
    } else {
      appendDebugLine(formatDebugValue(result), "result");
    }
  } catch (err) {
    appendDebugLine(formatDebugValue(err), "error");
  }
}

// ?? Ports ???????????????????????????????????????????????????????????????????

let knownPorts = [];

async function refreshPorts() {
  try {
    const res = await fetch(`/api/ports?session=${encodeURIComponent(currentSessionId)}`);
    if (res.ok) {
      const data = await res.json();
      knownPorts = Array.isArray(data.ports) ? data.ports : [];
    }
  } catch {
    /* leave the last known list in place when the poll fails */
  }
  updatePortsBadge();
  if (activePanelTab === "ports") renderPorts();
}

function updatePortsBadge() {
  const badge = els.portsBadge;
  if (!badge) return;
  const running = knownPorts.filter((p) => p.state === "ready" || p.state === "starting").length;
  badge.textContent = String(running);
  badge.classList.toggle("hidden", running === 0);
}

function renderPorts() {
  const host = els.portsList;
  if (!host) return;

  if (knownPorts.length === 0) {
    host.innerHTML = `<div class="panel-empty">No ports in use. Start the preview, or run a server from the terminal, and its port shows up here.</div>`;
    return;
  }

  const table = document.createElement("table");
  table.className = "ports-table";
  table.innerHTML = `
    <thead>
      <tr>
        <th>Port</th><th>Project</th><th>Status</th><th>Local address</th><th></th>
      </tr>
    </thead>
    <tbody></tbody>
  `;
  const body = table.querySelector("tbody");

  for (const port of knownPorts) {
    const url = port.url || (port.port ? `http://127.0.0.1:${port.port}/` : "");
    // Detected ports have no dev-server entry behind them, so they are stopped
    // by pid rather than by project ... the row names the process instead.
    const isDetected = port.source === "detected";
    const owner = port.project || (port.process ? `${port.process}${port.pid ? ` (${port.pid})` : ""}` : "...");
    const row = document.createElement("tr");
    row.innerHTML = `
      <td>${escapeHTML(String(port.port || "..."))}</td>
      <td>${escapeHTML(owner)}</td>
      <td>
        <span class="port-state ${escapeHTML(port.state || "")}">
          <span class="port-state-dot" aria-hidden="true"></span>${escapeHTML(port.state || "unknown")}
        </span>
      </td>
      <td>${
        url
          ? `<a class="port-address" href="${escapeHTML(url)}" target="_blank" rel="noopener">${escapeHTML(url)}</a>`
          : "..."
      }</td>
      <td>
        <div class="port-actions">
          <button type="button" class="panel-icon-btn" data-port-action="copy" title="Copy address">
            <span class="codicon codicon-copy"></span>
          </button>
          <button type="button" class="panel-icon-btn" data-port-action="open" title="Open in browser">
            <span class="codicon codicon-link-external"></span>
          </button>
          <button type="button" class="panel-icon-btn" data-port-action="stop" title="${
            isDetected ? "Stop this process" : "Stop dev server"
          }">
            <span class="codicon codicon-debug-stop"></span>
          </button>
        </div>
      </td>
    `;
    row.querySelector('[data-port-action="copy"]').addEventListener("click", async () => {
      if (!url) return;
      try {
        await navigator.clipboard.writeText(url);
        showToast("Address copied", "success");
      } catch {
        showToast("Could not copy address", "error");
      }
    });
    row.querySelector('[data-port-action="open"]').addEventListener("click", () => {
      if (url) window.open(url, "_blank", "noopener");
    });
    row.querySelector('[data-port-action="stop"]')?.addEventListener("click", async () => {
      if (isDetected) {
        try {
          const res = await fetch(`/api/ports?port=${encodeURIComponent(port.port)}`, { method: "DELETE" });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            showToast(data.error || "Could not stop that process", "error");
          } else {
            showToast(`Stopped ${owner} on port ${port.port}`, "success");
          }
        } catch (err) {
          showToast(err.message || "Could not stop that process", "error");
        }
      } else {
        await stopDevPreview(currentSessionId, port.project);
        showToast(`Stopped dev server for ${port.project}`, "success");
      }
      await refreshPorts();
    });
    body.appendChild(row);
  }

  host.innerHTML = "";
  host.appendChild(table);
}

// ?? Panel wiring ????????????????????????????????????????????????????????????

/** Poll sources that change on their own. Memory and usage always refresh so
 *  tab badges stay current even when another panel tab is selected. */
async function refreshPanelData({ force = false } = {}) {
  const panelVisible = !els.terminalContainerView?.classList.contains("hidden");
  if (panelVisible || force) {
    if (activePanelTab === "output" || force) await refreshOutputChannels();
    if (activePanelTab === "ports" || force) await refreshPorts();
    if (activePanelTab === "debug") updateDebugTargetLabel();
  }
  // Brain/memory/usage badges live on the tab bar — keep them current even if
  // another tab (or the editor) is showing.
  await refreshBrain();
  await refreshMemory();
  await refreshUsage();
}

function initPanel() {
  if (!els.terminalContainerView) return;

  // Tag each pane so setPanelTab can toggle them by name.
  const paneIds = {
    problems: "panelProblems",
    output: "panelOutput",
    debug: "panelDebug",
    terminal: "panelTerminal",
    ports: "panelPorts",
    brain: "panelBrain",
    memory: "panelMemory",
    usage: "panelUsage",
  };
  for (const [name, id] of Object.entries(paneIds)) {
    document.getElementById(id)?.setAttribute("data-panel", name);
  }

  els.panelTabs?.querySelectorAll(".panel-tab").forEach((tab) => {
    tab.addEventListener("click", () => setPanelTab(tab.dataset.panel));
  });

  els.problemsFilter?.addEventListener("input", () => {
    problemsFilterText = els.problemsFilter.value;
    renderProblems();
  });
  els.problemsFilterMenuButton?.addEventListener("click", (event) => {
    event.stopPropagation();
    toggleProblemsFilterMenu();
  });
  document.getElementById("problemsFixButton")?.addEventListener("click", () => {
    askAgentToFix(problemsFixMessage(problems.filter(problemPassesFilters)));
  });
  // Clicking anywhere else, or Escape, dismisses the menu.
  document.addEventListener("click", (event) => {
    if (!els.problemsFilterMenu || els.problemsFilterMenu.classList.contains("hidden")) return;
    if (event.target.closest?.(".filter-field")) return;
    toggleProblemsFilterMenu(false);
  });
  els.problemsFilterMenu?.addEventListener("keydown", (event) => {
    if (event.key === "Escape") toggleProblemsFilterMenu(false);
  });
  renderProblemsFilterMenu();

  els.outputChannelSelect?.addEventListener("change", () => {
    activeOutputChannel = els.outputChannelSelect.value;
    renderOutputLog();
  });

  els.debugInput?.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      evaluateDebugExpression(els.debugInput.value);
      els.debugInput.value = "";
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      if (debugHistoryIndex > 0) {
        debugHistoryIndex--;
        els.debugInput.value = debugHistory[debugHistoryIndex] || "";
      }
    } else if (event.key === "ArrowDown") {
      event.preventDefault();
      if (debugHistoryIndex < debugHistory.length - 1) {
        debugHistoryIndex++;
        els.debugInput.value = debugHistory[debugHistoryIndex] || "";
      } else {
        debugHistoryIndex = debugHistory.length;
        els.debugInput.value = "";
      }
    }
  });

  els.previewFrame?.addEventListener("load", onPreviewFrameLoad);

  renderOutputChannelSelect();
  setPanelTab("terminal");
  updateProblemsBadge();
  void refreshBrain();
  void refreshMemory();
  void refreshUsage();

  if (panelPollTimer) clearInterval(panelPollTimer);
  panelPollTimer = setInterval(() => void refreshPanelData(), 2000);
}
