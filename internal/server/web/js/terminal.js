/**
 * terminal.js — the IDE's terminals. Each tab is a real shell on the server
 * (/api/terminal/pty), shown with xterm.js. A shell outlives the page: after
 * a reload the tab reattaches to it and gets its recent output back.
 * Uses app.js globals at runtime.
 */
// ?????????????????????????????????????????????????????????????????????????????
// TERMINAL
// ?????????????????????????????????????????????????????????????????????????????

const terminals = {};

/** Each project's tabs and their shells, kept for this browser tab. */
const TERMINAL_TABS_KEY = "spinui.terminalTabs";
const TERMINAL_RETRY_MAX_MS = 5000;
/** Connections that fail in a row before the tab stops trying. */
const TERMINAL_MAX_FAILURES = 5;

function terminalStorageKey() {
  return currentProject || "";
}

/** Collection of terminals for the current project: list + active index. */
function getTerminalCollection() {
  const key = terminalStorageKey();
  if (!key) return null;
  if (!terminals[key]) {
    const saved = savedTerminalTabs()[key];
    const list = (saved?.tabs || []).map((tab, index) => createTerminalObject(key, index, tab));
    const active = Number.isInteger(saved?.active) ? saved.active : 0;
    terminals[key] = { list, activeIndex: list.length ? Math.min(Math.max(active, 0), list.length - 1) : -1 };
  }
  return terminals[key];
}

function savedTerminalTabs() {
  try {
    return JSON.parse(sessionStorage.getItem(TERMINAL_TABS_KEY) || "{}") || {};
  } catch {
    return {};
  }
}

/** Remember the tabs and their shells, so a reload reattaches to them. */
function saveTerminalTabs() {
  const saved = savedTerminalTabs();
  for (const [project, col] of Object.entries(terminals)) {
    saved[project] = {
      active: col.activeIndex,
      tabs: col.list.map((term) => ({ id: term.id, title: term.title })),
    };
  }
  try {
    sessionStorage.setItem(TERMINAL_TABS_KEY, JSON.stringify(saved));
  } catch {
    /* private mode: the shells just won't be reattached */
  }
}

function createTerminalObject(project, index, saved = {}) {
  return {
    project,
    title: saved.title || `Terminal ${index + 1}`,
    id: saved.id || "", // the server's shell; "" until one starts
    root: "", // the project folder, as the shell names it
    cwd: "", // where the shell is, within the project ("" is its root)
    cwdOutside: false, // the shell is outside the project
    integration: false, // the shell marks its commands (bash, zsh)
    busy: false,
    command: "",
    nextCommand: "",
    commandStart: null, // xterm marker where the running command's output starts
    replaying: false, // output the shell made while no page was attached
    ended: false,
    taken: false,
    closed: false,
    failures: 0,
    retryMs: 500,
    socket: null,
    pending: [],
    xterm: null,
    fit: null,
    host: null,
    opened: false,
  };
}

function ensureProjectTerminal() {
  const col = getTerminalCollection();
  if (!col) return null;
  if (col.list.length === 0) {
    col.list.push(createTerminalObject(currentProject, 0));
    col.activeIndex = 0;
  }
  return col.list[col.activeIndex] || null;
}

function openTerminalView({ focusOnly = false } = {}) {
  if (!currentProject) {
    showToast("Select a project first", "error");
    return;
  }
  const term = ensureProjectTerminal();
  if (focusOnly) {
    // Returning to the view keeps whichever panel tab was last open.
    setPanelTab(activePanelTab);
    return;
  }
  setPanelTab("terminal");
  setOpenFileLabel(term ? term.title : "Terminal");
  setEditorView("terminal");
}

