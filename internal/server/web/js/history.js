/**
 * SpinUI — file history.
 *
 * Lists the project's commits and lets the user restore any of them. This is a
 * files-only rewind and deliberately independent of the chat: reverting a chat
 * turn rewinds conversation and files together, while this rewinds files alone
 * so you can look at an earlier state without losing the discussion.
 *
 * Depends on globals from app.js (currentSessionId, currentProject, showToast,
 * refreshProjectTreeInExplorer), all touched only after app.js has loaded.
 */

const FileHistory = {
  commits: [],
  head: "",
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("historyButton")?.addEventListener("click", () => this.open());
    document.getElementById("historyCloseButton")?.addEventListener("click", () => this.close());
  },

  async open() {
    if (!currentProject) {
      showToast("Open a project first", "info");
      return;
    }
    const dialog = document.getElementById("historyDialog");
    if (!dialog) return;

    const subtitle = document.getElementById("historySubtitle");
    if (subtitle) subtitle.textContent = currentProject;

    dialog.showModal();
    this.renderMessage("Loading…");
    await this.load();
  },

  close() {
    document.getElementById("historyDialog")?.close();
  },

  async load() {
    try {
      const res = await fetch(
        `/api/git/log?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}`
      );
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not read history");
      this.commits = data.commits || [];
      this.head = data.head || "";
      this.render(data.dirty);
    } catch (err) {
      this.renderMessage(err.message);
    }
  },

  renderMessage(text) {
    const body = document.getElementById("historyBody");
    if (body) body.innerHTML = `<p class="history-empty"></p>`;
    if (body) body.querySelector(".history-empty").textContent = text;
  },

  render(dirty) {
    const body = document.getElementById("historyBody");
    if (!body) return;

    if (this.commits.length === 0) {
      this.renderMessage("No changes recorded yet.");
      return;
    }

    body.innerHTML = "";

    if (dirty) {
      const note = document.createElement("p");
      note.className = "history-dirty";
      note.textContent = "This project has uncommitted edits. Restoring will save them as a new entry first, so nothing is lost.";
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

      const msg = document.createElement("p");
      msg.className = "history-message";
      msg.textContent = this.cleanMessage(commit.message);

      const meta = document.createElement("p");
      meta.className = "history-meta";
      meta.textContent = `${commit.shortHash} · ${this.formatDate(commit.date)}`;

      main.append(msg, meta);
      item.append(main);

      if (commit.fullHash === this.head) {
        const badge = document.createElement("span");
        badge.className = "history-current";
        badge.textContent = "Current";
        item.append(badge);
      } else {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "history-restore";
        btn.textContent = "Restore";
        btn.addEventListener("click", () => this.restore(commit));
        item.append(btn);
      }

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
    const label = this.cleanMessage(commit.message);
    const ok = window.confirm(
      `Restore the project to "${label}" (${commit.shortHash})?\n\n` +
        `Files will be reset to that point. Anything uncommitted is saved as a new entry first, so you can come back.`
    );
    if (!ok) return;

    try {
      const res = await fetch("/api/git/rollback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId: currentSessionId,
          project: currentProject,
          commit: commit.fullHash,
        }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Restore failed");

      showToast(`Restored to ${commit.shortHash}`, "success");
      await this.load();
      await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
      window.StudioEditor?.setView?.("editor");
    } catch (err) {
      showToast(err.message, "error");
    }
  },
};

window.FileHistory = FileHistory;
