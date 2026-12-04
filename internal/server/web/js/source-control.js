/**
 * SpinUI — Source Control (a sidebar pane) and the branch switcher.
 *
 * The pane replaces the explorer, as File history does: the project's
 * staged, unstaged and conflicted files, with stage, unstage, discard and a
 * diff on click; a commit box with a suggested message; and the branch, which
 * the switcher in the top bar shows too. The git is server-side
 * (sourcecontrol.go): a discard is saved first, Stage all leaves secrets out,
 * and a branch switch waits until tracked files are committed.
 *
 * Depends on globals from app.js and js/*.js: currentSessionId,
 * currentProject, currentFilePath, isDirty, editorView, showToast,
 * showConfirmDialog, escapeHTML, fileIconSrc, openFile, closeTab, setDirty,
 * flushAutosave, setEditorView, refreshProjectTreeInExplorer,
 * refreshGitFileStatus, reloadPreview.
 */

const SC_STATUS = {
  M: "Modified",
  A: "Added",
  D: "Deleted",
  R: "Renamed",
  U: "Untracked",
  C: "In conflict",
};

const SC_GROUPS = [
  { key: "conflicts", title: "Merge conflicts" },
  { key: "staged", title: "Staged changes" },
  { key: "changes", title: "Changes" },
];

/** "commit or discard…" → "Commit or discard…": the server's errors are sentences mid-way. */
function scSentence(text) {
  const s = String(text || "Something went wrong").trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
}

// What scSetHTML last put in each element.
const scRendered = new WeakMap();

/**
 * Replaces el's contents only when they'd change. A refresh that finds
 * nothing new (one comes after every save) then leaves the rows alone, so it
 * can't swap a row out from under the pointer between a press and its
 * release, or drop the hover that shows the row's buttons. Reports whether
 * it replaced them.
 */
function scSetHTML(el, html) {
  if (scRendered.get(el) === html) return false;
  scRendered.set(el, html);
  el.innerHTML = html;
  return true;
}

function scSplitPath(path) {
  const at = path.lastIndexOf("/");
  return at < 0 ? { name: path, dir: "" } : { name: path.slice(at + 1), dir: path.slice(0, at) };
}

