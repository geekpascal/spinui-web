/**
 * SpinUI — clone a GitHub repository into the workspace.
 *
 * Two ways in: paste any repository URL, or pick from the repositories the
 * configured token can reach. Public repositories clone with no token at all,
 * so the picker is a convenience rather than a requirement.
 *
 * Depends on globals from app.js (currentSessionId, showToast, loadApps,
 * showGlobalLoading, hideGlobalLoading), touched only after app.js has loaded.
 */

const CloneRepo = {
  repos: [],
  _bound: false,
  _busy: false,
  _loadedFor: null,

  bindUI() {
    if (this._bound) return;
    this._bound = true;

    document.getElementById("startCloneRepo")?.addEventListener("click", () => this.open());
    document.getElementById("cloneRepoButton")?.addEventListener("click", () => this.open());
    document.getElementById("cloneCloseButton")?.addEventListener("click", () => this.close());
    document.getElementById("clonePrimaryButton")?.addEventListener("click", () => void this.submit());

    document.getElementById("cloneUrlInput")?.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        void this.submit();
      }
    });
    document.getElementById("cloneFilterInput")?.addEventListener("input", () => this.renderRepos());
  },

  open() {
    const dialog = document.getElementById("cloneDialog");
    if (!dialog) return;
    if (!dialog.open) dialog.showModal();

    const url = document.getElementById("cloneUrlInput");
    if (url) {
      url.value = "";
      url.focus();
    }
    const filter = document.getElementById("cloneFilterInput");
    if (filter) filter.value = "";

    void this.loadRepos();
  },

  close() {
    document.getElementById("cloneDialog")?.close();
  },

  note(text) {
    const el = document.getElementById("cloneStatusNote");
    if (el) el.textContent = text || "";
  },

  // ── Repository picker ───────────────────────────────────────

  /** Fetch the account's repositories once per session token state. */
  async loadRepos() {
    const picker = document.getElementById("clonePicker");
    this.note("Any public repository works without a token.");

    try {
      const res = await fetch("/api/github/repos");
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not list repositories");

      if (!data.configured) {
        this.repos = [];
        if (picker) picker.hidden = true;
        this.note(
          "Paste any public repository URL to clone it. Add a GitHub token in Publish to GitHub to clone private repositories and pick from your own."
        );
        return;
      }

      this.repos = data.repos || [];
      if (picker) picker.hidden = this.repos.length === 0;
      this.note(
        this.repos.length
          ? "Pick one of your repositories, or paste any repository URL."
          : "No repositories found on your account — paste a URL to clone one."
      );
      this.renderRepos();
    } catch (err) {
      this.repos = [];
      if (picker) picker.hidden = true;
      this.note(`Could not list your repositories (${err.message}). Paste a URL instead.`);
    }
  },

  renderRepos() {
    const list = document.getElementById("cloneRepoList");
    if (!list) return;

    const needle = (document.getElementById("cloneFilterInput")?.value || "").trim().toLowerCase();
    const matches = needle
      ? this.repos.filter((repo) => repo.full_name.toLowerCase().includes(needle))
      : this.repos;

    list.replaceChildren();
    if (matches.length === 0) {
      const empty = document.createElement("li");
      empty.className = "clone-repo-empty";
      empty.textContent = "No repositories match that filter.";
      list.append(empty);
      return;
    }

    for (const repo of matches.slice(0, 60)) {
      const li = document.createElement("li");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "clone-repo";

      const icon = document.createElement("span");
      icon.className = `codicon codicon-${repo.private ? "lock" : repo.fork ? "repo-forked" : "repo"}`;

      const copy = document.createElement("span");
      copy.className = "clone-repo-copy";
      const name = document.createElement("strong");
      name.textContent = repo.full_name;
      const meta = document.createElement("small");
      meta.textContent = [repo.language, repo.description].filter(Boolean).join(" — ") || "No description";
      copy.append(name, meta);

      btn.append(icon, copy);
      btn.addEventListener("click", () => {
        const input = document.getElementById("cloneUrlInput");
        if (input) input.value = repo.html_url;
        void this.submit(repo.default_branch);
      });

      li.append(btn);
      list.append(li);
    }
  },

  // ── Clone ───────────────────────────────────────────────────

  async submit(branch = "") {
    if (this._busy) return;

    const input = document.getElementById("cloneUrlInput");
    const url = input?.value.trim();
    if (!url) {
      this.note("Paste a repository URL, or pick one from the list.");
      input?.focus();
      return;
    }

    const btn = document.getElementById("clonePrimaryButton");
    const label = btn?.textContent;
    this._busy = true;
    if (btn) {
      btn.disabled = true;
      btn.textContent = "Cloning…";
    }
    // Cloning a large repository is not quick; say so rather than looking stuck.
    showGlobalLoading("Cloning repository…");

    try {
      const res = await fetch("/api/github/clone", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: currentSessionId, url, branch }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not clone repository");

      this.close();
      showToast(`Cloned ${data.fullName}`, "success");

      await loadApps(data.name, { autoSelect: false });
      await window.Start?.refreshProjects?.();
      await window.Start?.openProject?.(data.name);
    } catch (err) {
      this.note(err.message);
      showToast(err.message, "error", { duration: 7000 });
    } finally {
      this._busy = false;
      hideGlobalLoading();
      if (btn) {
        btn.disabled = false;
        btn.textContent = label || "Clone repository";
      }
    }
  },
};

window.CloneRepo = CloneRepo;
