/**
 * explorer.js — the file explorer: the project tree, its rows, selection and badges, the
 * new file and folder dialog with its folder browser, and the right-click menu.
 * Moved from app.js; uses app.js globals at runtime.
 */
function preloadExplorerIcons() {
  for (const name of EXPLORER_ICON_PRELOAD) {
    const img = new Image();
    img.decoding = "async";
    img.src = `${ICON_BASE}/${name}.svg`;
  }
}

function renderExplorerError(message, retryFn) {
  els.explorerTree.innerHTML = `
    <div class="explorer-error">
      <span class="codicon codicon-error explorer-error-icon"></span>
      <div class="explorer-error-copy">
        <strong>Couldn't load files</strong>
        <span>${escapeHTML(message)}</span>
      </div>
      <button class="explorer-error-retry" type="button">Retry</button>
    </div>
  `;
  els.explorerTree.querySelector(".explorer-error-retry")?.addEventListener("click", retryFn);
}

function showExplorerLoading(message = "Opening project...") {
  if (!els.explorerTree) return;
  els.explorerTree.innerHTML = `
    <div class="explorer-loading" role="status" aria-live="polite">
      <span class="codicon codicon-loading explorer-loading-icon" aria-hidden="true"></span>
      <span class="explorer-loading-text">${escapeHTML(message)}</span>
    </div>
  `;
}

// Icon files are named in strings built at runtime, so a plain search for
// "file_type_go.svg" finds nothing; check this map before removing an icon.
function fileIconSrc(name, isDir = false, isOpen = false) {
  if (isDir) {
    return `${ICON_BASE}/${isOpen ? "folder_type_open" : "default_folder"}.svg`;
  }
  const ext = name.split(".").pop()?.toLowerCase() || "";
  const icons = {
    html: "file_type_html",
    htm: "file_type_html",
    css: "file_type_css",
    js: "file_type_js",
    mjs: "file_type_js",
    jsx: "file_type_reactjs",
    ts: "file_type_typescript",
    tsx: "file_type_reactts",
    json: "file_type_json",
    md: "file_type_markdown",
    go: "file_type_go",
    py: "file_type_python",
    svg: "file_type_svg",
    png: "file_type_image",
    jpg: "file_type_image",
    jpeg: "file_type_image",
    gif: "file_type_image",
    webp: "file_type_image",
    txt: "file_type_text",
    yml: "file_type_yaml",
    yaml: "file_type_yaml",
    env: "file_type_dotenv",
  };
  return `${ICON_BASE}/${icons[ext] || "default_file"}.svg`;
}

function applyDefaultFolderCollapse(projectName, tree) {
  for (const node of tree || []) {
    if (!node.isDir || node.path === ".") continue;
    const folderKey = `${projectName}:${node.path}`;
    if (seenFolders.has(folderKey)) continue;
    seenFolders.add(folderKey);
    collapsedFolders.add(folderKey);
  }
}

async function ensureProjectTree(projectName, { force = false } = {}) {
  if (!force && projectTreeCache[projectName]) {
    // Switching projects clears the folder state but keeps this cache, so
    // apply the default here too. Without it every folder rendered expanded.
    applyDefaultFolderCollapse(projectName, projectTreeCache[projectName]);
    return projectTreeCache[projectName];
  }
  const res = await fetch(
    `/api/project/tree?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(projectName)}`
  );
  const data = await res.json();
  const tree = data.tree || [];
  projectTreeCache[projectName] = tree;
  projectTreeSigs[projectName] = data.sig || "";
  applyDefaultFolderCollapse(projectName, tree);
  return tree;
}

// ── Files changed outside SpinUI ──────────────────────────────────────────

/** Each shown project's tree fingerprint, as /api/project/tree last gave it. */
const projectTreeSigs = {};
const EXPLORER_WATCH_EVERY_MS = 3000;
let explorerWatchBusy = false;
// A changed tree read while a name was being typed, still to be drawn.
let explorerRedrawDue = false;

/**
 * Show files another agent, a terminal or the person added, removed or
 * renamed, as VS Code does: every few seconds while SpinUI is on the screen,
 * and at once when its tab comes back. Folders stay open as they were, and
 * a name being typed for a new or renamed file is left alone. A file that
 * only changed inside gets its git badge when the tab comes back.
 */
function initExplorerWatch() {
  setInterval(() => void checkExplorerForOutsideChanges(), EXPLORER_WATCH_EVERY_MS);
  const onReturn = () => {
    if (document.visibilityState !== "visible") return;
    void checkExplorerForOutsideChanges();
    void refreshGitFileStatus();
  };
  document.addEventListener("visibilitychange", onReturn);
  window.addEventListener("focus", onReturn);
}

async function checkExplorerForOutsideChanges() {
  if (explorerWatchBusy || document.visibilityState !== "visible") return;
  if (inlineCreateState || inlineRenameState) return;
  const shown = Object.keys(projectTreeCache).filter((name) => expandedProjects.has(name) && projectTreeSigs[name]);
  if (!shown.length) return;
  explorerWatchBusy = true;
  try {
    let changed = explorerRedrawDue;
    for (const name of shown) {
      const sig = projectTreeSigs[name];
      const params = new URLSearchParams({ session: currentSessionId, project: name, since: sig });
      const res = await fetch(`/api/project/tree?${params}`);
      if (!res.ok) continue;
      const data = await res.json().catch(() => ({}));
      // Something SpinUI did meanwhile already read the tree again.
      if (data.unchanged || !Array.isArray(data.tree) || projectTreeSigs[name] !== sig) continue;
      projectTreeCache[name] = data.tree;
      projectTreeSigs[name] = data.sig || "";
      applyDefaultFolderCollapse(name, data.tree);
      changed = true;
    }
    if (!changed) return;
    // A name began being typed while the trees were read: draw them after.
    if (inlineCreateState || inlineRenameState) {
      explorerRedrawDue = true;
      return;
    }
    explorerRedrawDue = false;
    await renderExplorer({ preserveScroll: true });
    void refreshGitFileStatus();
    if (window.SourceControl?.active) void window.SourceControl.refresh();
  } catch {
    // SpinUI isn't answering; the connection strip says so.
  } finally {
    explorerWatchBusy = false;
  }
}

function saveExplorerScroll() {
  return els.explorerTree?.scrollTop || 0;
}

function restoreExplorerScroll(scrollTop) {
  if (els.explorerTree) {
    els.explorerTree.scrollTop = scrollTop;
  }
}

function expandExplorerPath(project, filePath) {
  if (!project || !filePath) return;
  expandedProjects.add(project);
  const parts = filePath.split("/");
  for (let i = 1; i < parts.length; i++) {
    const folderKey = `${project}:${parts.slice(0, i).join("/")}`;
    collapsedFolders.delete(folderKey);
    // Seen, so the default collapse doesn't close a folder revealed just now.
    seenFolders.add(folderKey);
  }
}

