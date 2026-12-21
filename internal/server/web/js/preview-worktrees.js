/**
 * preview-worktrees.js — which folder of the repository the Preview runs.
 *
 * The Preview's address starts with the branch it runs. Clicking it lists the
 * repository's worktrees, and picking one runs the app from that folder: it's
 * opened as a project of its own (without switching to it) so its app can
 * start, while the editor and the agent stay in the open project.
 *
 * A worktree can sit inside the project's folder, as Claude Code makes them
 * under .claude/worktrees. When the open file, or the latest change, is in
 * one the Preview doesn't run, a bar says so and offers to preview it: the
 * page would otherwise be the project's own, from another branch.
 * Uses app.js and preview.js globals at runtime.
 */
const PreviewWorktrees = {
  /** The project the list is for, and its repository's worktrees as /api/git/worktrees lists them. */
  forProject: "",
  list: [],
  loading: null,
  /** The worktree previewed instead of the project's own folder: {path, project}. */
  picked: null,
  /** The worktree inside the project that the latest change outside the previewed one was in. */
  changed: "",
  /** Worktrees whose bar was closed, by path. */
  dismissed: new Set(),
  menu: null,
  menuAnchor: null,
  menuActive: 0,

  /** The project the Preview runs instead of the open one, or null. */
  project() {
    return this.picked?.project || null;
  },

  /** The list for the open project, fetched when it's for another (or none yet). */
  async ready() {
    if (!currentProject) return;
    if (this.forProject === currentProject) {
      // A worktree made or removed since: fetched again behind the page.
      void this.load();
      return;
    }
    await this.load();
  },

  load() {
    const project = currentProject;
    if (!project) return Promise.resolve();
    if (this.loading?.project === project) return this.loading.promise;
    const promise = (async () => {
      let list = [];
      try {
        const params = new URLSearchParams({ session: currentSessionId, project });
        const res = await fetch(`/api/git/worktrees?${params}`);
        const data = await res.json().catch(() => ({}));
        if (res.ok) list = (data.worktrees || []).filter((w) => !w.missing);
      } catch {
        list = [];
      }
      if (currentProject !== project) return;
      this.forProject = project;
      this.list = list;
      // A worktree removed while it was previewed: back to the project's own folder.
      if (this.picked && !list.some((w) => w.path === this.picked.path)) {
        const gone = this.picked;
        this.picked = null;
        void stopDevPreview(currentSessionId, gone.project);
        if (editorView === "preview") void refreshPreview({ source: "auto" });
      }
      this.render();
    })().finally(() => {
      if (this.loading?.promise === promise) this.loading = null;
    });
    this.loading = { project, promise };
    return promise;
  },

  /** The project's own folder, when it's the top of a checkout. */
  current() {
    return this.forProject === currentProject ? this.list.find((w) => w.current) || null : null;
  },

  /** The worktree the Preview runs. */
  shown() {
    if (this.picked) return this.list.find((w) => w.path === this.picked.path) || null;
    return this.current();
  },

  label(w) {
    return w.branch || String(w.path || "").split(/[\\/]/).filter(Boolean).pop() || "worktree";
  },

  /** The worktree inside the open project that the project's file path is in, or null. */
  insideFor(path) {
    if (!path || this.forProject !== currentProject) return null;
    return this.list.find((w) => w.inside && (path === w.inside || path.startsWith(`${w.inside}/`))) || null;
  },

  /**
   * A file of the project as a path in what the Preview runs; null when it
   * isn't part of it (in a worktree the Preview doesn't run, say). Unchanged
   * while the list isn't known, as before there was one.
   */
  fileInPreview(project, path) {
    if (!path || project !== currentProject || this.forProject !== currentProject) return path;
    const inside = this.insideFor(path);
    if (this.picked) {
      return inside && inside.path === this.picked.path ? path.slice(inside.inside.length + 1) : null;
    }
    return inside ? null : path;
  },

  /** A file of what the Preview runs as a path in the open project; "" when it isn't in it. */
  projectPath(file) {
    if (!file || !this.picked) return file;
    const w = this.list.find((x) => x.path === this.picked.path);
    return w?.inside ? `${w.inside}/${file}` : "";
  },

  /** A file changed: one in a worktree inside the project that the Preview doesn't run is offered. */
  async noteChange(project, path) {
    if (!project || project !== currentProject) return;
    if (this.forProject !== currentProject) await this.load();
    if (project !== currentProject) return;
    const inside = this.insideFor(path);
    if (!inside || inside.path === this.shown()?.path) return;
    this.changed = inside.path;
    this.dismissed.delete(inside.path);
    this.render();
  },

  /** What the bar offers: the worktree of the open file, else of the latest change; null when it's the one shown. */
  offer() {
    const shown = this.shown();
    if (!shown || editorView !== "preview") return null;
    const file = this.insideFor(currentFilePath);
    const target = file || this.list.find((w) => w.path === this.changed) || null;
    if (!target || target.path === shown.path || this.dismissed.has(target.path)) return null;
    return { worktree: target, byFile: Boolean(file) };
  },

  render() {
    const button = document.getElementById("previewSourceButton");
    const form = document.getElementById("previewAddressForm");
    if (!button || !form) return;
    const shown = this.shown();
    button.hidden = !shown;
    form.classList.toggle("has-source", Boolean(shown));
    if (shown) {
      const label = this.label(shown);
      document.getElementById("previewSourceName").textContent = label;
      const where = shown.current ? "this project's folder" : shown.inside || shown.path;
      button.title = `The preview runs ${where}, on ${label}. Click to preview another worktree.`;
      button.setAttribute("aria-label", `Preview runs ${label}. Pick another worktree`);
    } else {
      this.closeMenu();
    }
    const toolbarShown = !document.getElementById("previewToolbar")?.classList.contains("hidden");
    if (!toolbarShown) this.closeMenu();

    const bar = document.getElementById("previewSourceBar");
    if (!bar) return;
    const offer = toolbarShown ? this.offer() : null;
    bar.classList.toggle("hidden", !offer);
    if (!offer) return;
    const name = `<strong>${escapeHTML(this.label(offer.worktree))}</strong>`;
    const runs = `This preview runs <strong>${escapeHTML(this.label(shown))}</strong>.`;
    const file = String(currentFilePath || "").split("/").pop();
    document.getElementById("previewSourceBarText").innerHTML = offer.byFile
      ? `<strong>${escapeHTML(file)}</strong> is in the ${name} worktree. ${runs}`
      : `Files changed in the ${name} worktree. ${runs}`;
    const go = document.getElementById("previewSourceSwitch");
    go.textContent = `Preview ${this.label(offer.worktree)}`;
    go.dataset.path = offer.worktree.path;
  },

  /** Run the app from worktree w in the Preview. */
  async use(w) {
    this.closeMenu();
    const shown = this.shown();
    if (!w || (shown && w.path === shown.path)) return;
    const was = this.picked;
    let next = null;
    if (!w.current) {
      try {
        const res = await fetch("/api/git/worktrees/open", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: currentSessionId, project: currentProject, path: w.path }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok || !data.project) throw new Error(data.error || `Couldn't open ${this.label(w)} (${res.status})`);
        next = { path: w.path, project: data.project };
      } catch (err) {
        showToast(err.message || `Couldn't open ${this.label(w)}`, "error");
        return;
      }
    }
    this.picked = next;
    if (this.changed === w.path) this.changed = "";
    // Its app was started for the Preview: it stops when the Preview leaves it.
    if (was && was.project !== currentProject) void stopDevPreview(currentSessionId, was.project);
    this.render();
    if (editorView === "preview") await refreshPreview({ source: "auto" });
  },

  /** Another project opened: the Preview runs its own folder again. */
  reset() {
    this.closeMenu();
    if (this.picked) void stopDevPreview(currentSessionId, this.picked.project);
    this.picked = null;
    this.changed = "";
    this.dismissed.clear();
    this.forProject = "";
    this.list = [];
    this.render();
  },

  dismiss() {
    const offer = this.offer();
    if (offer) this.dismissed.add(offer.worktree.path);
    this.render();
  },

  // ── The menu ──────────────────────────────────────────────────────────

  /** The worktrees the menu lists, filtered by what's typed: the one shown first, then the one offered. */
  menuWorktrees() {
    const query = this.menu?.querySelector(".branch-menu-input").value.trim().toLowerCase() || "";
    const shown = this.shown();
    const offered = this.offer()?.worktree;
    const rank = (w) => (w.path === shown?.path ? 0 : w.path === offered?.path ? 1 : w.current ? 2 : 3);
    return this.list
      .filter((w) => !query || this.label(w).toLowerCase().includes(query) || w.path.toLowerCase().includes(query))
      .sort((a, b) => rank(a) - rank(b) || this.label(a).localeCompare(this.label(b)));
  },

  async openMenu(anchor) {
    this.closeMenu();
    const menu = document.createElement("div");
    menu.className = "branch-menu preview-source-menu";
    menu.id = "previewSourceMenu";
    menu.setAttribute("role", "dialog");
    menu.setAttribute("aria-label", "Preview a worktree");
    menu.innerHTML = `
      <div class="branch-menu-search">
        <span class="codicon codicon-search" aria-hidden="true"></span>
        <input type="text" class="branch-menu-input" placeholder="Preview another worktree" aria-label="Find a worktree" spellcheck="false" autocomplete="off" />
      </div>
      <div class="branch-menu-list" role="listbox" aria-label="Worktrees"></div>`;
    document.body.append(menu);
    this.menu = menu;
    this.menuAnchor = anchor;
    this.menuActive = 0;
    anchor.setAttribute("aria-expanded", "true");
    const rect = anchor.getBoundingClientRect();
    const width = Math.min(340, window.innerWidth - 16);
    menu.style.width = `${width}px`;
    menu.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - width - 8))}px`;
    menu.style.top = `${rect.bottom + 6}px`;

    const input = menu.querySelector(".branch-menu-input");
    input.addEventListener("input", () => {
      this.menuActive = 0;
      this.renderMenu();
    });
    menu.addEventListener("keydown", (event) => this.onMenuKey(event));
    menu.querySelector(".branch-menu-list").addEventListener("click", (event) => {
      const item = event.target.closest(".branch-menu-item");
      if (item) void this.use(this.list.find((w) => w.path === item.dataset.path));
    });
    menu.addEventListener("mousemove", (event) => {
      const item = event.target.closest(".branch-menu-item");
      if (!item || Number(item.dataset.index) === this.menuActive) return;
      this.menuActive = Number(item.dataset.index);
      this.syncMenuActive();
    });
    this.renderMenu();
    input.focus();
    await this.load();
    if (this.menu === menu) this.renderMenu();
  },

  renderMenu() {
    if (!this.menu) return;
    const list = this.menu.querySelector(".branch-menu-list");
    const shown = this.shown();
    const offered = this.offer()?.worktree;
    const items = this.menuWorktrees();
    list.innerHTML = items
      .map((w, index) => {
        const on = w.path === shown?.path;
        const icon = on ? "check" : w.current ? "git-branch" : "folder-opened";
        const tag =
          w.path === offered?.path
            ? `<span class="branch-menu-tag is-offered">${this.insideFor(currentFilePath)?.path === w.path ? "open file" : "changed"}</span>`
            : "";
        const meta = w.current ? "this project" : w.detached ? "detached" : "worktree";
        return `<button type="button" class="branch-menu-item${on ? " is-current" : ""}" role="option" aria-selected="${on}" data-index="${index}" data-path="${escapeHTML(w.path)}" title="${escapeHTML(w.path)}">
          <span class="codicon codicon-${icon}" aria-hidden="true"></span>
          <span class="branch-menu-name">${escapeHTML(this.label(w))}</span>
          ${tag}<span class="branch-menu-meta">${meta}</span>
        </button>`;
      })
      .join("");
    if (!items.length) {
      list.innerHTML = `<div class="branch-menu-loading">${this.list.length ? "No worktree matches." : "Loading worktrees…"}</div>`;
    }
    const note =
      this.list.length > 1
        ? "The preview runs the app from the worktree you pick. The editor and the agent stay in this project."
        : "This repository has no other worktrees.";
    if (this.list.length) {
      list.insertAdjacentHTML(
        "beforeend",
        `<div class="branch-menu-note"><span class="codicon codicon-info" aria-hidden="true"></span>${note}</div>`
      );
    }
    this.syncMenuActive();
  },

  syncMenuActive() {
    const items = [...(this.menu?.querySelectorAll(".branch-menu-item") || [])];
    if (!items.length) return;
    this.menuActive = Math.max(0, Math.min(this.menuActive, items.length - 1));
    items.forEach((el, i) => el.classList.toggle("is-active", i === this.menuActive));
    items[this.menuActive].scrollIntoView({ block: "nearest" });
  },

  onMenuKey(event) {
    const items = [...(this.menu?.querySelectorAll(".branch-menu-item") || [])];
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      const anchor = this.menuAnchor;
      this.closeMenu();
      anchor?.focus();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!items.length) return;
      this.menuActive = (this.menuActive + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      this.syncMenuActive();
    } else if (event.key === "Enter") {
      event.preventDefault();
      const item = items[this.menuActive];
      if (item) void this.use(this.list.find((w) => w.path === item.dataset.path));
    }
  },

  closeMenu() {
    if (!this.menu) return;
    this.menu.remove();
    this.menu = null;
    this.menuAnchor?.setAttribute("aria-expanded", "false");
    this.menuAnchor = null;
  },

  init() {
    document.getElementById("previewSourceButton")?.addEventListener("click", (event) => {
      event.preventDefault();
      if (this.menu) this.closeMenu();
      else void this.openMenu(event.currentTarget);
    });
    document.getElementById("previewSourceSwitch")?.addEventListener("click", (event) => {
      void this.use(this.list.find((w) => w.path === event.currentTarget.dataset.path));
    });
    document.getElementById("previewSourceBarClose")?.addEventListener("click", () => this.dismiss());
    document.addEventListener("mousedown", (event) => {
      if (this.menu && !this.menu.contains(event.target) && !event.target.closest?.("#previewSourceButton")) {
        this.closeMenu();
      }
    });
    window.addEventListener("resize", () => this.closeMenu());
  },
};

window.PreviewWorktrees = PreviewWorktrees;
PreviewWorktrees.init();
