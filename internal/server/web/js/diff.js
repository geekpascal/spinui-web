/**
 * diff.js — Line diff engine (shared with chat diff cards) and interactive
 * editor Diff view (Unified & Split side-by-side against HEAD or saved disk).
 */

function renderDiffHTML(oldContent, newContent, change) {
  if (change === "created") {
    return `<div class="diff-view">${renderDiffLines(newContent.split("\n"), "add")}</div>`;
  }
  if (change === "deleted") {
    return `<div class="diff-view">${renderDiffLines(oldContent.split("\n"), "del")}</div>`;
  }

  const oldLines = oldContent ? oldContent.split("\n") : [];
  const newLines = newContent ? newContent.split("\n") : [];
  const rows = computeLineDiff(oldLines, newLines);

  return `<div class="diff-view">${rows
    .map(
      (row) =>
        `<div class="diff-line ${row.type}"><span class="diff-gutter">${
          row.type === "add" ? "+" : row.type === "del" ? "-" : " "
        }</span><code>${escapeHTML(row.text)}</code></div>`
    )
    .join("")}</div>`;
}

// computeLineDiff produces an LCS-based line diff so that small, surgical edits
// render as a tight set of +/- lines instead of marking everything after an
// insertion as changed. Falls back gracefully for very large inputs.
function computeLineDiff(oldLines, newLines) {
  const m = oldLines.length;
  const n = newLines.length;

  if (m * n > 4_000_000) {
    const rows = [];
    const max = Math.max(m, n);
    for (let i = 0; i < max; i++) {
      if (oldLines[i] === newLines[i]) {
        if (oldLines[i] !== undefined) rows.push({ type: "same", text: oldLines[i] });
      } else {
        if (oldLines[i] !== undefined) rows.push({ type: "del", text: oldLines[i] });
        if (newLines[i] !== undefined) rows.push({ type: "add", text: newLines[i] });
      }
    }
    return rows;
  }

  const lcs = Array.from({ length: m + 1 }, () => new Int32Array(n + 1));
  for (let i = 1; i <= m; i++) {
    for (let j = 1; j <= n; j++) {
      lcs[i][j] =
        oldLines[i - 1] === newLines[j - 1]
          ? lcs[i - 1][j - 1] + 1
          : Math.max(lcs[i - 1][j], lcs[i][j - 1]);
    }
  }

  const rows = [];
  let i = m;
  let j = n;
  while (i > 0 && j > 0) {
    if (oldLines[i - 1] === newLines[j - 1]) {
      rows.push({ type: "same", text: oldLines[i - 1] });
      i--;
      j--;
    } else if (lcs[i - 1][j] >= lcs[i][j - 1]) {
      rows.push({ type: "del", text: oldLines[i - 1] });
      i--;
    } else {
      rows.push({ type: "add", text: newLines[j - 1] });
      j--;
    }
  }
  while (i > 0) {
    rows.push({ type: "del", text: oldLines[i - 1] });
    i--;
  }
  while (j > 0) {
    rows.push({ type: "add", text: newLines[j - 1] });
    j--;
  }
  rows.reverse();
  return rows;
}

function renderDiffLines(lines, type) {
  return lines
    .map(
      (line) =>
        `<div class="diff-line ${type}"><span class="diff-gutter">${
          type === "add" ? "+" : "-"
        }</span><code>${escapeHTML(line)}</code></div>`
    )
    .join("");
}

