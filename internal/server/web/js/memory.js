/**
 * memory.js — the Memory panel: commands and notes SpinUI remembers about the project.
 * Moved from app.js; uses app.js globals at runtime.
 */
// ── Memory ───────────────────────────────────────────────────────────────────
// What the agent wrote with the `remember` tool and reads back with `recall`.
// It lives in <project>/.spinui/memory.json and steers later turns, so it needs
// to be reviewable — a wrong "lesson" otherwise keeps misleading the agent with
// no way to see why.

let projectMemory = [];
let memoryRefreshTimer = null;
// What the panel last drew. The panel polls every 2 s; redrawing an unchanged
// list would reset the open note editor, the caret and the scroll position.
let memoryRenderedKey = "";

/** Coalesce remember/build-command writes so the badge updates without opening the tab. */
function scheduleMemoryPanelRefresh() {
  if (memoryRefreshTimer) return;
  memoryRefreshTimer = setTimeout(() => {
    memoryRefreshTimer = null;
    void refreshMemory();
  }, 200);
}

/** The panel's content: the lessons, plus the minute (so "5 min ago" labels move
 *  on) unless a note editor is open. */
function memoryViewKey() {
  const minute = memoryAdding || memoryEditingId ? 0 : Math.floor(Date.now() / 60000);
  return JSON.stringify([currentProject, minute, projectMemory]);
}

/** Reloads the lessons; redraws the panel only when what it shows has changed. */
async function refreshMemory({ redraw = false } = {}) {
  const redrawIfChanged = () => {
    if (activePanelTab === "memory" && (redraw || memoryViewKey() !== memoryRenderedKey)) renderMemory();
  };
  if (!currentProject) {
    projectMemory = [];
    updateMemoryBadge();
    redrawIfChanged();
    return;
  }
  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
    const res = await fetch(`/api/memory?${params}`, { cache: "no-store" });
    if (res.ok) {
      const data = await res.json();
      projectMemory = Array.isArray(data.lessons) ? data.lessons : [];
    } else {
      projectMemory = [];
    }
  } catch {
    /* keep the last known list when the fetch fails */
  }
  updateMemoryBadge();
  redrawIfChanged();
}

function updateMemoryBadge() {
  const badge = els.memoryBadge;
  if (!badge) return;
  badge.textContent = String(projectMemory.length);
  badge.classList.toggle("hidden", projectMemory.length === 0);
}

const MEMORY_ROLE_LABELS = {
  install: "Install",
  build: "Build",
  test: "Tests",
  lint: "Lint",
  typecheck: "Types",
  format: "Format",
  run: "Run",
};
const MEMORY_ROLE_ORDER = Object.keys(MEMORY_ROLE_LABELS);
const MEMORY_KIND_LABELS = {
  preference: "Preference",
  convention: "Convention",
  gotcha: "Gotcha",
  decision: "Decision",
  note: "Note",
};
let memoryEditingId = null;
let memoryAdding = false;

/** A command lesson's role: "test" for key "command:test@web". */
function memoryRole(lesson) {
  const key = String(lesson.key || "");
  const role = key.startsWith("command:") ? key.slice("command:".length) : lesson.tags?.[0] || "";
  return role.split("@")[0];
}

/** "just now", "5 min ago", "3 h ago", "2 days ago", or a date. */
function memoryTimeAgo(iso) {
  const when = iso ? new Date(iso) : null;
  if (!when || Number.isNaN(when.getTime())) return "";
  const secs = Math.max(0, (Date.now() - when.getTime()) / 1000);
  if (secs < 60) return "just now";
  if (secs < 3600) return `${Math.floor(secs / 60)} min ago`;
  if (secs < 86400) return `${Math.floor(secs / 3600)} h ago`;
  if (secs < 86400 * 14) {
    const days = Math.floor(secs / 86400);
    return days === 1 ? "yesterday" : `${days} days ago`;
  }
  return when.toLocaleDateString();
}

