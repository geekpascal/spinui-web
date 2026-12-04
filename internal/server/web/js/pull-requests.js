/**
 * SpinUI — pull requests.
 *
 * A sidebar view, beside Source Control: the repository's open pull
 * requests, and one's page with its checks, reviews and comments. The
 * current branch's card in the Source Control pane: its pull request, or a
 * way to open one. The create and merge dialogs.
 *
 * GitHub is server-side (pullrequests.go), so the token never reaches the
 * page. "Ask the agent" sends a comment to the agent as a message: it changes
 * the files, and the user reviews, commits and pushes them from Source
 * Control. Text from GitHub (titles, descriptions, comments) is other
 * people's, so it is escaped or rendered as Markdown without run buttons.
 *
 * Depends on globals from app.js and js/*.js: currentSessionId,
 * currentProject, isDirty, showToast, escapeHTML, renderMarkdown, openFile,
 * setEditorView, flushAutosave, askAgentToFix, SpinEditor, and
 * window.SourceControl, window.FileHistory and window.GitHub.
 */

const PR_METHODS = {
  squash: { label: "Squash and merge", hint: "One commit with all the changes" },
  merge: { label: "Create a merge commit", hint: "Every commit, joined by a merge commit" },
  rebase: { label: "Rebase and merge", hint: "Every commit, replayed on top" },
};

/** "3h ago" for an ISO time from GitHub. */
function prAgo(iso) {
  const at = Date.parse(iso || "");
  if (!at) return "";
  const seconds = Math.max(0, (Date.now() - at) / 1000);
  if (seconds < 60) return "just now";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;
  const date = new Date(at);
  return date.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    ...(date.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }),
  });
}

function prPlural(n, word) {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}

/**
 * Markdown from GitHub. renderMarkdown escapes raw HTML and unsafe links;
 * the Run buttons it gives shell blocks are taken out, so a comment can't
 * put a command one click from the terminal.
 */
function prMarkdown(text) {
  const source = String(text || "").trim();
  if (!source) return "";
  const html = typeof renderMarkdown === "function" ? renderMarkdown(source) : escapeHTML(source).replace(/\n/g, "<br>");
  const box = document.createElement("template");
  box.innerHTML = html;
  box.content.querySelectorAll("[data-code-run]").forEach((el) => el.remove());
  box.content.querySelectorAll("[data-run-command]").forEach((el) => el.removeAttribute("data-run-command"));
  return box.innerHTML;
}

/** An author's picture, or their initial when GitHub gave none. */
function prAvatar(login, url, size = 20) {
  const name = String(login || "?");
  if (/^https:\/\//.test(url || "")) {
    return `<img class="pr-avatar" src="${escapeHTML(url)}" alt="" width="${size}" height="${size}" loading="lazy" decoding="async" referrerpolicy="no-referrer" />`;
  }
  return `<span class="pr-avatar is-initial" style="width:${size}px;height:${size}px" aria-hidden="true">${escapeHTML(name.charAt(0).toUpperCase())}</span>`;
}

/** The icon and word for a pull request's state. */
function prStateOf(pull) {
  if (pull.state === "merged") return { key: "merged", icon: "git-merge", label: "Merged" };
  if (pull.state === "closed") return { key: "closed", icon: "git-pull-request-closed", label: "Closed" };
  if (pull.draft) return { key: "draft", icon: "git-pull-request-draft", label: "Draft" };
  return { key: "open", icon: "git-pull-request", label: "Open" };
}

/** A line for the checks: icon, words, and a tone. */
function prChecksSummary(checks) {
  const c = checks || {};
  if (c.failed) return { tone: "failed", icon: "error", text: `${c.failed} failing` };
  if (c.running) return { tone: "running", icon: "loading codicon-modifier-spin", text: `${c.running} running` };
  if (c.passed) return { tone: "passed", icon: "pass", text: c.passed === 1 ? "Check passed" : `All ${c.passed} passed` };
  if (c.skipped) return { tone: "none", icon: "circle-slash", text: "Checks skipped" };
  return { tone: "none", icon: "circle-large-outline", text: "No checks" };
}

function prReviewSummary(state) {
  if (state === "approved") return { tone: "passed", icon: "check", text: "Approved" };
  if (state === "changes_requested") return { tone: "failed", icon: "request-changes", text: "Changes requested" };
  return { tone: "none", icon: "eye", text: "No review yet" };
}

const PR_CHECK_ICON = {
  failed: "error",
  running: "loading codicon-modifier-spin",
  passed: "pass",
  skipped: "circle-slash",
};

