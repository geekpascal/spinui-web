/**
 * terminal.js — the IDE's terminals: tabs, input, running commands and streaming their output.
 * Moved from app.js; uses app.js globals at runtime.
 */
// ?????????????????????????????????????????????????????????????????????????????
// TERMINAL
// ?????????????????????????????????????????????????????????????????????????????

const terminals = {};

function terminalStorageKey() {
  return currentProject || "";
}

/** Collection of terminals for the current project: list + active index. */
function getTerminalCollection() {
  const key = terminalStorageKey();
  if (!key) return null;
  if (!terminals[key]) {
    terminals[key] = { list: [], activeIndex: -1 };
  }
  return terminals[key];
}

function createTerminalObject(project, index) {
  return {
    project,
    cwd: "",
    log: [{ type: "welcome", text: `Terminal ${index + 1} - ${project}` }],
    history: [],
    historyIndex: -1,
    busy: false,
    runId: null,
    live: null,
    stopRequested: false,
    title: `Terminal ${index + 1}`,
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
  setPanelTab("terminal");
  setOpenFileLabel(term.title);
  setEditorView("terminal");
  scrollActiveTerminalTabIntoView();
}

function selectTerminal(index) {
  const col = getTerminalCollection();
  if (!col || index < 0 || index >= col.list.length) return;
  col.activeIndex = index;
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
      lines: [`"${closing.title}" is still running a command.`, "Closing it stops the command."],
      confirmLabel: "Close anyway",
      tone: "danger",
    });
    if (!ok) return;
    // The list can shift while the dialog is open (a new terminal, another
    // close); re-find the terminal we actually asked about.
    index = col.list.indexOf(closing);
    if (index < 0) return;
  }

  if (col.list.length === 1) {
    // Never leave the project with zero terminals — reset to a fresh one.
    col.list = [createTerminalObject(currentProject, 0)];
    col.activeIndex = 0;
  } else {
    col.list.splice(index, 1);
    if (col.activeIndex >= col.list.length) col.activeIndex = col.list.length - 1;
    else if (index < col.activeIndex) col.activeIndex -= 1;
  }
  renderTerminalTabs();
  renderActiveTerminal();
  updatePanelLabel();
}

function terminalPromptPath(term) {
  const base = currentProject || "project";
  return term.cwd ? `${base}/${term.cwd}` : base;
}

function appendTerminalLines(term, text, type = "output") {
  if (text === undefined || text === null || text === "") return;
  // cmd.exe emits CRLF; a stray \r would render as a blank glyph.
  for (const line of String(text).split("\n")) {
    term.log.push({ type, text: line.replace(/\r$/, "") });
  }
}

/** Render an output line, converting ANSI colour escapes when present. */
function setTerminalOutputText(line, text) {
  if (typeof hasANSI === "function" && hasANSI(text)) {
    line.innerHTML = ansiToHTML(text);
  } else {
    line.textContent = text;
  }
}

function createTerminalLineElement(item) {
    const line = document.createElement("div");
    if (item.type === "welcome") {
      line.className = "terminal-welcome";
      line.innerHTML = `<div class="terminal-welcome-title">${escapeHTML(item.text)}</div>`;
    } else if (item.type === "system") {
      line.className = "terminal-line system";
      line.textContent = item.text;
    } else if (item.type === "prompt") {
      line.className = "terminal-line command-entered";
      line.innerHTML = `
        <span class="terminal-prompt-prefix">$</span>
        <span class="terminal-prompt-cwd">${escapeHTML(item.cwd)}</span>
        <span class="terminal-prompt-char">&gt;</span>
        <span class="terminal-command-text">${highlightShell(item.text)}</span>
      `;
    } else if (item.type === "error") {
      line.className = "terminal-line error-output";
      setTerminalOutputText(line, item.text);
    } else if (item.type === "stderr") {
      line.className = "terminal-line stderr-output";
      setTerminalOutputText(line, item.text);
    } else {
      line.className = "terminal-line output";
      setTerminalOutputText(line, item.text);
    }
  return line;
}

/** Repaint the highlight layer sitting behind the transparent-text input. */
function syncTerminalInputHighlight(inputEl) {
  const ghost = inputEl?._ghost;
  if (!ghost) return;
  ghost.innerHTML = highlightShell(inputEl.value);
  ghost.scrollLeft = inputEl.scrollLeft;
}