function createNewTerminal() {
  if (!currentProject) {
    showToast("Select a project first", "error");
    return;
  }
  const col = getTerminalCollection();
  if (!col) return;
  const term = createTerminalObject(currentProject, col.list.length);
  col.list.push(term);
  col.activeIndex = col.list.length - 1;
  saveTerminalTabs();
  setPanelTab("terminal");
  setOpenFileLabel(term.title);
  setEditorView("terminal");
  scrollActiveTerminalTabIntoView();
}

function selectTerminal(index) {
  const col = getTerminalCollection();
  if (!col || index < 0 || index >= col.list.length) return;
  col.activeIndex = index;
  saveTerminalTabs();
  setOpenFileLabel(col.list[index].title);
  renderTerminalTabs();
  renderActiveTerminal();
  scrollActiveTerminalTabIntoView();
}

/** Keep the active terminal visible when the rail overflows. */
function scrollActiveTerminalTabIntoView() {
  const active = els.terminalRail?.querySelector(".terminal-rail-item.active");
  if (!active) return;
  active.scrollIntoView({ behavior: "smooth", block: "nearest", inline: "nearest" });
}

async function closeTerminal(index) {
  const col = getTerminalCollection();
  if (!col || col.list.length === 0) return;

  const closing = col.list[index];
  if (closing && closing.busy) {
    const ok = await showConfirmDialog({
      title: "Close running terminal",
      subtitle: closing.title,
      lines: [
        `"${closing.title}" is still running ${closing.command ? `\`${closing.command}\`` : "a command"}.`,
        "Closing it stops the command.",
      ],
      confirmLabel: "Close anyway",
      tone: "danger",
    });
    if (!ok) return;
    // The list can shift while the dialog is open (a new terminal, another
    // close); re-find the terminal we actually asked about.
    index = col.list.indexOf(closing);
    if (index < 0) return;
  }

  endTerminal(closing);
  if (col.list.length === 1) {
    // Never leave the project with zero terminals — reset to a fresh one.
    col.list = [createTerminalObject(currentProject, 0)];
    col.activeIndex = 0;
  } else {
    col.list.splice(index, 1);
    if (col.activeIndex >= col.list.length) col.activeIndex = col.list.length - 1;
    else if (index < col.activeIndex) col.activeIndex -= 1;
  }
  saveTerminalTabs();
  renderTerminalTabs();
  renderActiveTerminal();
  updatePanelLabel();
}

/** End a closed tab's shell, and everything running in it. */
function endTerminal(term) {
  if (!term) return;
  term.closed = true;
  if (term.id) {
    void fetch(`/api/terminal/close?id=${encodeURIComponent(term.id)}`, { method: "POST" }).catch(() => {});
  }
  term.socket?.close();
  term.socket = null;
  term.xterm?.dispose();
  term.host?.remove();
}

function getActiveTerminal() {
  return ensureProjectTerminal();
}

/**
 * Build the vertical terminal rail on the right of the panel (VS Code / Cursor
 * layout): one row per terminal.
 *
 * The rail only earns its space once there is something to switch between, so
 * a lone terminal gets the full panel width ... same as VS Code. Its actions
 * live in the panel tab bar, so the rail carries no buttons of its own.
 */
function renderTerminalTabs() {
  const rail = els.terminalRail;
  if (!rail) return;

  const col = getTerminalCollection();
  if (!col) return;

  rail.classList.toggle("hidden", col.list.length < 2);

  let list = rail.querySelector(".terminal-rail-list");
  if (!list) {
    list = document.createElement("div");
    list.className = "terminal-rail-list";
    list.setAttribute("role", "tablist");
    list.setAttribute("aria-label", "Terminals");
    rail.appendChild(list);
  }

  list.innerHTML = "";

  col.list.forEach((term, index) => {
    const item = document.createElement("button");
    item.type = "button";
    item.className = "terminal-rail-item" + (index === col.activeIndex ? " active" : "");
    item.title = `${term.title} · ${term.cwd ? `${term.project}/${term.cwd}` : term.project}`;
    item.setAttribute("role", "tab");
    item.setAttribute("aria-selected", index === col.activeIndex ? "true" : "false");

    const icon = document.createElement("span");
    icon.className = "terminal-tab-icon";
    icon.innerHTML = `<span class="codicon codicon-terminal" aria-hidden="true"></span>`;
    item.appendChild(icon);

    const name = document.createElement("span");
    name.className = "terminal-tab-name";
    name.textContent = term.title;
    item.appendChild(name);

    if (term.busy) {
      const busy = document.createElement("span");
      busy.className = "terminal-tab-busy";
      busy.title = term.command ? `Running ${term.command}` : "Running...";
      busy.innerHTML = `<span class="codicon codicon-loading" aria-hidden="true"></span>`;
      item.appendChild(busy);
    }

    const close = document.createElement("span");
    close.className = "terminal-tab-close";
    close.title = "Close terminal";
    close.innerHTML = `<span class="codicon codicon-close" aria-hidden="true"></span>`;
    close.addEventListener("click", (e) => {
      e.stopPropagation();
      void closeTerminal(index);
    });
    item.appendChild(close);

    item.addEventListener("click", () => selectTerminal(index));
    item.addEventListener("dblclick", (e) => {
      if (e.target.closest(".terminal-tab-close")) return;
      e.stopPropagation();
      beginTerminalRename(item, term);
    });
    list.appendChild(item);
  });
}

/** VS Code-style inline rename: double-click a rail item title. */
function beginTerminalRename(tab, term) {
  const nameEl = tab.querySelector(".terminal-tab-name");
  if (!nameEl) return;
  const input = document.createElement("input");
  input.type = "text";
  input.className = "terminal-tab-rename";
  input.value = term.title;
  input.maxLength = 40;
  nameEl.replaceWith(input);
  input.focus();
  input.select();

  const commit = (save) => {
    const title = save ? input.value.trim() : "";
    if (title) {
      term.title = title;
      saveTerminalTabs();
    }
    renderTerminalTabs();
  };

  input.addEventListener("keydown", (e) => {
    e.stopPropagation();
    if (e.key === "Enter") commit(true);
    else if (e.key === "Escape") commit(false);
  });
  input.addEventListener("blur", () => commit(true));
  input.addEventListener("click", (e) => e.stopPropagation());
}

let terminalResizeObserver = null;

/** Show the active terminal; every terminal keeps its own view, hidden. */
function renderActiveTerminal() {
  const container = els.terminalMain;
  if (!container) return;

  if (!terminalResizeObserver && typeof ResizeObserver !== "undefined") {
    // Fits the terminal to the panel, and opens one that was created while
    // the panel was hidden.
    terminalResizeObserver = new ResizeObserver(() => {
      const term = getActiveTerminal();
      if (term?.host?.parentElement === container) mountTerminal(term, container);
    });
    terminalResizeObserver.observe(container);
  }

  renderTerminalTabs();

  const term = getActiveTerminal();
  container.querySelector(".terminal-empty")?.remove();
  for (const el of container.querySelectorAll(".terminal-instance")) {
    el.classList.toggle("hidden", el !== term?.host);
  }
  if (!term) {
    const empty = document.createElement("div");
    empty.className = "terminal-empty";
    empty.textContent = "Select a project to use the terminal.";
    container.appendChild(empty);
    return;
  }

  hideSelectionToolbar(els.terminalSelectionToolbar);
  mountTerminal(term, container);
  if (term.opened && activePanelTab === "terminal" && editorView === "terminal") term.xterm.focus();
}

/** Open the terminal once it's on screen, fit it, and start or reattach its shell. */
function mountTerminal(term, container) {
  if (!term.xterm) createTerminalView(term);
  if (term.host.parentElement !== container) container.appendChild(term.host);
  // xterm.js measures its font when it opens, so it waits until it's seen;
  // and a terminal nobody has looked at needs no shell yet.
  if (!term.host.getClientRects().length) return;
  if (!term.opened) {
    term.xterm.open(term.host);
    term.opened = true;
  }
  try {
    term.fit.fit();
  } catch {
    /* not laid out yet */
  }
  connectTerminal(term);
}

// terminalTheme is xterm's palette from the colour theme. xterm draws on a
// canvas, so it reads the variables here rather than from CSS; the same
// --ansi-* colours draw the Output panel's escapes.
const ANSI_NAMES = [
  "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
  "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite",
];

function terminalTheme() {
  const styles = getComputedStyle(document.documentElement);
  const css = (name, fallback) => styles.getPropertyValue(name).trim() || fallback;
  const theme = {
    background: css("--terminal-bg", "#1e1e1e"),
    foreground: css("--terminal-fg", "#cccccc"),
    cursor: css("--terminal-fg", "#cccccc"),
    selectionBackground: css("--terminal-selection", "rgba(0, 122, 204, 0.45)"),
  };
  for (const name of ANSI_NAMES) {
    const value = css(`--ansi-${name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`, "");
    if (value) theme[name] = value;
  }
  return theme;
}

window.addEventListener("spinui:color-theme", () => {
  const theme = terminalTheme();
  for (const project of Object.values(terminals)) {
    for (const term of project.list) if (term.xterm) term.xterm.options.theme = theme;
  }
});

function createTerminalView(term) {
  const host = document.createElement("div");
  host.className = "terminal-instance";
  const xterm = new Terminal({
    cursorBlink: true,
    fontFamily: getComputedStyle(document.documentElement).getPropertyValue("--font-mono").trim() || "monospace",
    fontSize: 13,
    lineHeight: 1.2,
    scrollback: 5000,
    theme: terminalTheme(),
  });
  const fit = new FitAddon.FitAddon();
  xterm.loadAddon(fit);
  xterm.parser.registerOscHandler(633, (data) => {
    onShellMark(term, data);
    return true;
  });
  xterm.onData((data) => onTerminalInput(term, data));
  xterm.onResize(({ cols, rows }) => terminalSend(term, { type: "resize", cols, rows }, { latest: true }));
  xterm.onSelectionChange(() => requestAnimationFrame(() => refreshTerminalSelectionUi()));
  xterm.attachCustomKeyEventHandler((event) => onTerminalKey(term, event));
  term.xterm = xterm;
  term.fit = fit;
  term.host = host;
}

/** Keys the IDE handles rather than the shell. */
function onTerminalKey(term, event) {
  if (event.type !== "keydown") return true;
  const key = event.key.toLowerCase();
  const selected = term.xterm.hasSelection();
  const ctrlOnly = event.ctrlKey && !event.altKey && !event.metaKey;
  // With text selected, Ctrl+C copies it; without, the shell gets it.
  if (ctrlOnly && key === "c" && selected) {
    void navigator.clipboard?.writeText(term.xterm.getSelection()).catch(() => {});
    term.xterm.clearSelection();
    return false;
  }
  // With text selected, Ctrl+L adds it to the chat (the document's handler).
  if ((event.ctrlKey || event.metaKey) && key === "l" && selected) return false;
  // Ctrl+V pastes, outside macOS, where Cmd+V does.
  if (ctrlOnly && !event.shiftKey && key === "v" && !/Mac/.test(navigator.platform)) return false;
  return true;
}

function onTerminalInput(term, data) {
  if (term.ended || term.taken) {
    // "Press any key to start a new one" / "to bring it back here".
    restartTerminal(term);
    return;
  }
  terminalSend(term, { type: "input", data });
}

/** Send to the shell, or hold it until the socket opens. */
function terminalSend(term, msg, { latest = false } = {}) {
  const ws = term.socket;
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(msg));
    return;
  }
  if (latest) term.pending = term.pending.filter((m) => m.type !== msg.type);
  term.pending.push(msg);
}

/** Open the tab's socket: to its shell if it has one, or a new shell. */
function connectTerminal(term) {
  if (term.socket || term.closed || term.ended || term.taken || !currentSessionId) return;
  const params = new URLSearchParams({
    session: currentSessionId,
    project: term.project,
    cols: String(term.xterm?.cols || 80),
    rows: String(term.xterm?.rows || 24),
  });
  if (term.id) params.set("id", term.id);
  const scheme = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${scheme}//${location.host}/api/terminal/pty?${params}`);
  ws.binaryType = "arraybuffer";
  term.socket = ws;
  let opened = false;

  ws.onopen = () => {
    opened = true;
    term.failures = 0;
    term.retryMs = 500;
    const pending = term.pending;
    term.pending = [];
    if (term.xterm) pending.unshift({ type: "resize", cols: term.xterm.cols, rows: term.xterm.rows });
    for (const msg of pending) ws.send(JSON.stringify(msg));
  };
  ws.onmessage = (event) => {
    if (typeof event.data !== "string") {
      term.xterm?.write(new Uint8Array(event.data));
      return;
    }
    let msg;
    try {
      msg = JSON.parse(event.data);
    } catch {
      return;
    }
    onTerminalMessage(term, msg);
  };
  ws.onclose = () => {
    if (term.socket !== ws) return;
    term.socket = null;
    if (term.closed || term.ended || term.taken) return;
    if (!opened && ++term.failures >= TERMINAL_MAX_FAILURES) {
      term.ended = true;
      term.xterm?.write("\r\n\x1b[2m[Couldn't reach SpinUI for a shell. Press any key to try again.]\x1b[0m\r\n");
      return;
    }
    // SpinUI restarted, or the connection dropped: the shell, or a new one,
    // picks up where it left off.
    const wait = term.retryMs;
    term.retryMs = Math.min(wait * 2, TERMINAL_RETRY_MAX_MS);
    setTimeout(() => connectTerminal(term), wait);
  };
}

function onTerminalMessage(term, msg) {
  if (term.closed) return;
  const xterm = term.xterm;
  switch (msg.type) {
    case "hello":
      if (msg.attached) xterm.reset(); // the replay draws it again
      term.id = msg.id || "";
      term.root = String(msg.root || "").replace(/\/+$/, "");
      term.integration = Boolean(msg.integration);
      term.replaying = Boolean(msg.attached);
      term.busy = false;
      term.command = "";
      if (msg.restarted) {
        xterm.write("\x1b[2m[This terminal's shell had ended. Here's a new one.]\x1b[0m\r\n");
      }
      saveTerminalTabs();
      break;
    case "live":
      // Shell marks in the replay are old news: no problems or refreshes.
      xterm.write("", () => {
        term.replaying = false;
        renderTerminalTabs();
        renderPanelBarActions();
      });
      break;
    case "error":
      if (!term.id) {
        // No shell started.
        term.ended = true;
        xterm.write(`\r\n\x1b[31m${msg.text}\x1b[0m\r\n\x1b[2m[Press any key to try again.]\x1b[0m\r\n`);
      } else {
        showToast(msg.text, "error");
      }
      break;
    case "exit":
      term.ended = true;
      term.busy = false;
      term.id = "";
      xterm.write(
        `\r\n\x1b[2m[The shell exited${msg.code ? ` with code ${msg.code}` : ""}. Press any key to start a new one.]\x1b[0m\r\n`
      );
      saveTerminalTabs();
      renderTerminalTabs();
      renderPanelBarActions();
      break;
    case "taken":
      term.taken = true;
      xterm.write("\r\n\x1b[2m[This terminal is open in another window. Press any key to bring it back here.]\x1b[0m\r\n");
      break;
  }
}

/** After the shell ended (a new one) or another window took it (back here). */
function restartTerminal(term) {
  if (term.ended) {
    term.id = "";
    term.xterm?.reset();
  }
  term.ended = false;
  term.taken = false;
  term.failures = 0;
  term.retryMs = 500;
  connectTerminal(term);
}

/**
 * Shell integration (bash and zsh): the shell marks each command the way VS
 * Code's does (OSC 633), so a failed command becomes a problem and the
 * explorer catches up with the files it changed.
 */
function onShellMark(term, data) {
  const at = data.indexOf(";");
  const kind = at < 0 ? data : data.slice(0, at);
  const value = at < 0 ? "" : data.slice(at + 1);
  if (kind === "E") {
    term.nextCommand = unescapeShellMark(value);
  } else if (kind === "C") {
    term.busy = true;
    term.command = term.nextCommand;
    term.nextCommand = "";
    term.commandStart?.dispose();
    term.commandStart = term.xterm.registerMarker(0);
    renderTerminalTabs();
    renderPanelBarActions();
  } else if (kind === "D") {
    finishTerminalCommand(term, Number.parseInt(value, 10));
  } else if (kind === "P" && value.startsWith("Cwd=")) {
    const dir = unescapeShellMark(value.slice(4));
    const inside = dir === term.root || dir.startsWith(`${term.root}/`);
    term.cwd = inside ? dir.slice(term.root.length + 1) : "";
    term.cwdOutside = !inside;
  }
}

function unescapeShellMark(text) {
  return text.replace(/\\(\\|n)/g, (_, c) => (c === "n" ? "\n" : "\\"));
}

function finishTerminalCommand(term, code) {
  const { command, commandStart: marker, busy } = term;
  term.busy = false;
  term.command = "";
  term.commandStart = null;
  renderTerminalTabs();
  renderPanelBarActions();
  const output = terminalTextSince(term, marker);
  marker?.dispose();
  if (term.replaying || !busy || !command) return;

  appendOutputChannelLines("terminal", `$ ${command}`, "system");
  appendOutputChannelLines("terminal", output);
  // 130 is Ctrl+C: stopped, not failed.
  if (Number.isFinite(code) && code !== 0 && code !== 130) {
    reportTerminalProblem(term, command, output || `exited with code ${code}`, code);
  }
  void refreshExplorerFromTerminal(term, command);
}

/** The text from marker to the cursor: a command's output. */
function terminalTextSince(term, marker) {
  if (!marker || marker.isDisposed || marker.line < 0) return "";
  const buffer = term.xterm.buffer.active;
  const end = buffer.baseY + buffer.cursorY;
  const lines = [];
  for (let y = marker.line; y <= end; y++) {
    const line = buffer.getLine(y);
    if (!line) continue;
    const text = line.translateToString(true);
    if (line.isWrapped && lines.length) lines[lines.length - 1] += text;
    else lines.push(text);
  }
  return lines.join("\n").replace(/\s+$/, "");
}

/** The active terminal's selected text, and where it is on screen. */
function terminalSelection() {
  const term = activePanelTab === "terminal" ? getActiveTerminal() : null;
  const text = term?.xterm?.hasSelection() ? term.xterm.getSelection() : "";
  if (!text.trim()) return null;
  const boxes = [...term.host.querySelectorAll(".xterm-selection > div")]
    .map((el) => el.getBoundingClientRect())
    .filter((r) => r.width && r.height);
  const range = {
    getBoundingClientRect() {
      if (!boxes.length) return new DOMRect();
      const left = Math.min(...boxes.map((r) => r.left));
      const top = Math.min(...boxes.map((r) => r.top));
      const right = Math.max(...boxes.map((r) => r.right));
      const bottom = Math.max(...boxes.map((r) => r.bottom));
      return new DOMRect(left, top, right - left, bottom - top);
    },
  };
  return { text, range };
}

/** Commands that only inspect state ... skip explorer refresh. */
const TERMINAL_READONLY_COMMANDS = new Set([
  "ls", "dir", "cat", "type", "more", "head", "tail", "pwd", "echo", "help", "clear", "cls",
  "which", "where", "grep", "rg", "findstr", "tree", "stat", "file", "wc", "sort", "uniq",
]);

function terminalCommandMayChangeFiles(commandStr) {
  const trimmed = String(commandStr || "").trim();
  if (!trimmed) return false;
  // Redirections / writes always change files.
  if (/(?:^|[^>])>(?!>)|>>/.test(trimmed)) return true;

  const primary = trimmed.split(/\s+/)[0].toLowerCase().replace(/\.(exe|cmd|bat)$/i, "");
  if (TERMINAL_READONLY_COMMANDS.has(primary)) return false;

  // git status/log/diff/show are read-only; other git subcommands may mutate.
  if (primary === "git") {
    const sub = (trimmed.split(/\s+/)[1] || "").toLowerCase();
    return !["status", "log", "diff", "show", "branch", "remote", "rev-parse", "ls-files"].includes(sub);
  }

  return true;
}

function terminalExpandPathHint(term, commandStr) {
  const parts = String(commandStr || "").trim().split(/\s+/).filter(Boolean);
  const primary = (parts[0] || "").toLowerCase();
  const mutating = new Set([
    "touch", "mkdir", "md", "rm", "del", "erase", "cp", "copy", "mv", "move", "rename",
  ]);
  if (!mutating.has(primary) || parts.length < 2) {
    return term.cwd || null;
  }
  // Prefer the last path-like argument (destination for copy/move).
  let target = parts[parts.length - 1].replace(/^["']|["']$/g, "");
  if (!target || target.startsWith("-") || target.startsWith("/")) {
    return term.cwd || null;
  }
  if (term.cwd) {
    target = `${term.cwd}/${target}`.replace(/\\/g, "/");
  }
  return target.replace(/\\/g, "/");
}

async function refreshExplorerFromTerminal(term, commandStr) {
  if (!currentProject || !terminalCommandMayChangeFiles(commandStr)) return;
  const expandPath = terminalExpandPathHint(term, commandStr);
  try {
    await syncProjectListCounts();
    await refreshProjectTreeInExplorer(currentProject, {
      preserveScroll: true,
      expandPath: expandPath || undefined,
    });
    void refreshGitFileStatus();
  } catch {
    /* explorer refresh is best-effort */
  }
}

/** Interrupt the running command, as Ctrl+C does. */
function stopTerminalRun(term) {
  if (term) terminalSend(term, { type: "input", data: "\x03" });
}

/**
 * Bring the Terminal view to the front and run a command in the active
 * terminal's shell, as if typed. Used by the Memory panel and by the Run
 * button on chat shell blocks. With cwd the command runs from that folder of
 * the project; without, from wherever the shell is.
 */
async function runCommandInTerminal(command, { cwd } = {}) {
  openTerminalView();
  const term = getActiveTerminal();
  if (!term || !String(command || "").trim()) return;
  if (term.busy) {
    showToast("A command is already running in the terminal", "error");
    return;
  }
  if (term.ended || term.taken) restartTerminal(term);
  const msg = { type: "run", command };
  if (cwd !== undefined) {
    const want = String(cwd).replace(/\\/g, "/").replace(/^\/+|\/+$/g, "");
    // Already there, as far as the shell has said: no cd in front.
    if (!(term.integration && term.root && !term.cwdOutside && term.cwd === want)) msg.cwd = want;
  }
  terminalSend(term, msg);
  term.xterm?.focus();
}

/** Wipe the active terminal's scrollback, keeping the prompt. */
function clearActiveTerminal() {
  getActiveTerminal()?.xterm?.clear();
}

/** Close the active terminal (panel "kill" action). */
function killActiveTerminal() {
  const col = getTerminalCollection();
  if (!col || col.activeIndex < 0) return;
  void closeTerminal(col.activeIndex);
}
