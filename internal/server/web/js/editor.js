/**
 * editor.js — the code editor: opening and showing files, file previews, highlighting,
 * selections and quick edit, the editor's views and tabs, saving and autosave.
 * Moved from app.js; uses app.js globals at runtime.
 */
function setOpenFileLabel(relativePath) {
  if (!els.openFileLabel) return;
  if (!relativePath) {
    els.openFileLabel.textContent = "Select a file";
    els.openFileLabel.title = "Select a file";
    syncOpenFileIcon();
    return;
  }
  const full = currentProject ? `${currentProject} / ${relativePath}` : relativePath;
  els.openFileLabel.textContent = relativePath;
  els.openFileLabel.title = full;
  syncOpenFileIcon();
}

function syncOpenFileIcon() {
  const icon = els.openFileIcon;
  if (!icon) return;
  const panelIcons = {
    problems: "codicon-warning",
    output: "codicon-output",
    debug: "codicon-debug-console",
    terminal: "codicon-terminal",
    ports: "codicon-plug",
    memory: "codicon-book",
    usage: "codicon-graph",
  };
  let kind = "codicon-file";
  if (editorView === "plan") kind = "codicon-checklist";
  else if (editorView === "preview") kind = "codicon-open-preview";
  else if (editorView === "terminal") kind = panelIcons[activePanelTab] || "codicon-terminal";
  icon.className = `codicon ${kind}`;
}

function displayFileInEditor(relativePath, content) {
  currentFilePath = relativePath;
  setExplorerSelection("file", relativePath);
  currentFileContent = content;
  currentFileViewMode = "text";
  els.codeEditor.value = content;
  setOpenFileLabel(relativePath);
  els.editorEmpty.classList.add("hidden");
  addOrActivateTab(relativePath);
  setDirty(false);
  updateLineNumbers();
  updateSyntaxHighlight();
  updatePreviewAvailability();
  window.SpinDiff?.onFileChanged();
  updateEditorPanels();
  requestAnimationFrame(syncEditorLayers);
}

function fileExtension(path) {
  const base = String(path || "").split("/").pop() || "";
  const dot = base.lastIndexOf(".");
  if (dot <= 0) return "";
  return base.slice(dot + 1).toLowerCase();
}

const FILE_PREVIEW_KINDS = {
  image: new Set(["png", "jpg", "jpeg", "gif", "webp", "svg", "ico", "bmp", "avif"]),
  video: new Set(["mp4", "webm", "ogv", "mov"]),
  audio: new Set(["mp3", "wav", "ogg", "aac", "m4a", "flac"]),
  pdf: new Set(["pdf"]),
};

const TEXT_FILE_EXTENSIONS = new Set([
  "txt", "md", "markdown", "html", "htm", "css", "js", "mjs", "jsx", "ts", "tsx",
  "json", "xml", "yaml", "yml", "go", "py", "rb", "rs", "java", "c", "cpp", "h",
  "hpp", "cs", "php", "sql", "sh", "bash", "bat", "ps1", "env", "toml", "ini",
  "cfg", "conf", "log", "csv", "vue", "svelte", "scss", "sass", "less", "graphql",
  "lua", "swift", "kt", "r", "pl", "ex", "exs", "erl", "clj", "fs", "fsx", "dart",
  "zig", "v", "mod", "sum", "lock", "gitignore", "dockerignore", "editorconfig",
  "example", "sample", "template", "tpl", "local", "properties", "prettierrc",
  "eslintrc", "npmrc", "nvmrc", "tf", "hcl", "proto", "gradle", "cmake", "mk",
]);

const TEXT_FILE_BASENAMES = new Set([
  "dockerfile", "makefile", "license", "readme", "changelog", "procfile", "gemfile",
]);

// Extensions that are never text, so the editor shows the download card
// without asking the server.
const BINARY_FILE_EXTENSIONS = new Set([
  "zip", "gz", "tgz", "tar", "bz2", "xz", "7z", "rar", "jar", "war", "exe", "dll",
  "so", "dylib", "a", "o", "obj", "class", "pyc", "wasm", "bin", "dat", "db",
  "sqlite", "sqlite3", "dmg", "iso", "pkg", "deb", "rpm", "apk", "ipa", "woff",
  "woff2", "ttf", "otf", "eot", "psd", "ai", "sketch", "fig", "xls", "xlsx", "doc",
  "docx", "ppt", "pptx", "odt", "ods", "heic", "tif", "tiff", "mkv", "avi", "wmv",
]);

// Files with an extension we don't recognise that the server found to be text
// ("project/path"), so they open in the editor and save like any other.
const sniffedTextFiles = new Set();

