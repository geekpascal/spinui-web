/* Task worktrees: the repository's folders, listed at the foot of Source
 * Control, and a task started in a folder and branch of its own. A worktree
 * opens as a project of its own (the server mounts it), so the explorer,
 * editor, Source Control and the agent work in it as anywhere; switching to it
 * gives it an agent tab of its own (selectProjectByName).
 *
 * Server: internal/server/worktrees.go. Shares the globals of app.js
 * (currentProject, currentSessionId, loadApps, showToast, showConfirmDialog,
 * escapeHTML) and SourceControl's scSentence. */

/** A task's branch and folder name, as the server makes it (tools.TaskSlug). */
function wtSlug(name) {
  let out = "";
  let dash = false;
  for (const ch of String(name || "").trim().toLowerCase()) {
    if (/[a-z0-9]/.test(ch)) {
      out += ch;
      dash = false;
    } else if (ch === "/" && out && !dash) {
      out += "/";
      dash = true;
    } else if (out && !dash) {
      out += "-";
      dash = true;
    }
  }
  out = out.replace(/^[-/]+|[-/]+$/g, "");
  while (out.length > 48) out = out.slice(0, 48).replace(/[-/]+$/, "");
  return out;
}

/** The last folder of a path, for a row's second line. */
function wtFolderName(path) {
  const parts = String(path || "").split(/[\\/]+/).filter(Boolean);
  return parts[parts.length - 1] || path;
}

