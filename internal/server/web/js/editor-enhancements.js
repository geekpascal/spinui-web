/**
 * editor-enhancements.js — In-editor Find & Replace bar (Ctrl/Cmd+F, Ctrl/Cmd+H)
 * and smart editing keys (multi-line Tab/Shift+Tab, Enter auto-indent,
 * Ctrl/Cmd+/ comment toggle) for #codeEditor.
 */
(() => {
  const COMMENT_BY_EXT = {
    py: "#",
    rb: "#",
    sh: "#",
    bash: "#",
    zsh: "#",
    yaml: "#",
    yml: "#",
    toml: "#",
    ini: "#",
    env: "#",
    r: "#",
    pl: "#",
    ex: "#",
    exs: "#",
    dockerfile: "#",
    makefile: "#",
    sql: "--",
    lua: "--",
    hs: "--",
    html: "<!--",
    htm: "<!--",
    xml: "<!--",
    svg: "<!--",
    css: "/*",
  };

  function commentTokenForPath(path) {
    const base = String(path || "").split("/").pop().toLowerCase();
    if (base === "dockerfile" || base === "makefile") return "#";
    const dot = base.lastIndexOf(".");
    const ext = dot > 0 ? base.slice(dot + 1) : "";
    return COMMENT_BY_EXT[ext] || "//";
  }

  function emitEditorInput(ta) {
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  }

  /**
   * Replace ta.value[start, end) with text as one native edit, then select
   * [selStart, selEnd). Assigning ta.value would wipe the browser's undo
   * history; execCommand("insertText") puts the edit on it, so Cmd/Ctrl+Z
   * undoes it like typing, and fires the input event itself.
   */
  function editRange(ta, start, end, text, selStart = start + text.length, selEnd = selStart) {
    const before = ta.value;
    const expected = before.slice(0, start) + text + before.slice(end);
    if (expected !== before) {
      const active = document.activeElement;
      if (active !== ta) ta.focus({ preventScroll: true });
      ta.setSelectionRange(start, end);
      let applied = false;
      try {
        applied =
          text === "" ? document.execCommand("delete", false) : document.execCommand("insertText", false, text);
      } catch {
        applied = false;
      }
      if (!applied || ta.value === before) {
        // No execCommand support: still correct, just not undoable.
        ta.setRangeText(text, start, end, "end");
        emitEditorInput(ta);
      } else if (ta.value !== expected) {
        ta.value = expected;
        emitEditorInput(ta);
      }
      if (active && active !== ta && typeof active.focus === "function") {
        active.focus({ preventScroll: true });
      }
    }
    ta.setSelectionRange(selStart, selEnd);
  }

  function applySmartTab(ta, shiftKey) {
    const value = ta.value;
    const start = ta.selectionStart;
    const end = ta.selectionEnd;

    // Collapsed cursor without Shift -> insert 2 spaces
    if (!shiftKey && start === end) {
      editRange(ta, start, end, "  ");
      return;
    }

    const lineStart = value.lastIndexOf("\n", Math.max(0, start - 1)) + 1;
    let lineEnd = value.indexOf("\n", end);
    if (lineEnd === -1) lineEnd = value.length;
    // If selection ends exactly at the start of the next line, don't indent that trailing line.
    if (end > start && value[end - 1] === "\n") {
      lineEnd = end - 1;
    }

    const block = value.slice(lineStart, lineEnd);
    const lines = block.split("\n");
    let firstDelta = 0;
    let totalDelta = 0;

    const updated = lines.map((line, idx) => {
      if (shiftKey) {
        const remove = line.startsWith("  ") ? 2 : line.startsWith("\t") || line.startsWith(" ") ? 1 : 0;
        if (idx === 0) firstDelta = -remove;
        totalDelta -= remove;
        return line.slice(remove);
      }
      if (idx === 0) firstDelta = 2;
      totalDelta += 2;
      return "  " + line;
    });

    const selStart = Math.max(lineStart, start + firstDelta);
    const selEnd = Math.max(selStart, end + totalDelta);
    editRange(ta, lineStart, lineEnd, updated.join("\n"), selStart, selEnd);
  }

  function applySmartEnter(ta) {
    const value = ta.value;
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const lineStart = value.lastIndexOf("\n", Math.max(0, start - 1)) + 1;
    const beforeCursor = value.slice(lineStart, start);
    const indentMatch = beforeCursor.match(/^[ \t]*/);
    const baseIndent = indentMatch ? indentMatch[0] : "";
    const trimmed = beforeCursor.trimEnd();
    const lastChar = trimmed[trimmed.length - 1] || "";
    const nextChar = value[end] || "";

    const opensBlock = lastChar === "{" || lastChar === "[" || lastChar === "(" || lastChar === ":";
    const matchingClose =
      (lastChar === "{" && nextChar === "}") ||
      (lastChar === "[" && nextChar === "]") ||
      (lastChar === "(" && nextChar === ")");

    if (matchingClose) {
      const insert = `\n${baseIndent}  \n${baseIndent}`;
      editRange(ta, start, end, insert, start + 1 + baseIndent.length + 2);
      return;
    }

    const extra = opensBlock ? "  " : "";
    editRange(ta, start, end, `\n${baseIndent}${extra}`);
  }

  function applyToggleComment(ta, filePath) {
    const token = commentTokenForPath(filePath);
    const value = ta.value;
    const start = ta.selectionStart;
    const end = ta.selectionEnd;

    const lineStart = value.lastIndexOf("\n", Math.max(0, start - 1)) + 1;
    let lineEnd = value.indexOf("\n", end);
    if (lineEnd === -1) lineEnd = value.length;
    if (end > start && value[end - 1] === "\n") {
      lineEnd = end - 1;
    }

    const block = value.slice(lineStart, lineEnd);
    const lines = block.split("\n");
    const nonEmpty = lines.filter((l) => l.trim().length > 0);
    if (nonEmpty.length === 0) return;

    let updated;
    if (token === "<!--" || token === "/*") {
      const close = token === "<!--" ? "-->" : "*/";
      const allWrapped = nonEmpty.every((l) => {
        const t = l.trim();
        return t.startsWith(token) && t.endsWith(close);
      });
      updated = lines.map((line) => {
        if (!line.trim()) return line;
        const m = line.match(/^([ \t]*)(.*)$/);
        const indent = m[1];
        const body = m[2];
        if (allWrapped) {
          return indent + body.slice(token.length, body.length - close.length).trim();
        }
        return `${indent}${token} ${body} ${close}`;
      });
    } else {
      const allCommented = nonEmpty.every((l) => l.trimStart().startsWith(token));
      updated = lines.map((line) => {
        if (!line.trim()) return line;
        const m = line.match(/^([ \t]*)(.*)$/);
        const indent = m[1];
        const body = m[2];
        if (allCommented) {
          if (body.startsWith(token + " ")) return indent + body.slice(token.length + 1);
          if (body.startsWith(token)) return indent + body.slice(token.length);
          return line;
        }
        return `${indent}${token} ${body}`;
      });
    }

    const nextBlock = updated.join("\n");
    editRange(ta, lineStart, lineEnd, nextBlock, lineStart, lineStart + nextBlock.length);
  }

  function createFindBar(ta) {
    const bar = document.getElementById("editorFindBar");
    const findInput = document.getElementById("editorFindInput");
    const replaceInput = document.getElementById("editorReplaceInput");
    const replaceRow = document.getElementById("editorReplaceRow");
    const countEl = document.getElementById("editorFindCount");
    const caseBtn = document.getElementById("editorFindCaseBtn");
    const prevBtn = document.getElementById("editorFindPrevBtn");
    const nextBtn = document.getElementById("editorFindNextBtn");
    const toggleReplaceBtn = document.getElementById("editorToggleReplaceBtn");
    const replaceBtn = document.getElementById("editorReplaceOneBtn");
    const replaceAllBtn = document.getElementById("editorReplaceAllBtn");
    const closeBtn = document.getElementById("editorFindCloseBtn");
    if (!bar || !findInput) return null;

    let caseSensitive = false;
    let matches = [];
    let activeIdx = -1;

    function computeMatches() {
      const query = findInput.value;
      matches = [];
      if (!query) {
        activeIdx = -1;
        updateCount();
        return;
      }
      const haystack = caseSensitive ? ta.value : ta.value.toLowerCase();
      const needle = caseSensitive ? query : query.toLowerCase();
      let pos = 0;
      while (pos <= haystack.length) {
        const idx = haystack.indexOf(needle, pos);
        if (idx === -1) break;
        matches.push({ start: idx, end: idx + query.length });
        pos = idx + Math.max(1, query.length);
      }
      if (matches.length === 0) {
        activeIdx = -1;
      } else if (activeIdx < 0 || activeIdx >= matches.length) {
        const caret = ta.selectionStart;
        const firstAfter = matches.findIndex((m) => m.start >= caret);
        activeIdx = firstAfter >= 0 ? firstAfter : 0;
      }
      updateCount();
    }

    function updateCount() {
      if (!countEl) return;
      if (!findInput.value) {
        countEl.textContent = "";
      } else if (matches.length === 0) {
        countEl.textContent = "No matches";
      } else {
        countEl.textContent = `${activeIdx + 1} / ${matches.length}`;
      }
    }

    function revealMatch(idx, { focusEditor = false } = {}) {
      if (matches.length === 0) {
        updateCount();
        return;
      }
      activeIdx = ((idx % matches.length) + matches.length) % matches.length;
      const m = matches[activeIdx];
      ta.setSelectionRange(m.start, m.end);
      // Scroll match line into view.
      const before = ta.value.slice(0, m.start);
      const lineIdx = before.split("\n").length - 1;
      const targetTop = Math.max(0, lineIdx * 20 - ta.clientHeight / 3);
      ta.scrollTop = targetTop;
      ta.dispatchEvent(new Event("scroll"));
      if (focusEditor) ta.focus();
      updateCount();
    }

    function open({ showReplace = false } = {}) {
      bar.classList.remove("hidden");
      if (replaceRow) replaceRow.classList.toggle("hidden", !showReplace);
      toggleReplaceBtn?.classList.toggle("active", showReplace);
      const selected = ta.value.slice(ta.selectionStart, ta.selectionEnd);
      if (selected && !selected.includes("\n") && selected.length <= 120) {
        findInput.value = selected;
      }
      computeMatches();
      findInput.focus();
      findInput.select();
      if (matches.length > 0) revealMatch(activeIdx);
    }

    function close() {
      if (bar.classList.contains("hidden")) return;
      bar.classList.add("hidden");
      ta.focus();
    }

    findInput.addEventListener("input", () => {
      activeIdx = -1;
      computeMatches();
      if (matches.length > 0) revealMatch(activeIdx);
    });
    findInput.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        e.preventDefault();
        close();
      } else if (e.key === "Enter") {
        e.preventDefault();
        if (matches.length === 0) computeMatches();
        revealMatch(e.shiftKey ? activeIdx - 1 : activeIdx + 1);
      }
    });
    replaceInput?.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        e.preventDefault();
        close();
      } else if (e.key === "Enter") {
        e.preventDefault();
        replaceOne();
      }
    });

    caseBtn?.addEventListener("click", () => {
      caseSensitive = !caseSensitive;
      caseBtn.classList.toggle("active", caseSensitive);
      caseBtn.setAttribute("aria-pressed", caseSensitive ? "true" : "false");
      activeIdx = -1;
      computeMatches();
      if (matches.length > 0) revealMatch(activeIdx);
    });
    prevBtn?.addEventListener("click", () => revealMatch(activeIdx - 1));
    nextBtn?.addEventListener("click", () => revealMatch(activeIdx + 1));
    toggleReplaceBtn?.addEventListener("click", () => {
      const next = replaceRow?.classList.contains("hidden");
      replaceRow?.classList.toggle("hidden", !next);
      toggleReplaceBtn.classList.toggle("active", Boolean(next));
      if (next) replaceInput?.focus();
    });

    function replaceOne() {
      computeMatches();
      if (matches.length === 0 || activeIdx < 0) return;
      const m = matches[activeIdx];
      const replacement = replaceInput?.value ?? "";
      editRange(ta, m.start, m.end, replacement, m.start, m.start + replacement.length);
      computeMatches();
      if (matches.length > 0) revealMatch(activeIdx);
    }

    function replaceAll() {
      const query = findInput.value;
      if (!query) return;
      computeMatches();
      if (matches.length === 0) return;
      const replacement = replaceInput?.value ?? "";
      // One edit spanning the first to the last match, so a single Cmd/Ctrl+Z
      // brings every occurrence back.
      const value = ta.value;
      const from = matches[0].start;
      const to = matches[matches.length - 1].end;
      let out = "";
      let last = from;
      for (const m of matches) {
        out += value.slice(last, m.start) + replacement;
        last = m.end;
      }
      const { scrollTop, scrollLeft } = ta;
      editRange(ta, from, to, out, from, from);
      ta.scrollTop = scrollTop;
      ta.scrollLeft = scrollLeft;
      computeMatches();
    }

    replaceBtn?.addEventListener("click", replaceOne);
    replaceAllBtn?.addEventListener("click", replaceAll);
    closeBtn?.addEventListener("click", close);

    ta.addEventListener("input", () => {
      if (!bar.classList.contains("hidden")) computeMatches();
    });

    return { open, close, isOpen: () => !bar.classList.contains("hidden") };
  }

  function init({ getFilePath = () => "" } = {}) {
    const ta = document.getElementById("codeEditor");
    if (!ta || ta.dataset.enhancementsBound === "1") return;
    ta.dataset.enhancementsBound = "1";

    const findBar = createFindBar(ta);

    // Capture phase so multi-line Tab/Shift+Tab, Enter, and Cmd+/ run cleanly
    // before any legacy single-line Tab listener.
    ta.addEventListener(
      "keydown",
      (event) => {
        // While an IME (Chinese, Japanese, Korean…) is composing, Enter and Tab
        // confirm or move between candidates; they are not editor keys.
        if (event.isComposing || event.keyCode === 229) return;
        const mod = event.ctrlKey || event.metaKey;
        if (event.key === "Tab") {
          event.preventDefault();
          event.stopImmediatePropagation();
          applySmartTab(ta, event.shiftKey);
          return;
        }
        if (event.key === "Enter" && !mod && !event.altKey) {
          event.preventDefault();
          applySmartEnter(ta);
          return;
        }
        if (mod && event.key === "/") {
          event.preventDefault();
          applyToggleComment(ta, getFilePath());
          return;
        }
        if (mod && event.key.toLowerCase() === "f") {
          event.preventDefault();
          findBar?.open({ showReplace: false });
          return;
        }
        if (mod && event.key.toLowerCase() === "h") {
          event.preventDefault();
          findBar?.open({ showReplace: true });
          return;
        }
      },
      true
    );

    // Global Escape closes the Diff view even though #editorArea is hidden while
    // diffing, unless something else owns that Escape: a modal dialog over it
    // (Settings…), or a text field outside the diff (the chat composer).
    document.addEventListener("keydown", (event) => {
      if (event.key !== "Escape" || event.defaultPrevented || event.isComposing) return;
      if (!window.SpinDiff?.isOpen?.()) return;
      if (hasOpenModalDialog()) return;
      const target = event.target;
      if (
        target instanceof Element &&
        target.closest("input, textarea, select, [contenteditable]:not([contenteditable='false'])") &&
        !target.closest("#editorDiffArea")
      ) {
        return;
      }
      event.preventDefault();
      window.SpinDiff.close();
    });
  }

  function hasOpenModalDialog() {
    try {
      return Boolean(document.querySelector("dialog:modal"));
    } catch {
      return Boolean(document.querySelector("dialog[open]"));
    }
  }

  window.SpinEditorEnhancements = { init };
})();