/**
 * How the editor shows a file: "text", a preview kind, "binary" (a download
 * card), or "unknown" when only the file's content can tell (openFile asks the
 * server, which reports binary files).
 */
function getFileViewMode(path) {
  const ext = fileExtension(path);
  if (FILE_PREVIEW_KINDS.image.has(ext)) return "image";
  if (FILE_PREVIEW_KINDS.video.has(ext)) return "video";
  if (FILE_PREVIEW_KINDS.audio.has(ext)) return "audio";
  if (FILE_PREVIEW_KINDS.pdf.has(ext)) return "pdf";

  const base = String(path || "").split("/").pop()?.toLowerCase() || "";
  if (TEXT_FILE_BASENAMES.has(base) || TEXT_FILE_EXTENSIONS.has(ext)) {
    return "text";
  }
  if (!ext) return "text";
  if (currentProject && sniffedTextFiles.has(`${currentProject}/${path}`)) return "text";
  if (BINARY_FILE_EXTENSIONS.has(ext)) return "binary";
  return "unknown";
}

function isEditableTextFile(path) {
  return getFileViewMode(path) === "text";
}

function getRawFileUrl(project, path) {
  return `/api/project/raw?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}&path=${encodeURIComponent(path)}`;
}

function clearFilePreviewMedia() {
  if (els.filePreviewImage) {
    els.filePreviewImage.removeAttribute("src");
    els.filePreviewImage.classList.add("hidden");
  }
  if (els.filePreviewVideo) {
    els.filePreviewVideo.pause();
    els.filePreviewVideo.removeAttribute("src");
    els.filePreviewVideo.load();
    els.filePreviewVideo.classList.add("hidden");
  }
  if (els.filePreviewAudio) {
    els.filePreviewAudio.pause();
    els.filePreviewAudio.removeAttribute("src");
    els.filePreviewAudio.load();
    els.filePreviewAudio.classList.add("hidden");
  }
  if (els.filePreviewPdf) {
    els.filePreviewPdf.removeAttribute("src");
    els.filePreviewPdf.classList.add("hidden");
  }
  els.filePreviewFallback?.classList.add("hidden");
}

function displayFilePreview(relativePath, viewMode = getFileViewMode(relativePath)) {
  currentFilePath = relativePath;
  setExplorerSelection("file", relativePath);
  currentFileContent = "";
  currentFileViewMode = viewMode;
  els.codeEditor.value = "";
  setOpenFileLabel(relativePath);
  els.editorEmpty.classList.add("hidden");
  addOrActivateTab(relativePath);
  setDirty(false);

  clearFilePreviewMedia();

  const url = getRawFileUrl(currentProject, relativePath);
  const cacheBust = `${url}&_=${Date.now()}`;

  switch (viewMode) {
    case "image":
      if (els.filePreviewImage) {
        els.filePreviewImage.src = cacheBust;
        els.filePreviewImage.alt = relativePath.split("/").pop() || relativePath;
        els.filePreviewImage.classList.remove("hidden");
      }
      break;
    case "video":
      if (els.filePreviewVideo) {
        els.filePreviewVideo.src = cacheBust;
        els.filePreviewVideo.classList.remove("hidden");
      }
      break;
    case "audio":
      if (els.filePreviewAudio) {
        els.filePreviewAudio.src = cacheBust;
        els.filePreviewAudio.classList.remove("hidden");
      }
      break;
    case "pdf":
      if (els.filePreviewPdf) {
        els.filePreviewPdf.src = cacheBust;
        els.filePreviewPdf.classList.remove("hidden");
      }
      break;
    default:
      if (els.filePreviewFallback) {
        const fileName = relativePath.split("/").pop() || relativePath;
        if (els.filePreviewFallbackTitle) {
          els.filePreviewFallbackTitle.textContent = fileName;
        }
        if (els.filePreviewFallbackMessage) {
          els.filePreviewFallbackMessage.textContent =
            "This file can't be edited in the text editor. Open or download it instead.";
        }
        if (els.filePreviewOpenButton) {
          els.filePreviewOpenButton.onclick = () => {
            window.open(url, "_blank", "noopener,noreferrer");
          };
        }
        if (els.filePreviewDownloadLink) {
          els.filePreviewDownloadLink.href = url;
          els.filePreviewDownloadLink.download = fileName;
        }
        els.filePreviewFallback.classList.remove("hidden");
      }
      break;
  }

  updatePreviewAvailability();
  updateEditorPanels();
  updateSaveButtonState();
}

