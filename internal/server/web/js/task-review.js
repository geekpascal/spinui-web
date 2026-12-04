/* Review and land a task (a worktree with a branch of its own): a card in
 * Source Control, and a dialog with everything the task changed since it
 * left its base branch, committed or not. Keep marks a file as looked at;
 * Undo takes a file or one hunk back out (the files are saved as a snapshot
 * first). Commit records what's left, with the task's name as the message;
 * then Squash lands the whole task as one commit on its base, or a pull
 * request goes through PullRequests' dialog. A landed task offers to remove
 * its folder and branch.
 *
 * Server: internal/server/landing.go. Shares the globals of app.js
 * (currentProject, currentSessionId, isRunning, isDirty, flushAutosave,
 * showToast, escapeHTML) and SourceControl's scSentence and scSetHTML. */

function trPlural(n, one, many = `${one}s`) {
  return `${n} ${n === 1 ? one : many}`;
}

const TR_STATUS = { added: "A", modified: "M", deleted: "D", renamed: "R" };

const TaskReview = {
  project: "",
  /** The card's answer: { task, baseProject } or null for a folder that isn't a task. */
  card: null,
  requestId: 0,
  /** The dialog's answer: { task, diff, baseProject }. */
  review: null,
  /** Files the user kept, by their change's id: a changed file is new again. */
  kept: new Set(),
  /** After a squash: { commit, base, folder }. */
  landed: null,
  /** The message box, as typed; null while it's the suggestion. */
  message: null,
  busy: false,
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("scTaskCard")?.addEventListener("click", (event) => {
      const action = event.target.closest("[data-tr]")?.dataset.tr;
      if (action === "review") void this.open();
      else if (action === "remove") void this.removeTask();
    });
    const dialog = document.getElementById("taskReviewDialog");
    document.getElementById("taskReviewClose")?.addEventListener("click", () => this.close());
    dialog?.addEventListener("cancel", (event) => {
      if (this.busy) event.preventDefault();
    });
    document.getElementById("taskReviewFiles")?.addEventListener("click", (event) => {
      const item = event.target.closest(".tr-nav-item");
      if (!item) return;
      const section = document.querySelector(`#taskReviewDiff .tr-file[data-id="${CSS.escape(item.dataset.id)}"]`);
      section?.classList.remove("is-folded");
      section?.scrollIntoView({ block: "start", behavior: "smooth" });
    });
    document.getElementById("taskReviewDiff")?.addEventListener("click", (event) => this.onDiffClick(event));
    const foot = document.getElementById("taskReviewFoot");
    foot?.addEventListener("click", (event) => {
      const action = event.target.closest("[data-tr]")?.dataset.tr;
      if (action === "commit") void this.commit();
      else if (action === "land") void this.land();
      else if (action === "pr") void this.pullRequest();
      else if (action === "remove") void this.removeTask();
      else if (action === "keep-folder") this.close();
    });
    foot?.addEventListener("input", (event) => {
      if (event.target.id === "taskReviewMessage") this.message = event.target.value;
    });
  },

  // ── The card ──────────────────────────────────────────────────────────

  onProjectChange(name) {
    const project = String(name || "").trim();
    if (project && project === this.project) return;
    this.project = project;
    this.card = null;
    this.kept = new Set();
    this.requestId += 1;
    this.renderCard();
  },

  /** Source Control refreshed: so does the card, in a task's folder. */
  onSourceControl(data) {
    const here = window.Worktrees?.current?.();
    if (!data?.repo || here?.main) {
      this.card = null;
      this.renderCard();
      return;
    }
    void this.refreshCard();
  },

  async refreshCard() {
    const project = String(currentProject || "").trim();
    if (!project) return;
    const id = ++this.requestId;
    try {
      const data = await this.get(project, false);
      if (id !== this.requestId || project !== currentProject) return;
      this.project = project;
      this.card = data.task ? data : null;
    } catch (err) {
      if (id !== this.requestId) return;
      this.card = null;
      console.warn("task:", err);
    }
    this.renderCard();
  },

  renderCard() {
    const slot = document.getElementById("scTaskCard");
    if (!slot) return;
    const task = this.card?.task;
    if (!task) {
      slot.hidden = true;
      scSetHTML(slot, "");
      return;
    }
    const facts = task.landed
      ? [`Landed on ${task.base}`]
      : [
          task.ahead ? trPlural(task.ahead, "commit") : "",
          task.uncommitted ? "changes not committed" : "",
          !task.ahead && !task.uncommitted ? "nothing changed yet" : "",
        ].filter(Boolean);
    slot.hidden = false;
    scSetHTML(
      slot,
      `<div class="tr-card${task.landed ? " is-landed" : ""}">
        <div class="tr-card-head">
          <span class="tr-card-icon codicon codicon-${task.landed ? "pass-filled" : "tasklist"}" aria-hidden="true"></span>
          <div class="tr-card-text">
            <div class="tr-card-name" title="${escapeHTML(task.name)}">${escapeHTML(task.name)}</div>
            <div class="tr-card-meta"><code>${escapeHTML(task.branch)}</code><span class="codicon codicon-arrow-right" aria-hidden="true"></span><code>${escapeHTML(task.base)}</code></div>
          </div>
        </div>
        <div class="tr-card-facts">${facts.map(escapeHTML).join(" · ")}</div>
        ${
          task.landed
            ? `<button type="button" class="tr-card-button is-quiet" data-tr="remove"><span class="codicon codicon-trash" aria-hidden="true"></span>Remove the task</button>`
            : `<button type="button" class="tr-card-button" data-tr="review"><span class="codicon codicon-checklist" aria-hidden="true"></span>Review and land</button>`
        }
      </div>`
    );
  },

  // ── The dialog ────────────────────────────────────────────────────────

  async open() {
    if (typeof isRunning !== "undefined" && isRunning) {
      showToast("Wait for the agent to finish before reviewing", "info");
      return;
    }
    const dialog = document.getElementById("taskReviewDialog");
    if (!dialog || !currentProject) return;
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    this.review = null;
    this.landed = null;
    this.message = null;
    this.render();
    if (!dialog.open) dialog.showModal();
    try {
      const data = await this.get(currentProject, true);
      if (!data.task) throw new Error("This folder isn't a task any more");
      this.review = data;
    } catch (err) {
      this.close();
      showToast(scSentence(err.message), "error");
      return;
    }
    this.render();
  },

  close() {
    if (this.busy) return;
    document.getElementById("taskReviewDialog")?.close();
  },

  render() {
    const task = this.review?.task;
    const diff = this.review?.diff;
    const heading = document.getElementById("taskReviewHeading");
    const subtitle = document.getElementById("taskReviewSubtitle");
    const files = document.getElementById("taskReviewFiles");
    const body = document.getElementById("taskReviewDiff");
    const dialog = document.getElementById("taskReviewDialog");
    if (!heading || !files || !body) return;
    dialog?.classList.toggle("is-landed", !!(this.landed || task?.landed));
    if (!task) {
      heading.textContent = "Review";
      subtitle.textContent = "Loading the task's changes…";
      scSetHTML(files, "");
      scSetHTML(body, `<div class="tr-empty"><span class="codicon codicon-loading codicon-modifier-spin" aria-hidden="true"></span></div>`);
      this.renderFoot();
      return;
    }
    heading.textContent = `Review ${task.name}`;
    subtitle.innerHTML = [
      `<code>${escapeHTML(task.branch)}</code> → <code>${escapeHTML(task.base)}</code>`,
      trPlural(diff.files.length, "file"),
      `<span class="tr-add">+${diff.added}</span> <span class="tr-del">−${diff.deleted}</span>`,
      task.behind && !this.landed && !task.landed ? `${escapeHTML(task.base)} has ${trPlural(task.behind, "new commit")}` : "",
    ]
      .filter(Boolean)
      .join(" · ");

    if (this.landed || task.landed) {
      scSetHTML(files, "");
      scSetHTML(body, this.landedHTML(task));
      this.renderFoot();
      return;
    }
    scSetHTML(files, diff.files.map((f) => this.navHTML(f)).join(""));
    scSetHTML(
      body,
      diff.files.length
        ? diff.files.map((f) => this.fileHTML(f)).join("") +
            (diff.truncated ? `<p class="tr-note">Some files are too big to show together. Each can still be undone whole.</p>` : "")
        : `<div class="tr-empty"><span class="codicon codicon-git-branch" aria-hidden="true"></span><p>Nothing changed yet. Tell the agent what to do in this folder.</p></div>`
    );
    this.renderFoot();
  },

  navHTML(f) {
    const kept = this.kept.has(f.id);
    const slash = f.path.lastIndexOf("/");
    return `<button type="button" class="tr-nav-item${kept ? " is-kept" : ""}" data-id="${escapeHTML(f.id)}" title="${escapeHTML(f.path)}">
      <span class="tr-status is-${f.status}">${TR_STATUS[f.status] || "M"}</span>
      <span class="tr-nav-name">${escapeHTML(f.path.slice(slash + 1))}${
        slash > 0 ? `<span class="tr-nav-dir">${escapeHTML(f.path.slice(0, slash))}</span>` : ""
      }</span>
      ${kept ? `<span class="codicon codicon-check tr-nav-kept" aria-label="Kept"></span>` : ""}
    </button>`;
  },

  fileHTML(f) {
    const kept = this.kept.has(f.id);
    const name = f.oldPath ? `${escapeHTML(f.oldPath)} → ${escapeHTML(f.path)}` : escapeHTML(f.path);
    let content;
    if (f.binary) content = `<p class="tr-note">A binary file: there are no lines to show.</p>`;
    else if (f.tooBig) content = `<p class="tr-note">Too big to show here: ${f.added + f.deleted} lines changed.</p>`;
    else if (!f.hunks.length) content = `<p class="tr-note">Only the file's mode changed.</p>`;
    else content = f.hunks.map((h) => this.hunkHTML(f, h)).join("");
    return `<section class="tr-file${kept ? " is-kept is-folded" : ""}" data-id="${escapeHTML(f.id)}" data-path="${escapeHTML(f.path)}">
      <header class="tr-file-head" data-tr="fold">
        <span class="codicon codicon-chevron-down tr-fold" aria-hidden="true"></span>
        <span class="tr-status is-${f.status}">${TR_STATUS[f.status] || "M"}</span>
        <span class="tr-file-name">${name}</span>
        <span class="tr-file-count"><span class="tr-add">+${f.added}</span> <span class="tr-del">−${f.deleted}</span></span>
        <span class="tr-file-actions">
          <button type="button" class="tr-button" data-tr="undo-file" title="Put ${escapeHTML(f.path)} back as it was when the task started">
            <span class="codicon codicon-discard" aria-hidden="true"></span>Undo
          </button>
          <button type="button" class="tr-button is-keep${kept ? " is-on" : ""}" data-tr="keep" aria-pressed="${kept}">
            <span class="codicon codicon-check" aria-hidden="true"></span>${kept ? "Kept" : "Keep"}
          </button>
        </span>
      </header>
      <div class="tr-hunks">${content}</div>
    </section>`;
  },

  hunkHTML(f, h) {
    const lines = h.lines
      .map((line) => {
        const kind = line.kind === "+" ? " is-add" : line.kind === "-" ? " is-del" : "";
        return `<div class="tr-line${kind}"><span class="tr-ln">${line.old || ""}</span><span class="tr-ln">${line.new || ""}</span><span class="tr-sign">${
          line.kind === " " ? "" : line.kind === "-" ? "−" : "+"
        }</span><span class="tr-code">${escapeHTML(line.text)}</span></div>`;
      })
      .join("");
    return `<div class="tr-hunk" data-hunk="${escapeHTML(h.id)}">
      <div class="tr-hunk-head">
        <span class="tr-hunk-at">Line ${h.newStart || h.oldStart}</span>
        ${
          f.status === "renamed"
            ? ""
            : `<button type="button" class="tr-button is-small" data-tr="undo-hunk" title="Undo this part only">
          <span class="codicon codicon-discard" aria-hidden="true"></span>Undo this part
        </button>`
        }
      </div>
      <div class="tr-lines">${lines}</div>
    </div>`;
  },

  landedHTML(task) {
    const commit = this.landed?.commit;
    return `<div class="tr-landed">
      <span class="tr-landed-icon codicon codicon-pass-filled" aria-hidden="true"></span>
      <h3>Landed on ${escapeHTML(task.base)}</h3>
      <p>${
        commit
          ? `${escapeHTML(task.base)} has the task's changes as one commit, <code>${escapeHTML(commit)}</code>.`
          : `${escapeHTML(task.base)} already has everything ${escapeHTML(task.branch)} has.`
      }</p>
      <p class="tr-landed-sub">The task's folder and its branch aren't needed any more. Removing them leaves ${escapeHTML(task.base)} as it is.</p>
    </div>`;
  },

  renderFoot() {
    const foot = document.getElementById("taskReviewFoot");
    if (!foot) return;
    const task = this.review?.task;
    if (!task) {
      scSetHTML(foot, "");
      return;
    }
    const busy = this.busy ? " disabled" : "";
    if (this.landed || task.landed) {
      scSetHTML(
        foot,
        `<div class="tr-foot-row">
          <span class="tr-why"></span>
          <button type="button" class="material-button text" data-tr="keep-folder"${busy}>Keep them</button>
          <button type="button" class="material-button filled" data-tr="remove"${busy}>Remove the task</button>
        </div>`
      );
      return;
    }
    const changes = this.review.diff.files.length;
    const message = this.message ?? task.message;
    const messageBox = `<textarea class="tr-message" id="taskReviewMessage" rows="${task.uncommitted ? 1 : 3}" aria-label="${
      task.uncommitted ? "Commit message" : "Message for the commit on " + escapeHTML(task.base)
    }" spellcheck="true">${escapeHTML(message)}</textarea>`;
    if (task.uncommitted) {
      scSetHTML(
        foot,
        `${messageBox}
        <div class="tr-foot-row">
          <span class="tr-why">Commit the changes left here, then land them on ${escapeHTML(task.base)}.</span>
          <button type="button" class="material-button filled" data-tr="commit"${busy}>Commit</button>
        </div>`
      );
      return;
    }
    const why = !changes
      ? "There's nothing to land yet."
      : task.squash.ok
        ? `Lands as one commit on ${escapeHTML(task.base)}${task.baseFolder ? "" : " (it isn't checked out anywhere)"}.`
        : escapeHTML(scSentence(task.squash.why));
    scSetHTML(
      foot,
      `${messageBox}
      <div class="tr-foot-row">
        <span class="tr-why${task.squash.ok || !changes ? "" : " is-blocked"}">${why}</span>
        <button type="button" class="material-button text" data-tr="pr"${busy || (!changes ? " disabled" : "")}>Open a pull request</button>
        <button type="button" class="material-button filled" data-tr="land"${busy || (task.squash.ok ? "" : " disabled")}>Squash into ${escapeHTML(task.base)}</button>
      </div>`
    );
  },

  onDiffClick(event) {
    const action = event.target.closest("[data-tr]")?.dataset.tr;
    const section = event.target.closest(".tr-file");
    if (!action || !section) return;
    const file = this.review?.diff?.files.find((f) => f.id === section.dataset.id);
    if (!file) return;
    if (action === "fold") {
      if (event.target.closest("button")) return;
      section.classList.toggle("is-folded");
    } else if (action === "keep") {
      if (this.kept.has(file.id)) this.kept.delete(file.id);
      else this.kept.add(file.id);
      this.render();
      // Kept, it folds: bring the next file up.
      if (this.kept.has(file.id)) {
        document.querySelector(`#taskReviewDiff .tr-file[data-id="${CSS.escape(file.id)}"]`)?.scrollIntoView({ block: "nearest" });
      }
    } else if (action === "undo-file") {
      void this.undo(file);
    } else if (action === "undo-hunk") {
      void this.undo(file, event.target.closest(".tr-hunk")?.dataset.hunk);
    }
  },

  // ── Changes ───────────────────────────────────────────────────────────

  async undo(file, hunk = "") {
    const result = await this.run(async () => {
      if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
      return this.post("/api/git/task/undo", { path: file.path, fileId: file.id, hunk });
    });
    if (!result) return;
    this.review = result;
    this.render();
    showToast(
      `Undid ${hunk ? "that part of " : ""}${file.path}. The files before it are saved as snapshot ${String(result.saved).slice(0, 7)}.`,
      "success"
    );
    this.afterChange(true);
  },

  async commit() {
    const message = (this.message ?? this.review?.task?.message ?? "").trim();
    if (!message) {
      showToast("Write a commit message first", "info");
      document.getElementById("taskReviewMessage")?.focus();
      return;
    }
    const result = await this.run(() => this.post("/api/git/task/commit", { message }));
    if (!result) return;
    this.review = result;
    this.message = null;
    this.render();
    showToast(`Committed ${String(result.hash).slice(0, 7)} on ${result.task.branch}`, "success");
    this.afterChange(false);
  },

  async land() {
    const task = this.review?.task;
    if (!task?.squash?.ok) return;
    const message = (this.message ?? task.message).trim();
    const result = await this.run(() => this.post("/api/git/task/land", { message }));
    if (!result) return;
    this.landed = result.landed;
    this.review = { ...this.review, task: result.task };
    this.render();
    showToast(`Landed ${task.branch} on ${task.base} as ${result.landed.commit}`, "success");
    this.afterChange(false);
  },

  pullRequest() {
    if (this.busy) return;
    document.getElementById("taskReviewDialog")?.close();
    void window.PullRequests?.openCreate?.();
  },

  /** Remove the landed task's folder and branch, from the main checkout. */
  async removeTask() {
    const here = window.Worktrees?.current?.();
    if (!here || here.main || this.busy) return;
    this.busy = true;
    this.renderFoot();
    let removed = false;
    try {
      removed = await window.Worktrees.remove(here.path, { landed: true });
    } finally {
      this.busy = false;
    }
    if (removed) document.getElementById("taskReviewDialog")?.close();
    else this.renderFoot();
  },

  /** Files or commits changed: Source Control, the card, and the editor follow. */
  afterChange(filesReplaced) {
    if (filesReplaced) void window.SourceControl?.afterFilesReplaced?.();
    void window.SourceControl?.refresh?.();
    void window.Worktrees?.refresh?.();
  },

  /** Run one change at a time; errors become a toast. */
  async run(task) {
    if (this.busy) return null;
    this.busy = true;
    this.renderFoot();
    document.getElementById("taskReviewDialog")?.classList.add("is-busy");
    try {
      return await task();
    } catch (err) {
      showToast(scSentence(err.message), "error");
      if (this.review) void this.reload();
      return null;
    } finally {
      this.busy = false;
      document.getElementById("taskReviewDialog")?.classList.remove("is-busy");
      this.renderFoot();
    }
  },

  /** Show the task as it is now, after a change was refused. */
  async reload() {
    try {
      const data = await this.get(currentProject, true);
      if (data.task) {
        this.review = data;
        this.render();
      }
    } catch {
      // The toast already said what went wrong.
    }
  },

  async get(project, withDiff) {
    const res = await fetch(
      `/api/git/task?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}${withDiff ? "&diff=1" : ""}`
    );
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `Couldn't read the task (${res.status})`);
    return data;
  },

  async post(endpoint, body) {
    const res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project: currentProject, ...body }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `Request failed (${res.status})`);
    return data;
  },
};

window.TaskReview = TaskReview;