const Worktrees = {
  project: "",
  /** The server's answer: { repo, worktrees, insideRepo, root }. */
  data: null,
  requestId: 0,
  collapsed: false,
  busy: false,
  /** The create dialog's branches, to name the new one as the server will. */
  branches: [],
  creating: false,
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    const section = document.getElementById("scWorktrees");
    section?.addEventListener("click", (event) => this.onClick(event));
    section?.addEventListener("keydown", (event) => {
      const row = event.target.closest?.(".wt-row");
      if (row && (event.key === "Enter" || event.key === " ") && event.target === row) {
        event.preventDefault();
        void this.openRow(row);
      }
    });

    const name = document.getElementById("wtCreateName");
    name?.addEventListener("input", () => this.syncCreate());
    name?.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        void this.create();
      }
    });
    document.getElementById("wtCreateBase")?.addEventListener("change", () => this.syncCreate());
    document.getElementById("wtCreateSubmit")?.addEventListener("click", () => void this.create());
    for (const id of ["wtCreateCancel", "wtCreateClose"]) {
      document.getElementById(id)?.addEventListener("click", () => {
        if (!this.creating) document.getElementById("wtCreateDialog")?.close();
      });
    }
    document.getElementById("wtCreateDialog")?.addEventListener("cancel", (event) => {
      if (this.creating) event.preventDefault();
    });
  },

  // ── The list ──────────────────────────────────────────────────────────

  onProjectChange(name) {
    const project = String(name || "").trim();
    // The same folder again (after a run, say): keep the list until it's refreshed.
    if (project && project === this.project && this.data) return;
    this.project = project;
    this.data = null;
    this.requestId += 1;
    this.render();
  },

  async refresh() {
    const project = String(currentProject || "").trim();
    if (!project) return;
    const id = ++this.requestId;
    try {
      const res = await fetch(`/api/git/worktrees?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}`);
      const data = await res.json().catch(() => ({}));
      if (id !== this.requestId || project !== currentProject) return;
      if (!res.ok) throw new Error(data.error || `Couldn't list the worktrees (${res.status})`);
      this.project = project;
      this.data = data;
    } catch (err) {
      if (id !== this.requestId) return;
      this.data = null;
      console.warn("worktrees:", err);
    }
    this.render();
  },

  /** The folder the IDE is in, as listed. */
  current() {
    return (this.data?.worktrees || []).find((w) => w.current) || null;
  },

  render() {
    const section = document.getElementById("scWorktrees");
    if (!section) return;
    const list = this.data?.repo ? this.data.worktrees || [] : [];
    if (!list.length || !window.SourceControl?.data?.repo) {
      section.hidden = true;
      scSetHTML(section, "");
      return;
    }
    section.hidden = false;
    const open = !this.collapsed;
    const others = list.length - 1;
    const canStart = !this.data.insideRepo;
    const html = `<div class="sc-group-head wt-head" role="button" tabindex="0" aria-expanded="${open}" data-wt-action="toggle">
        <span class="codicon codicon-chevron-${open ? "down" : "right"}" aria-hidden="true"></span>
        <span class="sc-group-title">Worktrees</span>
        <span class="sc-group-actions wt-head-actions">${
          canStart
            ? `<button type="button" class="sc-icon-btn" data-wt-action="new" title="New task in a worktree" aria-label="New task in a worktree"><span class="codicon codicon-add"></span></button>`
            : ""
        }</span>
        <span class="sc-group-count">${list.length}</span>
      </div>
      ${
        open
          ? `<div class="wt-list">${list.map((w) => this.rowHTML(w)).join("")}</div>${
              others === 0 && canStart
                ? `<div class="wt-hint">
                    <p>Give a task its own folder and branch. Your work here stays as it is.</p>
                    <button type="button" class="wt-hint-button" data-wt-action="new"><span class="codicon codicon-add" aria-hidden="true"></span>New task</button>
                  </div>`
                : ""
            }`
          : ""
      }`;
    scSetHTML(section, html);
  },

  rowHTML(w) {
    const name = w.detached ? `${w.head} (detached)` : w.branch || w.head || wtFolderName(w.path);
    const where = w.missing
      ? "Folder gone"
      : w.main
        ? "Main checkout"
        : w.spinui
          ? "Task folder"
          : wtFolderName(w.path);
    const icon = w.missing ? "warning" : w.main ? "repo" : "git-branch";
    const button = (action, codicon, title) =>
      `<button type="button" class="sc-icon-btn" data-wt-action="${action}" title="${title}" aria-label="${title}: ${escapeHTML(name)}"><span class="codicon codicon-${codicon}"></span></button>`;
    const actions = [
      w.missing ? "" : button("reveal", "folder", navigator.platform.includes("Mac") ? "Show in Finder" : "Show the folder"),
      w.spinui ? button("remove", "trash", w.missing ? "Forget it" : "Remove worktree") : "",
    ].join("");
    const classes = ["wt-row", w.current ? "is-current" : "", w.missing ? "is-missing" : "", w.main ? "is-main" : ""]
      .filter(Boolean)
      .join(" ");
    return `<div class="${classes}" role="button" tabindex="0" data-path="${escapeHTML(w.path)}"
        title="${escapeHTML(w.path)}${w.current ? " · open here" : w.missing ? "" : " · click to open"}">
      <span class="wt-row-icon codicon codicon-${icon}" aria-hidden="true"></span>
      <span class="wt-row-text">
        <span class="wt-row-name">${escapeHTML(name)}</span>
        <span class="wt-row-where">${escapeHTML(where)}</span>
      </span>
      <span class="wt-row-actions">${actions}</span>
      ${w.current ? `<span class="wt-here">Here</span>` : ""}
    </div>`;
  },

  onClick(event) {
    const button = event.target.closest("[data-wt-action]");
    const row = event.target.closest(".wt-row");
    if (button) {
      event.stopPropagation();
      const action = button.dataset.wtAction;
      if (action === "toggle") {
        this.collapsed = !this.collapsed;
        this.render();
      } else if (action === "new") {
        void this.openCreate();
      } else if (row && action === "reveal") {
        void this.reveal(row.dataset.path);
      } else if (row && action === "remove") {
        void this.remove(row.dataset.path);
      }
      return;
    }
    if (row) void this.openRow(row);
  },

  async openRow(row) {
    const w = (this.data?.worktrees || []).find((x) => x.path === row.dataset.path);
    if (!w || w.current || w.missing) return;
    await this.open(w.path);
  },

  async post(endpoint, body) {
    const res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project: currentProject, ...body }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(scSentence(data.error || `Request failed (${res.status})`));
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  },

  /** Open a folder of the repository as the IDE's project, in its own agent tab. */
  async open(path) {
    if (this.busy || !path) return false;
    if (typeof isRunning !== "undefined" && isRunning) {
      showToast("Wait for the agent to finish before switching folders", "info");
      return false;
    }
    this.busy = true;
    try {
      if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
      const data = await this.post("/api/git/worktrees/open", { path });
      await loadApps(data.project, { autoSelect: false });
      return true;
    } catch (err) {
      showToast(scSentence(err.message), "error");
      return false;
    } finally {
      this.busy = false;
    }
  },

  async reveal(path) {
    try {
      await this.post("/api/git/worktrees/reveal", { path });
    } catch (err) {
      showToast(scSentence(err.message), "error");
    }
  },

  /**
   * Remove a worktree SpinUI made. With landed, the task is on its base
   * already: the review asked, and the branch goes too.
   */
  async remove(path, { landed = false } = {}) {
    if (!this.data && landed) await this.refresh();
    const w = (this.data?.worktrees || []).find((x) => x.path === path);
    if (!w || this.busy) return false;
    const name = w.branch || w.head;
    if (!w.missing && !landed) {
      const ok = await showConfirmDialog({
        title: `Remove the worktree for ${name}?`,
        subtitle: w.path,
        lines: [
          `Its folder is deleted. The branch ${name} stays, with its commits.`,
          w.current ? "You'll be back in the main checkout." : "",
        ].filter(Boolean),
        confirmLabel: "Remove",
        tone: "danger",
      });
      if (!ok) return false;
    }
    this.busy = true;
    try {
      // Removing the folder the IDE is in: go to the main checkout first.
      if (w.current) {
        const main = (this.data.worktrees || []).find((x) => x.main);
        if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
        const opened = main && (await this.post("/api/git/worktrees/open", { path: main.path }));
        if (!opened?.project) throw new Error("Couldn't open the main checkout first");
        await loadApps(opened.project, { autoSelect: false });
      }
      let data;
      try {
        data = await this.post("/api/git/worktrees/remove", { path, deleteBranch: landed });
      } catch (err) {
        if (err.status !== 409 || !err.data?.files) throw err;
        const files = err.data.files;
        const force = await showConfirmDialog({
          title: `${name} has ${files} changed file${files === 1 ? "" : "s"}`,
          subtitle: "Not committed",
          lines: [
            "Remove it anyway? SpinUI saves the files as a snapshot first, so you can get them back.",
            `To keep them on the branch instead, commit them in the worktree first.`,
          ],
          confirmLabel: "Remove anyway",
          tone: "danger",
        });
        if (!force) return false;
        data = await this.post("/api/git/worktrees/remove", { path, force: true, deleteBranch: landed });
      }
      showToast(
        data.branchDeleted
          ? `Removed the task's folder and its branch ${name}.`
          : data.branchKept
            ? `Removed the task's folder. ${scSentence(data.branchKept)}`
            : data.saved
          ? `Removed the worktree. Its changes are saved as snapshot ${String(data.saved).slice(0, 7)}, and the branch ${name} stays.`
          : w.missing
            ? `Forgot the worktree for ${name}.`
            : `Removed the worktree. The branch ${name} stays.`,
        "success"
      );
      // Its project is closed: the explorer's list of projects loses it.
      if (data.unmounted) {
        await ensureProjectsLoaded().catch(() => {});
        void window.Start?.refreshProjects?.();
      }
      await this.refresh();
      return true;
    } catch (err) {
      showToast(scSentence(err.message), "error");
      return false;
    } finally {
      this.busy = false;
    }
  },

  // ── A new task ────────────────────────────────────────────────────────

  async openCreate(base = "") {
    const dialog = document.getElementById("wtCreateDialog");
    if (!dialog || !currentProject) return;
    if (typeof isRunning !== "undefined" && isRunning) {
      showToast("Wait for the agent to finish before starting a task", "info");
      return;
    }
    const select = document.getElementById("wtCreateBase");
    const name = document.getElementById("wtCreateName");
    name.value = "";
    this.showCreateError("");
    this.branches = [];
    select.innerHTML = "";
    select.disabled = true;
    dialog.showModal();
    name.focus();
    this.syncCreate();
    try {
      const res = await fetch(`/api/git/branches?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}`);
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "Couldn't list the branches");
      this.branches = data.branches || [];
      const from = base || data.current || this.branches[0]?.name || "";
      select.innerHTML = this.branches
        .map((b) => `<option value="${escapeHTML(b.name)}"${b.name === from ? " selected" : ""}>${escapeHTML(b.name)}${b.current ? " (this folder)" : ""}</option>`)
        .join("");
      select.disabled = false;
    } catch (err) {
      this.showCreateError(scSentence(err.message));
    }
    this.syncCreate();
  },

  /** The branch the server will make: the name's slug, numbered if taken. */
  plannedBranch() {
    const slug = wtSlug(document.getElementById("wtCreateName")?.value);
    if (!slug) return "";
    const taken = new Set(this.branches.map((b) => b.name));
    let branch = slug;
    for (let i = 2; taken.has(branch); i++) branch = `${slug}-${i}`;
    return branch;
  },

  syncCreate() {
    const plan = document.getElementById("wtCreatePlan");
    const submit = document.getElementById("wtCreateSubmit");
    const base = document.getElementById("wtCreateBase")?.value || "";
    const branch = this.plannedBranch();
    if (submit) {
      submit.disabled = this.creating || !branch || !base;
      submit.textContent = this.creating ? "Starting…" : "Start task";
    }
    if (!plan) return;
    plan.innerHTML = `
      <div class="wt-plan-item">
        <span class="codicon codicon-git-branch" aria-hidden="true"></span>
        <span>Branch ${branch ? `<code>${escapeHTML(branch)}</code>` : `<span class="wt-plan-empty">named after the task</span>`}${base ? ` from <code>${escapeHTML(base)}</code>` : ""}</span>
      </div>
      <div class="wt-plan-item">
        <span class="codicon codicon-folder" aria-hidden="true"></span>
        <span>A folder of its own, in SpinUI's data folder</span>
      </div>
      <div class="wt-plan-item">
        <span class="codicon codicon-comment-discussion" aria-hidden="true"></span>
        <span>An agent tab that works there. Your files here stay as they are.</span>
      </div>`;
  },

  showCreateError(text) {
    const box = document.getElementById("wtCreateError");
    if (!box) return;
    box.hidden = !text;
    box.innerHTML = text ? `<span class="codicon codicon-error" aria-hidden="true"></span><span>${escapeHTML(text)}</span>` : "";
  },

  async create() {
    if (this.creating) return;
    const name = document.getElementById("wtCreateName")?.value.trim() || "";
    const base = document.getElementById("wtCreateBase")?.value || "";
    if (!wtSlug(name) || !base) return;
    this.creating = true;
    this.showCreateError("");
    this.syncCreate();
    try {
      if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
      const data = await this.post("/api/git/worktrees", { name, base });
      this.creating = false;
      document.getElementById("wtCreateDialog")?.close();
      await loadApps(data.project, { autoSelect: false });
      showToast(`Started ${data.worktree?.branch || name} in its own folder. Tell the agent what to do.`, "success");
      els.taskInput?.focus();
    } catch (err) {
      this.creating = false;
      this.showCreateError(scSentence(err.message));
    } finally {
      this.creating = false;
      this.syncCreate();
    }
  },
};

window.Worktrees = Worktrees;