function updateEditorPanels() {
  const isLegacyTerminalTab = Boolean(currentFilePath && currentFilePath.startsWith("terminal://"));
  const isTerminal = editorView === "terminal" || isLegacyTerminalTab;
  const hasFile = Boolean(currentProject && currentFilePath) && !isLegacyTerminalTab;
  const inAppPreview = editorView === "preview" && Boolean(currentProject);
  const inPlan = editorView === "plan" && Boolean(activePlanContent || pendingPlanApproval?.content);
  const showText = hasFile && editorView === "editor" && currentFileViewMode === "text";
  const showDiff = showText && Boolean(window.SpinDiff?.isOpen?.());
  const showFilePreview = hasFile && editorView === "editor" && currentFileViewMode !== "text";

  els.planWorkspaceView?.classList.toggle("hidden", !inPlan);
  els.editorArea?.classList.toggle("hidden", !showText || showDiff);
  document.getElementById("editorDiffArea")?.classList.toggle("hidden", !showDiff);
  els.filePreviewArea?.classList.toggle("hidden", !showFilePreview);
  window.SpinDiff?.syncButton?.();
  els.terminalContainerView?.classList.toggle("hidden", !isTerminal);
  if (isTerminal) {
    void refreshMemory();
    void refreshUsage();
  }

  if (inPlan || isTerminal) {
    hidePreviewLoading();
    hidePreviewError();
  }

  const showEmpty = !hasFile && !isTerminal && !inPlan && !inAppPreview;
  if (showEmpty) {
    els.editorEmpty?.classList.remove("hidden");
  } else {
    els.editorEmpty?.classList.add("hidden");
  }

  if (!inAppPreview) {
    els.previewFrame?.classList.add("hidden");
    hidePreviewError();
  }
  syncPreviewToolbar(inAppPreview);
}

async function liveSyncProjectFiles(workspacePath, change, newContent = "") {
  // Internal agent memory must not steal the active project (".spinui/..." used
  // to parse as a project name and blank the explorer).
  if (isAgentMemoryPath(workspacePath)) return;

  const parsed = splitWorkspacePath(workspacePath);
  if (!parsed) return;

  const { project, filePath } = parsed;
  if (!project) return;

  markFileState(workspacePathFor(project, filePath), change);

  if (change === "deleted") {
    if (currentProject === project) {
      for (const tab of [...openTabs]) {
        if (tab === filePath || tab.startsWith(`${filePath}/`)) {
          await closeTab(tab);
        }
      }
    }
    delete projectTreeCache[project];
    await loadApps(currentProject || project);
    return;
  }

  if (currentProject !== project) {
    currentProject = project;
    localStorage.setItem(storage.activeProject, project);
    window.Start?.setProjectLabel?.(project);
  }
  expandedProjects.add(project);
  setProjectPill(project);
  updatePreviewAvailability();
  void refreshGitFileStatus();

  expandExplorerPath(project, filePath);
  await syncProjectListCounts();
  await refreshProjectTreeInExplorer(project, { preserveScroll: true, expandPath: filePath });

  const truncated = typeof newContent === "string" && newContent.endsWith("... (truncated)");
  const refreshOpenFile = currentProject === project && currentFilePath === filePath;

  if (refreshOpenFile) {
    if (newContent && !truncated && isEditableTextFile(filePath)) {
      displayFileInEditor(filePath, newContent);
    } else {
      await openFile(filePath, true);
    }
    await maybeRefreshPreview(project, filePath);
    return;
  }

  if (isIndexPath(filePath)) {
    if (newContent && !truncated) {
      displayFileInEditor(filePath, newContent);
    } else {
      await openFile(filePath, true);
    }
    setEditorView("preview", { previewSource: "auto" });
    return;
  }

  await maybeRefreshPreview(project, filePath);
}

async function openFileFromWorkspacePath(workspacePath) {
  const parsed = splitWorkspacePath(workspacePath);
  if (!parsed) return;
  const { project, filePath } = parsed;
  if (currentProject !== project) {
    currentProject = project;
    expandedProjects.add(project);
    setProjectPill(project);
    delete projectTreeCache[project];
    await refreshProjectTreeInExplorer(project, { preserveScroll: true });
  }
  setEditorView("editor");
  await openFile(filePath, true, { source: "activity_feed" });
}

