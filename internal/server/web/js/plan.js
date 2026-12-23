/**
 * plan.js — plan review: the plan's checklist editor, the plan workspace, and approving or
 * revising a plan.
 * Moved from app.js; uses app.js globals at runtime.
 */
/** This chat has no plan: its card and the Plan tab go. */
function forgetPlan() {
  activePlanAgentId = null;
  activePlanContent = "";
  activePlanToggled = false;
  planWorkspaceState = "idle";
  planRevisionMode = false;
  syncViewTabs();
  if (els.activePlanContainer) {
    els.activePlanContainer.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
  }
}

/**
 * The plan's file is gone: the agent cleared the plan, say when the user
 * reverted the work. With steps left the plan is forgotten too, or the next
 * message would show it as being built. A built one only loses its card: the
 * chat's "Plan built" line still needs it, and the next message forgets it.
 */
function dropPlan() {
  const items = parsePlanChecklist(activePlanContent);
  if (items.length > 0 && items.every((item) => item.done)) {
    els.activePlanContainer?.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
    return;
  }
  forgetPlan();
}

/** Whether a manage_plan result says the agent cleared the plan. */
function isPlanCleared(event) {
  return !event.error && safeJSONParse(event.args)?.action === "clear";
}

async function refreshActivePlan() {
  const hasChatTurns = els.messages && els.messages.querySelectorAll(".chat-turn").length > 0;
  // Only show the plan if this agent has actually written plan content in its own session.
  // activePlanAgentId is set when the current agent emits a manage_plan or plan.md write event.
  // This prevents stale todos from a previous session/agent from leaking into new chats.
  if (!currentProject || !hasChatTurns || activePlanAgentId !== currentAgentId) {
    els.activePlanContainer?.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
    return;
  }
  const shown = activePlanContent;
  try {
    const res = await fetch(`/api/project/raw?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}&path=.spinui/plan.md&agent=${encodeURIComponent(currentAgentId)}`);
    if (res.status === 404) {
      // Unless the agent proposed another plan while this was asked.
      if (activePlanContent === shown) dropPlan();
    } else if (res.ok) {
      const content = await res.text();
      const items = parsePlanChecklist(content);
      const complete = items.length > 0 && items.every((item) => item.done);
      const mode = isRunning ? "progress" : complete ? "progress" : "paused";
      renderActivePlan(content, { mode });
    } else {
      els.activePlanContainer?.classList.add("hidden");
      els.activePlanContainer.innerHTML = "";
    }
  } catch {
    els.activePlanContainer?.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
  }
}

async function openPlanForReview(planPath, projectName = currentProject) {
  if (!planPath) return;
  pendingPlanReviewPath = planPath;
  activePlanContent = pendingPlanApproval?.content || activePlanContent;
  renderPlanWorkspace(activePlanContent);
  syncViewTabs();
  setEditorViewFromCandidate("plan");
}

function getPlanReviewContent() {
  return pendingPlanApproval?.content || activePlanContent || "";
}

function parsePlanChecklist(content) {
  return String(content || "")
    .split("\n")
    .filter((l) => /^\s*- \[[ xX]\]/.test(l))
    .map((line) => {
      const done = /^\s*- \[[xX]\]/.test(line);
      const text = line.replace(/^\s*- \[[ xX]\]\s*/, "").trim();
      return { done, text };
    });
}

/** Phases are the ### headings with steps under them, as the plan page groups them. */
function planPhaseCount(content) {
  let phases = 0;
  let inPhase = false;
  let counted = false;
  for (const line of String(content || "").split("\n")) {
    if (/^\s{0,3}#{1,6}\s/.test(line)) {
      inPhase = /^\s{0,3}###\s+\S/.test(line);
      counted = false;
    } else if (inPhase && !counted && /^\s*- \[[ xX]\]/.test(line)) {
      phases += 1;
      counted = true;
    }
  }
  return phases;
}

function serializePlanChecklist(items, opts = {}) {
  const keepEmpty = Boolean(opts.keepEmpty);
  return items
    .filter((item) => keepEmpty || String(item.text || "").trim())
    .map((item) => {
      const text = String(item.text || "").trim();
      // Keep a visible draft row when adding via + New / Enter.
      const body = text || (keepEmpty ? " " : "");
      return `- [${item.done ? "x" : " "}] ${body}`;
    })
    .join("\n");
}

