/**
 * plan.js — plan review: the plan's checklist editor, the plan workspace, and approving or
 * revising a plan.
 * Moved from app.js; uses app.js globals at runtime.
 */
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
  try {
    const res = await fetch(`/api/project/raw?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}&path=.spinui/plan.md&agent=${encodeURIComponent(currentAgentId)}`);
    if (res.ok) {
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
 * The run's approval_done may settle it here first; the feedback still goes
 * in the chat.
 */
function planPageDecided(msg) {
  const approved = Boolean(msg.approve);
  const notes = String(msg.notes || "").trim();
  const markdown = String(msg.markdown || "");
  if (!approved && notes) addPlanFeedbackMessage(notes);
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

function addPlanFeedbackMessage(content) {
  const body = addMessage("user", content);
  const turn = body?.closest(".chat-turn");
  const kicker = turn?.querySelector(".turn-kicker");
  if (kicker) kicker.textContent = "Plan feedback";
  turn?.querySelector(".revert-btn")?.remove();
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
    return;
  }

  settlePlanApproval(approved, { content, feedback });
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

  // After Build: Created Plan + progress. Build again only if the agent stopped early.
  // Historical / previous-session plans are stale — viewable, not completable.
  const isComplete = total > 0 && completed === total;
  const canBuild = !isStale && !isRunning && !isComplete;
  const statusLabel = isStale
    ? (isComplete ? "Complete" : "Stopped")
    : isComplete
      ? "Complete"
      : isRunning
        ? "Building…"
        : isPaused
          ? "Continue"
          : "Build";
  const card = document.createElement("div");
  card.className = `todo-card active-plan-card is-progress${isComplete ? " is-complete" : ""}${canBuild ? " can-build" : ""}${isStale ? " is-stale" : ""}`;

  const created = document.createElement("div");
  created.className = "created-plan-banner";
  created.innerHTML = `
    <div class="created-plan-copy">
      <span class="created-plan-kicker">${isStale ? "Stopped plan" : isPaused ? "Plan in progress" : "Created Plan"}</span>
      <strong class="created-plan-title">${escapeHTML(planTitle)}</strong>
      <span class="created-plan-meta">${isStale && !isComplete ? `${completed}/${total} steps · from a previous session` : `${completed}/${total} steps${isPaused && !isComplete ? " · not finished" : ""}`}</span>
    </div>
    <div class="created-plan-actions">
      <button type="button" class="created-plan-view">View Plan</button>
      <button type="button" class="created-plan-status${canBuild ? " is-build" : ""}${isStale && !isComplete ? " is-stopped" : ""}" ${canBuild ? "" : "disabled"}>${escapeHTML(statusLabel)}</button>
    </div>
  `;
  created.querySelector(".created-plan-view")?.addEventListener("click", () => {
    void openPlanForReview(planPath, currentProject);
  });
  created.querySelector(".created-plan-status")?.addEventListener("click", () => {
    if (!canBuild) return;
    startBuildingApprovedPlan();
  });
  card.appendChild(created);

  const header = document.createElement("div");
  header.className = `todo-header active-plan-header${isExpanded ? "" : " collapsed"}`;
  // The header tracks the same phase as the status button — reading "Build"
  // over a finished checklist made a done plan look like it still owed work.
  const headerLabel = isStale
    ? (isComplete ? "Complete" : "Stopped")
    : isComplete
      ? "Built"
      : isRunning
        ? "Building"
        : isPaused
          ? "Paused"
          : "Build";
  header.innerHTML = `
    <span class="active-plan-title">${headerLabel}</span>
    <span class="active-plan-progress-label">${completed} of ${total}</span>
    <div style="flex: 1;"></div>
    <span class="codicon codicon-chevron-${isExpanded ? "up" : "down"} active-plan-chevron"></span>
  `;
  card.appendChild(header);

  const listContainer = document.createElement("div");
  listContainer.className = `active-plan-list${isExpanded ? "" : " hidden"}`;

  let firstPending = true;
  for (const item of items) {
    let status = item.done ? "done" : "pending";
    if (!item.done && firstPending) {
      status = "active";
      firstPending = false;
    }
    let iconHtml = "";
    if (status === "done") {
      iconHtml = `<span class="todo-item-icon svg-icon"><svg width="1em" height="1em" viewBox="0 0 24 24" fill="none" xmlns="http://www.w3.org/2000/svg"><path fill-rule="evenodd" clip-rule="evenodd" d="M12 21a9 9 0 0 0 7.51-13.961l-7.155 7.95a2 2 0 0 1-2.687.262L6.4 12.8a1 1 0 0 1 1.2-1.6l3.268 2.451 7.346-8.161A9 9 0 1 0 12 21" fill="currentColor"/></svg></span>`;
    } else if (status === "active") {
      iconHtml = `<span class="todo-item-icon svg-icon"><svg width="1em" height="1em" viewBox="0 0 15 15" fill="currentColor" xmlns="http://www.w3.org/2000/svg"><path d="M14 7.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0"/></svg></span>`;
    } else {
      iconHtml = `<span class="todo-item-icon svg-icon"><svg width="1em" height="1em" viewBox="0 0 15 15" fill="none" xmlns="http://www.w3.org/2000/svg"><path fill-rule="evenodd" clip-rule="evenodd" d="M.877 7.5a6.623 6.623 0 1 1 13.246 0 6.623 6.623 0 0 1-13.246 0M7.5 1.827a5.673 5.673 0 1 0 0 11.346 5.673 5.673 0 0 0 0-11.346" fill="currentColor"/></svg></span>`;
    }
    const displayText = typeof marked !== "undefined" && marked.parseInline
      ? marked.parseInline(String(item.text || ""))
      : escapeHTML(item.text).replace(/\*\*(.*?)\*\*/g, "<strong>$1</strong>");
    const row = document.createElement("div");
    row.className = `todo-item ${status}`;
    row.innerHTML = `${iconHtml}<span class="todo-item-text">${displayText}</span>`;
    listContainer.appendChild(row);
  }

  const footer = document.createElement("div");
  footer.className = "active-plan-footer";
  footer.innerHTML = `
    <button type="button" class="active-plan-review-btn">
      <span class="codicon codicon-eye" aria-hidden="true"></span> Review
    </button>
  `;
  footer.querySelector(".active-plan-review-btn")?.addEventListener("click", () => {
    void openPlanForReview(planPath, currentProject);
  });
  listContainer.appendChild(footer);

  card.appendChild(listContainer);
  els.activePlanContainer.appendChild(card);

  header.addEventListener("click", () => {
    const isHidden = listContainer.classList.toggle("hidden");
    activePlanExpanded = !isHidden;
    header.classList.toggle("collapsed", isHidden);
    const chevron = header.querySelector(".active-plan-chevron");
    if (chevron) {
      chevron.className = `codicon codicon-chevron-${isHidden ? "down" : "up"} active-plan-chevron`;
    }
  });
}