async function openFile(path, force = false, { silent = false, source = "system" } = {}) {
  // Save the open file's edits before replacing it. A forced reload of the same
  // file (the agent just changed it) keeps the agent's version instead.
  if (isDirty && !(force && path === currentFilePath)) {
    const saved = await flushAutosave();
    if (!saved && !force && !(await confirmUnsavedChanges(currentFilePath))) {
      return false;
    }
  }

  if (path && path.startsWith("terminal://")) {
    openTerminalView();
    updateExplorerSelection();
    return true;
  }

  const viewMode = getFileViewMode(path);
  if (viewMode !== "text" && viewMode !== "unknown") {
    displayFilePreview(path, viewMode);
    if (source !== "system") {
    }
    updateExplorerSelection();
    return true;
  }

  try {
    const res = await fetch(
      `/api/project/file?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}&path=${encodeURIComponent(path)}&agent=${encodeURIComponent(currentAgentId)}`
    );
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Failed to open file");
    if (data.binary) {
      displayFilePreview(path, "binary");
      updateExplorerSelection();
      return true;
    }
    if (viewMode === "unknown") sniffedTextFiles.add(`${currentProject}/${path}`);

    displayFileInEditor(path, data.content || "");
    if (source !== "system") {
    }
    updateExplorerSelection();
    return true;
  } catch (error) {
    if (!silent) {
      addSystemNotice(error.message, "error");
    }
    return false;
  }
}

// toastMeta, toastContent, dismissToast, showToast, addSystemNotice, renderToastIcon  ->  extracted to /js/toast.js

// languageForPath, languageFromShebang, resolveHljsLanguage, ensureHljsLanguage,
// preloadCommonHljsLanguages  ->  extracted to /js/markdown.js

function renderPlainHighlight(code) {
  if (!els.codeHighlight) return;
  els.codeHighlight.textContent = code.endsWith("\n") ? code : `${code}\n`;
}

function applyHighlightedCode(code, lang) {
  if (!els.codeHighlight) return;
  try {
    if (window.hljs && lang) {
      els.codeHighlight.innerHTML =
        hljs.highlight(code, { language: lang, ignoreIllegals: true }).value + "\n";
    } else {
      renderPlainHighlight(code);
    }
  } catch {
    renderPlainHighlight(code);
  }
  syncEditorLayers();
}

function updateSyntaxHighlight() {
  if (!els.codeHighlight) return;
  const code = els.codeEditor?.value ?? "";
  const requested = languageForPath(currentFilePath || "", code);
  const token = ++syntaxHighlightToken;

  const immediate = resolveHljsLanguage(requested);
  if (immediate) {
    applyHighlightedCode(code, immediate);
    return;
  }
  if (!requested || requested === "plaintext" || !window.hljs) {
    renderPlainHighlight(code);
    syncEditorLayers();
    return;
  }

  // Show plain text immediately, then upgrade once the grammar loads.
  renderPlainHighlight(code);
  syncEditorLayers();
  void ensureHljsLanguage(requested).then((resolved) => {
    if (token !== syntaxHighlightToken) return;
    if (languageForPath(currentFilePath || "", els.codeEditor?.value ?? "") !== requested) return;
    if ((els.codeEditor?.value ?? "") !== code) return;
    applyHighlightedCode(code, resolved);
  });
}

function syncEditorLayers() {
  const ta = els.codeEditor;
  if (!ta) return;
  const pre = els.codeHighlight?.closest?.("pre.code-highlight") || els.codeHighlight?.parentElement;
  if (pre) {
    // Match the textarea content box (excludes its scrollbar) so glyphs line up.
    pre.style.transform = "";
    pre.style.width = `${ta.clientWidth}px`;
    pre.style.height = `${ta.clientHeight}px`;
    if (pre.scrollTop !== ta.scrollTop) pre.scrollTop = ta.scrollTop;
    if (pre.scrollLeft !== ta.scrollLeft) pre.scrollLeft = ta.scrollLeft;
  }
  if (els.lineNumbers && els.lineNumbers.scrollTop !== ta.scrollTop) {
    els.lineNumbers.scrollTop = ta.scrollTop;
  }
}

let editorSelectionState = null; // { start, end, text }
let editorCharWidthCache = 0;
let selectionUiRaf = 0;

function measureEditorCharWidth() {
  if (editorCharWidthCache) return editorCharWidthCache;
  const probe = document.createElement("span");
  probe.textContent = "MMMMMMMMMM";
  probe.style.cssText = "position:absolute;visibility:hidden;white-space:pre;font:400 13px/20px var(--font-mono),monospace";
  document.body.appendChild(probe);
  editorCharWidthCache = probe.getBoundingClientRect().width / 10 || 7.8;
  probe.remove();
  return editorCharWidthCache;
}

function getEditorSelection() {
  const ta = els.codeEditor;
  if (!ta) return null;
  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  if (start === end) return null;
  return {
    start,
    end,
    text: ta.value.slice(start, end),
  };
}

function lineColFromOffset(value, offset) {
  const before = String(value || "").slice(0, offset);
  const lines = before.split("\n");
  return { line: lines.length - 1, col: lines[lines.length - 1].length };
}

