/**
 * SpinUI — file history (sidebar pane).
 *
 * Replaces the explorer with a git history view for the *active* project only:
 * branch/remote status, commit list, and restore. Files-only rewind — chat is
 * left alone.
 *
 * Depends on globals from app.js (currentSessionId, currentProject, showToast,
 * refreshProjectTreeInExplorer) and MORPHING_INFINITY_SVG from utils.js.
 */

const FileHistory = {
  commits: [],
  head: "",
  remote: null,
  dirty: false,
  active: false,
  /** Project this pane is currently showing history for. */
  project: "",
  /** What the list on screen was drawn from, so a quiet read that finds nothing new leaves it be. */
  shown: "",
  requestId: 0,
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("historyButton")?.addEventListener("click", () => {
      if (this.active) this.close();
      else void this.open();
    });
    document.getElementById("historyBackButton")?.addEventListener("click", () => this.close());
    document.getElementById("historyRefreshButton")?.addEventListener("click", () => {
      if (this.active) void this.load(currentProject);
    });
  },

  /** Keep the pane tied to the workspace project when it changes. */
  onProjectChange(projectName) {
    const name = String(projectName || "").trim();
    if (!this.active) {
      this.resetState();
      return;
    }
    if (!name) {
      this.close();
      this.resetState();
      this.renderMessage("Open a project to see its history.");
      return;
    }
    if (name === this.project && this.commits.length > 0) return;
    void this.load(name);
  },

  /**
   * Called when a project's git state may have moved: a commit (SpinUI's
   * own, or Source Control's), a command the agent ran (it can run
   * `git commit` itself), or an agent's run ending. Quietly reads the open
   * history pane again for that project.
   */
  onCommit(projectName) {
    if (!this.active) return;
    const project = String(projectName || "").trim();
    if (!project) return;
    if (this.project && project !== this.project) return;
    if (currentProject && project !== currentProject) return;
    void this.load(project, { quiet: true });
  },

  resetState() {
    this.commits = [];
    this.head = "";
    this.remote = null;
    this.dirty = false;
    this.project = "";
    this.shown = "";
    this.requestId += 1;
  },

  async open() {
    const project = String(currentProject || "").trim();
    if (!project) {
      showToast("Open a project first", "info");
      return;
    }

    const explorer = document.getElementById("explorerView");
    const history = document.getElementById("historyView");
    if (!history) return;

    window.SourceControl?.close?.();
    window.PullRequests?.close?.();
    explorer?.classList.add("hidden");
    history.classList.remove("hidden");
    document.getElementById("historyButton")?.classList.add("is-active");
    this.active = true;

    await this.load(project);
  },

  close() {
    document.getElementById("historyView")?.classList.add("hidden");
    document.getElementById("explorerView")?.classList.remove("hidden");
    document.getElementById("historyButton")?.classList.remove("is-active");
    this.active = false;
  },

  setProjectLabel(project) {
    const label = document.getElementById("historyProjectLabel");
    if (!label) return;
    label.textContent = project || "";
    label.title = project || "";
    label.hidden = !project;
  },

  renderLoading(project) {
    this.shown = "";
    this.setProjectLabel(project);
    this.renderStatus(null);
    const body = document.getElementById("historyBody");
    if (!body) return;
    body.replaceChildren();
    const wrap = document.createElement("div");
    wrap.className = "history-loading";
    wrap.innerHTML = typeof MORPHING_INFINITY_SVG === "string" ? MORPHING_INFINITY_SVG : "";
    const text = document.createElement("p");
    text.className = "history-loading-text";
    text.textContent = "Loading history…";
    wrap.append(text);
    body.append(wrap);
  },

  async load(projectName, { quiet = false } = {}) {
    const project = String(projectName || currentProject || "").trim();
    if (!project) {
      this.resetState();
      this.setProjectLabel("");
      this.renderStatus(null);
      this.renderMessage("Open a project to see its history.");
      return;
    }

    // Refuse to show another project's history while a different one is active.
    if (currentProject && project !== currentProject) {
      return;
    }

    const requestId = ++this.requestId;
    this.project = project;
    if (!quiet) this.renderLoading(project);
    else this.setProjectLabel(project);

    try {
      const res = await fetch(
        `/api/git/log?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}`
      );
      const data = await res.json();
      if (requestId !== this.requestId) return;
      if (currentProject && project !== currentProject) return;
      if (!res.ok) throw new Error(data.error || "Could not read history");
      if (data.project && data.project !== project) {
        throw new Error("History response did not match the open project");
      }

      // Quiet reads come after every command the agent runs: drawing the
      // same list again would close a message the user opened.
      const shown = JSON.stringify([project, data.commits || [], data.head || "", Boolean(data.dirty), data.remote || null]);
      if (quiet && shown === this.shown) return;

      this.commits = data.commits || [];
      this.head = data.head || "";
      this.dirty = Boolean(data.dirty);
      this.remote = data.remote || null;
      this.setProjectLabel(project);
      this.renderStatus(this.remote);
      this.render(this.dirty);
      this.shown = shown;
    } catch (err) {
      if (requestId !== this.requestId) return;
      if (quiet && this.commits.length > 0) return;
      this.renderStatus(null);
      this.renderMessage(err.message);
    }
  },

  renderStatus(remote) {
    const el = document.getElementById("historyStatus");
    if (!el) return;
    el.replaceChildren();

    if (!remote) {
      el.hidden = true;
      return;
    }
    el.hidden = false;

    const branch = document.createElement("div");
    branch.className = "history-status-row";
    const branchIcon = document.createElement("span");
    branchIcon.className = "codicon codicon-git-branch";
    branchIcon.setAttribute("aria-hidden", "true");
    const branchLabel = document.createElement("span");
    branchLabel.className = "history-status-text";
    branchLabel.textContent = remote.branch || "DETACHED";
    branchLabel.title = remote.branch || "Detached HEAD";
    branch.append(branchIcon, branchLabel);
    el.append(branch);

    const remoteRow = document.createElement("div");
    remoteRow.className = "history-status-row";
    const remoteIcon = document.createElement("span");
    remoteIcon.className = `codicon codicon-${remote.hasRemote ? "cloud" : "cloud-offline"}`;
    remoteIcon.setAttribute("aria-hidden", "true");
    const remoteLabel = document.createElement("span");
    remoteLabel.className = "history-status-text";

    if (remote.hasRemote) {
      const url = remote.remoteURL || remote.htmlURL || "Remote connected";
      let short = url;
      try {
        if (/^https?:\/\//i.test(url)) {
          const u = new URL(url);
          short = `${u.host}${u.pathname}`.replace(/\.git$/, "").replace(/\/$/, "");
        } else if (url.includes(":")) {
          short = url.replace(/^[^@]+@/, "").replace(":", "/").replace(/\.git$/, "");
        }
      } catch (_) {}
      remoteLabel.textContent = short;
      remoteLabel.title = url;
      if (remote.hasUpstream && remote.ahead > 0) {
        const ahead = document.createElement("span");
        ahead.className = "history-status-badge";
        ahead.textContent = `${remote.ahead} ahead`;
        remoteRow.append(remoteIcon, remoteLabel, ahead);
      } else if (remote.hasUpstream) {
        const synced = document.createElement("span");
        synced.className = "history-status-badge is-muted";
        synced.textContent = "synced";
        remoteRow.append(remoteIcon, remoteLabel, synced);
      } else {
        const localOnly = document.createElement("span");
        localOnly.className = "history-status-badge is-muted";
        localOnly.textContent = "no upstream";
        remoteRow.append(remoteIcon, remoteLabel, localOnly);
      }
    } else {
      const connectBtn = document.createElement("button");
      connectBtn.type = "button";
      connectBtn.className = "history-remote-connect";
      connectBtn.textContent = "Connect to GitHub";
      connectBtn.title = "Create a GitHub repository and push this project";
      connectBtn.addEventListener("click", () => {
        window.GitHub?.open?.();
      });
      remoteRow.append(remoteIcon, connectBtn);
    }
    el.append(remoteRow);
  },

  renderMessage(text) {
    this.shown = "";
    const body = document.getElementById("historyBody");
    if (!body) return;
    body.replaceChildren();
    const empty = document.createElement("p");
    empty.className = "history-empty";
    empty.textContent = text;
    body.append(empty);
  },

  render(dirty) {
    const body = document.getElementById("historyBody");
    if (!body) return;

    if (this.commits.length === 0) {
      this.renderMessage("No changes recorded yet for this project.");
      return;
    }

    body.replaceChildren();

    if (dirty) {
      const note = document.createElement("p");
      note.className = "history-dirty";
      note.textContent =
        "Uncommitted edits will be saved as a new entry before restore, so nothing is lost.";
      body.append(note);
    }

    const list = document.createElement("ol");
    list.className = "history-list";

    for (const commit of this.commits) {
      const item = document.createElement("li");
      item.className = "history-item";
      if (commit.fullHash === this.head) item.classList.add("is-head");

      const main = document.createElement("div");
      main.className = "history-item-main";

      if (typeof commit.onRemote === "boolean") {
        const icon = document.createElement("span");
        icon.className = `history-remote-icon codicon ${commit.onRemote ? "codicon-github is-remote" : "codicon-arrow-up is-local"}`;
        icon.title = commit.onRemote ? "On GitHub" : "Not pushed to GitHub yet";
        icon.setAttribute("aria-label", icon.title);
        main.append(icon);
      }

      const message = this.cleanMessage(commit.message);
      const msgBtn = document.createElement("button");
      msgBtn.type = "button";
      msgBtn.className = "history-message";
      msgBtn.textContent = message;
      msgBtn.title = "Click to expand or collapse";
      msgBtn.addEventListener("click", () => {
        msgBtn.classList.toggle("is-expanded");
      });
      main.append(msgBtn);

      const footer = document.createElement("div");
      footer.className = "history-item-footer";
      if (typeof commit.onRemote === "boolean") {
        footer.classList.add("has-remote-icon");
      }

      const meta = document.createElement("span");
      meta.className = "history-meta";
      meta.textContent = `${commit.shortHash} · ${this.formatDate(commit.date)}`;
      meta.title = commit.fullHash;
      footer.append(meta);

      if (commit.fullHash === this.head) {
        const badge = document.createElement("span");
        badge.className = "history-current";
        badge.textContent = "Current";
        footer.append(badge);
      } else {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "history-restore";
        btn.textContent = "Restore";
        btn.addEventListener("click", (event) => {
          event.stopPropagation();
          void this.restore(commit);
        });
        footer.append(btn);
      }

      item.append(main, footer);
      list.append(item);
    }

    body.append(list);
  },

  /** Agent commits are prefixed with an internal marker; drop it for display. */
  cleanMessage(message) {
    return String(message || "").replace(/^#HS:\s*/, "");
  },

  formatDate(value) {
    const date = new Date(value);
    if (isNaN(date.getTime())) return value || "";
    return date.toLocaleString(undefined, {
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  },

  async restore(commit) {
    const project = String(currentProject || "").trim();
    if (!project || project !== this.project) {
      showToast("Switch back to this project before restoring", "info");
      return;
    }

    const label = this.cleanMessage(commit.message);
    const ok = await showConfirmDialog({
      title: "Restore this version",
      subtitle: `${project} · ${commit.shortHash}`,
      lines: [
        `Restore "${label}"?`,
        "Files will be reset to that point. Your current files, including anything uncommitted, are saved first as a SpinUI snapshot, so nothing is lost and no commit is added to your branch.",
      ],
      confirmLabel: "Restore files",
      tone: "warning",
    });
    if (!ok) return;

    this.renderLoading(project);
    try {
      const res = await fetch("/api/git/rollback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId: currentSessionId,
          project,
          commit: commit.fullHash,
        }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Restore failed");
      if (currentProject !== project) return;

      showToast(
        data.saved
          ? `Restored to ${commit.shortHash}. Your previous files are saved as snapshot ${String(data.saved).slice(0, 7)}.`
          : `Restored to ${commit.shortHash}`,
        "success"
      );
      await this.load(project);
      await refreshProjectTreeInExplorer(project, { preserveScroll: true });
      window.StudioEditor?.setView?.("editor");
    } catch (err) {
      showToast(err.message, "error");
      if (currentProject === project) await this.load(project);
    }
  },
};

window.FileHistory = FileHistory;