(() => {
  const state = {
    open: false,
    layout: "unified", // "unified" | "split"
    loading: false,
    cacheKey: "",
    hasHead: false,
    headContent: "",
    gitStatus: "",
    error: "",
  };

  let deps = {
    getSessionId: () => "default",
    getProject: () => "",
    getFilePath: () => "",
    getEditorValue: () => "",
    getSavedValue: () => "",
    isDirty: () => false,
    isTextFile: () => false,
    isEditorView: () => false,
    updateEditorPanels: () => {},
  };

  const els = {
    toggleBtn: null,
    area: null,
    stats: null,
    unifiedBtn: null,
    splitBtn: null,
    closeBtn: null,
    body: null,
  };

  function bindDom() {
    els.toggleBtn = document.getElementById("diffToggleButton");
    els.area = document.getElementById("editorDiffArea");
    els.stats = document.getElementById("editorDiffStats");
    els.unifiedBtn = document.getElementById("editorDiffUnifiedBtn");
    els.splitBtn = document.getElementById("editorDiffSplitBtn");
    els.closeBtn = document.getElementById("editorDiffCloseBtn");
    els.body = document.getElementById("editorDiffBody");

    els.toggleBtn?.addEventListener("click", () => {
      void toggle();
    });
    els.closeBtn?.addEventListener("click", () => {
      close();
    });
    els.unifiedBtn?.addEventListener("click", () => {
      state.layout = "unified";
      syncControls();
      render();
    });
    els.splitBtn?.addEventListener("click", () => {
      state.layout = "split";
      syncControls();
      render();
    });
  }

  function init(injected) {
    deps = { ...deps, ...injected };
    bindDom();
    syncButton();
  }

  function syncControls() {
    els.unifiedBtn?.classList.toggle("active", state.layout === "unified");
    els.splitBtn?.classList.toggle("active", state.layout === "split");
    els.unifiedBtn?.setAttribute("aria-pressed", state.layout === "unified" ? "true" : "false");
    els.splitBtn?.setAttribute("aria-pressed", state.layout === "split" ? "true" : "false");
  }

  function syncButton() {
    if (!els.toggleBtn) return;
    const canDiff = Boolean(deps.getProject() && deps.getFilePath() && deps.isTextFile() && deps.isEditorView());
    els.toggleBtn.classList.toggle("hidden", !canDiff);
    els.toggleBtn.classList.toggle("active", canDiff && state.open);
    els.toggleBtn.setAttribute("aria-pressed", canDiff && state.open ? "true" : "false");
    if (!canDiff && state.open) {
      state.open = false;
      els.area?.classList.add("hidden");
    }
  }

  // Bumped by every request and file switch, so a response that arrives after
  // the user moved on (another file, a newer save) is dropped rather than
  // diffing the open file against some other file's HEAD.
  let fetchSeq = 0;

  function currentKey() {
    return `${deps.getSessionId()}::${deps.getProject()}::${deps.getFilePath()}`;
  }

  async function fetchHeadBaseline(force = false) {
    const project = deps.getProject();
    const filePath = deps.getFilePath();
    if (!project || !filePath) return;

    const key = currentKey();
    if (!force && state.cacheKey === key && !state.error) return;

    const seq = ++fetchSeq;
    state.loading = true;
    state.error = "";
    render();

    let data = null;
    let error = "";
    try {
      const url = `/api/git/diff?session=${encodeURIComponent(deps.getSessionId())}&project=${encodeURIComponent(project)}&path=${encodeURIComponent(filePath)}`;
      const res = await fetch(url);
      data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "Failed to load git diff");
    } catch (err) {
      error = err.message || "Unable to load git diff";
    }

    if (seq !== fetchSeq) return; // superseded; the newer request renders
    state.loading = false;
    if (key !== currentKey()) {
      // The file changed without a new request; show nothing stale.
      render();
      return;
    }
    if (error) {
      state.error = error;
      state.hasHead = false;
      state.headContent = "";
      state.gitStatus = "";
    } else {
      state.cacheKey = key;
      state.hasHead = Boolean(data.hasHead);
      state.headContent = data.headContent || "";
      state.gitStatus = data.status || "";
    }
    syncControls();
    render();
  }

  async function open() {
    if (!deps.getProject() || !deps.getFilePath() || !deps.isTextFile()) return;
    state.open = true;
    syncButton();
    syncControls();
    deps.updateEditorPanels();
    await fetchHeadBaseline(true);
  }

  function close() {
    if (!state.open) return;
    state.open = false;
    syncButton();
    deps.updateEditorPanels();
    document.getElementById("codeEditor")?.focus();
  }

  async function toggle() {
    if (state.open) {
      close();
    } else {
      await open();
    }
  }

  function onFileChanged() {
    fetchSeq++; // drop any response still in flight for the previous file
    state.loading = false;
    state.cacheKey = "";
    state.hasHead = false;
    state.headContent = "";
    state.gitStatus = "";
    state.error = "";
    if (state.open) {
      void fetchHeadBaseline(true);
    }
    syncButton();
  }

  function onFileSaved() {
    state.cacheKey = "";
    if (state.open) {
      void fetchHeadBaseline(true);
    }
    syncButton();
  }

  function onEditorInput() {
    if (state.open) {
      render();
    }
  }

  function numberedRows(oldText, newText) {
    const oldLines = oldText ? oldText.split("\n") : [];
    const newLines = newText ? newText.split("\n") : [];
    const raw = computeLineDiff(oldLines, newLines);
    let oldNo = 1;
    let newNo = 1;
    let added = 0;
    let removed = 0;
    const rows = raw.map((row) => {
      if (row.type === "add") {
        added++;
        return { ...row, oldNo: "", newNo: newNo++ };
      }
      if (row.type === "del") {
        removed++;
        return { ...row, oldNo: oldNo++, newNo: "" };
      }
      return { ...row, oldNo: oldNo++, newNo: newNo++ };
    });
    return { rows, added, removed };
  }

  function buildSplitRows(rows) {
    const pairs = [];
    let i = 0;
    while (i < rows.length) {
      if (rows[i].type === "same") {
        pairs.push({ left: rows[i], right: rows[i] });
        i++;
        continue;
      }
      const dels = [];
      const adds = [];
      while (i < rows.length && rows[i].type === "del") {
        dels.push(rows[i++]);
      }
      while (i < rows.length && rows[i].type === "add") {
        adds.push(rows[i++]);
      }
      const count = Math.max(dels.length, adds.length);
      for (let k = 0; k < count; k++) {
        pairs.push({ left: dels[k] || null, right: adds[k] || null });
      }
    }
    return pairs;
  }

  /** Five blocks showing the share of added and removed lines, as on GitHub. */
  function changeBar(added, removed) {
    const total = added + removed;
    if (!total) return "";
    let adds = Math.round((added / total) * 5);
    if (added && !adds) adds = 1;
    let dels = Math.min(5 - adds, Math.round((removed / total) * 5));
    if (removed && !dels) {
      dels = 1;
      adds = Math.min(adds, 4);
    }
    const blocks = [];
    for (let i = 0; i < 5; i++) {
      blocks.push(`<i class="${i < adds ? "add" : i < adds + dels ? "del" : ""}"></i>`);
    }
    return `<span class="editor-diff-bar" aria-hidden="true">${blocks.join("")}</span>`;
  }

  function render() {
    if (!els.body || !els.area) return;
    if (!state.open) return;

    if (state.loading) {
      if (els.stats) els.stats.innerHTML = "";
      els.body.innerHTML = `<div class="editor-diff-empty">Loading diff&hellip;</div>`;
      return;
    }

    if (state.error) {
      if (els.stats) els.stats.innerHTML = "";
      els.body.innerHTML = `<div class="editor-diff-empty">${escapeHTML(state.error)}</div>`;
      return;
    }

    // The editor autosaves, so the file on disk is the working copy: the diff
    // is always against the last commit (empty for a file git doesn't have).
    const currentText = deps.getEditorValue();
    const baseText = state.headContent;
    const { rows, added, removed } = numberedRows(baseText, currentText);
    if (els.stats) {
      const base = state.hasHead
        ? `<span class="codicon codicon-git-commit" aria-hidden="true"></span><strong>HEAD</strong>`
        : `<span class="codicon codicon-diff-added" aria-hidden="true"></span><strong>New file</strong>`;
      const counts = added || removed
        ? `<span class="editor-diff-chip add" title="${added} line${added === 1 ? "" : "s"} added">+${added}</span>
           <span class="editor-diff-chip del" title="${removed} line${removed === 1 ? "" : "s"} removed">&minus;${removed}</span>
           ${changeBar(added, removed)}`
        : "";
      els.stats.innerHTML = `
        <span class="editor-diff-base">${base}<span class="editor-diff-arrow">&rarr;</span>Working copy</span>
        ${counts}
      `;
    }

    if (added === 0 && removed === 0) {
      const message = state.hasHead ? "No changes since the last commit" : "This new file is empty";
      els.body.innerHTML = `<div class="editor-diff-empty">
        <span class="codicon codicon-check" aria-hidden="true"></span>
        <span>${message}</span>
      </div>`;
      return;
    }

    if (state.layout === "split") {
      const pairs = buildSplitRows(rows);
      const html = pairs
        .map(({ left, right }) => {
          const lType = left ? left.type : "empty";
          const rType = right ? right.type : "empty";
          const lMark = left?.type === "del" ? "-" : " ";
          const rMark = right?.type === "add" ? "+" : " ";
          return `<div class="editor-diff-split-row">
            <div class="editor-diff-cell ${lType}">
              <span class="editor-diff-ln">${left ? left.oldNo : ""}</span>
              <span class="editor-diff-sign">${lMark}</span>
              <code>${left ? escapeHTML(left.text) : ""}</code>
            </div>
            <div class="editor-diff-cell ${rType}">
              <span class="editor-diff-ln">${right ? right.newNo : ""}</span>
              <span class="editor-diff-sign">${rMark}</span>
              <code>${right ? escapeHTML(right.text) : ""}</code>
            </div>
          </div>`;
        })
        .join("");
      els.body.innerHTML = `<div class="editor-diff-split">${html}</div>`;
      return;
    }

    const html = rows
      .map((row) => {
        const mark = row.type === "add" ? "+" : row.type === "del" ? "-" : " ";
        return `<div class="editor-diff-row ${row.type}">
          <span class="editor-diff-ln">${row.oldNo}</span>
          <span class="editor-diff-ln">${row.newNo}</span>
          <span class="editor-diff-sign">${mark}</span>
          <code>${escapeHTML(row.text)}</code>
        </div>`;
      })
      .join("");
    els.body.innerHTML = `<div class="editor-diff-unified">${html}</div>`;
  }

  window.SpinDiff = {
    init,
    open,
    close,
    toggle,
    isOpen: () => state.open,
    syncButton,
    onFileChanged,
    onFileSaved,
    onEditorInput,
  };
})();