async function memoryRequest(method, body) {
  const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
  const res = await fetch(`/api/memory?${params}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "Memory request failed");
  return data;
}

async function forgetMemory(lesson) {
  try {
    await memoryRequest("DELETE", lesson.id ? { id: lesson.id } : { kind: lesson.kind, text: lesson.text });
    showToast("Forgotten", "success");
  } catch (err) {
    showToast(err.message || "Could not forget that memory", "error");
    return;
  }
  await refreshMemory();
}

async function addMemoryNote(text) {
  try {
    await memoryRequest("POST", { text, kind: "preference" });
  } catch (err) {
    showToast(err.message || "Could not save the note", "error");
    return false;
  }
  memoryAdding = false;
  await refreshMemory({ redraw: true });
  return true;
}

async function updateMemoryLesson(id, patch) {
  try {
    await memoryRequest("PATCH", { id, ...patch });
  } catch (err) {
    showToast(err.message || "Could not update the memory", "error");
    return false;
  }
  // A saved edit closes its editor, even when the text did not change.
  if ("text" in patch && memoryEditingId === id) memoryEditingId = null;
  await refreshMemory({ redraw: true });
  return true;
}

/** Runs a remembered command in the Terminal tab, in the folder it ran in. */
async function runMemoryCommand(lesson) {
  await runCommandInTerminal(lesson.command || "", { cwd: lesson.cwd || "" });
}

async function clearProjectMemory() {
  if (!currentProject) {
    showToast("Open a project first", "error");
    return;
  }
  if (projectMemory.length === 0) return;

  const ok = await showConfirmDialog({
    title: "Forget everything?",
    subtitle: currentProject,
    lines: [
      `This deletes all ${projectMemory.length} remembered ${
        projectMemory.length === 1 ? "lesson" : "lessons"
      } for this project.`,
      "The agent will rediscover them from scratch on later runs.",
    ],
    confirmLabel: "Forget all",
    tone: "danger",
  });
  if (!ok) return;

  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
    const res = await fetch(`/api/memory?${params}`, { method: "DELETE" });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      showToast(data.error || "Could not clear memory", "error");
      return;
    }
    showToast("Project memory cleared", "success");
  } catch (err) {
    showToast(err.message || "Could not clear memory", "error");
    return;
  }
  await refreshMemory();
}

function renderMemory() {
  const host = els.memoryList;
  if (!host) return;
  memoryRenderedKey = memoryViewKey();

  if (!currentProject) {
    host.innerHTML = `<div class="panel-empty">Open a project to see what SpinUI remembers about it.</div>`;
    return;
  }

  const commands = projectMemory
    .filter((l) => l.kind === "command")
    .sort((a, b) => MEMORY_ROLE_ORDER.indexOf(memoryRole(a)) - MEMORY_ROLE_ORDER.indexOf(memoryRole(b)));
  const notes = projectMemory
    .filter((l) => l.kind !== "command")
    .sort((a, b) => {
      const rank = (l) => (l.pinned ? 0 : l.source === "you" ? 1 : 2);
      return rank(a) - rank(b) || String(b.created || "").localeCompare(String(a.created || ""));
    });

  // A redraw while a note is being written keeps its text, caret and focus,
  // and the list keeps its scroll position.
  const draft = memoryEditorState(host);
  const scrollTop = host.scrollTop;
  host.innerHTML = "";
  const view = document.createElement("div");
  view.className = "memory-view";

  const toolbar = document.createElement("div");
  toolbar.className = "memory-toolbar";
  toolbar.innerHTML = `
    <span class="memory-summary"></span>
    <button type="button" class="memory-add-btn"><span class="codicon codicon-add" aria-hidden="true"></span>Add note</button>
  `;
  toolbar.querySelector(".memory-summary").textContent =
    `${commands.length} ${commands.length === 1 ? "command" : "commands"} · ${notes.length} ${notes.length === 1 ? "note" : "notes"} · used by the agent every run`;
  toolbar.querySelector(".memory-add-btn").addEventListener("click", () => {
    memoryAdding = true;
    memoryEditingId = null;
    renderMemory();
  });
  view.appendChild(toolbar);

  if (memoryAdding) view.appendChild(memoryEditor("add", "", "Save note", (text) => addMemoryNote(text), () => {
    memoryAdding = false;
    renderMemory();
  }, "Something the agent should always know, e.g. “Use pnpm, not npm” or “Keep the API backwards compatible.”"));

  // Commands
  const cmdSection = memorySection("Commands", "terminal", "Saved automatically when they work");
  if (commands.length === 0) {
    cmdSection.appendChild(memoryEmpty("None yet. The first time the agent runs this project's tests, build, lint or dev server successfully, the command shows up here."));
  }
  for (const lesson of commands) {
    const row = document.createElement("div");
    row.className = "memory-row memory-cmd";
    const role = memoryRole(lesson);
    row.innerHTML = `
      <span class="memory-role memory-role-${escapeHTML(role)}"></span>
      <div class="memory-main">
        <code class="memory-command"></code>
        <div class="memory-meta"></div>
      </div>
      <div class="memory-actions">
        <button type="button" class="panel-icon-btn" data-act="run" title="Run in terminal"><span class="codicon codicon-play" aria-hidden="true"></span></button>
        <button type="button" class="panel-icon-btn" data-act="copy" title="Copy command"><span class="codicon codicon-copy" aria-hidden="true"></span></button>
        <button type="button" class="panel-icon-btn" data-act="forget" title="Forget"><span class="codicon codicon-trash" aria-hidden="true"></span></button>
      </div>
    `;
    row.querySelector(".memory-role").textContent = MEMORY_ROLE_LABELS[role] || role || "Command";
    row.querySelector(".memory-command").textContent = lesson.command || lesson.text || "";
    const meta = [];
    if (lesson.cwd) meta.push(`in ${lesson.cwd}`);
    if (lesson.uses) meta.push(lesson.uses === 1 ? "worked once" : `worked ${lesson.uses}×`);
    const last = memoryTimeAgo(lesson.lastUsed || lesson.created);
    if (last) meta.push(`last ${last}`);
    row.querySelector(".memory-meta").textContent = meta.join(" · ");
    row.querySelector('[data-act="run"]').addEventListener("click", () => void runMemoryCommand(lesson));
    row.querySelector('[data-act="copy"]').addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(lesson.command || "");
        showToast("Command copied", "success");
      } catch {
        showToast("Could not copy", "error");
      }
    });
    row.querySelector('[data-act="forget"]').addEventListener("click", () => void forgetMemory(lesson));
    cmdSection.appendChild(row);
  }
  view.appendChild(cmdSection);

  // Notes
  const noteSection = memorySection("Notes", "note", "Preferences, conventions, gotchas and decisions");
  if (notes.length === 0) {
    noteSection.appendChild(memoryEmpty("None yet. Add one, or tell the agent how you like things done and it will remember."));
  }
  for (const lesson of notes) {
    if (memoryEditingId === lesson.id) {
      noteSection.appendChild(memoryEditor(`edit:${lesson.id}`, lesson.text || "", "Save", (text) => updateMemoryLesson(lesson.id, { text }), () => {
        memoryEditingId = null;
        renderMemory();
      }));
      continue;
    }
    const row = document.createElement("div");
    row.className = "memory-row memory-note" + (lesson.pinned ? " pinned" : "");
    const kind = MEMORY_KIND_LABELS[lesson.kind] ? lesson.kind : "note";
    row.innerHTML = `
      <span class="memory-kind-chip memory-kind-${kind}"></span>
      <div class="memory-main">
        <div class="memory-text"></div>
        <div class="memory-meta"></div>
      </div>
      <div class="memory-actions">
        <button type="button" class="panel-icon-btn${lesson.pinned ? " active" : ""}" data-act="pin" title="${lesson.pinned ? "Unpin" : "Pin: always include it"}"><span class="codicon ${lesson.pinned ? "codicon-pinned" : "codicon-pin"}" aria-hidden="true"></span></button>
        <button type="button" class="panel-icon-btn" data-act="edit" title="Edit"><span class="codicon codicon-edit" aria-hidden="true"></span></button>
        <button type="button" class="panel-icon-btn" data-act="forget" title="Forget"><span class="codicon codicon-trash" aria-hidden="true"></span></button>
      </div>
    `;
    row.querySelector(".memory-kind-chip").textContent = MEMORY_KIND_LABELS[kind];
    // Lesson text is model-authored; never inject it as markup.
    row.querySelector(".memory-text").textContent = lesson.text || "";
    const meta = [lesson.source === "you" ? "by you" : lesson.source === "agent" ? "by the agent" : "saved automatically"];
    const when = memoryTimeAgo(lesson.created);
    if (when) meta.push(when);
    if (lesson.pinned || lesson.source === "you") meta.push("always included");
    row.querySelector(".memory-meta").textContent = meta.join(" · ");
    row.querySelector('[data-act="pin"]').addEventListener("click", () => void updateMemoryLesson(lesson.id, { pinned: !lesson.pinned }));
    row.querySelector('[data-act="edit"]').addEventListener("click", () => {
      memoryEditingId = lesson.id;
      memoryAdding = false;
      renderMemory();
    });
    row.querySelector('[data-act="forget"]').addEventListener("click", () => void forgetMemory(lesson));
    noteSection.appendChild(row);
  }
  view.appendChild(noteSection);

  host.appendChild(view);
  host.scrollTop = scrollTop;
  restoreMemoryEditor(host, draft);
}

/** The open note editor's key, text, caret and focus, or null. */
function memoryEditorState(host) {
  const input = host.querySelector(".memory-editor textarea");
  if (!input) return null;
  return {
    key: input.closest(".memory-editor").dataset.key,
    text: input.value,
    start: input.selectionStart,
    end: input.selectionEnd,
    focused: document.activeElement === input,
  };
}

/** Puts back what memoryEditorState saved, if the same editor is still open.
 *  An editor that was just opened gets the focus instead. */
function restoreMemoryEditor(host, draft) {
  const box = host.querySelector(".memory-editor");
  const input = box?.querySelector("textarea");
  if (!input) return;
  if (!draft || draft.key !== box.dataset.key) {
    input.focus();
    return;
  }
  input.value = draft.text;
  if (draft.focused) {
    input.focus({ preventScroll: true });
    input.setSelectionRange(draft.start, draft.end);
  }
}

function memorySection(title, icon, hint) {
  const section = document.createElement("section");
  section.className = "memory-section";
  section.innerHTML = `<h4 class="memory-section-title"><span class="codicon codicon-${icon}" aria-hidden="true"></span><span></span><small></small></h4>`;
  section.querySelector("h4 span:not(.codicon)").textContent = title;
  section.querySelector("h4 small").textContent = hint;
  return section;
}

function memoryEmpty(text) {
  const el = document.createElement("div");
  el.className = "memory-empty";
  el.textContent = text;
  return el;
}

/** An inline editor for a note: Enter saves (Shift+Enter for a new line), Esc cancels.
 *  key names which note it edits ("add" for a new one), so a redraw can keep its draft. */
function memoryEditor(key, value, saveLabel, onSave, onCancel, placeholder = "") {
  const box = document.createElement("div");
  box.className = "memory-editor";
  box.dataset.key = key;
  box.innerHTML = `
    <textarea rows="2" spellcheck="true"></textarea>
    <div class="memory-editor-actions">
      <button type="button" class="cmd-inline cancel">Cancel</button>
      <button type="button" class="cmd-inline run"></button>
    </div>
  `;
  const input = box.querySelector("textarea");
  input.value = value;
  input.placeholder = placeholder;
  const save = box.querySelector(".run");
  save.textContent = saveLabel;
  const submit = async () => {
    const text = input.value.trim();
    if (!text) return;
    save.disabled = true;
    const ok = await onSave(text);
    if (!ok) save.disabled = false;
  };
  save.addEventListener("click", () => void submit());
  box.querySelector(".cancel").addEventListener("click", onCancel);
  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      void submit();
    } else if (event.key === "Escape") {
      event.preventDefault();
      onCancel();
    }
  });
  return box;
}