function hideEditorSelectionToolbar() {
  els.editorSelectionToolbar?.classList.add("hidden");
}

function hideEditorQuickEdit() {
  els.editorQuickEdit?.classList.add("hidden");
  if (els.editorQuickEditInput) els.editorQuickEditInput.value = "";
}

function positionEditorFloatingUi(anchorEnd = true) {
  const ta = els.codeEditor;
  const stack = ta?.closest(".editor-stack");
  if (!ta || !stack || !editorSelectionState) return { top: 12, left: 12 };

  const padding = 16;
  const lineHeight = 20;
  const ch = measureEditorCharWidth();
  const anchor = lineColFromOffset(ta.value, anchorEnd ? editorSelectionState.end : editorSelectionState.start);
  const top = padding + (anchor.line + 1) * lineHeight - ta.scrollTop + 6;
  const left = padding + anchor.col * ch - ta.scrollLeft;
  return {
    top: Math.max(8, Math.min(top, Math.max(8, ta.clientHeight - 52))),
    left: Math.max(8, Math.min(left, Math.max(8, ta.clientWidth - 300))),
  };
}

function showEditorSelectionToolbar() {
  const toolbar = els.editorSelectionToolbar;
  if (!toolbar || !editorSelectionState?.text?.trim()) {
    hideEditorSelectionToolbar();
    return;
  }
  if (!els.editorQuickEdit?.classList.contains("hidden")) return;

  const pos = positionEditorFloatingUi(true);
  toolbar.style.top = `${pos.top}px`;
  toolbar.style.left = `${pos.left}px`;
  toolbar.classList.remove("hidden");
}

function showEditorQuickEdit() {
  const panel = els.editorQuickEdit;
  if (!panel || !editorSelectionState?.text?.trim()) return;
  hideEditorSelectionToolbar();
  const pos = positionEditorFloatingUi(false);
  panel.style.top = `${Math.max(8, pos.top - 8)}px`;
  panel.style.left = `${Math.min(pos.left, Math.max(8, (els.codeEditor?.clientWidth || 400) - 420))}px`;
  panel.classList.remove("hidden");
  els.editorQuickEditInput?.focus();
}

function refreshEditorSelectionUi() {
  const sel = getEditorSelection();
  if (!sel || !String(sel.text).trim()) {
    editorSelectionState = null;
    hideEditorSelectionToolbar();
    if (document.activeElement !== els.editorQuickEditInput) {
      hideEditorQuickEdit();
    }
    return;
  }
  editorSelectionState = sel;
  if (els.editorQuickEdit && !els.editorQuickEdit.classList.contains("hidden")) {
    const pos = positionEditorFloatingUi(false);
    els.editorQuickEdit.style.top = `${Math.max(8, pos.top - 8)}px`;
    return;
  }
  showEditorSelectionToolbar();
}

function scheduleEditorSelectionUi() {
  if (selectionUiRaf) return;
  selectionUiRaf = requestAnimationFrame(() => {
    selectionUiRaf = 0;
    refreshEditorSelectionUi();
  });
}

function attachSelectionToChat({ path, text, startLine, endLine, language, source }) {
  const clipped = String(text || "").replace(/\n$/, "");
  if (!clipped.trim()) return false;
  const existing = attachedContext.findIndex(
    (item) =>
      item.type === "selection" &&
      item.path === path &&
      item.startLine === startLine &&
      item.endLine === endLine &&
      item.text === clipped
  );
  if (existing >= 0) {
    attachedContext.splice(existing, 1);
  }
  attachedContext.push({
    type: "selection",
    project: currentProject || "",
    path,
    startLine,
    endLine,
    text: clipped,
    language: language || "",
    source: source || "file",
  });
  renderImageChips();
  updateComposerSendState();
  setAgentPanelOpen(true);
  els.taskInput?.focus();
  showToast("Added selection to chat", "success", { duration: 1800 });
  return true;
}

function addEditorSelectionToChat() {
  const sel = editorSelectionState || getEditorSelection();
  if (!sel?.text?.trim()) return;
  const path = currentFilePath || "selection";
  const startMeta = lineColFromOffset(els.codeEditor.value, sel.start);
  const endMeta = lineColFromOffset(els.codeEditor.value, Math.max(sel.start, sel.end - 1));
  attachSelectionToChat({
    path,
    startLine: startMeta.line + 1,
    endLine: endMeta.line + 1,
    text: sel.text,
    language: languageForPath(path),
    source: "file",
  });
  hideEditorSelectionToolbar();
}

