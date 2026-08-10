/**
 * SpinUI — publish to GitHub.
 *
 * Creates a repository for the current project and pushes it, then keeps
 * pushing on demand. The token lives in the server's environment, never in the
 * browser and never in .git/config — the UI only ever sees the account name.
 *
 * Depends on globals from app.js (currentSessionId, currentProject, showToast),
 * touched only after app.js has loaded.
 */

const GitHub = {
  status: null,
  _bound: false,
  _busy: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("githubButton")?.addEventListener("click", () => this.open());
    document.getElementById("githubCloseButton")?.addEventListener("click", () => this.close());
    document.getElementById("githubPrimaryButton")?.addEventListener("click", () => this.submit());
  },

  async open() {
    if (!currentProject) {
      showToast("Open a project first", "info");
      return;
    }
    const dialog = document.getElementById("githubDialog");
    if (!dialog) return;

    dialog.showModal();
    this.renderLoading();
    // Opening the dialog is the moment to spend a network round trip finding
    // out whether the remote has moved ahead of us.
    await this.load({ refresh: true });
  },

  close() {
    document.getElementById("githubDialog")?.close();
  },

  /** Reflect the remote state on the Publish button's status dot. */
  setStateDot(state) {
    const dot = document.getElementById("githubStateDot");
    if (!dot) return;
    dot.classList.remove("gh-ready", "gh-ahead", "gh-behind", "gh-unavailable");
    if (!this.status?.configured) {
      dot.classList.add("gh-unavailable");
      return;
    }
    const remote = this.status.remote || {};
    if (!remote.hasRemote) {
      dot.classList.add("gh-unavailable");
      return;
    }
    if (remote.behind > 0) dot.classList.add("gh-behind");
    else if (remote.ahead > 0) dot.classList.add("gh-ahead");
    else dot.classList.add("gh-ready");
  },

  /** Refresh status in the background without opening the dialog. */
  async refresh() {
    const btn = document.getElementById("githubButton");
    if (!currentProject) {
      if (btn) btn.title = "Publish this project to GitHub";
      this.status = null;
      this.setStateDot();
      return;
    }
    try {
      const res = await fetch(
        `/api/github/status?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}`
      );
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not reach GitHub");
      this.status = data;
      if (btn) btn.title = this.statusHint();
      this.setStateDot();
    } catch (err) {
      this.status = null;
      if (btn) btn.title = `GitHub unavailable: ${err.message}`;
      this.setStateDot();
    }
  },

  async load({ refresh = false } = {}) {
    try {
      const res = await fetch(
        `/api/github/status?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}` +
          (refresh ? "&refresh=1" : "")
      );
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Could not reach GitHub");
      this.status = data;
      this.render();
      const btn = document.getElementById("githubButton");
      if (btn) btn.title = this.statusHint();
      this.setStateDot();
    } catch (err) {
      this.status = null;
      this.renderMessage(err.message);
      const btn = document.getElementById("githubButton");
      if (btn) btn.title = `GitHub unavailable: ${err.message}`;
      this.setStateDot();
    }
  },

  statusHint() {
    if (!this.status) return "Publish this project to GitHub";
    if (!this.status.configured) return "GitHub not configured — click to add a token";
    const remote = this.status.remote || {};
    if (remote.hasRemote && remote.ahead > 0) {
      return `GitHub — ${remote.ahead} commit${remote.ahead === 1 ? "" : "s"} not pushed yet`;
    }
    if (remote.hasRemote && remote.behind > 0) {
      return `GitHub — ${remote.behind} commit${remote.behind === 1 ? "" : "s"} to pull`;
    }
    if (remote.hasRemote) return `GitHub — connected to ${remote.htmlURL || "repository"}`;
    return "GitHub — connected, click to create a repository";
  },

  // ── Rendering ───────────────────────────────────────────────

  body() {
    return document.getElementById("githubBody");
  },

  primary() {
    return document.getElementById("githubPrimaryButton");
  },

  renderLoading() {
    const body = this.body();
    if (body) body.innerHTML = `<p class="github-empty">Checking GitHub…</p>`;
    const btn = this.primary();
    if (btn) btn.hidden = true;
  },

  renderMessage(text) {
    const body = this.body();
    if (body) {
      body.innerHTML = "";
      const p = document.createElement("p");
      p.className = "github-empty";
      p.textContent = text;
      body.append(p);
    }
    const btn = this.primary();
    if (btn) btn.hidden = true;
  },

  render() {
    const body = this.body();
    const btn = this.primary();
    if (!body || !btn) return;

    if (!this.status?.configured) {
      body.innerHTML = "";
      const wrap = document.createElement("div");
      wrap.className = "github-setup";

      const lead = document.createElement("p");
      lead.textContent =
        this.status?.error || "SpinUI needs a GitHub token before it can publish this project.";
      wrap.append(lead);

      const steps = document.createElement("ol");
      steps.className = "github-steps";
      for (const [text, link] of [
        ["Create a personal access token with the repo scope", "https://github.com/settings/tokens/new?scopes=repo&description=SpinUI"],
        ["Add it to your .env as GITHUB_TOKEN=…", null],
        ["Restart SpinUI", null],
      ]) {
        const li = document.createElement("li");
        if (link) {
          const a = document.createElement("a");
          a.href = link;
          a.target = "_blank";
          a.rel = "noopener noreferrer";
          a.textContent = text;
          li.append(a);
        } else {
          li.textContent = text;
        }
        steps.append(li);
      }
      wrap.append(steps);

      const or = document.createElement("p");
      or.className = "github-or";
      or.textContent = "Or paste one here to use for this session:";
      wrap.append(or);

      const tokenField = document.createElement("label");
      tokenField.className = "github-field";
      tokenField.textContent = "Personal access token";
      const tokenInput = document.createElement("input");
      tokenInput.type = "password";
      tokenInput.id = "githubTokenInput";
      tokenInput.autocomplete = "off";
      tokenInput.spellcheck = false;
      tokenInput.placeholder = "ghp_…";
      tokenInput.addEventListener("keydown", (event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          void this.saveToken();
        }
      });
      tokenField.append(tokenInput);
      wrap.append(tokenField);

      const note = document.createElement("p");
      note.className = "github-note";
      note.textContent =
        "Kept in memory on the server only — never written to disk and never sent back to the browser. " +
        "It is forgotten when SpinUI restarts; put it in .env to keep it.";
      wrap.append(note);

      body.append(wrap);
      btn.textContent = "Save token";
      btn.dataset.mode = "token";
      btn.hidden = false;
      btn.disabled = false;
      return;
    }

    const remote = this.status.remote || {};
    body.innerHTML = "";

    const account = document.createElement("p");
    account.className = "github-account";
    account.textContent = `Signed in as ${this.status.login}`;
    body.append(account);

    if (remote.hasRemote) {
      const connected = document.createElement("div");
      connected.className = "github-connected";

      const link = document.createElement("a");
      link.href = remote.htmlURL;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.className = "github-repo-link";
      link.textContent = remote.htmlURL.replace(/^https:\/\/github\.com\//, "");
      connected.append(link);

      const state = document.createElement("p");
      state.className = "github-note";
      const parts = [];
      if (remote.ahead > 0) {
        parts.push(`${remote.ahead} commit${remote.ahead === 1 ? "" : "s"} to push`);
      }
      if (remote.behind > 0) {
        parts.push(`${remote.behind} commit${remote.behind === 1 ? "" : "s"} to pull`);
      }
      state.textContent = parts.length
        ? `${remote.branch}: ${parts.join(", ")}.`
        : `${remote.branch} is up to date with GitHub.`;
      connected.append(state);

      // Pushing on top of a stale branch is what produces the rejected-push
      // dead end, so offer the pull right where the count is shown.
      if (remote.behind > 0) {
        const pullBtn = document.createElement("button");
        pullBtn.type = "button";
        pullBtn.className = "material-button tonal github-pull";
        pullBtn.textContent = `Pull ${remote.behind} commit${remote.behind === 1 ? "" : "s"}`;
        pullBtn.addEventListener("click", async () => {
          pullBtn.disabled = true;
          pullBtn.textContent = "Pulling…";
          try {
            await this.pull();
          } catch (err) {
            showToast(err.message, "error", { duration: 6000 });
            pullBtn.disabled = false;
          }
        });
        connected.append(pullBtn);
      }

      body.append(connected);
      btn.textContent = remote.ahead > 0 ? "Push changes" : "Push anyway";
      btn.dataset.mode = "push";
      btn.hidden = false;
      btn.disabled = false;
      return;
    }

    // Not connected yet: collect a repo name and visibility.
    const form = document.createElement("div");
    form.className = "github-form";

    const nameLabel = document.createElement("label");
    nameLabel.className = "github-field";
    nameLabel.textContent = "Repository name";
    const nameInput = document.createElement("input");
    nameInput.type = "text";
    nameInput.id = "githubRepoName";
    nameInput.value = currentProject;
    nameInput.spellcheck = false;
    nameLabel.append(nameInput);
    form.append(nameLabel);

    const descLabel = document.createElement("label");
    descLabel.className = "github-field";
    descLabel.textContent = "Description (optional)";
    const descInput = document.createElement("input");
    descInput.type = "text";
    descInput.id = "githubRepoDescription";
    descInput.placeholder = "Built with SpinUI";
    descLabel.append(descInput);
    form.append(descLabel);

    const privacy = document.createElement("label");
    privacy.className = "github-checkbox";
    const privateInput = document.createElement("input");
    privateInput.type = "checkbox";
    privateInput.id = "githubRepoPrivate";
    privateInput.checked = true;
    privacy.append(privateInput, document.createTextNode("Private repository"));
    form.append(privacy);

    body.append(form);

    btn.textContent = "Create and push";
    btn.dataset.mode = "publish";
    btn.hidden = false;
    btn.disabled = false;
  },

  // ── Actions ─────────────────────────────────────────────────

  async submit() {
    if (this._busy) return;
    const btn = this.primary();
    const mode = btn?.dataset.mode;
    if (!mode) return;

    this._busy = true;
    const label = btn.textContent;
    btn.disabled = true;
    btn.textContent = { publish: "Creating…", push: "Pushing…", token: "Checking…" }[mode] || "Working…";

    try {
      if (mode === "publish") {
        await this.publish();
      } else if (mode === "token") {
        await this.saveToken();
      } else {
        await this.push();
      }
    } catch (err) {
      showToast(err.message, "error", { duration: 6000 });
    } finally {
      this._busy = false;
      btn.disabled = false;
      btn.textContent = label;
    }
  },

  /** Hand a pasted token to the server, which validates and holds it. */
  async saveToken() {
    const input = document.getElementById("githubTokenInput");
    const token = input?.value.trim();
    if (!token) throw new Error("Paste a personal access token first");

    const res = await fetch("/api/github/token", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token }),
    });
    const data = await res.json();
    // Clear the field either way — the value should not linger in the DOM.
    if (input) input.value = "";
    if (!res.ok) throw new Error(data.error || "Could not verify token");

    showToast(`Connected to GitHub as ${data.login}`, "success");
    await this.load();
  },

  async publish() {
    const name = document.getElementById("githubRepoName")?.value.trim();
    const description = document.getElementById("githubRepoDescription")?.value.trim() || "";
    const isPrivate = Boolean(document.getElementById("githubRepoPrivate")?.checked);
    if (!name) throw new Error("Repository name is required");

    const res = await fetch("/api/github/publish", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        name,
        description,
        private: isPrivate,
      }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Could not publish");

    showToast(data.created ? `Created ${data.fullName}` : `Pushed to ${data.fullName}`, "success");
    await this.load();
    if (window.FileHistory?.active) {
      void window.FileHistory.load(currentProject, { quiet: true });
    }
  },

  async push() {
    const res = await fetch("/api/github/push", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project: currentProject }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Push failed");

    showToast("Pushed to GitHub", "success");
    await this.load();
    if (window.FileHistory?.active) {
      void window.FileHistory.load(currentProject, { quiet: true });
    }
  },

  /** Fast-forward the project from its remote and refresh what the UI shows. */
  async pull() {
    const res = await fetch("/api/github/pull", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project: currentProject }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Pull failed");

    showToast("Pulled from GitHub", "success");
    await this.load();
    // The working tree just changed underneath the explorer.
    await window.refreshProjectTreeInExplorer?.(currentProject, { preserveScroll: true });
    if (window.FileHistory?.active) {
      void window.FileHistory.load(currentProject, { quiet: true });
    }
  },
};

window.GitHub = GitHub;