function mountTerminalInput(stream, term, container) {
  const inputLine = document.createElement("div");
  inputLine.className = "terminal-input-line";
  const promptPath = terminalPromptPath(term);
  inputLine.innerHTML = `
    <span class="terminal-prompt-prefix">$</span>
    <span class="terminal-prompt-cwd">${escapeHTML(promptPath)}</span>
    <span class="terminal-prompt-char">&gt;</span>
    <div class="terminal-input-wrapper">
      <div class="terminal-input-ghost" aria-hidden="true"></div>
      <input type="text" class="terminal-input" autocomplete="off" spellcheck="false" />
    </div>
  `;
  stream.appendChild(inputLine);
  stream.parentElement.scrollTop = stream.parentElement.scrollHeight;

  const inputEl = inputLine.querySelector(".terminal-input");
  if (!inputEl) return;

  const ghost = inputLine.querySelector(".terminal-input-ghost");
  if (ghost) {
    inputEl._ghost = ghost;
    const sync = () => syncTerminalInputHighlight(inputEl);
    inputEl.addEventListener("input", sync);
    inputEl.addEventListener("scroll", () => {
      ghost.scrollLeft = inputEl.scrollLeft;
    });
    sync();
  }

  inputEl.focus();
    const instanceEl = stream.parentElement;
    instanceEl.onclick = () => {
      if (window.getSelection().toString() === "") {
        inputEl.focus();
      }
    };

  inputEl.addEventListener("keydown", (event) => onTerminalInputKeydown(event, term, inputEl));
}

/**
 * Turn the prompt into a read-only status line for the duration of a command.
 *
 * Keeping it mounted (rather than removing it, as a blocking terminal could
 * afford to) gives the running command a visible state and keeps keyboard
 * focus where Ctrl+C is handled.
 */
function renderTerminalRunningLine(inputEl, label) {
  if (!inputEl) return;
  inputEl.value = "";
  inputEl.readOnly = true;
  inputEl.placeholder = label;
  inputEl.closest(".terminal-input-line")?.classList.add("running");
  syncTerminalInputHighlight(inputEl);
}

/**
 * Classify a chunk of process output for display.
 *
 * Python's http.server (and many CLIs) write normal logs to stderr. That is not
 * an error - only real failures and HTTP 4xx/5xx should read as red.
 */
function classifyTerminalChunk(text, stream) {
  const line = String(text || "");
  const http = /"[A-Z]+\s+\S+\s+HTTP\/[\d.]+"\s+(\d{3})\b/.exec(line);
  if (http) {
    const code = Number(http[1]);
    if (code >= 400) return "error";
    return "output";
  }
  if (stream === "stderr") return "stderr";
  return "output";
}

/**
 * Build a sink that paints output into the live terminal as it arrives.
 *
 * A progress redraw reuses the element it replaces, so a download bar animates
 * in place instead of scrolling hundreds of near-identical rows past the user.
 */
function makeTerminalLiveAppender(stream) {
  let lastLine = null;
  return (item) => {
    // Switching panels/views rebuilds the pane and detaches this stream.
    // Remount when the terminal is visible again; term.log already has the item.
    if (!stream.isConnected) {
      if (activePanelTab === "terminal" && editorView === "terminal") {
        renderActiveTerminal();
      }
      return;
    }

    const instance = stream.parentElement;
    // Only chase the tail if the user has not scrolled up to read something.
    const pinned =
      !instance || instance.scrollHeight - instance.scrollTop - instance.clientHeight < 40;

    const isError = item.type === "error";
    const isStderr = item.type === "stderr";
    if (item.replace && lastLine?.isConnected) {
      lastLine.className = isError
        ? "terminal-line error-output"
        : isStderr
          ? "terminal-line stderr-output"
          : "terminal-line output";
      setTerminalOutputText(lastLine, item.text);
    } else {
      lastLine = createTerminalLineElement(item);
      const inputLine = stream.querySelector(".terminal-input-line");
      if (inputLine) stream.insertBefore(lastLine, inputLine);
      else stream.appendChild(lastLine);
    }

    if (pinned && instance) instance.scrollTop = instance.scrollHeight;
  };
}

function appendTerminalLogItems(stream, items) {
  const inputLine = stream.querySelector(".terminal-input-line");
  for (const item of items) {
    const line = createTerminalLineElement(item);
    if (inputLine) {
      stream.insertBefore(line, inputLine);
    } else {
      stream.appendChild(line);
    }
  }
  stream.parentElement.scrollTop = stream.parentElement.scrollHeight;
}

