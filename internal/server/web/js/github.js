/**
 * SpinUI — publish to GitHub.
 *
 * Creates a repository for the current project and pushes it, then keeps
 * pushing on demand. The token lives in the server's environment, never in the
 * browser and never in .git/config — the UI only ever sees the account name.
 *
 * Depends on globals from app.js (currentSessionId, currentProject, showToast)
 * and MORPHING_INFINITY_SVG from utils.js, touched only after those load.
 */

/** Default Octocat mark used when no GitHub account is connected. */
const GITHUB_BTN_MARK_SVG = `<svg class="gh-btn-mark" viewBox="-143 145 512 512" xmlns="http://www.w3.org/2000/svg" fill="currentColor" aria-hidden="true"><path d="M113 145c-141.4 0-256 114.6-256 256s114.6 256 256 256 256-114.6 256-256S254.4 145 113 145zm159.8 415.7c-20.8 20.8-44.9 37.1-71.8 48.4-27.8 11.8-57.4 17.7-88 17.7s-60.1-6-88-17.7c-26.9-11.4-51.1-27.7-71.8-48.4-20.8-20.8-37.1-44.9-48.4-71.8C-107 461.1-113 431.5-113 401s6-60.1 17.7-88c11.4-26.9 27.7-51.1 48.4-71.8 20.9-20.8 45-37.1 71.9-48.5C52.9 181 82.5 175 113 175s60.1 6 88 17.7c26.9 11.4 51.1 27.7 71.8 48.4 20.8 20.8 37.1 44.9 48.4 71.8 11.8 27.8 17.7 57.4 17.7 88 0 30.5-6 60.1-17.7 88-11.4 26.9-27.7 51.1-48.4 71.8z"/><path d="M224.5 351.2c.9-20.1-1.8-39.6-8.6-58.6-.9-2.4-2-3.3-4.5-2.6-5.6 1.7-11.4 3-16.9 5-15.2 5.5-29.1 13.5-42.6 22.2-1.4.9-3.5 1.5-5.2 1.2-22.1-3.9-44.3-3.7-66.5-.3-2.2.3-5-.2-6.8-1.3-15.7-10.2-31.7-20.2-50-25-15.1-4-12-4.8-16.3 8.9-5.1 16.4-7.1 33.4-6 50.6.1 1.2-.8 2.7-1.6 3.8-6.6 7.9-11.7 16.6-14.8 26.4-6 19-4.8 38.2-1 57.3 7.5 37.5 32.8 63.8 70.2 70.3 19.3 3.4 39.2 3.7 57.3 5.2 20.2-1.5 38.9-1.6 57.1-4.5 31.8-5.1 55.8-22 67.8-52.7 4.2-10.7 6.5-22.4 7.9-33.8 3.1-25.2-1.2-48.8-18.4-68.7-.1-1.2-.6-2.6-.6-3.8zm-16.4 107.9c-3.3 15.6-12.4 26.3-27.6 31.8-14.7 5.4-29.9 7.6-45.4 8.6-7.5.5-15 .1-22.5.1-20.2.4-40.4-.4-59.9-6.2-24.5-7.3-35.5-21.9-36.2-47.5-.3-9.1.7-17.9 5-26.1 8.5-16.5 23.2-22.3 40.6-22.6 9.5-.1 19.1.7 28.7 1.6 20.1 1.8 40-.1 60-1.2 8.8-.5 17.8-.7 26.4.8 18.5 3.2 32.5 21.6 32.8 42.3.1 6.1-.6 12.4-1.8 18.4z"/><path d="M56.1 424.8c-5.5 5.7-7.4 12.9-7.7 19.3 0 9.6 2.8 17.3 7.7 22.3 6.8 6.9 16.1 6.7 22.6-.3 9.8-10.6 9.7-30.5 0-41-6.5-6.8-16-6.9-22.6-.3z"/><path d="M148.2 424c-11.2 10.3-11.2 33 0 43.2 6.5 5.9 15.3 5.6 21.4-.7 5.6-5.8 7.6-13.1 7.8-21-.2-7.9-2.2-15.1-7.9-20.9-6.1-5.3-14.9-5.5-21.3.4z"/></svg>`;

