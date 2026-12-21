/**
 * preview-worktrees.js — a worktree inside the open project, and the Preview.
 *
 * The Preview runs the open project's app, from the project's folder. A
 * worktree of the repository can sit inside that folder, as Claude Code makes
 * them under .claude/worktrees: another branch, with files of its own. When
 * the open file, or the latest change, is in one, the Preview's page isn't
 * that worktree's, so a bar says so and offers to open the worktree as a
 * project of its own, as Open in Source Control does. Its Preview then runs
 * there, the way each Claude Code session or Conductor workspace runs its own
 * app, once it's set up (worktree_setup.go): its packages are installed into
 * it, and the ignored files its .worktreeinclude lists are copied over. With
 * no .worktreeinclude, the bar offers to copy the main checkout's .env
 * files, which git ignores, so a worktree hasn't got them. Uses app.js,
 * preview.js, toast.js and worktrees.js globals at runtime.
 */
const PreviewWorktrees = {
  /** The project the list is for, and its repository's worktrees as /api/git/worktrees lists them. */
  forProject: "",
  list: [],
  loading: null,
  /** The worktree inside the project that the latest change was in. */
  changed: "",
  /** Bars closed, by what they offered (offerKey): a new reason shows it again. */
  dismissed: new Set(),
  /** The main checkout's .env files the open worktree hasn't got: { project, main, files }. */
  env: null,

  /** The list for the open project, fetched when it's for another (or none yet). */
  async ready() {
    if (!currentProject) return;
    if (this.forProject === currentProject) {
      // A worktree made or removed since: fetched again behind the page.
      void this.load();
      return;
    }
    await this.load();
  },

  load() {
    const project = currentProject;
    if (!project) return Promise.resolve();
    if (this.loading?.project === project) return this.loading.promise;
    const promise = (async () => {
      const params = new URLSearchParams({ session: currentSessionId, project });
      // Each answer, or undefined when it couldn't be had: a server error, or none.
      const [list, env] = await Promise.all([
        (async () => {
          try {
            const res = await fetch(`/api/git/worktrees?${params}`);
            const data = await res.json().catch(() => ({}));
            return res.ok ? (data.worktrees || []).filter((w) => !w.missing) : undefined;
          } catch {
            return undefined;
          }
        })(),
        (async () => {
          try {
            const res = await fetch(`/api/project/worktree-files?${params}`);
            const data = await res.json().catch(() => ({}));
            if (!res.ok) return undefined;
            return data.offer?.length ? { project, main: data.main || "", files: data.offer } : null;
          } catch {
            return undefined;
          }
        })(),
      ]);
      if (currentProject !== project) return;
      // A fetch again that fails keeps what's known of the project: the bar
      // stays, rather than going for want of a list.
      const known = this.forProject === project;
      this.forProject = project;
      if (list !== undefined) this.list = list;
      else if (!known) this.list = [];
      if (env !== undefined) this.env = env;
      else if (!known) this.env = null;
      this.render();
    })().finally(() => {
      if (this.loading?.promise === promise) this.loading = null;
    });
    this.loading = { project, promise };
    return promise;
  },

  /** The project's own folder, when it's the top of a checkout. */
  current() {
    return this.forProject === currentProject ? this.list.find((w) => w.current) || null : null;
  },

  label(w) {
    return w.branch || String(w.path || "").split(/[\\/]/).filter(Boolean).pop() || "worktree";
  },

  /** The worktree inside the open project that the project's file path is in, or null. */
  insideFor(path) {
    if (!path || this.forProject !== currentProject) return null;
    return this.list.find((w) => w.inside && (path === w.inside || path.startsWith(`${w.inside}/`))) || null;
  },

  /**
   * A file of the project, or null when it's in a worktree inside it, which
   * the Preview doesn't run. Unchanged while the list isn't known.
   */
  fileInPreview(project, path) {
    if (!path || project !== currentProject || this.forProject !== currentProject) return path;
    return this.insideFor(path) ? null : path;
  },

  /** A file changed: one in a worktree inside the project is offered. */
  async noteChange(project, path) {
    if (!project || project !== currentProject) return;
    if (this.forProject !== currentProject) await this.load();
    if (project !== currentProject) return;
    const inside = this.insideFor(path);
    if (!inside) return;
    this.changed = inside.path;
    this.dismissed.delete(this.offerKey({ worktree: inside, byFile: false }));
    this.render();
  },

  /**
   * What the bar offers: the worktree of the open file, else of the latest
   * change; else, in a worktree, the main checkout's .env files it hasn't got.
   */
  offer() {
    if (!this.current() || editorView !== "preview") return null;
    const file = this.insideFor(currentFilePath);
    const target = file || this.list.find((w) => w.path === this.changed) || null;
    let offer = target && { worktree: target, byFile: Boolean(file) };
    if (!offer && this.env?.project === currentProject) offer = { env: this.env };
    return offer && !this.dismissed.has(this.offerKey(offer)) ? offer : null;
  },

  /** What a bar is about: a worktree, for the open file or for a change, or .env files. */
  offerKey(offer) {
    if (offer.env) return `env\n${offer.env.project}\n${offer.env.files.join("\n")}`;
    return `${offer.worktree.path}\n${offer.byFile ? currentFilePath : "changed"}`;
  },

  /** Names, as a sentence lists them: .env, or .env and .env.local. */
  listNames(files) {
    const names = files.map((f) => `<strong>${escapeHTML(f)}</strong>`);
    return names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : names[0];
  },

  render() {
    const bar = document.getElementById("previewWorktreeBar");
    if (!bar) return;
    const toolbarShown = !document.getElementById("previewToolbar")?.classList.contains("hidden");
    const offer = toolbarShown ? this.offer() : null;
    bar.classList.toggle("hidden", !offer);
    if (!offer) return;
    const open = document.getElementById("previewWorktreeOpen");
    if (offer.env) {
      const { files, main } = offer.env;
      const one = files.length === 1;
      document.getElementById("previewWorktreeBarText").innerHTML =
        `The main checkout's ${this.listNames(files)} ${one ? "isn't" : "aren't"} in this worktree: git ignores ` +
        `${one ? "it" : "them"}, so a new worktree doesn't get ${one ? "it" : "them"}. The app may need ${one ? "it" : "them"}.`;
      open.textContent = one ? `Copy ${files[0]}` : `Copy ${files.length} files`;
      open.dataset.action = "copy-env";
      open.dataset.path = "";
      open.title = `Copy from ${main}, and list in .worktreeinclude so new worktrees get a copy too`;
      return;
    }
    const label = this.label(offer.worktree);
    const name = `<strong>${escapeHTML(label)}</strong>`;
    const runs = `The preview runs this project, on <strong>${escapeHTML(this.label(this.current()))}</strong>.`;
    const file = String(currentFilePath || "").split("/").pop();
    document.getElementById("previewWorktreeBarText").innerHTML = offer.byFile
      ? `<strong>${escapeHTML(file)}</strong> is in the ${name} worktree. ${runs}`
      : `Files changed in the ${name} worktree. ${runs}`;
    open.textContent = "Open worktree";
    open.dataset.action = "open";
    open.dataset.path = offer.worktree.path;
    open.title = `Open ${label} as a project of its own, with its own preview`;
  },

  /**
   * Open worktree path as the IDE's project, as Source Control does, and
   * show its preview: the bar was in the Preview, and a project switch
   * leaves the Preview showing nothing until it's started again.
   */
  async open(path) {
    if (!path || typeof Worktrees === "undefined") return;
    if (await Worktrees.open(path)) setEditorView("preview", { previewSource: "auto" });
  },

  /**
   * Copy the main checkout's .env files the open worktree hasn't got, and
   * list them in .worktreeinclude, so the next worktree gets them as it's set
   * up. The app starts again, to read them.
   */
  async copyEnv() {
    const env = this.env;
    if (!env || env.project !== currentProject) return;
    const params = new URLSearchParams({ session: currentSessionId, project: env.project });
    for (const file of env.files) params.append("file", file);
    try {
      const res = await fetch(`/api/project/worktree-files?${params}`, { method: "POST" });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `Couldn't copy them (${res.status})`);
      if (this.env === env) this.env = null;
      this.render();
      const one = env.files.length === 1;
      showToast(
        `Copied ${env.files.join(" and ")} from the main checkout, and listed ${one ? "it" : "them"} in .worktreeinclude, ` +
          `so new worktrees get ${one ? "it" : "them"} too.`,
        "success",
      );
      if (currentProject === env.project && editorView === "preview") await refreshPreview({ source: "auto" });
    } catch (err) {
      showToast(err.message || "Couldn't copy them", "error");
    }
  },

  /** Another project opened: its list is fetched when the Preview needs it. */
  reset() {
    this.changed = "";
    this.dismissed.clear();
    this.forProject = "";
    this.list = [];
    this.env = null;
    this.render();
  },

  dismiss() {
    const offer = this.offer();
    if (offer) this.dismissed.add(this.offerKey(offer));
    this.render();
  },

  init() {
    document.getElementById("previewWorktreeOpen")?.addEventListener("click", (event) => {
      const button = event.currentTarget;
      if (button.dataset.action === "copy-env") void this.copyEnv();
      else void this.open(button.dataset.path);
    });
    document.getElementById("previewWorktreeBarClose")?.addEventListener("click", () => this.dismiss());
  },
};

window.PreviewWorktrees = PreviewWorktrees;
PreviewWorktrees.init();