const PullRequests = {
  active: false,
  project: "",
  /** The list's answer, or null before it. */
  list: null,
  /** The open pull request's answer, or null on the list. */
  detail: null,
  number: 0,
  error: "",
  requestId: 0,
  busy: false,
  /** The Source Control card: its answer, the project and branch it's for. */
  card: null,
  cardFor: "",
  cardError: "",
  cardRequestId: 0,
  /** What the open dialog is for. */
  creating: null,
  merging: null,
  _bound: false,

  bindUI() {
    if (this._bound) return;
    this._bound = true;
    document.getElementById("pullRequestsButton")?.addEventListener("click", () => {
      if (this.active) this.close();
      else void this.open();
    });
    document.getElementById("prBackButton")?.addEventListener("click", () => this.close());
    document.getElementById("prListButton")?.addEventListener("click", () => this.showList());
    document.getElementById("prRefreshButton")?.addEventListener("click", () => void this.reload());
    document.getElementById("prCreateButton")?.addEventListener("click", () => void this.openCreate());
    document.getElementById("prBody")?.addEventListener("click", (event) => this.onClick(event));
    document.getElementById("scPullCard")?.addEventListener("click", (event) => this.onClick(event));

    document.getElementById("prCreateClose")?.addEventListener("click", () => this.closeCreate());
    document.getElementById("prCreateCancel")?.addEventListener("click", () => this.closeCreate());
    document.getElementById("prCreateSubmit")?.addEventListener("click", () => void this.create());
    document.getElementById("prCreateSuggest")?.addEventListener("click", () => void this.suggest(false));
    document.getElementById("prCreateTitle")?.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        void this.create();
      }
    });
    document.getElementById("prCreateBase")?.addEventListener("change", () => this.syncCreate());
    document.getElementById("prCreateDialog")?.addEventListener("cancel", (event) => {
      if (this.creating?.busy) event.preventDefault();
    });

    document.getElementById("prMergeConfirm")?.addEventListener("click", () => void this.merge());
    document.getElementById("prMergeMethods")?.addEventListener("change", () => this.syncMergeLabel());
    document.getElementById("prMergeDialog")?.addEventListener("cancel", (event) => {
      if (this.merging?.busy) event.preventDefault();
    });
    // "close" fires a task after the dialog shuts: if it has been opened
    // again since, the merge it would clear is the new one.
    document.getElementById("prMergeDialog")?.addEventListener("close", (event) => {
      if (!event.target.open) this.merging = null;
    });
  },

  // ── The view ──────────────────────────────────────────────────────────

  async open(number = 0) {
    if (!currentProject) {
      showToast("Open a project first", "info");
      return;
    }
    window.SourceControl?.active && window.SourceControl.close();
    window.FileHistory?.active && window.FileHistory.close();
    document.getElementById("explorerView")?.classList.add("hidden");
    document.getElementById("pullRequestsView")?.classList.remove("hidden");
    document.getElementById("pullRequestsButton")?.classList.add("is-active");
    this.active = true;
    if (this.project !== currentProject) {
      this.project = currentProject;
      this.list = null;
      this.detail = null;
    }
    if (number) await this.showDetail(number);
    else await this.showList();
  },

  close() {
    if (!this.active) return;
    document.getElementById("pullRequestsView")?.classList.add("hidden");
    document.getElementById("explorerView")?.classList.remove("hidden");
    document.getElementById("pullRequestsButton")?.classList.remove("is-active");
    this.active = false;
  },

  onProjectChange(name) {
    this.project = String(name || "").trim();
    this.list = null;
    this.detail = null;
    this.number = 0;
    this.error = "";
    this.requestId += 1;
    this.card = null;
    this.cardFor = "";
    this.cardError = "";
    this.cardRequestId += 1;
    this.renderCard();
    if (!this.project) {
      this.close();
      return;
    }
    if (this.active) void this.showList();
  },

  async showList() {
    this.number = 0;
    this.detail = null;
    this.render();
    await this.load();
  },

  async showDetail(number) {
    this.number = Number(number) || 0;
    if (this.detail?.pull?.number !== this.number) this.detail = null;
    this.render();
    await this.load();
  },

  reload() {
    return this.load();
  },

  async get(endpoint, params = {}) {
    const query = new URLSearchParams({ session: currentSessionId, project: currentProject, ...params });
    const res = await fetch(`${endpoint}?${query}`);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(scSentence(data.error || `GitHub request failed (${res.status})`));
    return data;
  },

  async post(endpoint, body = {}) {
    const res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ sessionId: currentSessionId, project: currentProject, ...body }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(scSentence(data.error || `GitHub request failed (${res.status})`));
      err.status = res.status;
      throw err;
    }
    return data;
  },

  async load() {
    const project = String(currentProject || "").trim();
    if (!project || !this.active) return;
    const number = this.number;
    const id = ++this.requestId;
    this.setLoading(true);
    try {
      const data = number
        ? await this.get("/api/github/pr", { number: String(number) })
        : await this.get("/api/github/prs");
      if (id !== this.requestId || project !== currentProject) return;
      this.error = "";
      if (number) this.detail = data;
      else this.list = data;
    } catch (err) {
      if (id !== this.requestId) return;
      this.error = err.message;
    } finally {
      if (id === this.requestId) {
        this.setLoading(false);
        this.render();
      }
    }
  },

  setLoading(on) {
    document.getElementById("pullRequestsView")?.classList.toggle("is-loading", !!on);
  },

  render() {
    const body = document.getElementById("prBody");
    if (!body) return;
    const onPage = !!this.number;
    const title = document.getElementById("prViewTitle");
    if (title) title.textContent = onPage ? `#${this.number}` : "Pull Requests";
    document.getElementById("prListButton")?.classList.toggle("hidden", !onPage);
    const answer = onPage ? this.detail : this.list;
    const create = document.getElementById("prCreateButton");
    if (create) create.hidden = onPage || !answer?.configured || !!answer.notOnGitHub;

    if (this.error) {
      scSetHTML(body, this.emptyHTML("error", onPage ? "Couldn't load this pull request" : "Couldn't load pull requests", escapeHTML(this.error),
        `<button type="button" class="sc-primary" data-pr-action="retry"><span class="codicon codicon-refresh" aria-hidden="true"></span>Try again</button>`));
      return;
    }
    if (!answer) {
      scSetHTML(body, `<div class="sc-skeleton pr-skeleton" aria-hidden="true"><span></span><span></span><span></span></div>`);
      return;
    }
    const blocked = this.blockedHTML(answer);
    if (blocked) {
      scSetHTML(body, blocked);
      return;
    }
    scSetHTML(body, onPage ? this.pageHTML(answer) : this.listHTML(answer));
  },

  /** Why there's nothing to show (no token, not on GitHub), or "". */
  blockedHTML(answer) {
    if (answer.notOnGitHub) {
      return this.emptyHTML("git-pull-request", "Not on GitHub",
        `Pull requests need the project on GitHub. ${escapeHTML(scSentence(answer.notOnGitHub))}.`,
        `<button type="button" class="sc-primary" data-pr-action="connect"><span class="codicon codicon-github" aria-hidden="true"></span>Publish to GitHub</button>`);
    }
    if (!answer.configured) {
      return this.emptyHTML("github", "Connect GitHub",
        `SpinUI needs a GitHub token to show ${answer.repo ? `<strong>${escapeHTML(answer.repo)}</strong>'s` : "the"} pull requests.`,
        `<button type="button" class="sc-primary" data-pr-action="connect"><span class="codicon codicon-github" aria-hidden="true"></span>Connect GitHub</button>`);
    }
    return "";
  },

  emptyHTML(icon, title, text, action = "") {
    return `<div class="sc-empty">
      <span class="sc-empty-icon codicon codicon-${icon}" aria-hidden="true"></span>
      <p class="sc-empty-title">${escapeHTML(title)}</p>
      <p class="sc-empty-text">${text}</p>
      ${action}
    </div>`;
  },

  listHTML(data) {
    const pulls = data.pulls || [];
    const repo = `<a class="pr-repo" href="${escapeHTML(data.repoUrl || `https://github.com/${data.repo}`)}" target="_blank" rel="noopener noreferrer" title="Open ${escapeHTML(data.repo)} on GitHub">
        <span class="codicon codicon-repo" aria-hidden="true"></span><span>${escapeHTML(data.repo)}</span>
        <span class="codicon codicon-link-external" aria-hidden="true"></span>
      </a>`;
    if (!pulls.length) {
      return `${repo}${this.emptyHTML("git-pull-request", "No open pull requests",
        "Make a branch, commit your change, then open one with <strong>Create pull request</strong> in Source Control.")}`;
    }
    const rows = pulls.map((pull) => {
      const state = prStateOf(pull);
      const mine = pull.head === data.branch;
      return `<button type="button" class="pr-item" data-pr-action="show" data-number="${pull.number}" title="${escapeHTML(pull.title)}">
        <span class="pr-item-icon codicon codicon-${state.icon} is-${state.key}" aria-label="${state.label}"></span>
        <span class="pr-item-main">
          <span class="pr-item-title">${escapeHTML(pull.title)}</span>
          <span class="pr-item-meta">#${pull.number} · ${escapeHTML(pull.author)} · ${prAgo(pull.updatedAt)}</span>
          <span class="pr-item-branches" title="${escapeHTML(pull.head)} into ${escapeHTML(pull.base)}">${escapeHTML(pull.head)} → ${escapeHTML(pull.base)}</span>
        </span>
        ${mine ? `<span class="pr-chip is-here" title="You're on this branch">Here</span>` : ""}
        ${pull.commentCount ? `<span class="pr-item-comments" title="${prPlural(pull.commentCount, "comment")}"><span class="codicon codicon-comment" aria-hidden="true"></span>${pull.commentCount}</span>` : ""}
      </button>`;
    });
    return `${repo}<div class="pr-list" role="list">${rows.join("")}</div>`;
  },

  pageHTML(data) {
    const pull = data.pull;
    const state = prStateOf(pull);
    const here = data.branch === pull.head;
    const size = [
      pull.commits ? prPlural(pull.commits, "commit") : "",
      pull.changedFiles ? `<span class="pr-add">+${pull.additions || 0}</span> <span class="pr-del">−${pull.deletions || 0}</span> in ${prPlural(pull.changedFiles, "file")}` : "",
    ].filter(Boolean).join(" · ");
    const canMerge = pull.state === "open";
    const checkout = here
      ? `<span class="pr-here"><span class="codicon codicon-check" aria-hidden="true"></span>On this branch</span>`
      : canMerge
        ? `<button type="button" class="pr-btn" data-pr-action="checkout" data-number="${pull.number}" title="Switch to ${escapeHTML(pull.head)}, as GitHub has it">
            <span class="codicon codicon-git-branch" aria-hidden="true"></span>Check out</button>`
        : "";
    const merge = canMerge
      ? `<button type="button" class="pr-btn is-primary" data-pr-action="merge" title="Merge ${escapeHTML(pull.head)} into ${escapeHTML(pull.base)}">
          <span class="codicon codicon-git-merge" aria-hidden="true"></span>Merge…</button>`
      : "";
    const afterMerge = pull.state === "merged" && here
      ? `<div class="pr-banner is-merged"><span class="codicon codicon-git-merge" aria-hidden="true"></span>
          <span>Merged into <strong>${escapeHTML(pull.base)}</strong>. You're still on ${escapeHTML(pull.head)}.</span>
          <button type="button" class="pr-btn" data-pr-action="switch-base" data-branch="${escapeHTML(pull.base)}">Switch to ${escapeHTML(pull.base)} and pull</button>
        </div>`
      : "";
    return `<article class="pr-page" data-number="${pull.number}">
      <header class="pr-head">
        <h3 class="pr-title">${escapeHTML(pull.title)}</h3>
        <div class="pr-state-row">
          <span class="pr-state is-${state.key}"><span class="codicon codicon-${state.icon}" aria-hidden="true"></span>${state.label}</span>
          <span class="pr-branches"><code>${escapeHTML(pull.head)}</code><span class="codicon codicon-arrow-right" aria-hidden="true"></span><code>${escapeHTML(pull.base)}</code></span>
        </div>
        <p class="pr-by">${prAvatar(pull.author, pull.authorAvatar, 16)}<span><strong>${escapeHTML(pull.author)}</strong> opened ${prAgo(pull.createdAt)}${size ? ` · ${size}` : ""}</span></p>
        <div class="pr-actions">
          ${merge}${checkout}
          <a class="pr-btn is-icon" href="${escapeHTML(pull.url)}" target="_blank" rel="noopener noreferrer" title="Open on GitHub" aria-label="Open on GitHub">
            <span class="codicon codicon-link-external" aria-hidden="true"></span></a>
        </div>
      </header>
      ${afterMerge}
      ${pull.body ? `<section class="pr-section"><h4 class="pr-section-head">Description</h4><div class="pr-markdown">${prMarkdown(pull.body)}</div></section>` : ""}
      ${this.checksHTML(pull.checks)}
      ${this.reviewsHTML(pull)}
      ${this.commentsHTML(pull, here)}
    </article>`;
  },

  checksHTML(checks) {
    const runs = checks?.runs || [];
    const summary = prChecksSummary(checks);
    const rows = runs.map((run) => {
      const link = run.url
        ? `<a class="pr-check-link" href="${escapeHTML(run.url)}" target="_blank" rel="noopener noreferrer" title="Open ${escapeHTML(run.name)}'s details on GitHub" aria-label="Details of ${escapeHTML(run.name)}"><span class="codicon codicon-link-external" aria-hidden="true"></span></a>`
        : "";
      return `<div class="pr-check is-${escapeHTML(run.state)}">
        <span class="codicon codicon-${PR_CHECK_ICON[run.state] || "circle-large-outline"}" aria-label="${escapeHTML(run.state)}"></span>
        <span class="pr-check-name" title="${escapeHTML(run.name)}">${escapeHTML(run.name)}</span>
        ${run.detail ? `<span class="pr-check-detail" title="${escapeHTML(run.detail)}">${escapeHTML(run.detail)}</span>` : ""}
        ${link}
      </div>`;
    });
    return `<section class="pr-section">
      <h4 class="pr-section-head">Checks<span class="pr-section-note is-${summary.tone}"><span class="codicon codicon-${summary.icon}" aria-hidden="true"></span>${summary.text}</span></h4>
      ${rows.length ? `<div class="pr-checks">${rows.join("")}</div>` : `<p class="pr-none">No checks ran on the newest commit.</p>`}
    </section>`;
  },

  reviewsHTML(pull) {
    const reviews = pull.reviews || [];
    const summary = prReviewSummary(pull.reviewState);
    const rows = reviews.map((review) => {
      const verdict = {
        approved: { icon: "check", text: "approved", tone: "passed" },
        changes_requested: { icon: "request-changes", text: "requested changes", tone: "failed" },
        dismissed: { icon: "circle-slash", text: "review dismissed", tone: "none" },
      }[review.state] || { icon: "comment", text: "reviewed", tone: "none" };
      return `<div class="pr-review">
        <div class="pr-review-head">${prAvatar(review.author, review.authorAvatar, 18)}
          <strong>${escapeHTML(review.author)}</strong>
          <span class="pr-verdict is-${verdict.tone}"><span class="codicon codicon-${verdict.icon}" aria-hidden="true"></span>${verdict.text}</span>
          <span class="pr-time">${prAgo(review.submittedAt)}</span>
        </div>
        ${review.body ? `<div class="pr-markdown">${prMarkdown(review.body)}</div>` : ""}
      </div>`;
    });
    return `<section class="pr-section">
      <h4 class="pr-section-head">Reviews<span class="pr-section-note is-${summary.tone}"><span class="codicon codicon-${summary.icon}" aria-hidden="true"></span>${summary.text}</span></h4>
      ${rows.length ? rows.join("") : `<p class="pr-none">Nobody has reviewed it yet.</p>`}
    </section>`;
  },

  /** Line comments in threads (a reply under what it answers), then the conversation. */
  commentThreads(pull) {
    const comments = pull.comments || [];
    const byId = new Map(comments.map((c) => [c.id, { ...c, replies: [] }]));
    const threads = [];
    for (const c of byId.values()) {
      const parent = c.replyTo && byId.get(c.replyTo);
      if (parent) parent.replies.push(c);
      else threads.push(c);
    }
    const rank = (c) => (c.kind !== "review" ? 2 : c.outdated ? 1 : 0);
    const time = (c) => Date.parse(c.createdAt || "") || 0;
    return threads.sort((a, b) => rank(a) - rank(b) || time(a) - time(b));
  },

  /** The comments the agent should address: line comments (not outdated) and reviews asking for changes. */
  askable(pull) {
    const items = [];
    for (const review of pull.reviews || []) {
      if (review.body && review.state === "changes_requested") items.push({ kind: "review", author: review.author, body: review.body });
    }
    for (const thread of this.commentThreads(pull)) {
      if (thread.kind === "review" && !thread.outdated) items.push(thread);
    }
    return items;
  },

  commentsHTML(pull, here) {
    const threads = this.commentThreads(pull);
    const open = pull.state === "open";
    const askAll = open && this.askable(pull).length
      ? `<button type="button" class="pr-btn is-small" data-pr-action="ask-all" ${here ? "" : "disabled"} title="${here ? "Ask the agent to address every review comment" : `Check out ${escapeHTML(pull.head)} first`}">
          <span class="codicon codicon-sparkle" aria-hidden="true"></span>Address all</button>`
      : "";
    const away = open && threads.length && !here
      ? `<p class="pr-banner"><span class="codicon codicon-info" aria-hidden="true"></span><span>Check out <strong>${escapeHTML(pull.head)}</strong> to have the agent address these.</span></p>`
      : "";
    const cards = threads.map((thread) => this.commentHTML(thread, open && here, pull));
    return `<section class="pr-section">
      <h4 class="pr-section-head">Comments<span class="pr-section-count">${(pull.comments || []).length}</span>${askAll}</h4>
      ${away}
      ${cards.length ? cards.join("") : `<p class="pr-none">No comments yet.</p>`}
    </section>`;
  },

  commentHTML(c, canAsk, pull) {
    const where = c.path
      ? `<button type="button" class="pr-file-link" data-pr-action="open-file" data-path="${escapeHTML(c.path)}" data-line="${c.line || 0}" title="Open ${escapeHTML(c.path)}${c.line ? ` at line ${c.line}` : ""}">
          <span class="codicon codicon-file-code" aria-hidden="true"></span><span>${escapeHTML(c.path)}${c.line ? `<span class="pr-line">:${c.line}</span>` : ""}</span>
        </button>`
      : "";
    const hunk = c.hunk && !c.outdated ? this.hunkHTML(c.hunk) : "";
    const replies = (c.replies || []).map((r) => `<div class="pr-reply">
        <div class="pr-comment-head">${prAvatar(r.author, r.authorAvatar, 16)}<strong>${escapeHTML(r.author)}</strong><span class="pr-time">${prAgo(r.createdAt)}</span></div>
        <div class="pr-markdown">${prMarkdown(r.body)}</div>
      </div>`).join("");
    const ask = pull.state === "open"
      ? `<button type="button" class="pr-ask" data-pr-action="ask" data-comment="${c.id}" ${canAsk ? "" : "disabled"} title="${canAsk ? "Ask the agent to address this comment" : `Check out ${escapeHTML(pull.head)} first`}">
          <span class="codicon codicon-sparkle" aria-hidden="true"></span>Ask the agent</button>`
      : "";
    return `<article class="pr-comment${c.outdated ? " is-outdated" : ""}" data-comment="${c.id}">
      <div class="pr-comment-head">${prAvatar(c.author, c.authorAvatar, 18)}<strong>${escapeHTML(c.author)}</strong>
        <span class="pr-time">${prAgo(c.createdAt)}</span>
        ${c.outdated ? `<span class="pr-chip" title="The branch has changed these lines since">Outdated</span>` : ""}
      </div>
      ${where}${hunk}
      <div class="pr-markdown">${prMarkdown(c.body)}</div>
      ${replies}
      <div class="pr-comment-foot">${ask}
        ${c.url ? `<a class="pr-check-link" href="${escapeHTML(c.url)}" target="_blank" rel="noopener noreferrer" title="Open on GitHub" aria-label="Open the comment on GitHub"><span class="codicon codicon-link-external" aria-hidden="true"></span></a>` : ""}
      </div>
    </article>`;
  },

  /** A comment's lines of the diff: the "@@" header left out, additions and removals marked. */
  hunkHTML(hunk) {
    const lines = String(hunk).split("\n").filter((line) => !line.startsWith("@@"));
    if (!lines.length) return "";
    const html = lines.map((line) => {
      const kind = line.startsWith("+") ? "is-add" : line.startsWith("-") ? "is-del" : "";
      return `<span class="pr-hunk-line ${kind}">${escapeHTML(line) || " "}</span>`;
    });
    return `<pre class="pr-hunk">${html.join("")}</pre>`;
  },

  // ── Clicks ────────────────────────────────────────────────────────────

  onClick(event) {
    const target = event.target.closest?.("[data-pr-action]");
    if (!target || target.disabled) return;
    event.stopPropagation();
    const action = target.dataset.prAction;
    switch (action) {
      case "retry":
        void this.reload();
        return;
      case "connect":
        void window.GitHub?.open?.();
        return;
      case "show":
        void this.open(Number(target.dataset.number));
        return;
      case "checkout":
        void this.checkout({ number: Number(target.dataset.number) });
        return;
      case "switch-base":
        void this.checkout({ branch: target.dataset.branch });
        return;
      case "merge":
        this.openMerge();
        return;
      case "open-file":
        void this.openLocation(target.dataset.path, Number(target.dataset.line) || 0);
        return;
      case "ask":
        this.askAbout(Number(target.dataset.comment));
        return;
      case "ask-all":
        this.askAll();
        return;
      case "create":
        void this.openCreate();
        return;
      case "push":
        void this.push();
        return;
      case "card-retry":
        void this.refreshCard();
        return;
    }
  },

  async openLocation(path, line) {
    if (!path) return;
    const opened = await openFile(path, false, { source: "pull-request" });
    if (!opened) return;
    setEditorView("editor");
    if (line && window.SpinEditor?.goToLine) SpinEditor.goToLine(line, 1);
  },

  /** Switch branches the way a pull request needs: its head, or the base after a merge. */
  async checkout(target) {
    if (this.busy) return;
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    this.busy = true;
    this.setLoading(true);
    try {
      const sc = window.SourceControl;
      const data = sc ? await sc.request("/api/github/pr/checkout", target) : await this.post("/api/github/pr/checkout", target);
      showToast(target.branch ? `Switched to ${data.branch}, as GitHub has it` : `Checked out ${data.branch}`, "success");
      if (data.note) showToast(data.note, "info");
      await sc?.afterFilesReplaced?.(true);
      void window.GitHub?.refresh?.();
      if (this.active) await this.load();
    } catch (err) {
      showToast(scSentence(err.message), "error");
    } finally {
      this.busy = false;
      this.setLoading(false);
    }
  },

  // ── Ask the agent ─────────────────────────────────────────────────────

  pullLine(pull) {
    return `pull request #${pull.number} "${pull.title}" (${pull.head} into ${pull.base})`;
  },

  quote(text) {
    return String(text || "").trim().split("\n").map((line) => `> ${line}`).join("\n");
  },

  describe(c) {
    if (c.kind === "review") {
      if (!c.path) return `${c.author} (review, changes requested):\n${this.quote(c.body)}`;
      const replies = (c.replies || []).map((r) => `\n${r.author} replied:\n${this.quote(r.body)}`).join("");
      return `${c.author} on ${c.path}${c.line ? ` line ${c.line}` : ""}:\n${this.quote(c.body)}${replies}`;
    }
    return `${c.author} commented:\n${this.quote(c.body)}`;
  },

  ask(message) {
    if (typeof askAgentToFix !== "function" || !askAgentToFix(message)) return;
    showToast("Asked the agent. Review what it changes in Source Control, then commit and push.", "success");
  },

  askAbout(id) {
    const pull = this.detail?.pull;
    if (!pull) return;
    const thread = this.commentThreads(pull).find((c) => c.id === id);
    if (!thread) return;
    this.ask(`Address this comment on ${this.pullLine(pull)}.\n\n${this.describe(thread)}\n\n` +
      "Change the files only: I'll review, commit and push them myself.");
  },

  askAll() {
    const pull = this.detail?.pull;
    if (!pull) return;
    const items = this.askable(pull);
    if (!items.length) return;
    const list = items.map((c, i) => `${i + 1}. ${this.describe(c).replace(/\n/g, "\n   ")}`).join("\n\n");
    this.ask(`Address the review comments on ${this.pullLine(pull)}:\n\n${list}\n\n` +
      "Change the files only: I'll review, commit and push them myself.");
  },

  // ── The card in Source Control ────────────────────────────────────────

  /** Fetch the current branch's pull request for the card. Not on every save: on open, a branch change, and after a commit, push, create or merge. */
  async refreshCard() {
    const project = String(currentProject || "").trim();
    const sc = window.SourceControl;
    // Off GitHub there's nothing to ask, and no card: not even a loading one,
    // which would push the panel's rows down and back up as it opens.
    if (!project || !sc?.active || !sc.data?.repo || !sc.data.github) {
      this.renderCard();
      return;
    }
    const id = ++this.cardRequestId;
    const key = `${project}\n${sc.data.branch || ""}`;
    if (this.cardFor !== key) {
      this.card = null;
      this.cardError = "";
    }
    this.cardFor = key;
    this.renderCard(true);
    try {
      const data = await this.get("/api/github/pr/branch");
      if (id !== this.cardRequestId || project !== currentProject) return;
      this.card = data;
      this.cardError = "";
    } catch (err) {
      if (id !== this.cardRequestId) return;
      this.cardError = err.message;
    }
    this.renderCard();
  },

  /** Source Control has a new answer: refresh the card when its branch changed. */
  onSourceControl(data) {
    if (!data?.repo || !data.github) {
      this.renderCard();
      return;
    }
    const key = `${currentProject}\n${data.branch || ""}`;
    if (key !== this.cardFor) void this.refreshCard();
  },

  renderCard(loading = false) {
    const el = document.getElementById("scPullCard");
    if (!el) return;
    const sc = window.SourceControl;
    const data = this.card;
    let html = "";
    if (!currentProject || !sc?.data?.repo || !sc.data.github || sc.data.detached) {
      html = "";
    } else if (this.cardError) {
      html = this.quietCardHTML("warning", escapeHTML(this.cardError),
        `<button type="button" class="pr-card-icon-btn" data-pr-action="card-retry" title="Try again" aria-label="Try again"><span class="codicon codicon-refresh" aria-hidden="true"></span></button>`);
    } else if (!data) {
      html = loading
        ? `<div class="pr-card is-loading" aria-hidden="true"><span class="pr-skeleton-pill"></span><span></span><span></span></div>`
        : "";
    } else if (data.notOnGitHub) {
      html = "";
    } else if (!data.configured) {
      html = this.quietCardHTML("github", "Connect GitHub to see pull requests here.",
        `<button type="button" class="pr-card-button is-small" data-pr-action="connect">Connect</button>`);
    } else {
      html = this.cardHTML(data);
    }
    scSetHTML(el, html);
    el.hidden = !html;
  },

  /** A one-line card: an icon, a sentence and a button. */
  quietCardHTML(icon, text, action) {
    return `<div class="pr-card is-quiet">
      <span class="pr-card-quiet-icon codicon codicon-${icon}" aria-hidden="true"></span>
      <p class="pr-card-quiet-text">${text}</p>
      ${action}
    </div>`;
  },

  /** "↑ 1 commit not on GitHub · Push", along the card's foot. */
  pushFootHTML(data, toPush) {
    return `<div class="pr-card-foot">
      <span class="pr-card-foot-text"><span class="codicon codicon-arrow-up" aria-hidden="true"></span>${prPlural(toPush, "commit")} not on GitHub</span>
      <button type="button" class="pr-card-button is-small" data-pr-action="push" title="Push ${escapeHTML(data.branch)} to GitHub">
        <span class="codicon codicon-repo-push" aria-hidden="true"></span>Push</button>
    </div>`;
  },

  cardHTML(data) {
    const toPush = Number(data.toPush) || 0;
    const pull = data.pull;
    if (!data.branch) return "";
    const branches = (base) => `<span class="pr-card-branches"><code>${escapeHTML(data.branch)}</code><span class="codicon codicon-arrow-right" aria-hidden="true"></span><code>${escapeHTML(base)}</code></span>`;

    // No pull request (or only a closed one): a way to open one.
    if (!pull || pull.state === "closed") {
      if (data.branch === data.defaultBranch) {
        return toPush ? `<div class="pr-card is-bare">${this.pushFootHTML(data, toPush)}</div>` : "";
      }
      return `<div class="pr-card is-none">
        <div class="pr-card-top">
          <span class="pr-card-lead"><span class="codicon codicon-git-pull-request-create" aria-hidden="true"></span>No pull request yet</span>
        </div>
        ${branches(data.defaultBranch)}
        ${pull ? `<p class="pr-card-note"><a href="${escapeHTML(pull.url)}" target="_blank" rel="noopener noreferrer">#${pull.number}</a> was closed without merging.</p>` : ""}
        <button type="button" class="pr-card-button is-primary is-wide" data-pr-action="create">
          <span class="codicon codicon-git-pull-request-create" aria-hidden="true"></span>Create pull request</button>
        ${toPush ? `<p class="pr-card-note is-center">Pushes ${prPlural(toPush, "commit")} to GitHub first</p>` : ""}
      </div>`;
    }

    // Its pull request: state, number and a link up top, then the title.
    const state = prStateOf(pull);
    const comments = pull.state === "open" && pull.commentCount
      ? `<span class="pr-card-comments" title="${prPlural(pull.commentCount, "comment")}"><span class="codicon codicon-comment" aria-hidden="true"></span>${pull.commentCount}</span>`
      : "";
    const top = `<div class="pr-card-top">
        <span class="pr-state is-${state.key}"><span class="codicon codicon-${state.icon}" aria-hidden="true"></span>${state.label}</span>
        <span class="pr-card-number">#${pull.number}</span>
        ${comments}
        <a class="pr-card-icon-btn pr-card-github" href="${escapeHTML(pull.url)}" target="_blank" rel="noopener noreferrer" title="Open #${pull.number} on GitHub" aria-label="Open #${pull.number} on GitHub">
          <span class="codicon codicon-link-external" aria-hidden="true"></span></a>
      </div>
      <button type="button" class="pr-card-title" data-pr-action="show" data-number="${pull.number}" title="Open #${pull.number} in Pull Requests">${escapeHTML(pull.title)}</button>`;

    if (pull.state === "merged") {
      return `<div class="pr-card is-merged">
        ${top}
        <p class="pr-card-meta">Merged into <code>${escapeHTML(pull.base)}</code>${pull.mergedAt ? ` ${prAgo(pull.mergedAt)}` : ""}</p>
        <button type="button" class="pr-card-button is-wide" data-pr-action="switch-base" data-branch="${escapeHTML(pull.base)}">
          <span class="codicon codicon-repo-pull" aria-hidden="true"></span>Switch to ${escapeHTML(pull.base)} and pull</button>
      </div>`;
    }

    const checks = prChecksSummary(data.checks);
    const review = prReviewSummary(data.reviewState);
    return `<div class="pr-card is-${state.key}">
      ${top}
      <div class="pr-card-facts">
        <span class="pr-fact is-${checks.tone}" title="Checks on the newest commit"><span class="codicon codicon-${checks.icon}" aria-hidden="true"></span>${checks.text}</span>
        <span class="pr-fact is-${review.tone}"><span class="codicon codicon-${review.icon}" aria-hidden="true"></span>${review.text}</span>
      </div>
      ${toPush ? this.pushFootHTML(data, toPush) : ""}
    </div>`;
  },

  async push() {
    if (this.busy) return;
    this.busy = true;
    const button = document.querySelector('#scPullCard [data-pr-action="push"]');
    if (button) button.disabled = true;
    try {
      const data = await this.post("/api/github/pr/push");
      showToast(data.pushed ? `Pushed ${prPlural(data.pushed, "commit")} to GitHub` : "GitHub already has every commit", "success");
      void window.GitHub?.refresh?.();
    } catch (err) {
      showToast(scSentence(err.message), "error");
    } finally {
      this.busy = false;
      void this.refreshCard();
    }
  },

  // ── Create ────────────────────────────────────────────────────────────

  async openCreate() {
    const sc = window.SourceControl;
    const branch = sc?.data?.branch || "";
    if (!currentProject || !sc?.data?.repo || sc.data.detached || !branch) {
      showToast("Switch to a branch first", "info");
      return;
    }
    let card = this.card;
    if (!card || this.cardFor !== `${currentProject}\n${branch}`) {
      try {
        card = await this.get("/api/github/pr/branch");
      } catch (err) {
        showToast(scSentence(err.message), "error");
        return;
      }
    }
    if (card.notOnGitHub || !card.configured) {
      void window.GitHub?.open?.();
      return;
    }
    if (branch === card.defaultBranch) {
      showToast(`A pull request merges one branch into another: make a branch from ${branch} for your change first.`, "info");
      return;
    }
    if (card.pull && card.pull.state === "open") {
      void this.open(card.pull.number);
      return;
    }
    const dialog = document.getElementById("prCreateDialog");
    if (!dialog) return;
    this.creating = { branch, defaultBranch: card.defaultBranch, toPush: Number(card.toPush) || 0, upstream: !!card.remote?.hasUpstream, busy: false, typed: false };
    document.getElementById("prCreateTitle").value = "";
    document.getElementById("prCreateBody").value = "";
    document.getElementById("prCreateDraft").checked = false;
    this.showCreateError("");
    this.fillBases(card.defaultBranch, branch, []);
    this.syncCreate();
    dialog.showModal();
    document.getElementById("prCreateTitle").focus();
    void this.loadBases(card.defaultBranch, branch);
    void this.suggest(true);
  },

  closeCreate() {
    if (this.creating?.busy) return;
    document.getElementById("prCreateDialog")?.close();
    this.creating = null;
  },

  fillBases(defaultBranch, branch, branches) {
    const select = document.getElementById("prCreateBase");
    if (!select) return;
    const chosen = select.value && this.creating?.basesLoaded ? select.value : defaultBranch;
    const names = [defaultBranch, ...branches.filter((b) => b.upstream && !b.gone).map((b) => b.name)]
      .filter((name, i, all) => name && name !== branch && all.indexOf(name) === i);
    select.innerHTML = names.map((name) => `<option value="${escapeHTML(name)}">${escapeHTML(name)}${name === defaultBranch ? " (default)" : ""}</option>`).join("");
    select.value = names.includes(chosen) ? chosen : defaultBranch;
  },

  async loadBases(defaultBranch, branch) {
    try {
      const data = await this.get("/api/git/branches");
      if (!this.creating) return;
      this.fillBases(defaultBranch, branch, data.branches || []);
      this.creating.basesLoaded = true;
      this.syncCreate();
    } catch {
      // The default branch alone is still a base.
    }
  },

  syncCreate() {
    const c = this.creating;
    if (!c) return;
    const base = document.getElementById("prCreateBase")?.value || c.defaultBranch;
    const subtitle = document.getElementById("prCreateSubtitle");
    if (subtitle) subtitle.textContent = `${c.branch} into ${base}`;
    const note = document.getElementById("prCreateNote");
    if (note) {
      note.textContent = c.toPush || !c.upstream
        ? `${c.branch} isn't all on GitHub yet: ${c.toPush ? `its ${prPlural(c.toPush, "commit")}` : "it"} will be pushed first.`
        : "";
      note.hidden = !note.textContent;
    }
    const submit = document.getElementById("prCreateSubmit");
    if (submit) {
      submit.disabled = c.busy;
      submit.textContent = c.busy ? (c.toPush || !c.upstream ? "Pushing and creating…" : "Creating…") : "Create pull request";
    }
    const suggest = document.getElementById("prCreateSuggest");
    if (suggest) suggest.disabled = c.busy;
  },

  showCreateError(text) {
    const box = document.getElementById("prCreateError");
    if (!box) return;
    box.textContent = text;
    box.hidden = !text;
  },

  /** Fill the title and description: quick is built from the commits (free, on open); otherwise the model writes them. */
  async suggest(quick) {
    const c = this.creating;
    if (!c || c.busy) return;
    const title = document.getElementById("prCreateTitle");
    const body = document.getElementById("prCreateBody");
    const button = document.getElementById("prCreateSuggest");
    if (!quick) button?.classList.add("is-thinking");
    try {
      const base = document.getElementById("prCreateBase")?.value || c.defaultBranch;
      const data = await this.post("/api/github/pr/suggest", { base, quick });
      if (this.creating !== c) return;
      // The first fill never overwrites what the user has started typing.
      if (quick && (title.value.trim() || body.value.trim())) return;
      title.value = data.title || "";
      body.value = data.body || "";
      this.showCreateError("");
    } catch (err) {
      if (this.creating === c && !quick) this.showCreateError(err.message);
    } finally {
      button?.classList.remove("is-thinking");
    }
  },

  async create() {
    const c = this.creating;
    if (!c || c.busy) return;
    const title = document.getElementById("prCreateTitle").value.trim();
    if (!title) {
      this.showCreateError("Give the pull request a title.");
      document.getElementById("prCreateTitle").focus();
      return;
    }
    if (typeof isDirty !== "undefined" && isDirty) await flushAutosave();
    c.busy = true;
    this.showCreateError("");
    this.syncCreate();
    try {
      const data = await this.post("/api/github/pr/create", {
        base: document.getElementById("prCreateBase").value || c.defaultBranch,
        title,
        body: document.getElementById("prCreateBody").value,
        draft: document.getElementById("prCreateDraft").checked,
      });
      c.busy = false;
      this.closeCreate();
      showToast(`Opened pull request #${data.pull.number}${data.pushed ? ", after pushing the branch" : ""}`, "success");
      void window.GitHub?.refresh?.();
      void this.refreshCard();
      this.list = null;
      if (this.active) void this.load();
    } catch (err) {
      c.busy = false;
      this.showCreateError(err.message);
      this.syncCreate();
    }
  },

  // ── Merge ─────────────────────────────────────────────────────────────

  openMerge() {
    const data = this.detail;
    const pull = data?.pull;
    const dialog = document.getElementById("prMergeDialog");
    if (!pull || !dialog || pull.state !== "open") return;
    this.merging = { number: pull.number, sha: pull.headSha, busy: false };
    document.getElementById("prMergeTitle").textContent = `Merge #${pull.number}?`;
    document.getElementById("prMergeSubtitle").textContent = pull.title;
    document.getElementById("prMergeSummary").innerHTML =
      `${pull.commits ? `${prPlural(pull.commits, "commit")} from` : "From"} <strong>${escapeHTML(pull.head)}</strong> into <strong>${escapeHTML(pull.base)}</strong>, as GitHub has them now.`;

    const warnings = [];
    const checks = pull.checks || {};
    if (pull.draft) warnings.push(["error", "It's a draft. Mark it ready for review on GitHub before merging."]);
    if (pull.mergeable === false) warnings.push(["error", `It has conflicts with ${pull.base}. Resolve them first.`]);
    if (checks.failed) warnings.push(["warning", `${prPlural(checks.failed, "check")} failing.`]);
    else if (checks.running) warnings.push(["warning", `${prPlural(checks.running, "check")} still running.`]);
    if (pull.reviewState === "changes_requested") warnings.push(["warning", "A reviewer asked for changes."]);
    document.getElementById("prMergeWarnings").innerHTML = warnings
      .map(([tone, text]) => `<p class="pr-warning is-${tone}"><span class="codicon codicon-${tone}" aria-hidden="true"></span>${escapeHTML(text)}</p>`)
      .join("");

    const methods = (data.pull.mergeMethods || []).filter((m) => PR_METHODS[m]);
    document.getElementById("prMergeMethods").innerHTML = (methods.length ? methods : ["squash"])
      .map((m, i) => `<label class="pr-method">
        <input type="radio" name="prMergeMethod" value="${m}" ${i === 0 ? "checked" : ""} />
        <span class="pr-method-text"><span class="pr-method-label">${PR_METHODS[m].label}</span><span class="pr-method-hint">${PR_METHODS[m].hint}</span></span>
      </label>`)
      .join("");

    const del = document.getElementById("prMergeDelete");
    const delLabel = document.getElementById("prMergeDeleteLabel");
    if (!pull.sameRepo) {
      del.checked = false;
      del.disabled = true;
      delLabel.textContent = `The branch is in ${pull.headRepo || "a fork"}, so it stays`;
    } else if (pull.deleteBranchOnMerge) {
      del.checked = true;
      del.disabled = true;
      delLabel.textContent = `GitHub deletes ${pull.head} after a merge (a repository setting)`;
    } else {
      del.checked = false;
      del.disabled = false;
      delLabel.textContent = `Delete ${pull.head} on GitHub`;
    }
    this.showMergeError("");
    const confirm = document.getElementById("prMergeConfirm");
    confirm.disabled = !!pull.draft || pull.mergeable === false;
    this.syncMergeLabel();
    dialog.showModal();
    dialog.querySelector('input[name="prMergeMethod"]:checked')?.focus();
  },

  /** The confirm button says what it will do: "Squash and merge". */
  syncMergeLabel() {
    const method = document.querySelector('#prMergeDialog input[name="prMergeMethod"]:checked')?.value || "squash";
    const confirm = document.getElementById("prMergeConfirm");
    if (confirm && !this.merging?.busy) confirm.textContent = PR_METHODS[method]?.label || "Merge";
  },

  showMergeError(text) {
    const box = document.getElementById("prMergeError");
    if (!box) return;
    box.textContent = text;
    box.hidden = !text;
  },

  async merge() {
    const m = this.merging;
    const pull = this.detail?.pull;
    if (!m || m.busy || !pull) return;
    const dialog = document.getElementById("prMergeDialog");
    const confirm = document.getElementById("prMergeConfirm");
    const method = dialog.querySelector('input[name="prMergeMethod"]:checked')?.value || "squash";
    const del = document.getElementById("prMergeDelete");
    m.busy = true;
    confirm.disabled = true;
    confirm.textContent = "Merging…";
    this.showMergeError("");
    try {
      const data = await this.post("/api/github/pr/merge", {
        number: m.number,
        method,
        sha: m.sha,
        deleteBranch: del.checked && !del.disabled,
      });
      m.busy = false;
      dialog.close();
      showToast(`Merged #${m.number} into ${data.base}${data.deleted ? ` and deleted ${data.head} on GitHub` : ""}`, "success");
      if (data.deleteError) showToast(`${data.head} wasn't deleted: ${data.deleteError}`, "info");
      void window.GitHub?.refresh?.();
      void this.refreshCard();
      this.list = null;
      await this.load();
    } catch (err) {
      m.busy = false;
      this.syncMergeLabel();
      if (err.status === 409) {
        // It moved, or GitHub won't merge it as it is: show what's there now.
        confirm.disabled = true;
        this.showMergeError(`${err.message}. The page now shows it as it is; look again before merging.`);
        await this.load();
      } else {
        confirm.disabled = false;
        this.showMergeError(err.message);
      }
    }
  },
};

window.PullRequests = PullRequests;