const GitHub = {
  status: null,
  _bound: false,
  _busy: false,
  _nameCheckTimer: null,
  _nameCheckSeq: 0,
  _nameCheck: null,
  _progress: null,
  _typedName: null,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("githubButton")?.addEventListener("click", () => this.open());
    document.getElementById("githubCloseButton")?.addEventListener("click", () => this.close());
    document.getElementById("githubPrimaryButton")?.addEventListener("click", () => this.submit());
    // Esc closes a <dialog> natively, which would hide a push that is still
    // running. The operation would finish on the server, but out of sight.
    document.getElementById("githubDialog")?.addEventListener("cancel", (event) => {
      if (this._busy) event.preventDefault();
    });
    this.updateButtonIcon();
  },

  async open() {
    if (!currentProject) {
      showToast("Open a project first", "info");
      return;
    }
    const dialog = document.getElementById("githubDialog");
    if (!dialog) return;

    dialog.showModal();
    // A fresh open starts from the project's own name again.
    this._typedName = null;
    this.renderLoading();
    // Opening the dialog is the moment to spend a network round trip finding
    // out whether the remote has moved ahead of us.
    await this.load({ refresh: true });
  },

  close() {
    if (this._busy) return;
    clearTimeout(this._nameCheckTimer);
    document.getElementById("githubDialog")?.close();
  },

  /** Reflect the remote state on the Publish button's status dot. */
  setStateDot(state) {
    const dot = document.getElementById("githubStateDot");
    if (dot) {
      dot.classList.remove("gh-ready", "gh-ahead", "gh-behind", "gh-unavailable");
      if (!this.status?.configured) {
        dot.classList.add("gh-unavailable");
      } else {
        const remote = this.status.remote || {};
        if (!remote.hasRemote) {
          dot.classList.add("gh-unavailable");
        } else if (remote.behind > 0) {
          dot.classList.add("gh-behind");
        } else if (remote.ahead > 0) {
          dot.classList.add("gh-ahead");
        } else {
          dot.classList.add("gh-ready");
        }
      }
    }
    this.updateButtonIcon();
  },

  /**
   * Swap the Publish button icon: profile avatar when connected,
   * default Octocat mark otherwise.
   */
  updateButtonIcon() {
    const slot = document.getElementById("githubButtonIcon");
    if (!slot) return;
    const avatarUrl = this.status?.configured ? this.status.avatarUrl : "";
    const current = slot.querySelector(".gh-btn-avatar");
    if (avatarUrl) {
      if (current?.getAttribute("src") === avatarUrl) return;
      const img = document.createElement("img");
      img.className = "gh-btn-avatar";
      img.src = avatarUrl;
      img.alt = "";
      img.width = 16;
      img.height = 16;
      img.decoding = "async";
      img.referrerPolicy = "no-referrer";
      slot.replaceChildren(img);
      return;
    }
    if (!slot.querySelector(".gh-btn-mark")) {
      slot.innerHTML = GITHUB_BTN_MARK_SVG;
    }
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
    if (body) {
      body.replaceChildren();
      const wrap = document.createElement("div");
      wrap.className = "gh-checking";
      wrap.setAttribute("aria-live", "polite");
      wrap.innerHTML = typeof MORPHING_INFINITY_SVG === "string" ? MORPHING_INFINITY_SVG : "";
      const text = document.createElement("p");
      text.className = "gh-checking-text";
      text.textContent = "Checking GitHub…";
      wrap.append(text);
      body.append(wrap);
    }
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

  // ── Progress panel ──────────────────────────────────────────
  //
  // The checklist is drawn entirely from what the server reports. It used to
  // advance on a 1.2s timer, which showed steps completing before the work had
  // started and could leave the last one spinning after the push was finished.

  /** Start a run: title, plus the step plan the server announced. */
  startProgress(title, steps) {
    this._progress = {
      title,
      state: "running",
      steps: steps.map((step) => ({ ...step, status: "pending", detail: "" })),
    };
    this.paintProgress();
  },

  /** Apply one step event from the server. */
  updateProgress({ id, status, label, detail }) {
    const run = this._progress;
    if (!run) return;
    const step = run.steps.find((s) => s.id === id);
    if (!step) return;
    if (label) step.label = label;
    if (status) step.status = status;
    // A step that reports itself active implies everything before it finished.
    if (status === "active") {
      for (const earlier of run.steps) {
        if (earlier === step) break;
        if (earlier.status !== "done") earlier.status = "done";
      }
    }
    if (detail !== undefined) step.detail = detail;
    this.paintProgress();
  },

  /** Attach a line of git's own output to the step it belongs to. */
  progressDetail(id, text) {
    const step = this._progress?.steps.find((s) => s.id === id);
    if (!step || step.status === "done") return;
    step.detail = text;
    this.paintProgress();
  },

  /** Close the run out: every step done, or the failing one marked. */
  endProgress(state, { title, failedId } = {}) {
    const run = this._progress;
    if (!run) return;
    run.state = state;
    if (title) run.title = title;
    if (state === "done") {
      for (const step of run.steps) step.status = "done";
    } else {
      for (const step of run.steps) {
        if (step.id === failedId) step.status = "failed";
        else if (step.status === "active") step.status = "pending";
      }
    }
    this.paintProgress();
  },

  paintProgress() {
    const body = this.body();
    const run = this._progress;
    if (!body || !run) return;
    body.innerHTML = "";

    const wrap = document.createElement("div");
    wrap.className = `gh-progress is-${run.state}`;
    wrap.setAttribute("aria-live", "polite");

    const head = document.createElement("div");
    head.className = "gh-progress-head";
    const mark = document.createElement("div");
    mark.className =
      run.state === "running" ? "gh-progress-spinner" : `gh-progress-badge is-${run.state}`;
    mark.setAttribute("aria-hidden", "true");
    const label = document.createElement("p");
    label.className = "gh-progress-title";
    label.textContent = run.title;
    head.append(mark, label);
    wrap.append(head);

    const list = document.createElement("ol");
    list.className = "gh-progress-steps";
    for (const step of run.steps) {
      const li = document.createElement("li");
      li.className = "gh-progress-step";
      if (step.status !== "pending") li.classList.add(`is-${step.status}`);

      const bullet = document.createElement("span");
      bullet.className = "gh-progress-mark";
      bullet.setAttribute("aria-hidden", "true");

      const copy = document.createElement("span");
      copy.className = "gh-progress-copy";
      const text = document.createElement("span");
      text.textContent = step.label;
      copy.append(text);
      if (step.detail) {
        const detail = document.createElement("small");
        detail.className = "gh-progress-detail";
        detail.textContent = step.detail;
        copy.append(detail);
      }

      li.append(bullet, copy);
      list.append(li);
    }
    wrap.append(list);
    body.append(wrap);
  },

  renderError(message, { repoURL, hint, title: heading } = {}) {
    const body = this.body();
    if (!body) return;
    const banner = document.createElement("div");
    banner.className = "gh-error";
    banner.setAttribute("role", "alert");

    const title = document.createElement("strong");
    title.textContent = heading || "Something went wrong";
    const detail = document.createElement("p");
    detail.textContent = message;
    banner.append(title, detail);

    // What to do about it, when the server knows. A refusal the user cannot act
    // on is the state this dialog kept leaving people in.
    if (hint) {
      const next = document.createElement("p");
      next.className = "gh-error-hint";
      next.textContent = hint;
      banner.append(next);
    }

    // Only an http(s) address is worth offering as a link — a project wired to
    // a path or an ssh remote would otherwise get a dead "open on GitHub".
    if (/^https?:\/\//.test(repoURL || "")) {
      const link = document.createElement("a");
      link.href = repoURL;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = "Open repository on GitHub";
      banner.append(link);
    }

    body.prepend(banner);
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

    const account = document.createElement("div");
    account.className = "github-account";
    if (this.status.avatarUrl) {
      const avatar = document.createElement("img");
      avatar.className = "github-avatar";
      avatar.src = this.status.avatarUrl;
      avatar.alt = "";
      account.append(avatar);
    }
    const login = document.createElement("p");
    login.textContent = `Signed in as ${this.status.login}`;
    account.append(login);

    if (remote.hasRemote) {
      const panel = document.createElement("div");
      panel.className = "gh-status-panel";
      panel.append(account);

      const link = document.createElement("a");
      link.href = remote.htmlURL;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.className = "github-repo-link";
      link.textContent = remote.htmlURL.replace(/^https:\/\/github\.com\//, "");
      panel.append(link);

      const statusRow = document.createElement("div");
      statusRow.className = "gh-status-row";

      const state = document.createElement("p");
      state.className = "gh-status-copy";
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
      statusRow.append(state);

      const badge = document.createElement("span");
      if (remote.behind > 0) {
        badge.className = "gh-sync-badge gh-sync-behind";
        badge.textContent = `${remote.behind} behind`;
      } else if (remote.ahead > 0) {
        badge.className = "gh-sync-badge gh-sync-ahead";
        badge.textContent = `${remote.ahead} unpushed`;
      } else {
        badge.className = "gh-sync-badge gh-sync-ready";
        badge.textContent = "Synced";
      }
      statusRow.append(badge);
      panel.append(statusRow);

      // Pushing on top of a stale branch is what GitHub rejects, so when the
      // remote is ahead the pull becomes the action offered — not a second
      // button next to a push that cannot succeed. When already synced there
      // is nothing to push: offer Done so the footer matches the status.
      if (remote.behind > 0) {
        const hint = document.createElement("p");
        hint.className = "gh-status-hint";
        hint.textContent =
          "GitHub has commits this project does not. Pull them first — a push would be rejected.";
        panel.append(hint);
        btn.textContent = `Pull ${remote.behind} commit${remote.behind === 1 ? "" : "s"}`;
        btn.dataset.mode = "pull";
      } else if (remote.ahead > 0) {
        btn.textContent = `Push ${remote.ahead} commit${remote.ahead === 1 ? "" : "s"}`;
        btn.dataset.mode = "push";
      } else {
        btn.textContent = "Done";
        btn.dataset.mode = "done";
      }

      body.append(panel);
      btn.hidden = false;
      btn.disabled = false;
      return;
    }

    // Not connected yet: collect a repo name and visibility.
    body.append(account);

    const form = document.createElement("div");
    form.className = "github-form";

    const nameLabel = document.createElement("label");
    nameLabel.className = "github-field";
    nameLabel.textContent = "Repository name";

    const nameRow = document.createElement("div");
    nameRow.className = "gh-name-row";
    const nameInput = document.createElement("input");
    nameInput.type = "text";
    nameInput.id = "githubRepoName";
    // Whatever the user last typed survives a re-render. Resetting to the
    // project name after a refused connect threw away the name they had chosen
    // and put a different one in front of them.
    nameInput.value = this._typedName ?? currentProject;
    nameInput.spellcheck = false;
    nameInput.autocomplete = "off";
    nameInput.setAttribute("aria-describedby", "githubNameStatus");

    const nameMark = document.createElement("span");
    nameMark.className = "gh-name-mark";
    nameMark.id = "githubNameMark";
    nameMark.setAttribute("aria-hidden", "true");

    nameRow.append(nameInput, nameMark);
    nameLabel.append(nameRow);

    const nameStatus = document.createElement("p");
    nameStatus.className = "gh-name-status";
    nameStatus.id = "githubNameStatus";
    nameStatus.setAttribute("aria-live", "polite");

    const nameGroup = document.createElement("div");
    nameGroup.className = "gh-field-group";
    nameGroup.append(nameLabel, nameStatus);

    nameInput.addEventListener("input", () => {
      this._typedName = nameInput.value;
      this.scheduleNameCheck(nameInput.value);
    });
    nameInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        void this.submit();
      }
    });

    form.append(nameGroup);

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
    btn.disabled = true;

    this._nameCheck = null;
    this.scheduleNameCheck(nameInput.value, { immediate: true });
  },

  // ── Name availability ───────────────────────────────────────

  scheduleNameCheck(raw, { immediate = false } = {}) {
    clearTimeout(this._nameCheckTimer);
    const name = String(raw || "").trim();
    this.setNameStatus({ status: name ? "checking" : "empty", message: name ? "Checking availability…" : "Enter a repository name", name });

    const run = () => void this.checkName(name);
    if (immediate) run();
    else this._nameCheckTimer = setTimeout(run, 350);
  },

  async checkName(name) {
    const seq = ++this._nameCheckSeq;
    if (!name) {
      this._nameCheck = { status: "empty", valid: false, available: false, message: "Enter a repository name" };
      this.applyNameCheck(this._nameCheck);
      return;
    }

    try {
      const res = await fetch(`/api/github/check-name?name=${encodeURIComponent(name)}`);
      const data = await res.json();
      if (seq !== this._nameCheckSeq) return;
      if (!res.ok) throw new Error(data.error || "Could not check name");
      this._nameCheck = data;
      this.applyNameCheck(data);
    } catch (err) {
      if (seq !== this._nameCheckSeq) return;
      this._nameCheck = { status: "error", valid: false, available: false, message: err.message, name };
      this.applyNameCheck(this._nameCheck);
    }
  },

  setNameStatus(check) {
    const status = document.getElementById("githubNameStatus");
    const mark = document.getElementById("githubNameMark");
    const input = document.getElementById("githubRepoName");
    const btn = this.primary();
    if (!status || !mark) return;

    status.className = `gh-name-status is-${check.status || "empty"}`;
    status.replaceChildren(document.createTextNode(check.message || ""));

    // A name already in use on this account is not an error — GitHub scopes
    // repository names per owner, so the only thing it can collide with is
    // something the same user already made. The second line says what
    // connecting to it will do, which is the part that was missing.
    if (check.detail) {
      const detail = document.createElement("small");
      detail.className = "gh-name-detail";
      detail.textContent = check.detail;
      status.append(detail);
    }

    mark.className = `gh-name-mark is-${check.status || "empty"}`;
    mark.textContent = "";

    if (input) {
      input.classList.toggle("is-available", check.status === "available");
      input.classList.toggle("is-taken", check.status === "taken");
      input.classList.toggle("is-invalid", check.status === "invalid" || check.status === "error");
    }

    if (btn?.dataset.mode === "publish") {
      const ok = check.status === "available" || check.status === "taken";
      btn.disabled = this._busy || !ok;
      if (check.status === "taken") btn.textContent = "Connect and push";
      else btn.textContent = "Create and push";
    }
  },

  applyNameCheck(check) {
    this.setNameStatus(check);
  },

  // ── Actions ─────────────────────────────────────────────────

  async submit() {
    if (this._busy) return;
    const btn = this.primary();
    const mode = btn?.dataset.mode;
    if (!mode) return;

    if (mode === "done") {
      this.close();
      return;
    }

    if (mode === "token") {
      this._busy = true;
      const label = btn.textContent;
      btn.disabled = true;
      btn.textContent = "Checking…";
      try {
        await this.saveToken();
      } catch (err) {
        this.render();
        this.renderError(err.message);
        showToast(err.message, "error", { duration: 7000 });
        btn.disabled = false;
        btn.textContent = label;
      } finally {
        this._busy = false;
      }
      return;
    }

    if (mode === "publish") {
      const check = this._nameCheck;
      if (!check || (check.status !== "available" && check.status !== "taken")) {
        showToast(check?.message || "Choose an available repository name", "error");
        return;
      }
    }

    // Capture form values before the progress panel replaces the body.
    const payload = { sessionId: currentSessionId, project: currentProject };
    if (mode === "publish") {
      payload.name = document.getElementById("githubRepoName")?.value.trim() || "";
      payload.description = document.getElementById("githubRepoDescription")?.value.trim() || "";
      payload.private = Boolean(document.getElementById("githubRepoPrivate")?.checked);
      if (!payload.name) {
        showToast("Repository name is required", "error");
        return;
      }
    }

    const taken = this._nameCheck?.status === "taken";
    const run = {
      publish: {
        url: "/api/github/publish",
        title: taken ? "Connecting to GitHub…" : "Publishing to GitHub…",
        working: taken ? "Connecting…" : "Publishing…",
        finished: "Published to GitHub",
      },
      push: {
        url: "/api/github/push",
        title: "Pushing to GitHub…",
        working: "Pushing…",
        finished: "Pushed to GitHub",
      },
      pull: {
        url: "/api/github/pull",
        title: "Pulling from GitHub…",
        working: "Pulling…",
        finished: "Pulled from GitHub",
      },
    }[mode];
    if (!run) return;

    this._busy = true;
    btn.disabled = true;
    btn.textContent = run.working;

    try {
      const result = await this.stream(run.url, payload, run.title);
      this.endProgress("done", { title: run.finished });

      const message = this.outcomeMessage(mode, run, result);
      showToast(message, "success");

      // A pull, or a connect that resolved to one, changes what is on disk.
      if (mode === "pull" || result.verdict === "adopt" || result.verdict === "fast-forward") {
        await window.refreshProjectTreeInExplorer?.(currentProject, { preserveScroll: true });
      }
      if (window.FileHistory?.active) {
        void window.FileHistory.load(currentProject, { quiet: true });
      }

      // Hold the completed checklist just long enough to be read, then show
      // the state it produced.
      this.status = { ...(this.status || {}), remote: result.remote || this.status?.remote };
      this.setStateDot();
      await new Promise((resolve) => setTimeout(resolve, 750));
      await this.load();
      this.renderSuccess(message);
    } catch (err) {
      // Cleared before the re-read: render() decides whether the primary button
      // is usable, and it refuses to enable anything while a run is in flight.
      this._busy = false;
      this.endProgress("failed", { title: "Could not finish", failedId: err.stepId });
      // Re-read the server's state rather than redrawing from the status this
      // dialog opened with. A failed connect usually still leaves the project
      // wired to origin, and rendering the stale state put the "create a
      // repository" form back on screen under a rejection banner — no mention
      // that the project was now connected, and no pull offered for the commits
      // that had caused the rejection.
      await this.load({ refresh: true });
      this.renderError(err.message, { repoURL: err.repoURL, hint: err.hint });
      showToast(err.message, "error", { duration: 7000 });
      const current = this.primary();
      if (current) current.disabled = false;
    } finally {
      this._busy = false;
    }
  },

  /**
   * What actually happened, in the words of the thing that happened.
   *
   * "Published" is wrong for three of the six outcomes a connect can reach:
   * connecting to an empty repository, pulling a repository into an empty
   * project, and fast-forwarding onto commits that were already there.
   */
  outcomeMessage(mode, run, result) {
    if (mode !== "publish") return run.finished;
    const repo = result.fullName || "GitHub";
    if (result.created) return `Created ${repo}`;
    switch (result.verdict) {
      case "adopt":
        return `Brought ${repo} into this project`;
      case "fast-forward":
        return `Pulled ${repo} into this project`;
      case "up-to-date":
        return `Connected to ${repo} — already in sync`;
      default:
        return `Pushed to ${repo}`;
    }
  },

  /**
   * Run a streamed GitHub operation and drive the checklist from it.
   *
   * The server sends NDJSON: one plan, a step event per stage, then done or
   * error. Everything the panel shows comes from those events, so a stage only
   * reads as finished once the server says it is.
   */
  async stream(url, payload, title) {
    this.startProgress(title, [{ id: "connect", label: "Contacting SpinUI" }]);

    const res = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });

    // Anything rejected before the stream opens is an ordinary JSON error.
    if (!res.ok || !res.body) {
      let message = `Request failed (${res.status})`;
      try {
        const data = await res.json();
        message = data.error || message;
      } catch {
        /* not JSON — keep the status message */
      }
      throw new Error(message);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let result = null;
    let failure = null;

    const handle = (event) => {
      switch (event.type) {
        case "plan":
          this.startProgress(title, event.steps || []);
          break;
        case "step":
          this.updateProgress(event);
          break;
        case "detail":
          this.progressDetail(event.id, event.text);
          break;
        case "done":
          result = event;
          break;
        case "error": {
          failure = new Error(event.error || "Something went wrong");
          failure.stepId = event.id;
          failure.repoURL = event.repoURL;
          failure.hint = event.hint;
          failure.verdict = event.verdict;
          break;
        }
      }
    };

    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      let newline;
      while ((newline = buffer.indexOf("\n")) >= 0) {
        const line = buffer.slice(0, newline).trim();
        buffer = buffer.slice(newline + 1);
        if (!line) continue;
        try {
          handle(JSON.parse(line));
        } catch {
          /* a half-written line is not worth failing the run over */
        }
      }
    }

    if (failure) throw failure;
    if (!result) throw new Error("SpinUI stopped responding before the operation finished");
    return result;
  },

  /** A short confirmation above the refreshed connected view. */
  renderSuccess(message) {
    const body = this.body();
    if (!body) return;
    const banner = document.createElement("div");
    banner.className = "gh-success";
    banner.setAttribute("role", "status");
    const mark = document.createElement("span");
    mark.className = "gh-success-mark";
    mark.setAttribute("aria-hidden", "true");
    const text = document.createElement("span");
    text.textContent = message;
    banner.append(mark, text);
    body.prepend(banner);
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

};

window.GitHub = GitHub;