function planDocumentParts(content) {
  const lines = String(content || "").split("\n");
  const headingIndex = lines.findIndex((line) => /^#\s+\S/.test(line.trim()));
  const title = headingIndex >= 0 ? lines[headingIndex].trim().replace(/^#\s+/, "") : "Implementation plan";
  if (headingIndex >= 0) lines.splice(headingIndex, 1);
  return { title, body: lines.join("\n").trim() };
}

/** Drop checklist rows and a lone ## Todos heading (rendered by the interactive editor). */
function planProseWithoutChecklist(content) {
  const lines = String(content || "").split("\n");
  const out = [];
  for (const line of lines) {
    if (/^\s*- \[[ xX]\]/.test(line)) continue;
    if (/^##\s+todos?\s*$/i.test(line.trim())) continue;
    out.push(line);
  }
  while (out.length && !out[out.length - 1].trim()) out.pop();
  while (out.length && !out[0].trim()) out.shift();
  return out.join("\n").trim();
}

/** Rebuild plan markdown with an updated checklist while preserving title/prose. */
function withPlanChecklist(content, items, opts = {}) {
  const keepEmpty = Boolean(opts.keepEmpty);
  const source = String(content || "").trim() || "# Implementation plan";
  const parts = planDocumentParts(source);
  const foundTitle = source.split("\n").find((l) => /^#\s+\S/.test(l.trim()));
  const titleLine = foundTitle ? foundTitle.trim() : `# ${parts.title}`;
  const bodyProse = planProseWithoutChecklist(source).replace(/^#\s+.+\n?/, "").trim();
  const checklist = serializePlanChecklist(items, { keepEmpty });
  const blocks = [titleLine];
  if (bodyProse) blocks.push(bodyProse);
  blocks.push("## Todos");
  if (checklist) blocks.push(checklist);
  return `${blocks.join("\n\n")}\n`;
}

function syncPlanContent(content) {
  activePlanContent = content;
  if (pendingPlanApproval) {
    pendingPlanApproval = { ...pendingPlanApproval, content };
  }
}

function isPlanTodoTextField(el) {
  return (
    (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) &&
    el.classList.contains("plan-todo-text")
  );
}

function sizePlanTodoText(textarea, expanded) {
  if (!(textarea instanceof HTMLTextAreaElement)) return;
  textarea.style.height = "auto";
  if (expanded) {
    textarea.style.height = `${Math.max(textarea.scrollHeight, 22)}px`;
  } else {
    textarea.style.height = "";
  }
}

function syncPlanTodoExpand(row) {
  const textarea = row?.querySelector(".plan-todo-text");
  const btn = row?.querySelector(".plan-todo-expand");
  if (!(textarea instanceof HTMLTextAreaElement) || !btn) return;
  const expanded = row.classList.contains("is-expanded");
  sizePlanTodoText(textarea, expanded);
  const overflows =
    expanded ||
    textarea.scrollWidth > textarea.clientWidth + 4 ||
    textarea.scrollHeight > textarea.clientHeight + 2;
  btn.hidden = !overflows;
  btn.setAttribute("aria-expanded", expanded ? "true" : "false");
  btn.setAttribute("aria-label", expanded ? "Hide extra detail" : "Show full step");
  btn.title = expanded ? "Hide extra detail" : "Show full step";
  const icon = btn.querySelector(".codicon");
  if (icon) {
    icon.classList.toggle("codicon-chevron-up", expanded);
    icon.classList.toggle("codicon-chevron-down", !expanded);
  }
}

function togglePlanTodoExpand(row, expanded = !row.classList.contains("is-expanded")) {
  row.classList.toggle("is-expanded", expanded);
  syncPlanTodoExpand(row);
}

function readPlanTodosFromDom(listEl) {
  if (!listEl) return [];
  return Array.from(listEl.querySelectorAll(".plan-todo-item")).map((row) => {
    const box = row.querySelector('input[type="checkbox"]');
    const text = row.querySelector(".plan-todo-text");
    return {
      done: Boolean(box?.checked),
      text: String(text?.value || "").trim(),
    };
  });
}

function commitPlanChecklist(items, opts = {}) {
  const source = activePlanContent || pendingPlanApproval?.content || "# Implementation plan\n";
  const next = withPlanChecklist(source, items, { keepEmpty: Boolean(opts.keepEmpty) });
  if (next !== source && next !== lastCandidatePlanContent) {
    lastCandidatePlanContent = next;
  }
  syncPlanContent(next);
  renderPlanWorkspace(next, opts);
  if (pendingPlanApproval) {
    renderActivePlan(next, { mode: "review", planPath: pendingPlanApproval.planPath });
  } else if (["building", "approved", "complete"].includes(planWorkspaceState)) {
    renderActivePlan(next, { mode: "progress" });
  }
}

function mountPlanTodosEditor(container, items, opts = {}) {
  if (!container) return;
  const focusNew = Boolean(opts.focusNew);
  const section = document.createElement("section");
  section.className = "plan-todos-section";
  const count = items.length;
  section.innerHTML = `
    <div class="plan-todos-header">
      <h2 class="plan-todos-title">${count} To-do${count === 1 ? "" : "s"}</h2>
      <button type="button" class="plan-todos-new" id="planTodosNewBtn">
        <span class="plan-todos-new-plus" aria-hidden="true">+</span> New
      </button>
    </div>
    <ul class="plan-todos-list" id="planTodosList"></ul>
  `;
  const list = section.querySelector("#planTodosList");
  let dragFromIndex = -1;
  let suppressFocusout = false;
  items.forEach((item, index) => {
    const li = document.createElement("li");
    li.className = `plan-todo-item${item.done ? " is-done" : ""}`;
    li.dataset.todoIndex = String(index);
    const textValue = escapeHTML(item.text || "");
    li.innerHTML = `
      <span class="plan-todo-handle" title="Drag to reorder" draggable="true" role="button" aria-label="Drag to reorder" tabindex="-1">
        <span class="codicon codicon-gripper"></span>
      </span>
      <label class="plan-todo-check">
        <input type="checkbox" ${item.done ? "checked" : ""} data-todo-index="${index}" aria-label="Mark step complete">
      </label>
      <div class="plan-todo-body">
        <textarea class="plan-todo-text" data-todo-index="${index}" rows="1" placeholder="Describe this step…" maxlength="500">${textValue}</textarea>
      </div>
      <button type="button" class="plan-todo-expand" data-todo-expand="${index}" aria-expanded="false" aria-label="Show full step" title="Show full step" hidden>
        <span class="codicon codicon-chevron-down" aria-hidden="true"></span>
      </button>
      <button type="button" class="plan-todo-remove" data-todo-remove="${index}" aria-label="Remove to-do" title="Remove">
        <span class="codicon codicon-close" aria-hidden="true"></span>
      </button>
    `;
    list.appendChild(li);
    syncPlanTodoExpand(li);
  });
  container.appendChild(section);
  requestAnimationFrame(() => {
    list.querySelectorAll(".plan-todo-item").forEach((row) => syncPlanTodoExpand(row));
  });

  const isPlanTodosChrome = (el) =>
    el instanceof Element &&
    Boolean(el.closest(".plan-todos-new, .plan-todo-remove, .plan-todo-handle, .plan-todo-expand"));

  section.querySelector("#planTodosNewBtn")?.addEventListener("mousedown", (e) => {
    // Prevent focusout-on-previous-input from wiping the new empty draft before click runs.
    e.preventDefault();
  });
  section.querySelector("#planTodosNewBtn")?.addEventListener("click", () => {
    const live = readPlanTodosFromDom(list);
    live.push({ done: false, text: "" });
    commitPlanChecklist(live, { keepEmpty: true, focusNew: true, action: "added step" });
  });

  list?.addEventListener("mousedown", (e) => {
    const target = e.target;
    if (!(target instanceof Element)) return;
    if (target.closest(".plan-todo-remove") || target.closest(".plan-todo-expand")) {
      // Keep focusout from filtering empties before remove/expand runs.
      e.preventDefault();
      suppressFocusout = true;
      return;
    }
    if (target.closest(".plan-todo-handle")) {
      // mousedown ? blur ? focusout happens before dragstart; don't remount mid-drag.
      suppressFocusout = true;
    }
  });

  list?.addEventListener("mouseup", () => {
    if (dragFromIndex < 0) suppressFocusout = false;
  });

  list?.addEventListener("click", (e) => {
    const expandBtn = e.target instanceof Element ? e.target.closest("[data-todo-expand]") : null;
    if (expandBtn) {
      e.preventDefault();
      const row = expandBtn.closest(".plan-todo-item");
      if (row) {
        const next = !row.classList.contains("is-expanded");
        togglePlanTodoExpand(row, next);
        if (!next) row.querySelector(".plan-todo-text")?.blur();
      }
      suppressFocusout = false;
      return;
    }
    const btn = e.target instanceof Element ? e.target.closest("[data-todo-remove]") : null;
    if (!btn) return;
    e.preventDefault();
    suppressFocusout = false;
    const index = Number(btn.getAttribute("data-todo-remove"));
    if (!Number.isFinite(index) || index < 0) return;
    const live = readPlanTodosFromDom(list);
    live.splice(index, 1);
    commitPlanChecklist(live, { keepEmpty: true, action: "removed step" });
  });

  list?.addEventListener("dragstart", (e) => {
    const handle = e.target instanceof Element ? e.target.closest(".plan-todo-handle") : null;
    const row = handle?.closest(".plan-todo-item");
    if (!handle || !row || !list.contains(row)) {
      e.preventDefault();
      return;
    }
    dragFromIndex = Number(row.dataset.todoIndex);
    if (!Number.isFinite(dragFromIndex) || dragFromIndex < 0) {
      e.preventDefault();
      return;
    }
    suppressFocusout = true;
    row.classList.add("is-dragging");
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", String(dragFromIndex));
    try {
      e.dataTransfer.setDragImage(row, 24, 16);
    } catch {
      /* older engines may reject custom drag images */
    }
  });

  list?.addEventListener("dragend", () => {
    list.querySelectorAll(".plan-todo-item.is-dragging, .plan-todo-item.is-drop-target").forEach((el) => {
      el.classList.remove("is-dragging", "is-drop-target");
    });
    dragFromIndex = -1;
    suppressFocusout = false;
  });

  list?.addEventListener("dragover", (e) => {
    const row = e.target instanceof Element ? e.target.closest(".plan-todo-item") : null;
    if (!row || !list.contains(row) || dragFromIndex < 0) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    list.querySelectorAll(".plan-todo-item.is-drop-target").forEach((el) => el.classList.remove("is-drop-target"));
    if (Number(row.dataset.todoIndex) !== dragFromIndex) {
      row.classList.add("is-drop-target");
    }
  });

  list?.addEventListener("drop", (e) => {
    const row = e.target instanceof Element ? e.target.closest(".plan-todo-item") : null;
    if (!row || !list.contains(row) || dragFromIndex < 0) return;
    e.preventDefault();
    const toIndex = Number(row.dataset.todoIndex);
    const fromIndex = dragFromIndex;
    dragFromIndex = -1;
    suppressFocusout = false;
    if (!Number.isFinite(toIndex) || toIndex === fromIndex) return;
    const live = readPlanTodosFromDom(list);
    const [moved] = live.splice(fromIndex, 1);
    if (!moved) return;
    live.splice(toIndex, 0, moved);
    commitPlanChecklist(live, { keepEmpty: true, action: "reordered steps" });
  });

  list?.addEventListener("change", (e) => {
    const input = e.target;
    if (!(input instanceof HTMLInputElement) || input.type !== "checkbox") return;
    const live = readPlanTodosFromDom(list);
    commitPlanChecklist(live, {
      keepEmpty: true,
      action: input.checked ? "completed step" : "reopened step",
    });
  });

  list?.addEventListener("input", (e) => {
    const field = e.target;
    if (!isPlanTodoTextField(field)) return;
    const row = field.closest(".plan-todo-item");
    if (row && !row.classList.contains("is-expanded")) togglePlanTodoExpand(row, true);
    else if (row) syncPlanTodoExpand(row);
  });

  list?.addEventListener("focusin", (e) => {
    const field = e.target;
    if (!isPlanTodoTextField(field)) return;
    const row = field.closest(".plan-todo-item");
    if (row && !row.classList.contains("is-expanded")) {
      const btn = row.querySelector(".plan-todo-expand");
      if (btn && !btn.hidden) togglePlanTodoExpand(row, true);
    }
  });

  list?.addEventListener("keydown", (e) => {
    const input = e.target;
    if (!isPlanTodoTextField(input)) return;
    if (e.key === "Enter") {
      e.preventDefault();
      const live = readPlanTodosFromDom(list);
      live.push({ done: false, text: "" });
      commitPlanChecklist(live, { keepEmpty: true, focusNew: true, action: "added step" });
      return;
    }
    if ((e.altKey || e.metaKey) && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault();
      const index = Number(input.dataset.todoIndex);
      if (!Number.isFinite(index)) return;
      const live = readPlanTodosFromDom(list);
      const swapWith = e.key === "ArrowUp" ? index - 1 : index + 1;
      if (swapWith < 0 || swapWith >= live.length) return;
      const tmp = live[index];
      live[index] = live[swapWith];
      live[swapWith] = tmp;
      commitPlanChecklist(live, { keepEmpty: true, action: "reordered steps" });
      queueMicrotask(() => {
        const next = list?.querySelector(`.plan-todo-text[data-todo-index="${swapWith}"]`);
        next?.focus();
      });
    }
  });

  list?.addEventListener("focusout", (e) => {
    const input = e.target;
    if (!isPlanTodoTextField(input)) return;
    if (suppressFocusout) return;
    const related = e.relatedTarget;
    if (isPlanTodosChrome(related)) return;
    queueMicrotask(() => {
      // Remount from + New / Enter disconnects this list; ignore stale cleanup.
      if (!list.isConnected) return;
      if (suppressFocusout) return;
      if (list.contains(document.activeElement)) return;
      const live = readPlanTodosFromDom(list).filter((item) => item.text);
      commitPlanChecklist(live, { action: "edited step text" });
    });
  });

  if (focusNew) {
    const last = list?.querySelector(".plan-todo-item:last-child .plan-todo-text");
    last?.focus();
    last?.select?.();
  }
}

function renderPlanWorkspace(content = activePlanContent, opts = {}) {
  if (!els.planWorkspaceView || !content) return;
  hideSelectionToolbar(els.planSelectionToolbar);
  activePlanContent = content;
  const items = parsePlanChecklist(content);
  // Keep a trailing blank draft row visible when keepEmpty serialized " " style empties.
  const displayItems = items.length ? items : [];
  const completed = displayItems.filter((item) => item.done).length;
  const parts = planDocumentParts(content);
  const state = pendingPlanApproval ? "review" : planWorkspaceState;
  const copy = {
    review: ["Ready for review", "Read the plan, then choose Approve & build in chat to start."],
    revising: ["Changes requested", "The agent is rewriting the plan from your feedback."],
    approved: ["Approved", "Click Build in chat if the agent has not started yet."],
    building: ["Building", "The agent is working through the approved plan."],
    complete: ["Completed", "Every planned step has been completed."],
  }[state] || ["Implementation plan", "A structured view of the agent's approach."];

  els.planWorkspaceView.dataset.state = state;
  els.planWorkspaceStatus.textContent = copy[0];
  els.planWorkspaceTitle.textContent = parts.title;
  els.planWorkspaceSubtitle.textContent = copy[1];
  els.planWorkspaceMeta.innerHTML = `
    <span><span class="codicon codicon-checklist" aria-hidden="true"></span>${displayItems.length} step${displayItems.length === 1 ? "" : "s"}</span>
    ${completed > 0 ? `<span><span class="codicon codicon-pass-filled" aria-hidden="true"></span>${completed} complete</span>` : ""}
    ${currentProject ? `<span><span class="codicon codicon-folder" aria-hidden="true"></span>${escapeHTML(currentProject)}</span>` : ""}
  `;
  const proseForMd = planProseWithoutChecklist(content).replace(/^#\s+.+\n?/, "").trim();
  els.planWorkspaceDocument.innerHTML = proseForMd ? renderMarkdown(proseForMd) : "";
  enhanceMessageCode(els.planWorkspaceDocument);
  mountPlanTodosEditor(els.planWorkspaceDocument, displayItems, opts);
  syncViewTabs();
  void showPlanPage();
}

// ---- The plan's page ----------------------------------------------------
// The Plan tab shows the plan's own page, the one the terminal opens in a
// browser: diagrams, live mockups, snapshots, swatches and phases, editable,
// with Approve & build. This server serves it under /p/<token>/, one page per
// agent. The view above stays as the fallback when the page can't load.

/** The page shown: which agent's plan (key) and where it is (path). */
let planPage = { key: "", path: "" };

async function showPlanPage() {
  const frame = els.planPageFrame;
  const project = pendingPlanApproval?.project || currentProject || "";
  // With no project open there's no plan file for the page to read, so it
  // can show only a plan that's waiting for an OK.
  if (!frame || (!project && !pendingPlanApproval)) {
    usePlanPage(false);
    return;
  }
  const key = new URLSearchParams({ session: currentSessionId || "", project, agent: currentAgentId || "" }).toString();
  if (planPage.key === key) {
    usePlanPage(Boolean(planPage.path));
    return;
  }
  planPage = { key, path: "" };
  try {
    const response = await fetch(`/api/plan/page?${key}`);
    const data = await response.json().catch(() => ({}));
    if (!response.ok || !data.url) throw new Error(data.error || "No plan page");
    if (planPage.key !== key) return; // another agent's plan since
    planPage.path = data.url;
    frame.src = `${data.url}?embed=1`;
    usePlanPage(true);
  } catch (err) {
    console.warn("plan page unavailable", err);
    if (planPage.key === key) planPage = { key: "", path: "" }; // try again next time
    usePlanPage(false);
  }
}

function usePlanPage(on) {
  els.planWorkspaceView?.classList.toggle("has-plan-page", on);
  els.planPageFrame?.classList.toggle("hidden", !on);
}

// The page says what happened on it, from the Plan tab or a tab of its own,
// so the chat's Build button, gate card and step counts keep up.
const planPageChannel = "BroadcastChannel" in window ? new BroadcastChannel("spinui-plan") : null;
planPageChannel?.addEventListener("message", (event) => {
  const msg = event.data;
  if (!msg || msg.source !== "spinui-plan" || !planPage.path || msg.page !== planPage.path) return;
  if (msg.type === "saved") planPageSaved(String(msg.markdown || ""));
  else if (msg.type === "decided") planPageDecided(msg);
});

/** An edit saved on the page is the plan Build sends. */
function planPageSaved(markdown) {
  if (!markdown.trim()) return;
  if (pendingPlanApproval) {
    pendingPlanApproval.content = markdown;
    renderActivePlan(markdown, { mode: "review", approvalId: pendingPlanApproval.approvalId, planPath: pendingPlanApproval.planPath });
    return;
  }
  activePlanContent = markdown;
  if (!els.activePlanContainer?.classList.contains("hidden")) {
    renderActivePlan(markdown, { mode: "progress" });
  }
}

/**
 * Approved or sent back from the page, which answered the agent already.
 * The run's approval_done may settle it here first. The feedback reaches the
 * chat as the run's plan_feedback event, as it does from the composer.
 */
function planPageDecided(msg) {
  const approved = Boolean(msg.approve);
  const notes = String(msg.notes || "").trim();
  const markdown = String(msg.markdown || "");
  if (pendingPlanApproval) {
    settlePlanApproval(approved, { content: markdown || pendingPlanApproval.content, feedback: notes });
  }
}

function beginPlanRevision() {
  if (!pendingPlanApproval) return;
  planRevisionMode = true;
  setAgentPanelOpen(true);
  setPlanReviewLock(true);
  renderPlanWorkspace();
  if (els.taskInput) {
    els.taskInput.placeholder = "Describe the plan changes…";
    els.taskInput.focus();
  }
  showToast("Describe your changes in chat, then send.", "info", { duration: 2600 });
}

/** Tabler's arrow-back-up: the plan went back to the agent. */
const PLAN_FEEDBACK_ICON_SVG = `<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 14l-4-4 4-4"/><path d="M5 10h11a4 4 0 1 1 0 8h-1"/></svg>`;

/** Tabler's corner-left-up: a reply to what's above. */
const PLAN_REPLY_ICON_SVG = `<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 18h-6a3 3 0 0 1-3-3V5l-4 4m8 0L9 5"/></svg>`;

/**
 * The plan a turn's saved events last proposed, for the plan feedback after
 * them: the plan's review, or the manage_plan call that set it.
 */
function planRepliedTo(events) {
  let content = "";
  for (const event of events || []) {
    if (event.type === "plan_approval" && event.content) {
      content = event.content;
    } else if (event.type === "tool_call" && event.name === "manage_plan" && event.args) {
      try {
        const args = JSON.parse(event.args);
        if (args?.action === "set" && args.content) content = String(args.content);
      } catch {
        /* not the plan's arguments */
      }
    }
  }
  return content;
}

/**
 * The user's feedback on a plan, as a message of theirs: a reply to the plan,
 * as in Slack or Discord. It isn't one of the chat's own messages (it
 * answered the plan's gate), so it has no Edit.
 */
function addPlanFeedbackMessage(content, planContent = "") {
  const body = addMessage("user", content, { kind: "plan-feedback" });
  const turn = body?.closest(".chat-turn");
  if (!turn) return;
  const node = turn.querySelector(".rail-node.user-node");
  if (node) node.innerHTML = PLAN_FEEDBACK_ICON_SVG;
  const kicker = turn.querySelector(".turn-kicker");
  if (kicker) kicker.textContent = "You";
  const copy = turn.querySelector(".copy-brief-btn");
  copy?.setAttribute("title", "Copy feedback");
  copy?.setAttribute("aria-label", "Copy feedback");
  turn.querySelector(".revert-btn")?.remove();

  const title = planContent ? planDocumentParts(planContent).title : "";
  const ref = document.createElement("div");
  ref.className = "plan-reply-ref";
  ref.innerHTML = title
    ? `${PLAN_REPLY_ICON_SVG}<span>Replying to the plan <a href="#" class="plan-reply-open" title="Open the plan">${escapeHTML(title)}</a></span>`
    : `${PLAN_REPLY_ICON_SVG}<span>Replying to <a href="#" class="plan-reply-open" title="Open the plan">the plan</a></span>`;
  ref.querySelector(".plan-reply-open").addEventListener("click", (event) => {
    event.preventDefault();
    setEditorView("plan");
  });
  turn.querySelector(".turn-body.user-brief")?.insertAdjacentElement("beforebegin", ref);
}

/**
 * The run's plan_feedback event: the plan went back with the user's notes,
 * from the composer, the plan's page or another tab. The notes go in the
 * chat, and what the agent does next (the revised plan, then the build) is
 * its answer to them, so it goes under them in a turn of its own.
 */
function showPlanFeedback(content) {
  const notes = String(content || "").trim();
  if (!notes) return;
  const earlier = currentAssistantBody?.isConnected ? currentAssistantBody : null;
  addPlanFeedbackMessage(notes, getPlanReviewContent());
  if (!isRunning || !earlier) return;
  const turnContent = earlier.closest(".turn-content");
  stopAllStreamingIndicators(turnContent);
  setTurnStreaming(earlier, false);
  cleanupFinishedTurnPlaceholders(turnContent);
  foldTurnTrace(turnContent, traceLastAt);
  currentAssistantBody = addMessage("assistant", "");
  currentActivityFeed = null;
  currentContentBlock = "";
  lastBlockType = "text";
  assistantHasContent = false;
}

function setPlanReviewLock(locked) {
  document.body.classList.toggle("plan-review-pending", Boolean(locked));
  if (els.taskInput) {
    els.taskInput.disabled = false;
    els.taskInput.placeholder = locked
      ? "Ask for changes, or approve the plan…"
      : (isRunning ? COMPOSER_PLACEHOLDER_RUNNING : COMPOSER_PLACEHOLDER_IDLE);
  }
  syncComposerSendButton();
}

async function resolvePlanApproval(approved, opts = {}) {
  if (!pendingPlanApproval?.approvalId) return;
  const approvalId = pendingPlanApproval.approvalId;
  const content = getPlanReviewContent();
  const feedback = String(opts.feedback || "").trim();


  try {
    const response = await fetch("/api/plan/approve", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        approvalId,
        approved,
        content,
        agentId: currentAgentId,
        project: pendingPlanApproval.project || currentProject || "",
        feedback,
      }),
    });
    if (!response.ok) {
      const data = await response.json().catch(() => ({}));
      throw new Error(data.error || "Could not update plan review");
    }
  } catch (err) {
    console.error("plan approve failed", err);
    showToast(err.message || "Could not update plan review", "error");
    return false;
  }

  settlePlanApproval(approved, { content, feedback });
  return true;
}

/**
 * The plan review is over: approved (building) or not (revising). quiet is
 * for one answered before this page saw it (settleApprovalFromRun).
 */
function settlePlanApproval(approved, { content = pendingPlanApproval?.content || activePlanContent, feedback = "", quiet = false } = {}) {
  activePlanContent = content;
  pendingPlanApproval = null;
  pendingPlanReviewPath = null;
  planRevisionMode = false;
  planWorkspaceState = approved ? "building" : "revising";
  setPlanReviewLock(false);
  renderPlanWorkspace(content);
  syncViewTabs();
  if (approved) {
    activePlanExpanded = true;
    renderActivePlan(content, { mode: "progress" });
  } else {
    els.activePlanContainer?.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
    if (!quiet) {
      showToast(feedback ? "Feedback sent. The agent is revising the plan." : "Plan rejected.", "info", { duration: 3200 });
    }
  }
}

/** Kick off implementation for an approved plan (Cursor-style Build). */
function startBuildingApprovedPlan() {
  if (pendingPlanApproval) {
    void resolvePlanApproval(true);
    return;
  }
  if (isRunning || !activePlanContent) return;
  const items = parsePlanChecklist(activePlanContent);
  if (!items.length || items.every((item) => item.done)) return;
  void runTask(
    "The plan is approved. Implement every incomplete todo in the current plan now. " +
      "Do not ask for confirmation — start coding the first incomplete step immediately, " +
      "and update manage_plan checkboxes as you finish each step.",
    { preservePlan: true },
  );
}

// planOpenThisRun: the run's plan had steps left at some point, so when the
// run ends with all of them ticked, the chat says the plan was built.
let planOpenThisRun = false;

// addPlanBuiltRecord adds the line that stays in the chat once a plan is
// built and its card has left the agent pane.
function addPlanBuiltRecord(feed, content) {
  if (!feed || feed.querySelector(".plan-built-record")) return;
  const items = parsePlanChecklist(content);
  if (!items.length || items.some((item) => !item.done)) return;
  const title = planDocumentParts(content).title || "Implementation plan";
  const steps = items.length === 1 ? "The step is done." : `All ${items.length} steps are done.`;
  const row = document.createElement("div");
  row.className = "plan-built-record";
  row.innerHTML = `<span class="codicon codicon-pass" aria-hidden="true"></span>` +
    `<span>Plan built: <a href="#" class="plan-built-open" title="Open the plan">${escapeHTML(title)}</a>. ${steps}</span>`;
  // A link, not a button: a long title wraps with the sentence, where a
  // button stays a box of its own with the "." on a line after it.
  row.querySelector(".plan-built-open").addEventListener("click", (event) => {
    event.preventDefault();
    setEditorView("plan");
  });
  feed.appendChild(row);
}

function renderActivePlan(content, opts = {}) {
  if (!els.activePlanContainer) return;
  const mode = opts.mode || (pendingPlanApproval ? "review" : "progress");
  const items = parsePlanChecklist(content);
  if (items.length === 0 && mode !== "review") {
    els.activePlanContainer.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
    return;
  }

  const total = items.length;
  const completed = items.filter((i) => i.done).length;
  const isReview = mode === "review";
  const isPaused = mode === "paused";
  const isStale = mode === "stale" || mode === "stopped";
  const isExpanded = activePlanExpanded;
  const planPath = opts.planPath || pendingPlanReviewPath || agentPlanRelativePath();
  const parts = planDocumentParts(content);
  const planTitle = parts.title || "Implementation plan";
  activePlanContent = content;
  if (isStale) {
    planWorkspaceState = "idle";
  } else if (!isReview) {
    planWorkspaceState = total > 0 && completed === total ? "complete" : isRunning ? "building" : "approved";
  }
  renderPlanWorkspace(content);

  const isComplete = total > 0 && completed === total;
  if (isRunning && !isComplete && !isStale && !isReview) planOpenThisRun = true;
  // A finished plan leaves the agent pane once the run is over, as Claude
  // Code clears its todo list; the chat keeps a line saying it was built.
  if (isComplete && !isRunning && !isReview) {
    els.activePlanContainer.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
    return;
  }

  els.activePlanContainer.classList.remove("hidden");
  els.activePlanContainer.innerHTML = "";

  // Gate card: pause after plan is written — Build starts implementation.
  if (isReview) {
    // Laid out like VS Code's chat confirmation box: a bold question, one
    // line of detail with the plan's title as the link to the Plan tab, then
    // the two decisions, the primary one first. The agent revising an
    // approved plan keeps its ticked steps, so the detail says how much is
    // already done instead of presenting finished work as new.
    const phases = planPhaseCount(content);
    let scope = `${total} step${total === 1 ? "" : "s"}`;
    if (phases > 1) scope += ` in ${phases} phases`;
    const detail = completed > 0
      ? `${scope}, ${completed} already done.`
      : `${scope}. Nothing is built until you approve.`;
    const card = document.createElement("div");
    card.className = "plan-ready-notice";
    card.setAttribute("role", "group");
    card.setAttribute("aria-label", "Build this plan?");
    card.innerHTML = `
      <div class="plan-ready-title"><span class="codicon codicon-checklist" aria-hidden="true"></span>Build this plan?</div>
      <div class="plan-ready-detail"><button type="button" class="plan-ready-open" title="Open the plan">${escapeHTML(planTitle)}</button> · ${escapeHTML(detail)}</div>
      <div class="plan-ready-actions">
        <button type="button" class="plan-ready-approve">Approve &amp; build</button>
        <button type="button" class="plan-ready-revise">Request changes</button>
      </div>
    `;
    card.querySelector(".plan-ready-open")?.addEventListener("click", () => setEditorView("plan"));
    card.querySelector(".plan-ready-revise")?.addEventListener("click", () => beginPlanRevision());
    card.querySelector(".plan-ready-approve")?.addEventListener("click", () => void resolvePlanApproval(true));
    els.activePlanContainer.appendChild(card);
    return;
  }

  // After approval: the same plain layout as the gate card. A bold line says
  // where the build is, the detail line links the plan and counts the steps,
  // and Build or Continue shows only when the agent isn't building. Under it
  // is the step list, drawn like VS Code's chat todo list: a twisty, "Steps
  // (2/6)", then a pass, record or circle icon per step. Plans from an
  // earlier session are stale: viewable, not buildable.
  const canBuild = !isStale && !isRunning && !isComplete;
  let icon = "codicon-checklist";
  let status = "Plan approved";
  if (isComplete) {
    icon = "codicon-pass";
    status = "Plan built";
  } else if (isStale) {
    icon = "codicon-debug-stop";
    status = "Plan stopped";
  } else if (isRunning) {
    icon = "codicon-loading codicon-modifier-spin";
    status = "Building the plan";
  } else if (isPaused) {
    icon = "codicon-debug-pause";
    status = "Plan paused";
  }
  let detail = isComplete
    ? `${total === 1 ? "The step is" : `All ${total} steps are`} done.`
    : `${completed} of ${total} step${total === 1 ? "" : "s"} done.`;
  if (isStale && !isComplete) detail = `${completed} of ${total} steps done in an earlier session.`;
  const buildLabel = isPaused ? "Continue" : "Build";

  const card = document.createElement("div");
  card.className = `active-plan-card${isComplete ? " is-complete" : ""}${isRunning && !isStale ? " is-running" : ""}${isStale ? " is-stale" : ""}`;
  card.setAttribute("role", "group");
  card.setAttribute("aria-label", status);
  card.innerHTML = `
    <div class="plan-progress-title"><span class="codicon ${icon}" aria-hidden="true"></span>${escapeHTML(status)}</div>
    <div class="plan-progress-detail"><button type="button" class="plan-progress-open" title="Open the plan">${escapeHTML(planTitle)}</button> · ${escapeHTML(detail)}</div>
    ${canBuild ? `<div class="plan-progress-actions"><button type="button" class="plan-progress-build">${buildLabel}</button></div>` : ""}
  `;
  card.querySelector(".plan-progress-open")?.addEventListener("click", () => {
    void openPlanForReview(planPath, currentProject);
  });
  card.querySelector(".plan-progress-build")?.addEventListener("click", () => startBuildingApprovedPlan());

  // Steps: done, the one being built (only while the agent is building), and
  // still to do. Collapsed, the twisty names the next step, as VS Code does.
  const nextIndex = items.findIndex((item) => !item.done);
  const stepState = (index) => {
    if (items[index].done) return "done";
    return index === nextIndex && isRunning && !isStale ? "active" : "pending";
  };
  const stepIcon = { done: "codicon-pass", active: "codicon-record", pending: "codicon-circle-outline" };
  const stepWord = { done: "done", active: "in progress", pending: "not started" };
  // The count sits apart from the name so a long step name, cut short with
  // an ellipsis, never takes the count with it.
  const count = `<span class="active-plan-steps-count">(${completed}/${total})</span>`;
  const plain = (text) => {
    const tmp = document.createElement("span");
    tmp.innerHTML = typeof marked !== "undefined" && marked.parseInline ? marked.parseInline(String(text || "")) : escapeHTML(text);
    return tmp.textContent || "";
  };
  const headerLabel = () => {
    if (activePlanExpanded || nextIndex < 0) return `<span class="active-plan-steps-title">Steps</span> ${count}`;
    const state = stepState(nextIndex);
    return `<span class="codicon ${stepIcon[state]} active-plan-step-icon is-${state}" aria-hidden="true"></span>` +
      `<span class="active-plan-steps-title">${escapeHTML(plain(items[nextIndex].text))}</span> ${count}`;
  };

  const header = document.createElement("button");
  header.type = "button";
  header.className = "active-plan-header";
  const drawHeader = () => {
    header.setAttribute("aria-expanded", activePlanExpanded ? "true" : "false");
    header.setAttribute("aria-label", activePlanExpanded ? "Collapse steps" : "Expand steps");
    header.innerHTML = `<span class="codicon codicon-chevron-${activePlanExpanded ? "down" : "right"} active-plan-chevron" aria-hidden="true"></span>${headerLabel()}`;
  };
  drawHeader();
  card.appendChild(header);

  const list = document.createElement("div");
  list.className = `active-plan-list${isExpanded ? "" : " hidden"}`;
  list.setAttribute("role", "list");
  items.forEach((item, index) => {
    const state = stepState(index);
    const text = typeof marked !== "undefined" && marked.parseInline
      ? marked.parseInline(String(item.text || ""))
      : escapeHTML(item.text).replace(/\*\*(.*?)\*\*/g, "<strong>$1</strong>");
    const row = document.createElement("div");
    row.className = `active-plan-step is-${state}`;
    row.setAttribute("role", "listitem");
    row.setAttribute("aria-label", `${plain(item.text)}, ${stepWord[state]}`);
    row.innerHTML = `<span class="codicon ${stepIcon[state]} active-plan-step-icon is-${state}" aria-hidden="true"></span><span class="active-plan-step-text">${text}</span>`;
    list.appendChild(row);
  });
  card.appendChild(list);
  els.activePlanContainer.appendChild(card);

  header.addEventListener("click", () => {
    activePlanExpanded = list.classList.toggle("hidden") === false;
    activePlanToggled = true;
    drawHeader();
  });
}
