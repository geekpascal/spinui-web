/**
 * SpinUI — start screen and project chrome.
 *
 * The workspace stays hidden until a project is open. This module owns that
 * gate: it lists existing projects, creates new ones, opens folders from the
 * host machine, and hands control back to app.js once a project is active.
 *
 * Depends on globals defined in app.js (currentSessionId, currentProject,
 * loadApps, selectProjectByName, showPromptDialog, showGlobalLoading,
 * hideGlobalLoading, runTask). All of them are only touched after app.js
 * has finished loading.
 */

const Start = {
  projects: [],
  _bound: false,
  _promptBusy: false,

  async init() {
    this.bindUI();
    await this.refreshProjects();

    // `spinui open <dir>` in a terminal lands here with ?launch=<id>.
    if (await this.consumeLaunch()) return;

    // A project may already be restored from the previous session.
    if (typeof currentProject !== "undefined" && currentProject) {
      this.activateWorkspace(currentProject);
      return;
    }
    this.show();
  },

  bindUI() {
    if (this._bound) return;
    this._bound = true;

    document.getElementById("startNewProject")?.addEventListener("click", () => this.promptNewProject());
    document.getElementById("startOpenFolder")?.addEventListener("click", () => this.promptOpenFolder());
    document.getElementById("newProjectButton")?.addEventListener("click", () => this.promptNewProject());
    document.getElementById("openFolderButton")?.addEventListener("click", () => this.promptOpenFolder());
    document.getElementById("projectSwitcher")?.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      this.toggleProjectMenu();
    });
    document.getElementById("brandHomeButton")?.addEventListener("click", () => this.show());

    document.getElementById("startPromptForm")?.addEventListener("submit", (event) => {
      event.preventDefault();
      void this.startFromPrompt();
    });
    document.getElementById("startRecentMoreBtn")?.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      this.toggleRecentMore();
    });
  },

  // ── Project list ────────────────────────────────────────────

  async refreshProjects() {
    try {
      const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
      if (!res.ok) throw new Error("Could not load projects");
      const data = await res.json();
      this.projects = data.projects || [];
    } catch (err) {
      console.error("Start: project list failed", err);
      this.projects = [];
    }
    this.renderRecent();
    return this.projects;
  },

  renderRecent() {
    const wrap = document.getElementById("startRecent");
    const list = document.getElementById("startRecentList");
    const moreWrap = document.getElementById("startRecentMore");
    const moreBtn = document.getElementById("startRecentMoreBtn");
    const moreLabel = document.getElementById("startRecentMoreLabel");
    const moreMenu = document.getElementById("startRecentMoreMenu");
    if (!wrap || !list) return;

    if (this.projects.length === 0) {
      wrap.hidden = true;
      list.innerHTML = "";
      if (moreWrap) moreWrap.hidden = true;
      this.closeRecentMore();
      return;
    }

    const visible = this.projects.slice(0, 2);
    const extra = this.projects.slice(2);

    wrap.hidden = false;
    list.replaceChildren();
    for (const project of visible) {
      list.append(this.buildRecentItem(project, "li"));
    }

    if (!moreWrap || !moreBtn || !moreLabel || !moreMenu) return;

    if (extra.length === 0) {
      moreWrap.hidden = true;
      moreMenu.replaceChildren();
      this.closeRecentMore();
      return;
    }

    moreWrap.hidden = false;
    moreLabel.textContent = `${extra.length} more project${extra.length === 1 ? "" : "s"}`;
    moreMenu.replaceChildren();
    for (const project of extra) {
      moreMenu.append(this.buildRecentItem(project, "div"));
    }
  },

  buildRecentItem(project, tagName) {
    const row = document.createElement(tagName);
    row.className = "start-recent-item";
    if (tagName === "div") row.setAttribute("role", "none");

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "start-recent-open";
    if (tagName === "div") btn.setAttribute("role", "menuitem");

    const icon = document.createElement("span");
    icon.className = `codicon codicon-${
      project.gitRemote ? "repo" : project.external ? "folder-opened" : "folder"
    }`;
    const name = document.createElement("span");
    name.textContent = project.name;
    const meta = document.createElement("span");
    meta.className = "start-recent-meta";
    meta.textContent = project.external
      ? project.localPath || "local folder"
      : `${project.fileCount || 0} file${project.fileCount === 1 ? "" : "s"}`;

    btn.append(icon, name, meta);
    btn.addEventListener("click", () => {
      this.closeRecentMore();
      void this.openProject(project.name);
    });

    const del = document.createElement("button");
    del.type = "button";
    del.className = "start-recent-delete";
    del.title = project.external ? `Remove ${project.name}` : `Delete ${project.name}`;
    del.setAttribute("aria-label", del.title);
    const trash = document.createElement("span");
    trash.className = "codicon codicon-trash";
    trash.setAttribute("aria-hidden", "true");
    del.append(trash);
    del.addEventListener("click", (event) => {
      event.stopPropagation();
      this.closeRecentMore();
      void this.deleteProject(project);
    });

    row.append(btn, del);
    return row;
  },

  toggleRecentMore() {
    const menu = document.getElementById("startRecentMoreMenu");
    if (!menu || menu.hidden) this.openRecentMore();
    else this.closeRecentMore();
  },

  openRecentMore() {
    const menu = document.getElementById("startRecentMoreMenu");
    const btn = document.getElementById("startRecentMoreBtn");
    if (!menu || !btn || !menu.childElementCount) return;

    menu.hidden = false;
    btn.setAttribute("aria-expanded", "true");
    btn.querySelector(".codicon")?.classList.replace("codicon-chevron-down", "codicon-chevron-up");

    this._recentMoreClose = (event) => {
      const target = event.target;
      if (!(target instanceof Node)) return;
      if (menu.contains(target) || btn.contains(target)) return;
      this.closeRecentMore();
    };
    this._recentMoreKey = (event) => {
      if (event.key === "Escape") this.closeRecentMore();
    };
    document.addEventListener("pointerdown", this._recentMoreClose, true);
    document.addEventListener("keydown", this._recentMoreKey);
  },

  closeRecentMore() {
    const menu = document.getElementById("startRecentMoreMenu");
    const btn = document.getElementById("startRecentMoreBtn");
    if (menu) menu.hidden = true;
    btn?.setAttribute("aria-expanded", "false");
    btn?.querySelector(".codicon")?.classList.replace("codicon-chevron-up", "codicon-chevron-down");
    if (this._recentMoreClose) {
      document.removeEventListener("pointerdown", this._recentMoreClose, true);
      this._recentMoreClose = null;
    }
    if (this._recentMoreKey) {
      document.removeEventListener("keydown", this._recentMoreKey);
      this._recentMoreKey = null;
    }
  },

  // ── Gate ────────────────────────────────────────────────────

  show() {
    this.closeProjectMenu();
    this.closeRecentMore();
    document.documentElement.classList.remove("project-active");
    document.body.classList.remove("project-active");
    try {
      localStorage.setItem("spinui.preferStart", "1");
    } catch (e) {}
    const screen = document.getElementById("startScreen");
    if (screen) screen.hidden = false;
    document.getElementById("startPromptInput")?.focus();
  },

  hide() {
    const screen = document.getElementById("startScreen");
    if (screen) screen.hidden = true;
  },

  activateWorkspace(projectName) {
    document.documentElement.classList.add("project-active");
    document.body.classList.add("project-active");
    try {
      localStorage.removeItem("spinui.preferStart");
    } catch (e) {}
    this.hide();
    this.setProjectLabel(projectName);
    window.GitHub?.refresh?.();
    if (typeof els !== "undefined") els.taskInput?.focus();
  },

  setProjectLabel(projectName) {
    const label = document.getElementById("projectSwitcherName");
    if (label) label.textContent = projectName || "No project";
  },

  async openProject(name) {
    try {
      await selectProjectByName(name, true, true);
      this.activateWorkspace(name);
    } catch (err) {
      console.error("Start: could not open project", err);
      showToast(`Could not open ${name}: ${err.message}`, "error");
    }
  },

  async deleteProject(project) {
    const name = project?.name || project;
    if (!name) return;
    const ok = await deleteWorkspaceProject(name, { external: Boolean(project?.external) });
    if (ok) await this.refreshProjects();
  },

  // ── Actions ─────────────────────────────────────────────────

  async promptNewProject() {
    const name = await showPromptDialog({
      title: "New project",
      subtitle: "Creates an empty folder in your workspace",
      label: "Project name",
      placeholder: "my-app",
      confirmLabel: "Create project",
      iconClass: "codicon-new-folder",
    });
    if (!name) return;

    try {
      const res = await fetch("/api/project/create", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: currentSessionId, name }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not create project");

      await loadApps(data.name, { autoSelect: false });
      await this.refreshProjects();
      await this.openProject(data.name);
    } catch (err) {
      showToast(err.message, "error");
    }
  },

  async promptOpenFolder() {
    let homePath = "";
    try {
      const res = await fetch("/api/fs/list?path=");
      const data = await res.json();
      homePath = data.home || "";
    } catch (e) {}

    const path = await showPromptDialog({
      title: "Open folder",
      subtitle: "Work on code that already lives on this machine",
      label: "Folder path",
      placeholder: "C:\\Users\\you\\projects\\my-app",
      defaultValue: homePath,
      confirmLabel: "Open folder",
      iconClass: "codicon-folder-opened",
      browser: true,
    });
    if (!path) return;
    await this.openFolderPath(path);
  },

  /**
   * Redeem a one-time launch id from `spinui open`. The id, not a path, is in
   * the URL so that a link on some other website cannot make SpinUI mount
   * (and git-commit into) a folder of its choosing.
   */
  async consumeLaunch() {
    const params = new URLSearchParams(window.location.search);
    const id = params.get("launch");
    if (!id) return false;

    params.delete("launch");
    const rest = params.toString();
    history.replaceState(null, "", window.location.pathname + (rest ? `?${rest}` : "") + window.location.hash);

    try {
      const res = await fetch(`/api/launch?id=${encodeURIComponent(id)}`);
      const data = await res.json().catch(() => ({}));
      if (!res.ok || !data.path) {
        throw new Error(data.error || "That launch link has expired. Run spinui open again.");
      }
      return await this.openFolderPath(data.path);
    } catch (err) {
      showToast(err.message, "error");
      return false;
    }
  },

  /** Mount a folder from this machine and switch to it. */
  async openFolderPath(path) {
    showGlobalLoading("Opening folder…");
    try {
      const res = await fetch("/api/project/open", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: currentSessionId, path }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not open folder");

      await loadApps(data.name, { autoSelect: false });
      await this.refreshProjects();
      await this.openProject(data.name);
      return true;
    } catch (err) {
      showToast(err.message, "error");
      return false;
    } finally {
      hideGlobalLoading();
    }
  },

  /** Skip project setup: create a project and let the agent scaffold it. */
  async startFromPrompt() {
    if (this._promptBusy) return;

    const input = document.getElementById("startPromptInput");
    const btn = document.getElementById("startPromptSubmit");
    const task = input?.value.trim();
    if (!task) return;

    this._promptBusy = true;
    if (input) input.disabled = true;
    if (btn) {
      btn.disabled = true;
      btn.setAttribute("aria-busy", "true");
      btn.replaceChildren();
      const spinner = document.createElement("span");
      spinner.className = "codicon codicon-loading codicon-modifier-spin";
      spinner.setAttribute("aria-hidden", "true");
      const label = document.createElement("span");
      label.textContent = "Starting…";
      btn.append(spinner, label);
    }

    try {
      // The server names it — it has the model, and picking a name here from
      // the first few words produces things like "landing-page-for".
      const res = await fetch("/api/project/create", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: currentSessionId, task }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not create project");

      await loadApps(data.name, { autoSelect: false });
      await this.refreshProjects();
      await this.openProject(data.name);

      if (input) input.value = "";
      await runTask(task);
    } catch (err) {
      showToast(err.message, "error");
    } finally {
      this._promptBusy = false;
      if (input) input.disabled = false;
      if (btn) {
        btn.disabled = false;
        btn.removeAttribute("aria-busy");
        btn.textContent = "Start building";
      }
    }
  },

  // ── Project switcher menu ───────────────────────────────────

  toggleProjectMenu() {
    if (this._menuEl) {
      this.closeProjectMenu();
      return;
    }
    this.openProjectMenu();
    void this.refreshProjects().then(() => {
      if (this._menuEl) this.fillProjectMenu(this._menuEl);
    });
  },

  openProjectMenu() {
    const anchor = document.getElementById("projectSwitcher");
    if (!anchor) return;

    const menu = document.createElement("div");
    menu.className = "project-menu";
    menu.id = "projectMenu";
    menu.setAttribute("role", "menu");
    this._menuEl = menu;
    this.fillProjectMenu(menu);

    const rect = anchor.getBoundingClientRect();
    menu.style.left = `${Math.max(8, rect.left)}px`;
    menu.style.top = `${rect.bottom + 6}px`;
    document.body.append(menu);
    anchor.setAttribute("aria-expanded", "true");

    this._menuClose = (event) => {
      const target = event.target;
      if (!(target instanceof Node)) return;
      if (menu.contains(target) || anchor.contains(target)) return;
      this.closeProjectMenu();
    };
    this._menuKey = (event) => {
      if (event.key === "Escape") this.closeProjectMenu();
    };
    document.addEventListener("pointerdown", this._menuClose, true);
    document.addEventListener("keydown", this._menuKey);
  },

  fillProjectMenu(menu) {
    menu.replaceChildren();

    for (const project of this.projects) {
      const row = document.createElement("div");
      row.className = "project-menu-row";

      const btn = document.createElement("button");
      btn.type = "button";
      btn.setAttribute("role", "menuitem");
      if (project.name === currentProject) btn.classList.add("active");
      const icon = document.createElement("span");
      icon.className = `codicon codicon-${
        project.gitRemote ? "repo" : project.external ? "folder-opened" : "folder"
      }`;
      const name = document.createElement("span");
      name.textContent = project.name;
      btn.append(icon, name);
      btn.addEventListener("click", () => {
        this.closeProjectMenu();
        void this.openProject(project.name);
      });

      const del = document.createElement("button");
      del.type = "button";
      del.className = "project-menu-delete";
      del.title = project.external ? `Remove ${project.name}` : `Delete ${project.name}`;
      del.setAttribute("aria-label", del.title);
      const trash = document.createElement("span");
      trash.className = "codicon codicon-trash";
      del.append(trash);
      del.addEventListener("click", (event) => {
        event.stopPropagation();
        this.closeProjectMenu();
        void this.deleteProject(project);
      });

      row.append(btn, del);
      menu.append(row);
    }

    if (this.projects.length > 0) {
      const sep = document.createElement("div");
      sep.className = "project-menu-sep";
      menu.append(sep);
    }

    const back = document.createElement("button");
    back.type = "button";
    back.setAttribute("role", "menuitem");
    const backIcon = document.createElement("span");
    backIcon.className = "codicon codicon-home";
    const backLabel = document.createElement("span");
    backLabel.textContent = "Start screen";
    back.append(backIcon, backLabel);
    back.addEventListener("click", () => {
      this.closeProjectMenu();
      this.show();
    });
    menu.append(back);
  },

  closeProjectMenu() {
    this._menuEl?.remove();
    this._menuEl = null;
    document.getElementById("projectSwitcher")?.setAttribute("aria-expanded", "false");
    if (this._menuClose) {
      document.removeEventListener("pointerdown", this._menuClose, true);
      this._menuClose = null;
    }
    if (this._menuKey) {
      document.removeEventListener("keydown", this._menuKey);
      this._menuKey = null;
    }
  },
};

window.Start = Start;