function setExplorerSelection(kind, path = "") {
  explorerSelection = { kind, path: path || "" };
  if (kind === "folder") {
    currentActiveFolderPath = path || "";
  } else if (kind === "project") {
    currentActiveFolderPath = "";
  } else if (kind === "file") {
    currentActiveFolderPath = path.includes("/")
      ? path.substring(0, path.lastIndexOf("/"))
      : "";
  }
}

function updateExplorerSelection() {
  const container = els.explorerTree;
  if (!container) return;
  container.querySelectorAll(".tree-item.selected").forEach((row) => row.classList.remove("selected"));
  
  if (!currentProject) return;

  const sel = explorerSelection;
  if (sel?.kind === "folder") {
    const folderRow = container.querySelector(
      `.tree-item.folder-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(sel.path)}"]`
    );
    if (folderRow) {
      folderRow.classList.add("selected");
      return;
    }
  }

  if (sel?.kind === "project") {
    const projectRow = container.querySelector(".tree-item.project-root");
    projectRow?.classList.add("selected");
    return;
  }

  const filePath = sel?.kind === "file" ? sel.path : currentFilePath;
  if (filePath) {
    const row = container.querySelector(
      `.tree-item.file-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(filePath)}"]`
    );
    if (row) {
      row.classList.add("selected");
      return;
    }
  }

  if (currentActiveFolderPath) {
    const folderRow = container.querySelector(
      `.tree-item.folder-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(currentActiveFolderPath)}"]`
    );
    if (folderRow) {
      folderRow.classList.add("selected");
      return;
    }
  }

  const projectRow = container.querySelector(".tree-item.project-root");
  projectRow?.classList.add("selected");
}

async function refreshProjectTreeInExplorer(project, { preserveScroll = true, expandPath = null } = {}) {
  if (expandPath) {
    expandExplorerPath(project, expandPath);
  }
  delete projectTreeCache[project];
  await ensureProjectTree(project, { force: true });
  await renderExplorer({ preserveScroll });
}

async function syncProjectListCounts() {
  try {
    const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
    const data = await res.json();
    projects = deduplicateProjects(data.projects || projects);
  } catch {
    /* keep existing list */
  }
}

// The name boxes as last drawn, to tell a redraw that opens or closes one
// from a redraw that would only take it away.
let nameBoxDrawn = { create: null, rename: null };

// While a new file's name, or a file's new name, is typed in the tree, a
// redraw from elsewhere (a git status read, the agent writing a file, a run
// ending) would take the box away with what was typed: when it went, its
// blur made a file of the half-typed name. That redraw is skipped; the draw
// that closes the box shows all that changed meanwhile.
function nameBeingTyped() {
  if (!inlineCreateState && !inlineRenameState) return false;
  if (nameBoxDrawn.create !== inlineCreateState || nameBoxDrawn.rename !== inlineRenameState) return false;
  return !!els.explorerTree?.querySelector(".inline-create-input, .inline-rename-input");
}