const SourceControl = {
  active: false,
  /** Project the pane and switcher are showing. */
  project: "",
  /** The server's ProjectChanges for it, or null before the first answer. */
  data: null,
  count: 0,
  busy: false,
  requestId: 0,
  /** Counts the changes made from the panel; a status read from before one is old. */
  changeId: 0,
  /** The worktree list is to reload with the next read that lands. */
  worktreesDue: false,
  refreshTimer: 0,
  collapsed: new Set(),
  /** Commit message drafts, by project. */
  drafts: {},
  menu: null,
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("sourceControlButton")?.addEventListener("click", () => {
      if (this.active) this.close();
      else void this.open();
    });
    document.getElementById("scBackButton")?.addEventListener("click", () => this.close());
    document.getElementById("scRefreshButton")?.addEventListener("click", () => {
      void this.refresh();
      void window.PullRequests?.refreshCard?.();
      void window.Worktrees?.refresh?.();
    });
    document.getElementById("branchSwitcher")?.addEventListener("click", (event) => {
      event.stopPropagation();
      if (this.menu) this.closeBranchMenu();
      else void this.openBranchMenu(event.currentTarget);
    });

    const message = document.getElementById("scMessage");
    message?.addEventListener("input", () => {
      this.drafts[this.project] = message.value;
      this.growMessage();
      this.syncCommitBox();
    });
    message?.addEventListener("keydown", (event) => {
      if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
        event.preventDefault();
        void this.commit();
      }
    });
    document.getElementById("scCommitButton")?.addEventListener("click", () => void this.commit());
    document.getElementById("scSuggestButton")?.addEventListener("click", () => void this.suggest());

    const body = document.getElementById("scBody");
    body?.addEventListener("click", (event) => this.onBodyClick(event));
    body?.addEventListener("keydown", (event) => {
      const row = event.target.closest?.(".sc-row");
      if (row && (event.key === "Enter" || event.key === " ") && event.target === row) {
        event.preventDefault();
        void this.openDiff(row.dataset.path, row.dataset.status);
      }
    });

    document.addEventListener("mousedown", (event) => {
      if (this.menu && !this.menu.contains(event.target) && !event.target.closest?.("#branchSwitcher, .sc-branch")) {
        this.closeBranchMenu();
      }
    });
    window.addEventListener("resize", () => this.closeBranchMenu());
  },

  // ── Pane ──────────────────────────────────────────────────────────────

  async open() {
    if (!currentProject) {
      showToast("Open a project first", "info");
      return;
    }
    window.FileHistory?.active && window.FileHistory.close();
    window.PullRequests?.active && window.PullRequests.close();
    document.getElementById("explorerView")?.classList.add("hidden");
    document.getElementById("sourceControlView")?.classList.remove("hidden");
    document.getElementById("sourceControlButton")?.classList.add("is-active");
    this.active = true;
    this.render();
    this.worktreesDue = true;
    await this.refresh();
    if (!this.data?.repo) return;
    void window.PullRequests?.refreshCard?.();
    document.getElementById("scMessage")?.focus({ preventScroll: true });
  },

  close() {
    if (!this.active) return;
    document.getElementById("sourceControlView")?.classList.add("hidden");
    document.getElementById("explorerView")?.classList.remove("hidden");
    document.getElementById("sourceControlButton")?.classList.remove("is-active");
    this.active = false;
  },

  /** The workspace switched project (or closed it). */
  onProjectChange(name) {
    const project = String(name || "").trim();
    this.closeBranchMenu();
    this.data = null;
    this.count = 0;
    this.project = project;
    this.requestId += 1;
    window.Worktrees?.onProjectChange?.(project);
    window.TaskReview?.onProjectChange?.(project);
    if (!project) {
      this.close();
      this.syncChrome();
      return;
    }
    this.render();
    this.worktreesDue = true;
    void this.refresh();
  },

  /** Files changed somewhere (an edit, the agent, a pull): refresh, once things settle. */
  onFilesChanged() {
    if (!currentProject) return;
    clearTimeout(this.refreshTimer);
    this.refreshTimer = setTimeout(() => void this.refresh(), 250);
  },

  async refresh() {
    const project = String(currentProject || "").trim();
    if (!project) return;
    const id = ++this.requestId;
    // A change answered while this read is out (Stage, say) has newer
    // state: drawing this read after it would undo it on the screen.
    const change = this.changeId;
    this.setLoading(true);
    try {
      const res = await fetch(`/api/git/changes?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}`);
      const data = await res.json().catch(() => ({}));
      if (id !== this.requestId || change !== this.changeId || project !== currentProject) return;
      if (!res.ok) throw new Error(data.error || `Source control failed (${res.status})`);
      this.apply(project, data);
    } catch (err) {
      if (id !== this.requestId || change !== this.changeId) return;
      this.data = null;
      this.render(scSentence(err.message));
      this.syncChrome();
    } finally {
      if (id === this.requestId) this.setLoading(false);
    }
  },

  apply(project, answer) {
    this.project = project;
    this.data = answer.changes || null;
    this.count = Number(answer.count) || 0;
    this.render();
    this.syncChrome();
    window.PullRequests?.onSourceControl?.(this.data);
    // The worktree list reloads with the first read that lands after a switch
    // or the pane opening: a later read can overtake the one that started it.
    if (this.worktreesDue && this.active && this.data?.repo) {
      this.worktreesDue = false;
      void window.Worktrees?.refresh?.();
    }
    window.Worktrees?.render?.();
    window.TaskReview?.onSourceControl?.(this.data);
  },

  /** POST to one of the panel's endpoints for the current project. */
  async request(endpoint, body = {}) {
    const project = currentProject;
    const res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project, ...body }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(scSentence(data.error || `Request failed (${res.status})`));
      err.status = res.status;
      err.data = data;
      throw err;
    }
    if (data.changes && project === currentProject) {
      this.changeId += 1;
      this.apply(project, data);
    }
    return data;
  },

  /** Run one change at a time; errors become a toast. */
  async run(task) {
    if (this.busy) return null;
    this.busy = true;
    this.setLoading(true);
    try {
      return await task();
    } catch (err) {
      showToast(scSentence(err.message), "error");
      return null;
    } finally {
      this.busy = false;
      this.setLoading(false);
      this.syncCommitBox();
    }
  },

  setLoading(on) {
    document.getElementById("sourceControlView")?.classList.toggle("is-loading", !!on);
  },

  // ── Rendering ─────────────────────────────────────────────────────────

  render(error = "") {
    const body = document.getElementById("scBody");
    if (!body) return;
    const data = this.data;
    const notice = document.getElementById("scNotice");
    const commitBox = document.getElementById("scCommitBox");
    this.renderBranchRow();

    if (notice) {
      notice.hidden = !data?.busy;
      notice.innerHTML = data?.busy
        ? `<span class="codicon codicon-warning" aria-hidden="true"></span><span>A ${escapeHTML(data.busy)} is in progress. Resolve the conflicts, stage the files, then commit.</span>`
        : "";
    }
    if (error) {
      commitBox?.classList.add("hidden");
      scSetHTML(body, this.emptyHTML("error", "Source control isn't available", error));
      return;
    }
    if (!data) {
      commitBox?.classList.add("hidden");
      scSetHTML(body, `<div class="sc-skeleton" aria-hidden="true"><span></span><span></span><span></span></div>`);
      return;
    }
    if (!data.repo) {
      commitBox?.classList.add("hidden");
      scSetHTML(body, this.emptyHTML(
        "source-control",
        "This folder isn't in git",
        "Start a repository to track changes, commit them and work on branches.",
        `<button type="button" class="sc-primary" data-action="init"><span class="codicon codicon-repo" aria-hidden="true"></span>Start a git repository</button>`
      ));
      return;
    }
    commitBox?.classList.remove("hidden");
    const message = document.getElementById("scMessage");
    if (message && document.activeElement !== message) {
      message.value = this.drafts[this.project] || "";
      this.growMessage();
    }
    this.syncCommitBox();

    if (this.count === 0) {
      scSetHTML(body, this.emptyHTML(
        "git-commit is-clean",
        "No changes",
        `Every file matches the last commit${data.branch && !data.detached ? ` on <strong>${escapeHTML(data.branch)}</strong>` : ""}.`
      ));
      return;
    }
    scSetHTML(body, SC_GROUPS.map((group) => this.groupHTML(group, data[group.key] || [])).join(""));
  },

  emptyHTML(icon, title, text, action = "") {
    return `<div class="sc-empty">
      <span class="sc-empty-icon codicon codicon-${icon}" aria-hidden="true"></span>
      <p class="sc-empty-title">${escapeHTML(title)}</p>
      <p class="sc-empty-text">${text}</p>
      ${action}
    </div>`;
  },

  groupHTML(group, files) {
    if (!files.length) return "";
    const open = !this.collapsed.has(group.key);
    const actions = {
      staged: `<button type="button" class="sc-icon-btn" data-action="unstage-all" title="Unstage all" aria-label="Unstage all"><span class="codicon codicon-remove"></span></button>`,
      changes: `<button type="button" class="sc-icon-btn" data-action="discard-all" title="Discard all changes" aria-label="Discard all changes"><span class="codicon codicon-discard"></span></button>
        <button type="button" class="sc-icon-btn" data-action="stage-all" title="Stage all (leaves .env and dependencies out)" aria-label="Stage all"><span class="codicon codicon-add"></span></button>`,
      conflicts: "",
    }[group.key];
    return `<section class="sc-group" data-group="${group.key}">
      <div class="sc-group-head" role="button" tabindex="0" aria-expanded="${open}" data-action="toggle">
        <span class="codicon codicon-chevron-${open ? "down" : "right"}" aria-hidden="true"></span>
        <span class="sc-group-title">${group.title}</span>
        <span class="sc-group-actions">${actions}</span>
        <span class="sc-group-count">${files.length}</span>
      </div>
      ${open ? `<div class="sc-group-files">${files.map((f) => this.rowHTML(group.key, f)).join("")}</div>` : ""}
    </section>`;
  },

  rowHTML(group, file) {
    const { name, dir } = scSplitPath(file.path);
    const status = SC_STATUS[file.status] ? file.status : "M";
    const where = file.from ? `from ${file.from}` : dir;
    const isOpen = currentFilePath === file.path && window.SpinDiff?.isOpen?.() && editorView === "editor";
    const button = (action, icon, title) =>
      `<button type="button" class="sc-icon-btn" data-action="${action}" title="${title}" aria-label="${title} ${escapeHTML(name)}"><span class="codicon codicon-${icon}"></span></button>`;
    const actions = [
      status !== "D" ? button("open", "go-to-file", "Open file") : "",
      group === "changes" ? button("discard", "discard", "Discard changes") : "",
      group === "staged" ? button("unstage", "remove", "Unstage") : button("stage", "add", group === "conflicts" ? "Mark as resolved" : "Stage"),
    ].join("");
    return `<div class="sc-row${isOpen ? " is-open" : ""}" role="button" tabindex="0" data-group="${group}" data-path="${escapeHTML(file.path)}"
        data-status="${status}" title="${escapeHTML(file.path)} · ${SC_STATUS[status]}">
      <img class="sc-row-icon" src="${fileIconSrc(name, false, false)}" alt="" width="16" height="16" decoding="async" />
      <span class="sc-row-name${status === "D" ? " is-deleted" : ""}">${escapeHTML(name)}</span>
      <span class="sc-row-dir">${escapeHTML(where)}</span>
      <span class="sc-row-actions">${actions}</span>
      <span class="sc-status sc-status-${status.toLowerCase()}" aria-label="${SC_STATUS[status]}">${status}</span>
    </div>`;
  },

  renderBranchRow() {
    const row = document.getElementById("scBranchRow");
    if (!row) return;
    const data = this.data;
    if (!data?.repo) {
      scSetHTML(row, "");
      row.hidden = true;
      return;
    }
    row.hidden = false;
    const name = data.detached ? `${data.branch} (detached)` : data.branch || "main";
    const inside = data.insideRepo
      ? `<p class="sc-branch-note"><span class="codicon codicon-info" aria-hidden="true"></span>Part of the repository at ${escapeHTML(data.insideRepo)}; its branch is that whole repository's.</p>`
      : "";
    const html = `<button type="button" class="sc-branch" title="Switch or create a branch" aria-haspopup="dialog">
        <span class="codicon codicon-git-branch" aria-hidden="true"></span>
        <span class="sc-branch-name">${escapeHTML(name)}</span>
        <span class="codicon codicon-chevron-down" aria-hidden="true"></span>
      </button>${inside}`;
    if (!scSetHTML(row, html)) return;
    row.querySelector(".sc-branch").addEventListener("click", (event) => {
      event.stopPropagation();
      if (this.menu) this.closeBranchMenu();
      else void this.openBranchMenu(event.currentTarget);
    });
  },

  /** The count on the explorer's button and the branch in the top bar. */
  syncChrome() {
    const badge = document.getElementById("sourceControlCount");
    if (badge) {
      badge.textContent = this.count > 99 ? "99+" : String(this.count);
      badge.hidden = !this.count;
    }
    const button = document.getElementById("sourceControlButton");
    if (button) {
      const label = this.count ? `Source control (${this.count} changed file${this.count === 1 ? "" : "s"})` : "Source control";
      button.title = label;
      button.setAttribute("aria-label", label);
    }
    const switcher = document.getElementById("branchSwitcher");
    const data = this.data;
    if (switcher) {
      const show = !!(currentProject && data?.repo);
      switcher.hidden = !show;
      if (show) {
        document.getElementById("branchSwitcherName").textContent = data.detached ? data.branch : data.branch || "main";
        switcher.classList.toggle("has-changes", this.count > 0);
        switcher.title = data.detached
          ? `HEAD is detached at ${data.branch}. Switch to a branch, or make one here.`
          : `On ${data.branch}${this.count ? ` with ${this.count} changed file${this.count === 1 ? "" : "s"}` : ""}. Switch or create a branch.`;
      }
    }
  },

  syncCommitBox() {
    const data = this.data;
    const staged = data?.staged?.length || 0;
    const changes = data?.changes?.length || 0;
    const message = document.getElementById("scMessage");
    const commit = document.getElementById("scCommitButton");
    const label = document.getElementById("scCommitLabel");
    const suggest = document.getElementById("scSuggestButton");
    const hasMessage = !!message?.value.trim();
    if (label) label.textContent = staged || !changes ? "Commit" : "Stage all & commit";
    if (commit) {
      commit.disabled = this.busy || !hasMessage || (!staged && !changes) || !!data?.conflicts?.length;
      commit.title = data?.conflicts?.length
        ? "Resolve and stage the conflicts first"
        : !hasMessage
          ? "Write a message first"
          : staged
            ? `Commit ${staged} staged file${staged === 1 ? "" : "s"} (${navigator.platform.includes("Mac") ? "⌘" : "Ctrl+"}Enter)`
            : "Stage every change (leaving .env and dependencies out) and commit";
    }
    if (suggest) {
      suggest.disabled = this.busy || !staged;
      suggest.title = staged ? "Suggest a message from what's staged" : "Stage files to get a suggestion";
    }
  },

  growMessage() {
    const message = document.getElementById("scMessage");
    if (!message) return;
    message.style.height = "auto";
    message.style.height = `${Math.min(message.scrollHeight, 132)}px`;
  },

  // ── Actions ───────────────────────────────────────────────────────────

  onBodyClick(event) {
    const button = event.target.closest("[data-action]");
    const row = event.target.closest(".sc-row");
    const group = event.target.closest(".sc-group")?.dataset.group;
    if (button) {
      event.stopPropagation();
      const action = button.dataset.action;
      const path = row?.dataset.path;
      switch (action) {
        case "toggle":
          if (this.collapsed.has(group)) this.collapsed.delete(group);
          else this.collapsed.add(group);
          this.render();
          return;
        case "init":
          void this.run(() => this.request("/api/git/init"));
          return;
        case "open":
          void this.openFileOnly(path);
          return;
        case "stage":
          void this.run(() => this.request("/api/git/stage", { paths: [path] }));
          return;
        case "unstage":
          void this.run(() => this.request("/api/git/unstage", { paths: this.withRenameSource(path) }));
          return;
        case "discard":
          void this.discard([path]);
          return;
        case "stage-all":
          void this.stageAll();
          return;
        case "unstage-all":
          void this.run(() => this.request("/api/git/unstage"));
          return;
        case "discard-all":
          void this.discard((this.data?.changes || []).map((f) => f.path));
          return;
      }
      return;
    }
    if (row) void this.openDiff(row.dataset.path, row.dataset.status);
  },

  /** A staged rename is two paths to git: where it went and where it was. */
  withRenameSource(path) {
    const from = (this.data?.staged || []).find((f) => f.path === path)?.from;
    return from ? [path, from] : [path];
  },

  async stageAll() {
    const data = await this.run(() => this.request("/api/git/stage"));
    const left = data?.changes?.changes || [];
    if (data && left.length) {
      const names = left.slice(0, 3).map((f) => f.path).join(", ");
      showToast(
        `Left ${names}${left.length > 3 ? ` and ${left.length - 3} more` : ""} out: Stage all never stages secrets or dependencies. Stage a file on its own to commit it.`,
        "info"
      );
    }
  },

  async discard(paths) {
    paths = paths.filter(Boolean);
    if (!paths.length || this.busy) return;
    const files = (this.data?.changes || []).filter((f) => paths.includes(f.path));
    const untracked = files.filter((f) => f.status === "U").length;
    const one = paths.length === 1 ? scSplitPath(paths[0]).name : "";
    const ok = await showConfirmDialog({
      title: one ? `Discard changes to ${one}?` : `Discard changes to ${paths.length} files?`,
      subtitle: currentProject,
      lines: [
        untracked === paths.length
          ? `${one ? "It isn't" : "They aren't"} in git yet, so ${one ? "it" : "they"} will be deleted.`
          : untracked
            ? `They go back to how they are in the last commit, and the ${untracked} not in git yet ${untracked === 1 ? "is" : "are"} deleted.`
            : `${one ? "It goes" : "They go"} back to how ${one ? "it is" : "they are"} in the last commit.`,
        "SpinUI saves the current files first as a snapshot, so this can be undone.",
      ],
      confirmLabel: "Discard",
      tone: "danger",
    });
    if (!ok) return;
    const touchesOpenFile = paths.includes(currentFilePath);
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    const data = await this.run(() => this.request("/api/git/discard", { paths }));
    if (!data) return;
    showToast(
      data.saved
        ? `Discarded. The files are saved as snapshot ${String(data.saved).slice(0, 7)} if you need them back.`
        : "Discarded.",
      "success"
    );
    await this.afterFilesReplaced(touchesOpenFile);
  },

  async commit() {
    const message = document.getElementById("scMessage");
    const text = message?.value.trim() || "";
    if (!text) {
      message?.focus();
      return;
    }
    if (this.busy || !this.data?.repo) return;
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    const result = await this.run(async () => {
      if (!this.data.staged.length) {
        const staged = await this.request("/api/git/stage");
        if (!staged.changes?.staged?.length) {
          throw new Error("Nothing to commit: only files Stage all leaves out (.env, dependencies) have changed. Stage one on its own to commit it.");
        }
      }
      return this.request("/api/git/commit", { message: text });
    });
    if (!result) return;
    if (message) message.value = "";
    delete this.drafts[this.project];
    this.growMessage();
    this.syncCommitBox();
    const branch = this.data?.branch;
    showToast(`Committed ${result.hash}${branch ? ` on ${branch}` : ""}`, "success");
    window.FileHistory?.onCommit?.(currentProject);
    void window.GitHub?.refresh?.();
    void window.PullRequests?.refreshCard?.();
    void refreshGitFileStatus();
  },

  async suggest() {
    const button = document.getElementById("scSuggestButton");
    const message = document.getElementById("scMessage");
    button?.classList.add("is-thinking");
    const data = await this.run(() => this.request("/api/git/commit-message"));
    button?.classList.remove("is-thinking");
    if (!data?.message || !message) return;
    message.value = data.message;
    this.drafts[this.project] = data.message;
    this.growMessage();
    this.syncCommitBox();
    message.focus();
    message.setSelectionRange(message.value.length, message.value.length);
  },

  /** A row: the file, with its changes against the last commit. */
  async openDiff(path, status) {
    if (!path) return;
    if (status === "D") {
      showToast(`${scSplitPath(path).name} is deleted. Discard the change to bring it back.`, "info");
      return;
    }
    const opened = await openFile(path, false, { source: "source-control" });
    if (!opened) return;
    setEditorView("editor");
    await window.SpinDiff?.open?.();
    this.render();
  },

  async openFileOnly(path) {
    const opened = await openFile(path, false, { source: "source-control" });
    if (!opened) return;
    setEditorView("editor");
    window.SpinDiff?.close?.();
    this.render();
  },

  /** Files on disk were replaced (a discard, a branch switch): show them as they are now. */
  async afterFilesReplaced(reloadOpenFile = true) {
    const project = currentProject;
    await refreshProjectTreeInExplorer(project, { preserveScroll: true });
    if (reloadOpenFile && currentFilePath) {
      const path = currentFilePath;
      // The buffer's edits went to disk before the change; what's there now wins.
      setDirty(false);
      const opened = await openFile(path, true, { silent: true, source: "source-control" });
      if (!opened) await closeTab(path);
    }
    void refreshGitFileStatus();
    window.FileHistory?.onCommit?.(project);
    if (editorView === "preview") reloadPreview();
  },

  // ── Branch menu ───────────────────────────────────────────────────────

  async openBranchMenu(anchor) {
    if (!currentProject || !anchor) return;
    this.closeBranchMenu();
    const menu = document.createElement("div");
    menu.className = "branch-menu";
    menu.id = "branchMenu";
    menu.setAttribute("role", "dialog");
    menu.setAttribute("aria-label", "Switch branch");
    menu.innerHTML = `
      <div class="branch-menu-search">
        <span class="codicon codicon-search" aria-hidden="true"></span>
        <input type="text" class="branch-menu-input" placeholder="Switch to a branch, or name a new one" aria-label="Branch name" spellcheck="false" autocomplete="off" />
      </div>
      <div class="branch-menu-list" role="listbox" aria-label="Branches"><div class="branch-menu-loading">Loading branches…</div></div>
      <div class="branch-menu-error" hidden></div>
      <div class="branch-menu-foot">
        <button type="button" class="branch-menu-task" data-kind="task">
          <span class="codicon codicon-add" aria-hidden="true"></span>
          <span class="branch-menu-name">New task in a worktree…</span>
        </button>
      </div>`;
    document.body.append(menu);
    this.menu = menu;
    this.menuAnchor = anchor;
    this.menuBranches = [];
    this.menuActive = 0;
    anchor.setAttribute("aria-expanded", "true");
    this.placeBranchMenu();

    const input = menu.querySelector(".branch-menu-input");
    input.addEventListener("input", () => {
      this.menuActive = 0;
      this.renderBranchMenu();
    });
    // On the menu, not the input: after a click an item has focus, and
    // Escape should still close it.
    menu.addEventListener("keydown", (event) => this.onBranchMenuKey(event));
    menu.querySelector(".branch-menu-list").addEventListener("click", (event) => {
      const item = event.target.closest(".branch-menu-item");
      if (item) void this.pickBranchItem(item);
    });
    menu.querySelector(".branch-menu-task").addEventListener("click", () => {
      this.closeBranchMenu();
      void window.Worktrees?.openCreate?.();
    });
    menu.addEventListener("mousemove", (event) => {
      const item = event.target.closest(".branch-menu-item");
      if (!item) return;
      const index = Number(item.dataset.index);
      if (index !== this.menuActive) {
        this.menuActive = index;
        this.syncBranchMenuActive();
      }
    });
    input.focus();

    try {
      const res = await fetch(`/api/git/branches?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}`);
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "Couldn't list the branches");
      if (this.menu !== menu) return;
      this.menuBranches = data.branches || [];
      this.menuInside = data.insideRepo || "";
      this.renderBranchMenu();
    } catch (err) {
      if (this.menu === menu) this.showBranchMenuError(err.message);
    }
  },

  placeBranchMenu() {
    if (!this.menu || !this.menuAnchor) return;
    const rect = this.menuAnchor.getBoundingClientRect();
    const width = Math.min(320, window.innerWidth - 16);
    const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
    this.menu.style.width = `${width}px`;
    this.menu.style.left = `${left}px`;
    this.menu.style.top = `${rect.bottom + 6}px`;
  },

  closeBranchMenu() {
    if (!this.menu) return;
    this.menu.remove();
    this.menu = null;
    this.menuAnchor?.setAttribute("aria-expanded", "false");
    this.menuAnchor = null;
  },

  /** The menu's items: a new branch when the name typed isn't one, then the matches. */
  branchMenuItems() {
    const query = this.menu?.querySelector(".branch-menu-input").value.trim() || "";
    const lower = query.toLowerCase();
    const matches = this.menuBranches.filter((b) => !lower || b.name.toLowerCase().includes(lower));
    const exact = this.menuBranches.some((b) => b.name === query);
    const items = [];
    if (query && !exact) items.push({ kind: "create", name: query });
    for (const b of matches) items.push({ kind: "branch", ...b });
    if (!query) items.push({ kind: "hint" });
    return items;
  },

  renderBranchMenu() {
    if (!this.menu) return;
    const list = this.menu.querySelector(".branch-menu-list");
    const items = this.branchMenuItems();
    this.menuItems = items;
    const from = this.data?.detached ? this.data.branch : this.data?.branch || "HEAD";
    list.innerHTML = items
      .map((item, index) => {
        if (item.kind === "hint") {
          return `<div class="branch-menu-hint"><span class="codicon codicon-lightbulb" aria-hidden="true"></span>Type a new name to make a branch from ${escapeHTML(from)}.</div>`;
        }
        if (item.kind === "create") {
          return `<button type="button" class="branch-menu-item is-create" role="option" data-index="${index}" data-kind="create">
            <span class="codicon codicon-add" aria-hidden="true"></span>
            <span class="branch-menu-name">Create branch <strong>${escapeHTML(item.name)}</strong></span>
            <span class="branch-menu-meta">from ${escapeHTML(from)}</span>
          </button>`;
        }
        const sync = [
          item.ahead ? `<span class="branch-menu-sync" title="${item.ahead} commit${item.ahead === 1 ? "" : "s"} to push">↑${item.ahead}</span>` : "",
          item.behind ? `<span class="branch-menu-sync" title="${item.behind} commit${item.behind === 1 ? "" : "s"} to pull">↓${item.behind}</span>` : "",
          item.gone ? `<span class="branch-menu-sync is-gone" title="Its branch on the remote was deleted">gone</span>` : "",
        ].join("");
        if (item.worktree) {
          return `<button type="button" class="branch-menu-item is-worktree" role="option" aria-selected="false" data-index="${index}" data-kind="branch" data-branch="${escapeHTML(item.name)}"
              title="Checked out in ${escapeHTML(item.worktree)}: opens that folder">
            <span class="codicon codicon-folder-opened" aria-hidden="true"></span>
            <span class="branch-menu-name">${escapeHTML(item.name)}</span>
            ${sync}
            <span class="branch-menu-tag">worktree</span>
          </button>`;
        }
        return `<button type="button" class="branch-menu-item${item.current ? " is-current" : ""}" role="option" aria-selected="${!!item.current}" data-index="${index}" data-kind="branch" data-branch="${escapeHTML(item.name)}">
          <span class="codicon codicon-${item.current ? "check" : "git-branch"}" aria-hidden="true"></span>
          <span class="branch-menu-name">${escapeHTML(item.name)}</span>
          ${sync}
          ${item.upstream ? `<span class="branch-menu-meta">${escapeHTML(item.upstream)}</span>` : ""}
        </button>`;
      })
      .join("");
    if (!items.some((i) => i.kind !== "hint")) {
      list.insertAdjacentHTML("afterbegin", `<div class="branch-menu-loading">No branch matches.</div>`);
    }
    if (this.menuInside) {
      list.insertAdjacentHTML(
        "beforeend",
        `<div class="branch-menu-note"><span class="codicon codicon-info" aria-hidden="true"></span>Switching changes the branch of the whole repository at ${escapeHTML(this.menuInside)}.</div>`
      );
    }
    this.syncBranchMenuActive();
  },

  syncBranchMenuActive() {
    const items = [...(this.menu?.querySelectorAll(".branch-menu-item") || [])];
    if (!items.length) return;
    const active = Math.max(0, Math.min(this.menuActive, items.length - 1));
    this.menuActive = active;
    items.forEach((el, i) => el.classList.toggle("is-active", i === active));
    items[active].scrollIntoView({ block: "nearest" });
  },

  onBranchMenuKey(event) {
    const items = [...(this.menu?.querySelectorAll(".branch-menu-item") || [])];
    if (event.key === "Escape") {
      event.preventDefault();
      const anchor = this.menuAnchor;
      this.closeBranchMenu();
      anchor?.focus();
    } else if (!event.target.classList?.contains("branch-menu-input")) {
      // A button with focus (Show changes, say) keeps its own keys.
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!items.length) return;
      this.menuActive = (this.menuActive + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      this.syncBranchMenuActive();
    } else if (event.key === "Enter") {
      event.preventDefault();
      const item = items[this.menuActive];
      if (item) void this.pickBranchItem(item);
    }
  },

  showBranchMenuError(text) {
    const box = this.menu?.querySelector(".branch-menu-error");
    if (!box) return;
    box.hidden = !text;
    box.innerHTML = text
      ? `<span class="codicon codicon-error" aria-hidden="true"></span><span>${escapeHTML(scSentence(text))}</span>`
      : "";
  },

  async pickBranchItem(item) {
    const index = Number(item.dataset.index);
    const picked = this.menuItems?.[index];
    if (!picked || this.busy) return;
    if (picked.kind === "branch" && picked.current) {
      this.closeBranchMenu();
      return;
    }
    // Another folder has it: open that folder rather than switch this one.
    if (picked.kind === "branch" && picked.worktree) {
      this.closeBranchMenu();
      await window.Worktrees?.open?.(picked.worktree);
      return;
    }
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    const action = picked.kind === "create" ? "create" : "switch";
    this.showBranchMenuError("");
    this.menu?.classList.add("is-busy");
    this.busy = true;
    try {
      await this.request("/api/git/branch", { action, name: picked.name });
    } catch (err) {
      this.menu?.classList.remove("is-busy");
      this.showBranchMenuError(err.message);
      this.menu?.querySelector(".branch-menu-input")?.focus();
      if (err.status === 409 && this.menu && !this.menu.querySelector(".branch-menu-show")) {
        const worktree = err.data?.worktree;
        const show = document.createElement("button");
        show.type = "button";
        show.className = "branch-menu-show";
        show.textContent = worktree ? "Open its worktree" : "Show changes";
        show.addEventListener("click", () => {
          this.closeBranchMenu();
          if (worktree) void window.Worktrees?.open?.(worktree);
          else void this.open();
        });
        this.menu.querySelector(".branch-menu-error").append(show);
      }
      return;
    } finally {
      this.busy = false;
    }
    this.closeBranchMenu();
    showToast(action === "create" ? `Made branch ${picked.name} and switched to it` : `Switched to ${picked.name}`, "success");
    if (action === "switch") await this.afterFilesReplaced(true);
    void window.GitHub?.refresh?.();
  },
};

window.SourceControl = SourceControl;