async function submitEditorQuickEdit() {
  const instruction = String(els.editorQuickEditInput?.value || "").trim();
  const sel = editorSelectionState || getEditorSelection();
  if (!instruction || !sel?.text?.trim()) return;
  if (!currentFilePath) {
    showToast("Open a file before quick-editing", "error");
    return;
  }
  if (isRunning) {
    showToast("Wait for the current agent run to finish", "error");
    return;
  }

  const startMeta = lineColFromOffset(els.codeEditor.value, sel.start);
  const endMeta = lineColFromOffset(els.codeEditor.value, Math.max(sel.start, sel.end - 1));
  const startLine = startMeta.line + 1;
  const endLine = endMeta.line + 1;
  const lang = languageForPath(currentFilePath);
  const fence = lang && lang !== "plaintext" ? lang : "";
  const prompt = `Edit the selected code in \`${currentFilePath}\` (lines ${startLine}-${endLine}).

Instruction: ${instruction}

Selected code:
\`\`\`${fence}
${sel.text.replace(/\n$/, "")}
\`\`\`

Apply the change directly in the file with your editing tools. Keep unrelated code unchanged.`;


  hideEditorQuickEdit();
  hideEditorSelectionToolbar();
  setAgentPanelOpen(true);
  await runTask(prompt);
}

function initEditorSelectionActions() {
  const ta = els.codeEditor;
  if (!ta) return;

  const onMaybeSelection = () => scheduleEditorSelectionUi();
  ta.addEventListener("select", onMaybeSelection);
  ta.addEventListener("keyup", onMaybeSelection);
  ta.addEventListener("mouseup", onMaybeSelection);
  ta.addEventListener("scroll", () => {
    if (editorSelectionState) scheduleEditorSelectionUi();
  });
  document.addEventListener("selectionchange", () => {
    if (document.activeElement === ta) scheduleEditorSelectionUi();
  });

  els.editorAddToChatBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    addEditorSelectionToChat();
  });
  els.editorQuickEditBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    showEditorQuickEdit();
  });
  els.editorSelectionToolbar?.addEventListener("mousedown", (event) => {
    // Keep the textarea selection while clicking toolbar actions.
    event.preventDefault();
  });
  els.editorQuickEditClose?.addEventListener("click", () => hideEditorQuickEdit());
  els.editorQuickEditSend?.addEventListener("click", () => void submitEditorQuickEdit());
  els.editorQuickEditInput?.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      hideEditorQuickEdit();
      return;
    }
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      void submitEditorQuickEdit();
    }
  });

  document.addEventListener("mousedown", (event) => {
    const t = event.target;
    if (
      t instanceof Element &&
      (t.closest("#editorSelectionToolbar") ||
        t.closest("#editorQuickEdit") ||
        t === ta)
    ) {
      return;
    }
    hideEditorSelectionToolbar();
    if (!(t instanceof Element && t.closest("#editorQuickEdit"))) {
      hideEditorQuickEdit();
    }
  });

  document.addEventListener("keydown", (event) => {
    if (!(event.ctrlKey || event.metaKey)) return;
    const key = event.key.toLowerCase();
    if (key === "l") {
      const editorSel = getEditorSelection() || editorSelectionState;
      const inEditor = document.activeElement === ta || editorSelectionState;
      if (inEditor && editorSel?.text?.trim()) {
        event.preventDefault();
        editorSelectionState = editorSel;
        addEditorSelectionToChat();
        return;
      }
      if (addPlanSelectionToChat() || addTerminalSelectionToChat()) {
        event.preventDefault();
      }
      return;
    }
    const inEditor = document.activeElement === ta || editorSelectionState;
    if (!inEditor) return;
    if (key === "k") {
      const sel = getEditorSelection() || editorSelectionState;
      if (!sel?.text?.trim()) return;
      event.preventDefault();
      editorSelectionState = sel;
      showEditorQuickEdit();
    }
  });
}

function resetEditorPanel() {
  editorView = "editor";
  currentFileViewMode = "text";
  els.editorEmpty.classList.remove("hidden");
  els.planWorkspaceView?.classList.add("hidden");
  els.editorArea.classList.add("hidden");
  clearFilePreviewMedia();
  els.filePreviewArea?.classList.add("hidden");
  els.previewFrame.classList.add("hidden");
  els.previewFrame.src = "about:blank";
  hidePreviewError();
  els.viewTabs.classList.add("hidden");
  els.openPreviewButton?.classList.add("hidden");
  els.editorTabButton.classList.add("active");
  els.previewTabButton.classList.remove("active");
  els.planTabButton?.classList.remove("active");
  els.terminalTabButton?.classList.remove("active");
  els.tabBar.classList.add("hidden");
  els.tabBar.innerHTML = "";
  setOpenFileLabel("");
  updateSaveButtonState();
}