async function renderExplorer({ preserveScroll = false } = {}) {
  if (nameBeingTyped()) return;
  const renderId = ++explorerRenderId;
  recomputeDirtyFolders();
  projects = deduplicateProjects(projects);
  const scrollTop = preserveScroll ? saveExplorerScroll() : 0;
  const container = els.explorerTree;
  container.innerHTML = "";
  const filter = explorerFilterText.trim().toLowerCase();

  if (projects.length === 0) {
    container.innerHTML = `<div class="explorer-empty">Your project files will appear here.</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  // Heal a stale selection only when the saved name still exists. Never pick
  // an arbitrary project — that is how restart opened the wrong app.
  if (currentProject && !projects.some((p) => p.name === currentProject)) {
    const saved = localStorage.getItem(storage.activeProject);
    if (saved && projects.some((p) => p.name === saved)) {
      currentProject = saved;
      window.Start?.setProjectLabel?.(saved);
      expandedProjects.add(saved);
    } else {
      currentProject = null;
      localStorage.removeItem(storage.activeProject);
      window.Start?.setProjectLabel?.("");
    }
  }

  if (!currentProject) {
    container.innerHTML = `<div class="explorer-empty">No files match your filter.</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  const visibleProjects = projects.filter((project) => project.name === currentProject);

  if (visibleProjects.length === 0) {
    container.innerHTML = `<div class="explorer-empty">Project "${escapeHTML(currentProject)}" is not in this workspace</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  const expanded = visibleProjects.filter((project) => expandedProjects.has(project.name));
  await Promise.all(expanded.map((project) => ensureProjectTree(project.name)));

  if (renderId !== explorerRenderId) {
    return;
  }
  nameBoxDrawn = { create: inlineCreateState, rename: inlineRenameState };

  for (const project of visibleProjects) {
    const isActive = project.name === currentProject;
    const isExpanded = expandedProjects.has(project.name);
    appendProjectRow(container, project, isActive, isExpanded);

    if (isExpanded) {
      const tree = projectTreeCache[project.name] || [];
      const root = buildPathTreeFromNodes(tree);
      renderTreeNode(root, 1, container, project.name, filter);
    }
  }

  if (preserveScroll) {
    restoreExplorerScroll(scrollTop);
  }
  updateExplorerSelection();
}

function buildPathTreeFromNodes(tree) {
  const root = { name: "", children: new Map(), isDir: true, path: "" };
  for (const node of tree) {
    if (!node?.path || node.path === ".") continue;
    // Agent memory is implementation detail, not part of the user's project surface.
    if (isAgentMemoryPath(node.path)) continue;
    const parts = node.path.split("/");
    let current = root;
    let currentPath = "";
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      const isLast = i === parts.length - 1;
      const isDir = isLast ? Boolean(node.isDir) : true;
      if (!current.children.has(part)) {
        current.children.set(part, {
          name: part,
          path: currentPath,
          isDir,
          children: new Map(),
        });
      } else if (isLast && node.isDir) {
        current.children.get(part).isDir = true;
      }
      current = current.children.get(part);
    }
  }
  return root;
}

function focusProject(name, { expand = true } = {}) {
  if (expand) {
    expandedProjects = new Set([name]);
  }
}

function refreshExplorerTree() {
  projectTreeCache = {};
  void loadApps(currentProject);
}

function collapseExplorerFolders() {
  expandedProjects = new Set(currentProject ? [currentProject] : []);
  collapsedFolders = new Set();
  for (const [project, tree] of Object.entries(projectTreeCache)) {
    for (const node of tree) {
      if (node.isDir && node.path !== ".") {
        const folderKey = `${project}:${node.path}`;
        collapsedFolders.add(folderKey);
        seenFolders.add(folderKey);
      }
    }
  }
  renderExplorer({ preserveScroll: true });
}

function appendProjectRow(container, project, isActive, isExpanded) {
  const row = document.createElement("div");
  const highlightProject =
    isActive &&
    (explorerSelection?.kind === "project" ||
      (!explorerSelection && !currentFilePath && !currentActiveFolderPath));
  row.className = `tree-item project-root${highlightProject ? " selected" : ""}`;
  row.style.setProperty("--depth", "0");
  row.innerHTML = `
    <button class="tree-twistie" type="button" aria-label="Toggle project">
      <span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span>
    </button>
    <img class="tree-icon-img" src="${fileIconSrc(project.name, true, isExpanded)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_folder.svg'" />
    <span class="tree-name">${escapeHTML(project.name)}</span>
    ${project.external ? `<span class="tree-local-badge" title="${escapeHTML(project.localPath || "Opened from your computer")}">local</span>` : ""}
    <span class="tree-badge">${project.fileCount}</span>
    <div class="tree-actions explorer-root-actions">
      <button class="tree-action-btn new-file-btn" type="button" title="New File..." aria-label="New File">
        <span class="codicon codicon-new-file"></span>
      </button>
      <button class="tree-action-btn new-folder-btn" type="button" title="New Folder..." aria-label="New Folder">
        <span class="codicon codicon-new-folder"></span>
      </button>
      <button class="tree-action-btn refresh-btn" type="button" title="Refresh Explorer" aria-label="Refresh Explorer">
        <span class="codicon codicon-refresh"></span>
      </button>
      <button class="tree-action-btn collapse-btn" type="button" title="Collapse Folders in Explorer" aria-label="Collapse Folders in Explorer">
        <span class="codicon codicon-collapse-all"></span>
      </button>
    </div>
  `;

  row.querySelector(".tree-twistie").addEventListener("click", async (event) => {
    event.stopPropagation();
    if (expandedProjects.has(project.name)) {
      expandedProjects.delete(project.name);
      await renderExplorer({ preserveScroll: true });
      return;
    }
    focusProject(project.name);
    await selectProjectByName(project.name, true);
  });

  row.addEventListener("click", async () => {
    focusProject(project.name);
    await selectProjectByName(project.name, true);
  });

  row.querySelector(".new-file-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    void promptNewFile();
  });

  row.querySelector(".new-folder-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    void promptNewFolder();
  });

  row.querySelector(".refresh-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    refreshExplorerTree();
  });

  row.querySelector(".collapse-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    collapseExplorerFolders();
  });


  row.addEventListener("contextmenu", (event) => {
    event.preventDefault();
    event.stopPropagation();
    showExplorerContextMenu(event, { path: "" }, project.name, true);
  });

  container.appendChild(row);
}

function matchesFilter(name, filter) {
  if (!filter) return true;
  return name.toLowerCase().includes(filter);
}

function renderTreeNode(node, depth, container, projectName, filter) {
  if (inlineCreateState && inlineCreateState.parentPath === node.path) {
    const isDir = inlineCreateState.type === "folder";
    const row = document.createElement("div");
    row.className = `tree-item inline-create-item${isDir ? " folder-item" : " file-item"}`;
    row.style.setProperty("--depth", String(depth));
    
    const iconSrc = fileIconSrc(isDir ? "folder" : "file", isDir, false);
    
    row.innerHTML = `
      ${isDir ? `<button class="tree-twistie hidden" type="button"><span class="codicon codicon-chevron-right"></span></button>` : `<span class="tree-twistie hidden"></span>`}
      <img class="tree-icon-img" src="${iconSrc}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/${isDir ? "default_folder.svg" : "default_file.svg"}'" />
      <input type="text" class="inline-create-input" placeholder="${isDir ? "Folder name" : "File name"}" />
    `;
    
    const input = row.querySelector(".inline-create-input");
    
    const commit = async () => {
      const name = input.value.trim();
      if (!name) {
        cancel();
        return;
      }
      
      const fullPath = inlineCreateState.parentPath ? `${inlineCreateState.parentPath}/${name}` : name;
      const normalizedPath = normalizeRelativeProjectPath(fullPath);
      
      if (!normalizedPath) {
        cancel();
        return;
      }
      
      inlineCreateState = null;
      
      if (isDir) {
        try {
          const res = await fetch("/api/project/mkdir", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              sessionId: currentSessionId,
              project: currentProject,
              path: normalizedPath,
            }),
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || "Could not create folder");

          await syncProjectListCounts();
          await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true, expandPath: normalizedPath });
          showToast(`Created folder ${normalizedPath}`, "success", { duration: 2000 });
        } catch (error) {
          showToast(error.message, "error");
        }
      } else {
        try {
          const res = await fetch("/api/project/file", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              sessionId: currentSessionId,
              project: currentProject,
              path: normalizedPath,
              content: "",
            }),
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || "Could not create file");

          await syncProjectListCounts();
          await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true, expandPath: normalizedPath });
          await openFile(normalizedPath, true, { source: "created_file" });
          showToast(`Created ${normalizedPath}`, "success", { duration: 2000 });
        } catch (error) {
          showToast(error.message, "error");
        }
      }
    };
    
    const cancel = () => {
      inlineCreateState = null;
      renderExplorer({ preserveScroll: true });
    };
    
    input.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        commit();
      } else if (event.key === "Escape") {
        event.preventDefault();
        cancel();
      }
    });
    
    input.addEventListener("blur", () => {
      setTimeout(() => {
        if (inlineCreateState) {
          commit();
        }
      }, 150);
    });
    
    container.appendChild(row);
    
    setTimeout(() => {
      input.focus();
      input.select();
    }, 50);
  }

  const entries = [...node.children.values()].sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
    return a.name.localeCompare(b.name);
  });

  for (const entry of entries) {
    const isDir = entry.isDir;
    const folderKey = `${projectName}:${entry.path}`;
    const isExpanded = isDir && !collapsedFolders.has(folderKey);
    const isSelected = (() => {
      if (projectName !== currentProject) return false;
      if (explorerSelection?.kind === "folder") {
        return isDir && entry.path === explorerSelection.path;
      }
      if (explorerSelection?.kind === "file") {
        return !isDir && entry.path === explorerSelection.path;
      }
      if (explorerSelection?.kind === "project") return false;
      if (currentFilePath) {
        return !isDir && entry.path === currentFilePath;
      }
      return isDir && entry.path === currentActiveFolderPath;
    })();

    if (!isDir && filter && !matchesFilter(entry.name, filter) && !matchesFilter(entry.path, filter)) {
      continue;
    }

    if (isDir && filter) {
      const hasMatch = hasMatchingDescendant(entry, filter);
      if (!hasMatch) continue;
    }

    const row = document.createElement("div");
    row.className = `tree-item${isDir ? " folder-item" : " file-item"}${isSelected ? " selected" : ""}`;
    row.style.setProperty("--depth", String(depth));
    row.dataset.project = projectName;
    row.dataset.path = entry.path;

    const state = !isDir ? fileStates[`${projectName}/${entry.path}`] : null;
    const stateBadge = state ? `<span class="tree-status-badge status-${state.toLowerCase()}">${state}</span>` : "";
    // Folders carry a dot when something beneath them changed, so collapsing a
    // branch never hides the fact that it holds edits.
    const folderDot =
      isDir && dirtyFolderPaths.has(`${projectName}/${entry.path}`)
        ? `<span class="tree-folder-dot" title="Contains changed files"></span>`
        : "";

    const isBeingRenamed = inlineRenameState && inlineRenameState.project === projectName && inlineRenameState.path === entry.path;

    if (isBeingRenamed) {
      row.innerHTML = `
        ${isDir ? `<button class="tree-twistie" type="button"><span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span></button>` : `<span class="tree-twistie hidden"></span>`}
        <img class="tree-icon-img" src="${fileIconSrc(entry.name, isDir, isExpanded)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_file.svg'" />
        <input type="text" class="inline-rename-input" value="${escapeHTML(entry.name)}" style="
          background: var(--bg-editor, #1e1e1e);
          color: var(--fg-default, #cccccc);
          border: 1px solid var(--border-accent, #555);
          border-radius: 4px;
          padding: 2px 6px;
          font-family: inherit;
          font-size: 13px;
          outline: none;
          width: calc(100% - 32px);
          margin-left: 4px;
        " />
      `;

      const input = row.querySelector(".inline-rename-input");
      
      const commit = async () => {
        const newName = input.value.trim();
        if (!newName || newName === entry.name) {
          cancel();
          return;
        }
        
        inlineRenameState = null;
        try {
          const res = await fetch('/api/project/file/rename', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ sessionId: currentSessionId, project: projectName, path: entry.path, newName })
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || 'Rename failed');
          const lastSlash = entry.path.lastIndexOf('/');
          let newPath = '';
          if (lastSlash >= 0) {
            newPath = entry.path.substring(0, lastSlash) + '/' + newName;
          } else {
            newPath = newName;
          }

          let tabsChanged = false;
          
          if (isDir) {
            const prefix = entry.path + '/';
            const newPrefix = newPath + '/';
            
            for (let i = 0; i < openTabs.length; i++) {
              if (openTabs[i].startsWith(prefix)) {
                openTabs[i] = newPrefix + openTabs[i].substring(prefix.length);
                tabsChanged = true;
              }
            }
            if (currentFilePath && currentFilePath.startsWith(prefix)) {
              currentFilePath = newPrefix + currentFilePath.substring(prefix.length);
              tabsChanged = true;
            }
          } else {
            const tabIndex = openTabs.indexOf(entry.path);
            if (tabIndex !== -1) {
              openTabs[tabIndex] = newPath;
              tabsChanged = true;
            }
            if (currentFilePath === entry.path) {
              currentFilePath = newPath;
              tabsChanged = true;
            }
          }
          
          if (tabsChanged) {
            renderTabs();
          }
          await refreshProjectTreeInExplorer(projectName, { preserveScroll: true, expandPath: newPath });
        } catch(e) {
          showToast(e.message, 'error');
          await refreshProjectTreeInExplorer(projectName, { preserveScroll: true });
        }
      };
      
      const cancel = () => {
        inlineRenameState = null;
        renderExplorer({ preserveScroll: true });
      };
      
      input.addEventListener("keydown", (event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          commit();
        } else if (event.key === "Escape") {
          event.preventDefault();
          cancel();
        }
      });
      
      input.addEventListener("blur", () => {
        setTimeout(() => {
          if (inlineRenameState) {
            commit();
          }
        }, 150);
      });

      container.appendChild(row);

      setTimeout(() => {
        input.focus();
        const dotIndex = entry.name.lastIndexOf('.');
        if (dotIndex > 0) {
          input.setSelectionRange(0, dotIndex);
        } else {
          input.select();
        }
      }, 50);

      if (isDir && isExpanded) {
        renderTreeNode(entry, depth + 1, container, projectName, filter);
      }
      
      continue;
    }

    row.innerHTML = `
      ${isDir ? `<button class="tree-twistie" type="button"><span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span></button>` : `<span class="tree-twistie hidden"></span>`}
      <img class="tree-icon-img" src="${fileIconSrc(entry.name, isDir, isExpanded)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_file.svg'" />
      <span class="tree-name">${escapeHTML(entry.name)}</span>
      ${stateBadge}${folderDot}
    `;

    if (isDir) {
      row.querySelector(".tree-twistie").addEventListener("click", (event) => {
        event.stopPropagation();
        if (collapsedFolders.has(folderKey)) {
          collapsedFolders.delete(folderKey);
        } else {
          collapsedFolders.add(folderKey);
        }
        renderExplorer({ preserveScroll: true });
      });

      row.addEventListener("click", () => {
        setExplorerSelection("folder", entry.path);
        if (collapsedFolders.has(folderKey)) {
          collapsedFolders.delete(folderKey);
        } else {
          collapsedFolders.add(folderKey);
        }
        renderExplorer({ preserveScroll: true });
      });
    } else {
      row.addEventListener("click", async () => {
        setExplorerSelection("file", entry.path);
        if (currentProject !== projectName) {
          await selectProjectByName(projectName, false);
        }

        const opened = await openFile(entry.path, false, { source: "explorer" });
        if (opened) {
          setEditorView("editor");
        } else {
          updateExplorerSelection();
        }
      });
    }

    row.addEventListener("contextmenu", (event) => {
      event.preventDefault();
      event.stopPropagation();
      showExplorerContextMenu(event, entry, projectName, isDir);
    });

    container.appendChild(row);

    if (isDir && isExpanded) {
      renderTreeNode(entry, depth + 1, container, projectName, filter);
    }
  }
}

function hasMatchingDescendant(node, filter) {
  for (const child of node.children.values()) {
    if (child.isDir) {
      if (hasMatchingDescendant(child, filter)) return true;
    } else if (matchesFilter(child.name, filter) || matchesFilter(child.path, filter)) {
      return true;
    }
  }
  return false;
}

async function loadProjectTree(projectName) {
  try {
    const tree = await ensureProjectTree(projectName);
    await renderExplorer();

    const files = tree.filter((node) => !node.isDir && node.path !== "." && !isAgentMemoryPath(node.path));
    const preferred = firstFileToOpen(files);
    if (preferred && !currentFilePath) {
      void openFile(preferred.path, true);
    }
  } catch (error) {
    console.error(error);
    markServerUnreachable();
    renderExplorerError(error.message || "Could not load project files", () => loadProjectTree(projectName));
  }
}

// The app's own page in frameworks without an index.html: Next.js, Nuxt,
// SvelteKit, Astro, Remix, and a Vite or CRA app's root component.
const FIRST_FILE_PAGES = [
  /^(src\/)?app\/page\.[jt]sx?$/,
  /^(src\/)?pages\/index\.(astro|[jt]sx?|vue|md)$/,
  /^(app\/)?app\.vue$/,
  /^src\/routes\/\+page\.svelte$/,
  /^app\/(root|routes\/_index)\.[jt]sx?$/,
  /^src\/App\.([jt]sx?|vue|svelte)$/,
];

/**
 * The file opening a folder shows: its index.html, else the app's own page,
 * its README, a main file, or package.json. Never a file in a hidden folder
 * or a hidden file, such as a framework's generated .svelte-kit or a .env
 * with keys in it, unless there is nothing else.
 */
function firstFileToOpen(files) {
  const shown = files.filter((f) => !f.path.split("/").some((part) => part.startsWith(".")));
  const named = (re) => shown.find((f) => re.test(f.path));
  return (
    shown.find((f) => f.path === "index.html") ||
    named(/(^|\/)index\.html$/) ||
    FIRST_FILE_PAGES.map(named).find(Boolean) ||
    named(/^readme\.md$/i) ||
    named(/^(main\.(go|py|rs)|app\.py|server\.[jt]s|index\.[jt]s)$/) ||
    named(/^package\.json$/) ||
    shown[0] ||
    files[0]
  );
}

function buildPathTree(paths) {
  const root = { name: "", children: new Map(), isDir: true, path: "" };
  for (const fullPath of paths) {
    const parts = fullPath.split("/");
    let node = root;
    let currentPath = "";
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      const isFile = i === parts.length - 1;
      if (!node.children.has(part)) {
        node.children.set(part, {
          name: part,
          path: currentPath,
          isDir: !isFile,
          children: new Map(),
        });
      }
      node = node.children.get(part);
    }
  }
  return root;
}

// markFileState is told that a file was written or deleted. The M/U/D badges
// come from git alone: guessing one here put an M on files git ignores, such
// as .env, and the guess stayed whenever git's answer didn't arrive.
function markFileState(workspacePath, change) {
  if (!workspacePath) return;
  void refreshGitFileStatus();
  // New and deleted files change the tree itself, not only a badge.
  if (change === "created" || change === "deleted") {
    window.explorerNeedsRefresh = true;
  }
}

/**
 * Workspace paths of folders holding a changed file somewhere beneath them.
 *
 * Keyed the same way as fileStates ("project/rel/path"), so a folder row can
 * check membership directly. Rebuilt whenever fileStates changes — it is a walk
 * over the changed files only, not the tree.
 */
let dirtyFolderPaths = new Set();

function recomputeDirtyFolders() {
  dirtyFolderPaths = new Set();
  for (const [key, state] of Object.entries(fileStates)) {
    if (!state) continue;
    const parts = key.split("/");
    // Walk up from the file's own folder to the project root, marking each
    // ancestor so the change stays visible however deeply the tree is collapsed.
    for (let i = parts.length - 1; i > 1; i--) {
      dirtyFolderPaths.add(parts.slice(0, i).join("/"));
    }
  }
}

/** Sync folder dots against the current fileStates without a full re-render. */
function updateExplorerFolderDots() {
  if (!els.explorerTree) return;
  recomputeDirtyFolders();
  els.explorerTree.querySelectorAll(".tree-item.folder-item").forEach((row) => {
    const key = `${row.dataset.project}/${row.dataset.path}`;
    const shouldShow = dirtyFolderPaths.has(key);
    const dot = row.querySelector(".tree-folder-dot");
    if (shouldShow && !dot) {
      const marker = document.createElement("span");
      marker.className = "tree-folder-dot";
      marker.title = "Contains changed files";
      row.appendChild(marker);
    } else if (!shouldShow && dot) {
      dot.remove();
    }
  });
}

function updateExplorerFileBadge(projectName, filePath) {
  const key = workspacePathFor(projectName, filePath);
  const state = fileStates[key];
  if (!els.explorerTree) return;

  const row = els.explorerTree.querySelector(
    `.tree-item.file-item[data-project="${CSS.escape(projectName)}"][data-path="${CSS.escape(filePath)}"]`
  );

  // The file's own row may be scrolled out of an unexpanded branch, but its
  // ancestors still have to pick the change up.
  if (row) {
    let badge = row.querySelector(".tree-status-badge");
    if (!state) {
      badge?.remove();
    } else {
      if (!badge) {
        badge = document.createElement("span");
        row.appendChild(badge);
      }
      badge.className = `tree-status-badge status-${state.toLowerCase()}`;
      badge.textContent = state;
    }
  }

  updateExplorerFolderDots();
}

async function fetchTree() {
  if (!currentProject) return [];
  return ensureProjectTree(currentProject);
}

function normalizeRelativeProjectPath(raw) {
  return String(raw || "")
    .trim()
    .replace(/\\/g, "/")
    .replace(/^\/+/, "")
    .replace(/\/+$/, "");
}

function requireActiveProject() {
  if (!currentProject) {
    showToast("Select or import a project first", "error");
    return false;
  }
  return true;
}

let promptDialogResolver = null;

function initPromptDialog() {
  els.promptForm?.addEventListener("submit", (event) => {
    event.preventDefault();
    const multiline = !els.promptTextarea?.classList.contains("hidden");
    const field = multiline ? els.promptTextarea : els.promptInput;
    const value = String(field?.value || "").trim();
    if (!value) {
      field?.classList.add("is-invalid");
      field?.focus();
      return;
    }
    closePromptDialog(value);
  });

  const cancel = () => closePromptDialog(null);
  els.promptCancelButton?.addEventListener("click", cancel);
  els.promptCloseButton?.addEventListener("click", cancel);
  els.promptDialog?.addEventListener("cancel", (event) => {
    event.preventDefault();
    cancel();
  });
  els.promptInput?.addEventListener("input", () => els.promptInput?.classList.remove("is-invalid"));
  els.promptTextarea?.addEventListener("input", () => els.promptTextarea?.classList.remove("is-invalid"));

  els.promptToggleBrowserButton?.addEventListener("click", () => {
    if (promptBrowserState.active) {
      hidePromptBrowser();
    } else {
      showPromptBrowser();
    }
  });

  // Folder browser navigation (Open folder dialog).
  els.promptBrowseUp?.addEventListener("click", () => {
    if (promptBrowserState.loading) return;
    void loadPromptBrowser(promptBrowserState.parent || "");
  });
  els.promptBrowseHome?.addEventListener("click", () => {
    if (promptBrowserState.loading) return;
    if (promptBrowserState.home) {
      void loadPromptBrowser(promptBrowserState.home);
    } else {
      void loadPromptBrowser("");
    }
  });
  els.promptBrowseSearch?.addEventListener("input", (e) => {
    const term = e.target.value.toLowerCase();
    const rows = els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [];
    let visibleCount = 0;
    for (const row of rows) {
      const name = row.querySelector(".prompt-browser-row-name")?.textContent.toLowerCase() || "";
      if (name.includes(term)) {
        row.style.display = "";
        visibleCount++;
      } else {
        row.style.display = "none";
      }
    }
    const total = promptBrowserState.entries.length;
    setPromptBrowserHint(
      promptBrowserState.current === "" 
        ? "Pick a drive, then browse into it."
        : `Showing ${visibleCount} of ${total} folder${total === 1 ? "" : "s"}`
    );
  });

  els.promptBrowseSearch?.addEventListener("keydown", (event) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
      if (rows.length > 0) rows[0].focus();
    } else if (event.key === "Enter") {
      event.preventDefault();
      const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
      if (rows.length > 0) {
        navigatePromptBrowser(rows[0].dataset.path);
      }
    }
  });

  els.promptBrowseList?.addEventListener("keydown", (event) => {
    const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
    if (rows.length === 0) return;
    const idx = rows.indexOf(document.activeElement);
    if (event.key === "ArrowDown") {
      event.preventDefault();
      rows[(idx + 1) % rows.length].focus();
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      rows[(idx - 1 + rows.length) % rows.length].focus();
    }
    // Enter is handled by each row's own keydown (navigates into the folder).
  });
}

function closePromptDialog(result) {
  els.promptDialog?.close();
  els.promptInput?.classList.remove("is-invalid");
  els.promptTextarea?.classList.remove("is-invalid");
  hidePromptBrowser();
  if (promptDialogResolver) {
    promptDialogResolver(result);
    promptDialogResolver = null;
  }
}

function showPromptDialog({
  title,
  subtitle = "",
  label = "Path",
  placeholder = "",
  defaultValue = "",
  confirmLabel = "Create",
  iconClass = "codicon-new-file",
  multiline = false,
  browser = false,
} = {}) {
  return new Promise((resolve) => {
    if (!els.promptDialog) {
      resolve(null);
      return;
    }

    promptDialogResolver = resolve;
    if (els.promptTitle) els.promptTitle.textContent = title;
    if (els.promptSubtitle) {
      els.promptSubtitle.textContent = subtitle;
      els.promptSubtitle.style.display = subtitle ? "" : "none";
    }
    if (els.promptLabel) els.promptLabel.textContent = label;
    if (els.promptConfirmButton) els.promptConfirmButton.textContent = confirmLabel;
    if (els.promptIcon) {
      els.promptIcon.innerHTML = `<span class="codicon ${iconClass}"></span>`;
    }

    const useTextarea = Boolean(multiline);
    els.promptInput?.classList.toggle("hidden", useTextarea);
    els.promptTextarea?.classList.toggle("hidden", !useTextarea);

    const field = useTextarea ? els.promptTextarea : els.promptInput;
    if (field) {
      field.placeholder = placeholder;
      field.value = defaultValue;
      field.classList.remove("is-invalid");
    }

    // Optional host-filesystem folder browser (Open folder dialog only).
    // Use the .hidden class ... .material-button sets display and overrides [hidden].
    if (els.promptToggleBrowserButton) {
      els.promptToggleBrowserButton.hidden = !browser;
      els.promptToggleBrowserButton.classList.toggle("hidden", !browser);
    }
    hidePromptBrowser();

    els.promptDialog.showModal();
    requestAnimationFrame(() => {
      field?.focus();
      if (!useTextarea && field?.setSelectionRange) {
        field.setSelectionRange(field.value.length, field.value.length);
      }
    });
  });
}

// ?? Prompt dialog: host filesystem browser ????????????????????
// Lets the user navigate the machine's folders and select a directory to
// open. The chosen folder path is written into the prompt input; the dialog
// submit flow (validation + /api/project/open) is untouched.

const promptBrowserState = {
  active: false,
  current: "",
  parent: "",
  home: "",
  entries: [],
  selected: null,
  requestId: 0,
  loading: false,
};

async function loadPromptBrowser(path) {
  const requestId = ++promptBrowserState.requestId;
  promptBrowserState.loading = true;
  setPromptBrowserBusy(true);
  setPromptBrowserHint("Loading…");

  try {
    const url = "/api/fs/list?path=" + encodeURIComponent(path || "");
    const res = await fetch(url);
    const data = await res.json();
    if (requestId !== promptBrowserState.requestId) return; // stale response
    if (!res.ok || !data.ok) {
      throw new Error(data.error || "Could not read folder");
    }

    promptBrowserState.current = data.path || "";
    promptBrowserState.parent = data.parent || "";
    promptBrowserState.home = data.home || "";
    promptBrowserState.entries = data.entries || [];
    promptBrowserState.selected = null;
    if (els.promptBrowseSearch) els.promptBrowseSearch.value = "";
    renderPromptBrowser();
    setPromptBrowserBusy(false);

    // Keep the path input in sync with the browsed location.
    if (els.promptInput) {
      els.promptInput.value = promptBrowserState.current || "";
      els.promptInput.classList.remove("is-invalid");
    }
    if (els.promptBrowseUp) {
      els.promptBrowseUp.disabled = !data.parent;
    }
    setPromptBrowserHint(
      data.isRoot
        ? "Pick a drive, then browse into it."
        : `Showing ${promptBrowserState.entries.length} folder${promptBrowserState.entries.length === 1 ? "" : "s"}`
    );
  } catch (err) {
    if (requestId !== promptBrowserState.requestId) return;
    promptBrowserState.loading = false;
    setPromptBrowserBusy(false);
    setPromptBrowserHint("");
    renderPromptBrowserError(err.message);
  }
}

function renderPromptBrowser() {
  if (!els.promptBrowseList) return;
  els.promptBrowseList.innerHTML = "";
  els.promptBrowseList.classList.remove("is-error", "is-empty");

  if (promptBrowserState.entries.length === 0) {
    els.promptBrowseList.classList.add("is-empty");
    const empty = document.createElement("div");
    empty.className = "prompt-browser-empty";
    empty.textContent = "No folders here";
    els.promptBrowseList.append(empty);
    renderPromptBrowserCrumbs();
    return;
  }

  for (const entry of promptBrowserState.entries) {
    const row = document.createElement("div");
    row.className = "prompt-browser-row";
    row.setAttribute("role", "option");
    row.dataset.path = entry.path;
    row.tabIndex = -1;

    const icon = document.createElement("span");
    icon.className = "codicon codicon-folder";
    icon.setAttribute("aria-hidden", "true");
    const name = document.createElement("span");
    name.className = "prompt-browser-row-name";
    name.textContent = entry.name;
    name.title = entry.path;

    row.append(icon, name);
    row.addEventListener("click", () => selectPromptBrowserRow(row, entry));
    row.addEventListener("dblclick", () => navigatePromptBrowser(entry.path));
    row.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        navigatePromptBrowser(entry.path);
      }
    });
    els.promptBrowseList.append(row);
  }
  renderPromptBrowserCrumbs();
}

function renderPromptBrowserCrumbs() {
  if (!els.promptBrowseCrumbs) return;
  els.promptBrowseCrumbs.innerHTML = "";

  if (!promptBrowserState.current) {
    const root = document.createElement("button");
    root.type = "button";
    root.className = "prompt-browser-crumb is-current";
    root.textContent = "This PC";
    root.disabled = true;
    els.promptBrowseCrumbs.append(root);
    return;
  }

  // Split "C:\Users\you\app" into ["C:", "Users", "you", "app"].
  const parts = promptBrowserState.current
    .replace(/\\/g, "/")
    .replace(/^\/+/, "")
    .split("/")
    .filter(Boolean);

  const rootCrumb = document.createElement("button");
  rootCrumb.type = "button";
  rootCrumb.className = "prompt-browser-crumb";
  rootCrumb.textContent = parts[0] && /^[A-Za-z]:$/.test(parts[0]) ? parts[0] : "This PC";
  rootCrumb.title = "Go to volume roots";
  rootCrumb.addEventListener("click", () => navigatePromptBrowser(""));
  els.promptBrowseCrumbs.append(rootCrumb);

  let acc = "";
  for (let i = 1; i < parts.length; i++) {
    acc = acc ? `${acc}/${parts[i]}` : parts[i];
    const full = /^[A-Za-z]:$/.test(parts[0])
      ? `${parts[0]}\\${acc.replace(/\//g, "\\")}`
      : `/${acc}`;
    const crumb = document.createElement("button");
    crumb.type = "button";
    crumb.className = "prompt-browser-crumb" + (i === parts.length - 1 ? " is-current" : "");
    crumb.textContent = parts[i];
    crumb.title = full;
    const isLast = i === parts.length - 1;
    crumb.disabled = isLast;
    if (!isLast) {
      crumb.addEventListener("click", () => navigatePromptBrowser(full));
    }
    els.promptBrowseCrumbs.append(crumb);
  }
}

function selectPromptBrowserRow(row, entry) {
  if (promptBrowserState.selected) {
    promptBrowserState.selected.classList.remove("is-selected");
  }
  promptBrowserState.selected = row;
  row.classList.add("is-selected");
  row.focus();
  if (els.promptInput) {
    els.promptInput.value = entry.path;
    els.promptInput.classList.remove("is-invalid");
  }
}

function navigatePromptBrowser(path) {
  if (promptBrowserState.loading) return;
  void loadPromptBrowser(path);
}

function setPromptBrowserBusy(busy) {
  promptBrowserState.loading = busy;
  els.promptBrowseList?.classList.toggle("is-busy", busy);
  els.promptBrowseUp?.toggleAttribute("disabled", busy);
  els.promptBrowseHome?.toggleAttribute("disabled", busy);
}

function setPromptBrowserHint(message) {
  if (els.promptBrowseHint) els.promptBrowseHint.textContent = message;
}

function renderPromptBrowserError(message) {
  if (!els.promptBrowseList) return;
  els.promptBrowseList.innerHTML = "";
  els.promptBrowseList.classList.add("is-error");
  const error = document.createElement("div");
  error.className = "prompt-browser-error";
  const icon = document.createElement("span");
  icon.className = "codicon codicon-error";
  icon.setAttribute("aria-hidden", "true");
  const text = document.createElement("span");
  text.textContent = message;
  error.append(icon, text);
  els.promptBrowseList.append(error);
  renderPromptBrowserCrumbs();
}

function showPromptBrowser() {
  promptBrowserState.active = true;
  promptBrowserState.requestId = 0;
  els.promptBrowser?.classList.remove("hidden");
  if (els.promptToggleBrowserButton) els.promptToggleBrowserButton.textContent = "Hide";
  void loadPromptBrowser(els.promptInput?.value || "");
}

function hidePromptBrowser() {
  promptBrowserState.active = false;
  promptBrowserState.requestId++; // invalidate in-flight loads
  els.promptBrowser?.classList.add("hidden");
  if (els.promptToggleBrowserButton) els.promptToggleBrowserButton.textContent = "Browse...";
  els.promptBrowseList && (els.promptBrowseList.innerHTML = "");
  els.promptBrowseCrumbs && (els.promptBrowseCrumbs.innerHTML = "");
  els.promptBrowseHint && (els.promptBrowseHint.textContent = "");
  if (els.promptBrowseUp) els.promptBrowseUp.disabled = true;
  if (els.promptBrowseHome) els.promptBrowseHome.disabled = true;
  promptBrowserState.current = "";
  promptBrowserState.parent = "";
  promptBrowserState.home = "";
  promptBrowserState.entries = [];
  promptBrowserState.selected = null;
  promptBrowserState.loading = false;
}

async function promptNewFile() {
  if (!requireActiveProject()) return;

  let parentPath = "";
  if (currentActiveFolderPath) {
    parentPath = currentActiveFolderPath;
  } else if (currentFilePath) {
    parentPath = currentFilePath.includes("/") ? currentFilePath.substring(0, currentFilePath.lastIndexOf("/")) : "";
  }

  if (parentPath) {
    collapsedFolders.delete(`${currentProject}:${parentPath}`);
  }

  inlineCreateState = {
    type: "file",
    parentPath: parentPath,
  };

  await renderExplorer({ preserveScroll: true });
}

async function promptNewFolder() {
  if (!requireActiveProject()) return;

  let parentPath = "";
  if (currentActiveFolderPath) {
    parentPath = currentActiveFolderPath;
  } else if (currentFilePath) {
    parentPath = currentFilePath.includes("/") ? currentFilePath.substring(0, currentFilePath.lastIndexOf("/")) : "";
  }

  if (parentPath) {
    collapsedFolders.delete(`${currentProject}:${parentPath}`);
  }

  inlineCreateState = {
    type: "folder",
    parentPath: parentPath,
  };

  await renderExplorer({ preserveScroll: true });
}

function addToAgentFiles(project, path, isDir) {
  attachedContext.push({ type: 'file', project, path, isDir });
  renderImageChips();
}

let explorerClipboard = null;

function showExplorerContextMenu(event, entry, project, isDir) {
  const menu = els.explorerContextMenu;
  if (!menu) return;

  const targetPath = entry.path;
  const isRoot = !targetPath;
  
  menu.innerHTML = '';

  const addMenuItem = (icon, label, onClick, className = '') => {
    const btn = document.createElement('button');
    btn.className = `context-menu-item ${className}`;
    btn.type = 'button';
    btn.innerHTML = `<span class="codicon codicon-${icon}"></span><span>${label}</span>`;
    btn.addEventListener('click', () => {
      hideExplorerContextMenu();
      onClick();
    });
    menu.appendChild(btn);
  };

  const addSeparator = () => {
    const sep = document.createElement('div');
    sep.className = 'context-menu-separator';
    menu.appendChild(sep);
  };

  addMenuItem('comment-discussion', 'Add to agent', () => {
    addToAgentFiles(project, targetPath, isDir);
  });

  addSeparator();

  if (!isRoot) {
    addMenuItem('edit', 'Rename', () => {
      promptRenameFile(project, targetPath, isDir);
    });

    addMenuItem('copy', 'Copy', () => {
      explorerClipboard = { type: 'copy', project, path: targetPath, isDir };
    });

    addMenuItem('debug-step-over', 'Cut', () => {
      explorerClipboard = { type: 'cut', project, path: targetPath, isDir };
    });
  }

  if (isDir && explorerClipboard && explorerClipboard.project === project) {
    addMenuItem('clippy', 'Paste', () => {
      executePaste(project, targetPath);
    });
  }

  if (!isRoot) {
    addSeparator();

    addMenuItem("trash", isDir ? "Delete folder" : "Delete", () => {
      promptDeleteFileItem(project, targetPath, isDir);
    }, "danger");
  } else {
    addSeparator();
    const meta = (typeof projects !== "undefined" ? projects : []).find((p) => p.name === project);
    const external = Boolean(meta?.external);
    addMenuItem("trash", external ? "Remove from workspace" : "Delete project", () => {
      void deleteWorkspaceProject(project, { external });
    }, "danger");
  }

  // Position the menu
  menu.style.left = `${event.clientX}px`;
  menu.style.top = `${event.clientY}px`;
  menu.classList.add('visible');
  
  // ensure it doesn't go offscreen
  const rect = menu.getBoundingClientRect();
  if (rect.right > window.innerWidth) {
    menu.style.left = `${window.innerWidth - rect.width - 8}px`;
  }
  if (rect.bottom > window.innerHeight) {
    menu.style.top = `${window.innerHeight - rect.height - 8}px`;
  }
}

function hideExplorerContextMenu() {
  if (els.explorerContextMenu) {
    els.explorerContextMenu.classList.remove('visible');
  }
}

async function promptRenameFile(project, targetPath, isDir) {
  inlineRenameState = { project, path: targetPath };
  await renderExplorer({ preserveScroll: true });
}

function confirmDeleteFile(filePath, { isDir = false } = {}) {
  const kind = isDir ? "folder" : "file";
  const label = fileNameFromPath(filePath) || filePath;
  return confirmDestructiveAction({
    title: `Delete ${kind}`,
    subtitle: "This action cannot be undone",
    bodyHTML: `Delete ${kind} <strong id="deleteAppName">${escapeHTML(label)}</strong>? This cannot be undone.`,
    confirmLabel: `Delete ${kind}`,
  });
}

async function deleteWorkspaceProject(projectName, { external = false } = {}) {
  const name = String(projectName || "").trim();
  if (!name) return false;
  const confirmed = await confirmDestructiveAction({
    title: external ? "Remove folder" : "Delete project",
    subtitle: external ? "Files on disk are not deleted" : "This cannot be undone",
    bodyHTML: external
      ? `Remove <strong id="deleteAppName">${escapeHTML(name)}</strong> from the workspace? The folder on disk stays put.`
      : `Delete project <strong id="deleteAppName">${escapeHTML(name)}</strong> and all of its files? This cannot be undone.`,
    confirmLabel: external ? "Remove" : "Delete project",
  });
  if (!confirmed) return false;

  try {
    const params = new URLSearchParams({ session: currentSessionId, project: name });
    const res = await fetch(`/api/project?${params}`, { method: "DELETE" });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "Could not delete project");

    const wasOpen = currentProject === name;
    if (wasOpen) {
      localStorage.removeItem(storage.activeProject);
      resetWorkspaceUI();
      window.Start?.show?.();
    }
    await loadApps("", { autoSelect: false });
    await window.Start?.refreshProjects?.();
    showToast(external ? `Removed ${name}` : `Deleted ${name}`, "success");
    return true;
  } catch (err) {
    showToast(err.message || "Could not delete project", "error");
    return false;
  }
}

async function promptDeleteFileItem(project, targetPath, isDir) {
  const confirmed = await confirmDeleteFile(targetPath, { isDir });
  if (!confirmed) return;

  try {
    const res = await fetch('/api/project/file/delete', {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId: currentSessionId, project, path: targetPath })
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Delete failed');

    const isAffected = (path) =>
      isDir ? path === targetPath || path.startsWith(`${targetPath}/`) : path === targetPath;
    const wasOpen = currentFilePath && isAffected(currentFilePath);
    const prevTabCount = openTabs.length;
    openTabs = openTabs.filter((path) => !isAffected(path));

    if (wasOpen) {
      isDirty = false;
      if (openTabs.length > 0) {
        await openFile(openTabs[0], true);
      } else {
        currentFilePath = null;
        currentFileContent = "";
        currentFileViewMode = "text";
        SpinEditor.setValue("");
        clearFilePreviewMedia();
        els.filePreviewArea?.classList.add("hidden");
        els.editorEmpty.classList.remove("hidden");
        els.editorArea.classList.add("hidden");
        els.tabBar.classList.add("hidden");
        setOpenFileLabel("");
        setDirty(false);
      }
      renderTabs();
    } else if (openTabs.length !== prevTabCount) {
      renderTabs();
    }

    markFileState(workspacePathFor(project, targetPath), "deleted");
    await refreshProjectTreeInExplorer(project, { preserveScroll: true });
  } catch (e) {
    showToast(e.message, 'error');
  }
}

async function executePaste(project, targetPath) {
  if (!explorerClipboard) return;
  const { type, path: srcPath } = explorerClipboard;
  const newPath = targetPath ? `${targetPath}/${srcPath.split('/').pop()}` : srcPath.split('/').pop();

  try {
    const res = await fetch(`/api/project/file/${type === 'cut' ? 'move' : 'copy'}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId: currentSessionId, project, path: srcPath, newPath })
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Paste failed');
    if (type === 'cut') explorerClipboard = null;

    markFileState(workspacePathFor(project, newPath), "created");
    await refreshProjectTreeInExplorer(project, { preserveScroll: true, expandPath: newPath });
  } catch (e) {
    showToast(e.message, 'error');
  }
}