async function onTerminalInputKeydown(event, term, inputEl) {
      // Ctrl+C interrupts the running command, exactly as in a real shell ...
      // unless there is a selection, where it still has to mean "copy".
      if (event.key === "c" && event.ctrlKey && window.getSelection().toString() === "") {
        if (term.busy) {
          event.preventDefault();
          emitTerminalItem(term, { type: "system", text: "^C" }, term.live);
          renderTerminalRunningLine(inputEl, "Stopping...");
          void stopTerminalRun(term);
        }
        return;
      }

      if (term.busy) {
        // No stdin plumbing yet: swallow keystrokes rather than letting them
        // pile up in an input the command will never see.
        if (event.key.length === 1 || event.key === "Enter") event.preventDefault();
        return;
      }

      if (event.key === "Enter") {
        const cmd = inputEl.value.trim();
        if (!cmd) return;

    const promptPath = terminalPromptPath(term);
        term.history.push(cmd);
        term.historyIndex = term.history.length;

    const promptItem = { type: "prompt", text: cmd, cwd: promptPath };
    term.log.push(promptItem);
        inputEl.value = "";
    syncTerminalInputHighlight(inputEl);

    const stream = inputEl.closest(".terminal-stream");
    const inputLine = inputEl.closest(".terminal-input-line");
    if (stream && inputLine) {
      stream.insertBefore(createTerminalLineElement(promptItem), inputLine);
    }

    // The prompt stays on screen while the command runs so Ctrl+C has
    // somewhere to land, and so output has an anchor to appear above.
    renderTerminalRunningLine(inputEl, "Running... Ctrl+C to stop");

    term.busy = true;
    // Held on the terminal so Ctrl+C can paint into the same live stream.
    term.live = stream ? makeTerminalLiveAppender(stream) : null;
    renderTerminalTabs(); // live "running" spinner on the tab
    renderPanelBarActions(); // reveal the stop button
    await executeTerminalCommand(term, cmd, term.live);
    term.busy = false;
    term.live = null;
    renderTerminalTabs();
    renderPanelBarActions();

    const primary = cmd.split(/\s+/)[0].toLowerCase();
    if (primary === "clear") {
        renderActiveTerminal();
      return;
    }

    if (stream && inputLine?.isConnected) {
      // Output was painted live; just hand the prompt back.
      inputLine.remove();
      mountTerminalInput(stream, term, els.terminalContainerView);
    } else {
      renderActiveTerminal();
    }
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        if (term.history.length > 0 && term.historyIndex > 0) {
          term.historyIndex--;
          inputEl.value = term.history[term.historyIndex];
          syncTerminalInputHighlight(inputEl);
        }
      } else if (event.key === "ArrowDown") {
        event.preventDefault();
        if (term.historyIndex < term.history.length - 1) {
          term.historyIndex++;
          inputEl.value = term.history[term.historyIndex];
        } else {
          term.historyIndex = term.history.length;
          inputEl.value = "";
        }
        syncTerminalInputHighlight(inputEl);
      } else if (event.key === "l" && event.ctrlKey) {
        event.preventDefault();
        term.log = term.log.filter((line) => line.type === "welcome");
        renderActiveTerminal();
      }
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
    item.title = `${term.title} · ${term.cwd || term.project}`;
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
      busy.title = "Running...";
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
    if (title) term.title = title;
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

function renderActiveTerminal() {
  const container = els.terminalMain;
  if (!container) return;

  renderTerminalTabs();

  const term = getActiveTerminal();
  if (!term) {
    container.innerHTML =
      `<div class="terminal-line system" style="padding:16px">Select a project to use the terminal.</div>`;
    return;
  }

  container.innerHTML = "";
  hideSelectionToolbar(els.terminalSelectionToolbar);

  const instance = document.createElement("div");
  instance.className = "terminal-instance";

  const stream = document.createElement("div");
  stream.className = "terminal-stream";

  term.log.forEach((item) => {
    stream.appendChild(createTerminalLineElement(item));
  });

  instance.appendChild(stream);
  container.appendChild(instance);
  instance.scrollTop = instance.scrollHeight;
  instance.addEventListener("scroll", () => {
    if (!els.terminalSelectionToolbar?.classList.contains("hidden")) {
      refreshTerminalSelectionUi();
    }
  });

  mountTerminalInput(stream, term, container);

  // A terminal reopened mid-command keeps its running prompt, so Ctrl+C still
  // has somewhere to land - and rebinds the live sink to this fresh stream.
  if (term.busy) {
    renderTerminalRunningLine(
      stream.querySelector(".terminal-input"),
      "Running... Ctrl+C to stop"
    );
    term.live = makeTerminalLiveAppender(stream);
  }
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

/** How often a running command is polled for new output. */
const TERMINAL_POLL_MS = 150;

/**
 * Record one line of terminal output and, when the terminal is on screen,
 * paint it immediately.
 *
 * `replace` marks a progress redraw ... pip's download bar, npm's spinner ...
 * which overwrites the previous line the way a carriage return does in a real
 * terminal, instead of leaving hundreds of stale frames behind.
 */
function emitTerminalItem(term, item, onLive) {
  const last = term.log[term.log.length - 1];
  const replaceable =
    last && (last.type === "output" || last.type === "error" || last.type === "stderr");
  if (item.replace && replaceable) {
    term.log[term.log.length - 1] = item;
  } else {
    term.log.push(item);
  }
  // Prefer term.live so a remount mid-command paints into the new DOM.
  // The poll loop may still hold a stale onLive closure from start time.
  (term.live || onLive)?.(item);
}

async function executeTerminalCommand(term, commandStr, onLive) {
  const parts = commandStr.split(/\s+/);
  const primary = parts[0].toLowerCase();

  if (primary === "clear") {
    term.log = term.log.filter((line) => line.type === "welcome");
    return;
  }

  if (primary === "help") {
    for (const text of [
      "Built-in commands:",
      "  clear       Clear output",
      "  help        Show this help",
      "  cd [dir]    Change directory within the project",
      "",
      "Other commands run in the project folder (git, npm, go, python, etc.).",
      "Press Ctrl+C to stop a running command.",
    ]) {
      emitTerminalItem(term, { type: "output", text }, onLive);
    }
    return;
  }

  if (primary === "cd") {
    const target = parts[1] || "";
    if (!target || target === "~" || target === "/") {
      term.cwd = "";
      return;
    }

    if (target === "..") {
      if (term.cwd) {
        const segs = term.cwd.split("/").filter(Boolean);
        segs.pop();
        term.cwd = segs.join("/");
      }
      return;
    }

    const normalized = (term.cwd ? `${term.cwd}/${target}` : target)
      .replace(/\\/g, "/")
      .split("/")
      .filter(Boolean)
      .reduce((acc, seg) => {
        if (seg === ".") return acc;
        if (seg === "..") {
          acc.pop();
          return acc;
        }
        acc.push(seg);
        return acc;
      }, [])
      .join("/");
    term.cwd = normalized;
    return;
  }

  appendOutputChannelLines("terminal", `$ ${commandStr}`, "system");

  try {
    const res = await fetch("/api/terminal/start", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        command: commandStr,
        cwd: term.cwd,
      }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok && res.status !== 202) {
      const message = data.error || "Failed to execute command";
      emitTerminalItem(term, { type: "error", text: message }, onLive);
      appendOutputChannelLines("terminal", message, "stderr");
      reportTerminalProblem(term, commandStr, message);
      void refreshExplorerFromTerminal(term, commandStr);
      return;
    }

    term.runId = data.runId || null;
    await streamTerminalRun(term, commandStr, onLive);
  } catch (err) {
    emitTerminalItem(term, { type: "error", text: err.message }, onLive);
    appendOutputChannelLines("terminal", err.message, "stderr");
    reportTerminalProblem(term, commandStr, err.message);
  } finally {
    term.runId = null;
    void refreshExplorerFromTerminal(term, commandStr);
  }
}

// Each open stream holds one of the six connections a browser allows per
// origin (shared by every SpinUI tab), and the chat and every API call need
// the rest. So at most two runs stream at once, and a run that is still going
// after a minute (a dev server, a watcher) hands its connection back and polls.
const MAX_TERMINAL_STREAMS = 2;
const TERMINAL_STREAM_MAX_MS = 60_000;
let openTerminalStreams = 0;

/**
 * Stream a running command's output in real time over Server-Sent Events
 * (/api/terminal/stream), automatically falling back to polling
 * (/api/terminal/output) if SSE disconnects or is unavailable, when two other
 * runs are already streaming, or once the run has streamed for a minute.
 */
async function streamTerminalRun(term, commandStr, onLive) {
  let since = 0;
  let failureText = "";
  let exitCode = 0;

  const ingestChunks = (chunks) => {
    for (const chunk of chunks || []) {
      const type = classifyTerminalChunk(chunk.text, chunk.stream);
      emitTerminalItem(term, { type, text: chunk.text, replace: chunk.replace }, onLive);
      const outStream = type === "error" ? "error" : type === "stderr" ? "stderr" : "stdout";
      appendOutputChannelLines("terminal", chunk.text, outStream);
      if (type === "error" || chunk.stream === "stderr") failureText = chunk.text;
    }
  };

  let finishedViaSSE = false;
  if (typeof EventSource !== "undefined" && term.runId && openTerminalStreams < MAX_TERMINAL_STREAMS) {
    openTerminalStreams++;
    finishedViaSSE = await new Promise((resolve) => {
      let settled = false;
      const url = `/api/terminal/stream?run=${encodeURIComponent(term.runId)}&since=${since}`;
      const es = new EventSource(url);
      const handBack = setTimeout(() => finish(false), TERMINAL_STREAM_MAX_MS);
      const finish = (done) => {
        if (settled) return;
        settled = true;
        clearTimeout(handBack);
        es.close();
        openTerminalStreams--;
        resolve(done);
      };

      es.addEventListener("chunk", (event) => {
        try {
          const data = JSON.parse(event.data || "{}");
          ingestChunks(data.chunks);
          if (typeof data.nextSeq === "number") since = data.nextSeq;
        } catch {
          /* ignore malformed frame */
        }
      });

      es.addEventListener("done", (event) => {
        try {
          const data = JSON.parse(event.data || "{}");
          if (typeof data.nextSeq === "number") since = data.nextSeq;
          exitCode = typeof data.exitCode === "number" ? data.exitCode : 0;
          if (data.error) {
            emitTerminalItem(term, { type: "error", text: data.error }, onLive);
            appendOutputChannelLines("terminal", data.error, "error");
            failureText = data.error;
          }
        } catch {
          /* ignore malformed frame */
        }
        finish(true);
      });

      es.onerror = () => {
        // Fall back seamlessly to polling from the last seen sequence number.
        finish(false);
      };
    });
  }

  if (!finishedViaSSE) {
    for (;;) {
      const res = await fetch(`/api/terminal/output?run=${encodeURIComponent(term.runId)}&since=${since}`);
      if (res.status === 404) break; // run was reaped
      const data = await res.json().catch(() => ({}));

      ingestChunks(data.chunks);
      if (typeof data.nextSeq === "number") since = data.nextSeq;

      if (data.state !== "running") {
        exitCode = typeof data.exitCode === "number" ? data.exitCode : 0;
        if (data.error) {
          emitTerminalItem(term, { type: "error", text: data.error }, onLive);
          appendOutputChannelLines("terminal", data.error, "error");
          failureText = data.error;
        }
        break;
      }
      await new Promise((resolve) => setTimeout(resolve, TERMINAL_POLL_MS));
    }
  }

  if (exitCode !== 0 && !term.stopRequested) {
    // A non-zero exit with no separate error text means the diagnostic is in
    // the output itself ... that is what belongs in Problems.
    reportTerminalProblem(term, commandStr, failureText || `exited with code ${exitCode}`, exitCode);
  }
  term.stopRequested = false;
}

/** Ask the server to kill the command this terminal is running. */
async function stopTerminalRun(term) {
  if (!term?.runId) return;
  term.stopRequested = true;
  try {
    await fetch(`/api/terminal/stop?run=${encodeURIComponent(term.runId)}`, { method: "POST" });
  } catch {
    /* the poll loop ends on its own when the run disappears */
  }
}

/**
 * Bring the Terminal view to the front, then type a command into the active
 * terminal and press Enter, as the user would. Used by the Memory panel and
 * by the Run button on chat shell blocks. With no cwd the terminal stays
 * where it is.
 */
async function runCommandInTerminal(command, { cwd } = {}) {
  openTerminalView();
  const term = getActiveTerminal();
  if (!term) return;
  if (term.busy) {
    showToast("A command is already running in the terminal", "error");
    return;
  }
  if (cwd !== undefined) term.cwd = cwd;
  renderActiveTerminal();
  const inputEl = els.terminalContainerView?.querySelector(".terminal-input");
  if (!inputEl) return;
  inputEl.value = command;
  syncTerminalInputHighlight(inputEl);
  await onTerminalInputKeydown({ key: "Enter", ctrlKey: false, preventDefault() {} }, term, inputEl);
}

/** Wipe the active terminal's scrollback, keeping its welcome line. */
function clearActiveTerminal() {
  const term = getActiveTerminal();
  if (!term) return;
  term.log = term.log.filter((line) => line.type === "welcome");
  renderActiveTerminal();
}

/** Close the active terminal (panel "kill" action). */
function killActiveTerminal() {
  const col = getTerminalCollection();
  if (!col || col.activeIndex < 0) return;
  void closeTerminal(col.activeIndex);
}