function updateSaveButtonState() {
  if (!els.saveFileButton) return;
  const hasFile = Boolean(currentProject && currentFilePath);
  const canSave = hasFile && isEditableTextFile(currentFilePath);
  els.saveFileButton.disabled = !canSave;
  els.saveFileButton.classList.toggle("is-dirty", canSave && isDirty);
  els.saveFileButton.classList.toggle("is-ready", canSave && !isDirty);
}

function setEditorView(view, { previewSource = "candidate" } = {}) {
  editorView = view;
  const showEditor = view === "editor";
  const showPreview = view === "preview";
  const showPlan = view === "plan";
  const showTerminal = view === "terminal";
  els.editorTabButton.classList.toggle("active", showEditor);
  els.previewTabButton.classList.toggle("active", showPreview);
  els.planTabButton?.classList.toggle("active", showPlan);
  els.terminalTabButton?.classList.toggle("active", showTerminal);
  els.editorTabButton?.setAttribute("aria-selected", showEditor ? "true" : "false");
  els.previewTabButton?.setAttribute("aria-selected", showPreview ? "true" : "false");
  els.planTabButton?.setAttribute("aria-selected", showPlan ? "true" : "false");
  els.terminalTabButton?.setAttribute("aria-selected", showTerminal ? "true" : "false");
  updateEditorPanels();
  if (showEditor) {
    setOpenFileLabel(currentFilePath || "");
    hidePreviewError();
  } else if (showPlan) {
    setOpenFileLabel("Implementation plan");
    renderPlanWorkspace(activePlanContent || pendingPlanApproval?.content || "");
  } else if (showPreview) {
    refreshPreview({ source: previewSource });
  } else if (showTerminal) {
    openTerminalView({ focusOnly: true });
  }
  syncOpenFileIcon();
}

function setEditorViewFromCandidate(view) {
  const previousView = editorView;
  setEditorView(view);
  if (previousView !== view) {
  }
}

function addOrActivateTab(path) {
  if (!openTabs.includes(path)) {
    openTabs.push(path);
  }
  renderTabs();
}

async function closeTab(path) {
  const index = openTabs.indexOf(path);
  if (index < 0) return;

  if (path === currentFilePath && isDirty) {
    const saved = await flushAutosave();
    if (!saved && !(await confirmUnsavedChanges(path))) {
      return;
    }
  }

  openTabs.splice(index, 1);

  if (path === currentFilePath) {
    if (openTabs.length > 0) {
      const next = openTabs[Math.min(index, openTabs.length - 1)];
      const opened = await openFile(next, true);
      if (opened) {
        setEditorView("editor");
      }
    } else {
      currentFilePath = null;
      currentFileContent = "";
      currentFileViewMode = "text";
      isDirty = false;
      els.codeEditor.value = "";
      clearFilePreviewMedia();
      els.filePreviewArea?.classList.add("hidden");
      els.editorEmpty.classList.remove("hidden");
      els.editorArea.classList.add("hidden");
      els.tabBar.classList.add("hidden");
      setOpenFileLabel("");
      setDirty(false);
      renderTabs();
      renderExplorer({ preserveScroll: true });
    }
    return;
  }

  renderTabs();
}

function renderTabs() {
  if (openTabs.length === 0) {
    els.tabBar.classList.add("hidden");
    els.tabBar.innerHTML = "";
    return;
  }

  els.tabBar.classList.remove("hidden");
  els.tabBar.innerHTML = "";

  let activeTabElement = null;

  for (const path of openTabs) {
    if (path.startsWith("terminal://")) continue;
    const fileName = path.split("/").pop() || path;
    const isActive = path === currentFilePath;
    const tab = document.createElement("button");
    tab.type = "button";
    tab.className = `file-tab${isActive ? " active" : ""}${isActive && isDirty ? " dirty" : ""}`;
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-selected", String(isActive));
    tab.innerHTML = `
      <img class="tab-icon" src="${fileIconSrc(fileName)}" alt="" width="16" height="16" />
      <span class="tab-label">${escapeHTML(fileName)}</span>
      <span class="tab-dirty" aria-hidden="true"></span>
      <span class="tab-close codicon codicon-close" role="button" aria-label="Close ${escapeHTML(fileName)}"></span>
    `;

    tab.addEventListener("click", async () => {
      if (path !== currentFilePath) {
        const opened = await openFile(path, false, { source: "file_tab" });
        if (opened) {
          setEditorView("editor");
        }
      } else {
        setEditorView("editor");
      }
    });

    tab.querySelector(".tab-close").addEventListener("click", async (event) => {
      event.stopPropagation();
      await closeTab(path);
    });

    els.tabBar.appendChild(tab);

    if (isActive) {
      activeTabElement = tab;
    }
  }

  if (activeTabElement) {
    requestAnimationFrame(() => {
      const scroll = els.tabBar;
      const left = activeTabElement.offsetLeft - 4;
      const right = left + activeTabElement.offsetWidth + 8;
      if (left < scroll.scrollLeft) {
        scroll.scrollTo({ left, behavior: "smooth" });
      } else if (right > scroll.scrollLeft + scroll.clientWidth) {
        scroll.scrollTo({ left: right - scroll.clientWidth, behavior: "smooth" });
      }
    });
  }
}

