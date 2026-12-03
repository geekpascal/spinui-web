/**
 * editor-enhancements.js — the editor's Find & Replace bar (Ctrl/Cmd+F,
 * Ctrl/Cmd+H), which searches the CodeMirror editor through SpinEditor, and
 * Escape closing the Diff view. Indenting, Enter and comment toggling are
 * CodeMirror's own keys now.
 */
(() => {
  function createFindBar() {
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
      const text = SpinEditor.getValue();
      const haystack = caseSensitive ? text : text.toLowerCase();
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
        const caret = SpinEditor.selection()?.start ?? 0;
        const firstAfter = matches.findIndex((m) => m.start >= caret);
        activeIdx = firstAfter >= 0 ? firstAfter : 0;
      }
      updateCount();
      SpinEditor.setSearchMarks(matches, activeIdx);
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
      SpinEditor.select(m.start, m.end, { focus: focusEditor });
      SpinEditor.setSearchMarks(matches, activeIdx);
      updateCount();
    }

    function open({ showReplace = false } = {}) {
      bar.classList.remove("hidden");
      if (replaceRow) replaceRow.classList.toggle("hidden", !showReplace);
      toggleReplaceBtn?.classList.toggle("active", showReplace);
      const selected = SpinEditor.selection()?.text || "";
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
      SpinEditor.setSearchMarks([]);
      SpinEditor.focus();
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
      SpinEditor.replace(m.start, m.end, replacement, m.start, m.start + replacement.length);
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
      const value = SpinEditor.getValue();
      const from = matches[0].start;
      const to = matches[matches.length - 1].end;
      let out = "";
      let last = from;
      for (const m of matches) {
        out += value.slice(last, m.start) + replacement;
        last = m.end;
      }
      SpinEditor.replace(from, to, out, from, from);
      computeMatches();
    }

    replaceBtn?.addEventListener("click", replaceOne);
    replaceAllBtn?.addEventListener("click", replaceAll);
    closeBtn?.addEventListener("click", close);

    // Keep the count and marks right while the text changes under the bar.
    SpinEditor.configure({
      onChange: () => {
        if (!bar.classList.contains("hidden")) computeMatches();
      },
      onLoad: () => {
        activeIdx = -1;
        if (!bar.classList.contains("hidden")) computeMatches();
      },
    });

    return { open, close, isOpen: () => !bar.classList.contains("hidden") };
  }

  function init() {
    const host = document.getElementById("codeEditor");
    if (!host || host.dataset.enhancementsBound === "1") return;
    host.dataset.enhancementsBound = "1";

    const findBar = createFindBar();
    SpinEditor.configure({ onFind: (options) => findBar?.open(options) });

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