// Autosave: the editor saves on its own shortly after typing stops, and at
// once before anything replaces the open file (another file or tab, another
// project or session, a restart, leaving the page). Ctrl/Cmd+S saves at once.
// The discard prompt is left only for a save that failed.
function scheduleAutosave() {
  clearTimeout(autosaveTimer);
  autosaveTimer = setTimeout(() => {
    autosaveTimer = 0;
    void saveCurrentFile();
  }, AUTOSAVE_DELAY_MS);
}

function cancelAutosave() {
  clearTimeout(autosaveTimer);
  autosaveTimer = 0;
}

/** Save pending edits now. Resolves true once nothing is left unsaved. */
async function flushAutosave() {
  cancelAutosave();
  if (saveInFlight) await saveInFlight;
  if (!isDirty) return true;
  return saveCurrentFile();
}

function showSaveFailed(path, message) {
  els.saveStatus.textContent = "Not saved";
  els.saveStatus.className = "save-status error";
  els.saveStatus.title = message;
  if (!saveFailed) {
    // Once per failure streak: autosave retries on the next edit or switch.
    showToast(`Couldn't save ${fileNameFromPath(path)}: ${message}`, "error");
  }
  saveFailed = true;
}

async function saveCurrentFile() {
  if (!currentProject || !currentFilePath || !isEditableTextFile(currentFilePath)) return true;
  cancelAutosave();
  // One save at a time; a later one picks up whatever was typed meanwhile.
  while (saveInFlight) await saveInFlight;
  if (!isDirty) return true;

  const project = currentProject;
  const path = currentFilePath;
  const content = els.codeEditor.value;
  const run = (async () => {
    try {
      const res = await fetch("/api/project/file", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId: currentSessionId,
          project,
          path,
          content,
          agentId: currentAgentId,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `Save failed (${res.status})`);

      saveFailed = false;
      els.saveStatus.title = "";
      if (currentProject === project && currentFilePath === path) {
        currentFileContent = content;
        setDirty(els.codeEditor.value !== content);
      }
      window.SpinDiff?.onFileSaved?.();
      void refreshGitFileStatus();
      void maybeRefreshPreview(project, path);
      return true;
    } catch (error) {
      showSaveFailed(path, error.message || "Save failed");
      return false;
    }
  })();
  saveInFlight = run;
  try {
    return await run;
  } finally {
    if (saveInFlight === run) saveInFlight = null;
  }
}

/** Last-chance save while the page goes away; a keepalive request outlives it. */
function saveOnLeave() {
  if (!isDirty || !currentProject || !currentFilePath || !isEditableTextFile(currentFilePath)) return;
  cancelAutosave();
  try {
    void fetch("/api/project/file", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      keepalive: true,
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        path: currentFilePath,
        content: els.codeEditor.value,
        agentId: currentAgentId,
      }),
    });
  } catch {
    /* too large for a keepalive request; the 0.8s autosave normally got there first */
  }
}

// setDirty records whether the editor holds edits that aren't on disk yet and
// schedules the autosave for them. The explorer's M/U/D badges come from git
// status alone (refreshGitFileStatus), so an unsaved edit doesn't mark a file,
// and an ignored file such as .env never gets a badge.
function setDirty(dirty) {
  isDirty = dirty;
  const hasFile = Boolean(currentProject && currentFilePath);
  if (hasFile && dirty) {
    scheduleAutosave();
  } else {
    cancelAutosave();
    if (!saveFailed) {
      els.saveStatus.textContent = "";
      els.saveStatus.className = "save-status hidden";
    }
  }
  updateSaveButtonState();
  renderTabs();
}

function updateLineNumbers() {
  const lines = els.codeEditor.value.split("\n").length || 1;
  els.lineNumbers.textContent = Array.from({ length: lines }, (_, i) => i + 1).join("\n");
}
