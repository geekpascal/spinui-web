/**
 * chat-cards.js — the cards in the chat: file changes, commands and their approval, tool
 * approvals, questions for the user, page checks, end-of-run banners, errors and test results.
 * Moved from app.js; uses app.js globals at runtime.
 */
function addFileChangeCard({ path, change, oldContent = "", newContent = "", linesAdded = 0, linesRemoved = 0, error = "", tool = "" }) {
  const norm = (path || "").replace(/\\/g, "/");
  const isPlanFile =
    norm.endsWith(".spinui/plan.md") ||
    /\/\.spinui\/plan-[^/]+\.md$/.test(norm) ||
    norm.startsWith(".spinui/plan");

  if (isPlanFile) {
    if (newContent) {
      renderActivePlan(newContent, {
        mode: pendingPlanApproval ? "review" : "progress",
        planPath: path,
      });
    }
    return;
  }

  // Internal agent memory stays out of the user-facing change stream.
  if (isAgentMemoryPath(path)) {
    return;
  }

  const feed = getActivityFeed();
  if (!feed) return;

  if (activityItems.has(path)) {
    activityItems.get(path).remove();
    activityItems.delete(path);
  }

  // Set a flag to trigger explorer refresh after stream finishes
  window.explorerNeedsRefresh = true;
  
  const skipped = change === "error" ? refusalReason(error) : "";
  if (skipped) change = "skipped";
  const badge = skipped ? { label: "Skipped", className: "badge-skipped" } : changeBadge(change);
  const fileName = fileNameFromPath(path);
  const iconSrc = fileIconSrc(fileName, false, false);
  const card = document.createElement("div");
  card.className = `file-change-card ${change === "error" ? "is-error" : skipped ? "is-skipped" : change}`;
  card.innerHTML = `
    <div class="file-change-head" ${change !== "error" && change !== "deleted" && change !== "skipped" ? 'title="Open in editor" role="button" tabindex="0"' : ""}>
      <img class="file-change-icon-img" src="${iconSrc}" alt="" width="16" height="16" onerror="this.onerror=null;this.src='${ICON_BASE}/default_file.svg'" />
      <div class="file-change-meta">
        <span class="file-change-path">${escapeHTML(path)}</span>
        <span class="file-change-badges">
          <span class="change-badge ${badge.className}">${badge.label}</span>
          ${change !== "error" && change !== "deleted" && change !== "skipped" ? `<span class="line-stat add">+${linesAdded}</span><span class="line-stat del">-${linesRemoved}</span>` : ""}
        </span>
      </div>
      ${change === "error" ? `<button class="error-toggle" type="button" aria-expanded="false">Details</button>` : ""}
      ${change !== "error" && (oldContent || newContent) ? `<button class="diff-toggle" type="button" aria-expanded="false">Diff</button>` : ""}
    </div>
    ${change === "error" ? `<div class="file-change-error-panel hidden"><div class="file-change-error">${escapeHTML(error)}${truncationErrorHint(error)}</div></div>` : ""}
    ${skipped ? `<div class="card-skip-reason">${escapeHTML(skipped)}</div>` : ""}
    <div class="file-diff-panel hidden"></div>
  `;

  const head = card.querySelector(".file-change-head");
  if (change !== "error" && change !== "deleted" && change !== "skipped") {
    const openInEditor = (event) => {
      if (event.target.closest(".diff-toggle")) return;
      void openFileFromWorkspacePath(path);
    };
    head.addEventListener("click", openInEditor);
    head.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        void openFileFromWorkspacePath(path);
      }
    });
  }

  if (change === "error") {
    const toggle = card.querySelector(".error-toggle");
    const panel = card.querySelector(".file-change-error-panel");
    toggle?.addEventListener("click", () => {
      const isHidden = panel.classList.toggle("hidden");
      toggle.setAttribute("aria-expanded", String(!isHidden));
      toggle.textContent = isHidden ? "Details" : "Hide";
    });
  }

  if (change !== "error" && (oldContent || newContent)) {
    const toggle = card.querySelector(".diff-toggle");
    const panel = card.querySelector(".file-diff-panel");
    toggle.addEventListener("click", () => {
      const open = panel.classList.toggle("hidden");
      toggle.setAttribute("aria-expanded", String(!open));
      toggle.textContent = open ? "Diff" : "Hide";
      if (!open) {
        if (!panel.innerHTML) {
          panel.innerHTML = renderDiffHTML(oldContent, newContent, change);
        }
      }
    });
  }

  feed.appendChild(card);
  activityItems.set(path, card);
}

// renderDiffHTML, computeLineDiff, renderDiffLines  ->  extracted to /js/diff.js

function addAutoApprovedCommandCard(command, cwd = "") {
  const feed = getActivityFeed();
  if (!feed) return;


  const card = document.createElement("div");
  card.className = "command-card state-running resolved";
  card.dataset.command = command;
  card.dataset.autoApproved = "true";
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">Shell command</span>
        <span class="change-badge badge-created">Running</span>
      </div>
      <span class="codicon codicon-loading command-spinner"></span>
    </div>
    ${cwd ? `<div class="command-card-cwd">in <code>${escapeHTML(cwd)}</code></div>` : ""}
    <div class="command-terminal">
      <div class="command-body">
        <pre class="command-line">${formatCommandPromptHTML(command)}</pre>
      </div>
    </div>
  `;
  feed.appendChild(card);
}

function addCommandApprovalCard(approvalId, command, cwd = "", note = "") {
  const feed = getActivityFeed();
  if (!feed) return;

  const cwdLine = cwd ? `<div class="command-card-cwd">in <code>${escapeHTML(cwd)}</code></div>` : "";
  // Why SpinUI's command checker wants a yes for this one (shown even in YOLO mode).
  const noteLine = note ? `<div class="command-card-cwd command-card-note">${escapeHTML(note)}</div>` : "";
  const card = document.createElement("div");
  card.className = "command-card state-pending";
  card.dataset.approvalId = approvalId;
  // No "Awaiting approval" badge: the Run and Cancel buttons say it, and the
  // badge wrapped onto two lines in a narrow panel.
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">Shell command</span>
      </div>
      <div class="command-card-actions">
        <button class="cmd-inline cancel" type="button">Cancel</button>
        <button class="cmd-inline run" type="button">Run</button>
      </div>
    </div>
    ${cwdLine}
    ${noteLine}
    <div class="command-terminal">
      <div class="command-input-wrap">
        <textarea class="command-input" rows="1" wrap="off" spellcheck="false">${escapeHTML(command)}</textarea>
      </div>
    </div>
  `;

  const input = card.querySelector(".command-input");
  // The box is fitted once the card is on the page (a detached box has no
  // height to measure), and again when the panel's width changes: a narrower
  // panel can make a line scroll sideways, and its scrollbar needs room.
  let fitWidth = 0;
  const widthWatch = window.ResizeObserver
    ? new ResizeObserver(([entry]) => {
        const width = Math.round(entry.contentRect.width);
        if (width === fitWidth) return;
        fitWidth = width;
        requestAnimationFrame(() => configureCommandInput(input));
      })
    : null;

  const resolve = async (approved) => {
    widthWatch?.disconnect();
    const cmd = input.value.trim();
    if (approved) {
      setCommandCardRunning(card, cmd);
    } else {
      setCommandCardCancelled(card, cmd);
    }
    await fetch("/api/command/approve", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        approvalId,
        approved,
        command: cmd,
      }),
    });
  };

  input.addEventListener("input", () => configureCommandInput(input));
  card.querySelector(".cmd-inline.run").addEventListener("click", () => resolve(true));
  card.querySelector(".cmd-inline.cancel").addEventListener("click", () => resolve(false));
  feed.appendChild(card);
  configureCommandInput(input);
  widthWatch?.observe(input);
}

/**
 * Approval card for an MCP tool call from a server the user has not marked
 * trusted (and for SpinUI settings changes and files outside the project).
 * It is three short rows: the tool and its server (with the JSON toggle at
 * the end), one line on what the tool does, and the choices. Once
 * answered it shrinks to one line saying what was decided, so there is
 * nothing left to click again.
 */
function addToolApprovalCard(approvalId, server, tool, args, { summary = "", historical = false } = {}) {
  const feed = getActivityFeed();
  if (!feed) return;
  const special = server === "SpinUI settings" || server === "Outside this project";
  const name = tool || "MCP tool";
  const card = document.createElement("div");
  card.className = "command-card tool-approval-card state-pending";
  // For a run that says it was answered elsewhere (settleApprovalFromRun).
  card.dataset.approvalId = approvalId || "";
  card.dataset.toolName = name;
  card.dataset.toolPreview = toolArgPreview(args);
  if (historical) {
    settleToolApprovalCard(card, "asked", name, toolArgPreview(args));
    feed.appendChild(card);
    return;
  }
  const icon = server === "SpinUI settings" ? "settings-gear" : server === "Outside this project" ? "file-symlink-file" : "plug";
  const json = toolArgsJSON(args);
  // Special approvals send a sentence, not JSON: that sentence is the summary.
  const rawText = json === null ? String(args || "").trim() : "";
  const what =
    summary ||
    rawText ||
    (special ? "" : `Wants to run a tool from the ${server || "?"} MCP server.`);
  const source = special ? server : `${server || "?"} MCP`;
  card.innerHTML = `
    <div class="tool-approval-head">
      <span class="codicon codicon-${icon} tool-approval-icon" aria-hidden="true"></span>
      <span class="tool-approval-tool">${escapeHTML(name)}</span>
      <span class="tool-approval-source">${escapeHTML(source)}</span>
      ${
        json
          ? `<button class="tool-approval-toggle" type="button" aria-expanded="false" title="Show the arguments the tool will get">
               <span class="codicon codicon-json" aria-hidden="true"></span>JSON<span class="codicon codicon-chevron-down tool-approval-chevron" aria-hidden="true"></span>
             </button>`
          : ""
      }
    </div>
    ${what ? `<p class="tool-approval-summary">${escapeHTML(what)}</p>` : ""}
    ${json ? `<pre class="tool-approval-json" hidden>${highlightToolJSON(json)}</pre>` : ""}
    <div class="tool-approval-actions">
      <button class="tool-approval-btn allow" type="button" data-choice="allow">Allow</button>
      ${
        special
          ? ""
          : `<button class="tool-approval-btn always" type="button" data-choice="always" title="Don't ask again for ${escapeHTML(name)} in this chat">Always allow</button>`
      }
      <button class="tool-approval-btn deny" type="button" data-choice="deny">Deny</button>
    </div>
  `;
  const toggle = card.querySelector(".tool-approval-toggle");
  if (toggle) {
    const panel = card.querySelector(".tool-approval-json");
    toggle.addEventListener("click", () => {
      const open = toggle.getAttribute("aria-expanded") !== "true";
      toggle.setAttribute("aria-expanded", String(open));
      panel.hidden = !open;
    });
  }
  let answered = false;
  card.querySelectorAll("button[data-choice]").forEach((button) =>
    button.addEventListener("click", async () => {
      if (answered) return;
      answered = true;
      const choice = button.dataset.choice;
      settleToolApprovalCard(card, choice, name, toolArgPreview(args));
      try {
        await fetch("/api/command/approve", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            sessionId: currentSessionId,
            approvalId,
            approved: choice !== "deny",
            always: choice === "always",
            command: "",
          }),
        });
      } catch (err) {
        console.error("tool approval failed", err);
      }
    }),
  );
  feed.appendChild(card);
}

/** Shrinks an approval card to one line: what was decided, and for what. */
function settleToolApprovalCard(card, choice, name, preview) {
  const verdict = {
    allow: ["check", "Allowed", ""],
    always: ["check-all", "Always allowed", "for this chat"],
    deny: ["circle-slash", "Denied", ""],
    asked: ["shield", "Asked to use", ""],
  }[choice];
  const [icon, label, note] = verdict;
  card.className = `command-card tool-approval-card tool-approval-settled is-${choice}`;
  const detail = note || preview;
  card.innerHTML = `
    <span class="codicon codicon-${icon} tool-approval-verdict-icon" aria-hidden="true"></span>
    <span class="tool-approval-verdict">${label}</span>
    <span class="tool-approval-name">${escapeHTML(name)}</span>
    ${detail ? `<span class="tool-approval-detail">${escapeHTML(detail)}</span>` : ""}
  `;
}

/** A tool call's arguments as indented JSON, or null when they aren't JSON. */
function toolArgsJSON(args) {
  const raw = String(args || "").trim();
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") return null;
    if (!Array.isArray(parsed) && !Object.keys(parsed).length) return null;
    return JSON.stringify(parsed, null, 2);
  } catch {
    return null;
  }
}

/** Colours keys, strings, numbers and literals in indented JSON. */
function highlightToolJSON(json) {
  return escapeHTML(json).replace(
    /(&quot;(?:\\&quot;|\\.|[^&\\]|&(?!quot;))*?&quot;)(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
    (match, str, colon, literal, num) => {
      if (str) return colon ? `<span class="json-key">${str}</span>${colon}` : `<span class="json-string">${str}</span>`;
      if (literal) return `<span class="json-literal">${literal}</span>`;
      return `<span class="json-number">${num}</span>`;
    },
  );
}

/** The first text argument, shortened, to show what a settled card was about. */
function toolArgPreview(args) {
  let parsed = null;
  try {
    parsed = JSON.parse(String(args || "").trim() || "{}");
  } catch {
    return "";
  }
  if (!parsed || typeof parsed !== "object") return "";
  const text = Object.values(parsed).find((v) => typeof v === "string" && v.trim());
  if (!text) return "";
  const one = text.replace(/\s+/g, " ").trim();
  return one.length > 80 ? `${one.slice(0, 79)}…` : one;
}

let activeAskUser = null;
let askUserKeyHandler = null;

function parseAskUserQuestions(event) {
  const fromContent = safeJSONParse(event?.content);
  if (Array.isArray(fromContent)) return normalizeAskUserQuestions(fromContent);
  if (fromContent?.questions) return normalizeAskUserQuestions(fromContent.questions);

  const fromArgs = safeJSONParse(event?.args);
  if (Array.isArray(fromArgs?.questions)) return normalizeAskUserQuestions(fromArgs.questions);
  return [];
}

function safeJSONParse(value) {
  if (value == null || value === "") return null;
  if (typeof value === "object") return value;
  try {
    return JSON.parse(value);
  } catch {
    return null;
  }
}

function normalizeAskUserQuestions(questions) {
  if (!Array.isArray(questions)) return [];
  return questions
    .map((q, index) => {
      const prompt = String(q?.prompt || "").trim();
      if (!prompt) return null;
      const options = (Array.isArray(q.options) ? q.options : [])
        .map((opt, optIndex) => {
          const label = String(opt?.label || "").trim();
          if (!label) return null;
          return {
            id: String(opt?.id || `opt${optIndex + 1}`).trim() || `opt${optIndex + 1}`,
            label,
            description: String(opt?.description || "").trim(),
          };
        })
        .filter(Boolean)
        .slice(0, 4);
      if (options.length < 2) return null;
      const allowOther = q?.allow_other !== false && q?.allowOther !== false;
      return {
        id: String(q?.id || `q${index + 1}`).trim() || `q${index + 1}`,
        prompt,
        options,
        allowOther,
        allowMultiple: Boolean(q?.allow_multiple || q?.allowMultiple),
      };
    })
    .filter(Boolean)
    .slice(0, 4);
}

function clearAskUserCard() {
  if (askUserKeyHandler) {
    document.removeEventListener("keydown", askUserKeyHandler, true);
    askUserKeyHandler = null;
  }
  activeAskUser = null;
  if (els.askUserHost) {
    els.askUserHost.classList.add("hidden");
    els.askUserHost.innerHTML = "";
  }
}

function showAskUserQuestions(approvalId, questions, { historical = false } = {}) {
  if (!els.askUserHost || !approvalId || !questions?.length) return;
  clearAskUserCard();

  const state = {
    approvalId,
    questions,
    index: 0,
    answers: questions.map((q) => ({
      questionId: q.id,
      optionIds: [],
      labels: [],
      otherText: "",
      skipped: false,
    })),
    collapsed: false,
    historical,
    resolved: false,
  };
  activeAskUser = state;
  renderAskUserCard();

  if (!historical) {
    askUserKeyHandler = (event) => handleAskUserKeydown(event);
    document.addEventListener("keydown", askUserKeyHandler, true);
    pauseTurnForApprovalGate(currentAssistantBody);
  }
}

function currentAskSelection() {
  if (!activeAskUser) return null;
  return activeAskUser.answers[activeAskUser.index];
}

function renderAskUserCard() {
  if (!els.askUserHost || !activeAskUser) return;
  const { questions, index, collapsed, historical, resolved } = activeAskUser;
  const question = questions[index];
  if (!question) return;

  const total = questions.length;
  const progress = `${index + 1}/${total}`;
  const selection = activeAskUser.answers[index];
  const otherSelected = selection.optionIds.includes("__other__");
  const hasSelection =
    selection.skipped ||
    selection.optionIds.length > 0 ||
    Boolean(String(selection.otherText || "").trim());
  const isLast = index >= total - 1;
  const canGoBack = index > 0;

  const optionsHTML = question.options
    .map((opt, optIndex) => {
      const selected = selection.optionIds.includes(opt.id);
      const key = optIndex < 9 ? String(optIndex + 1) : "";
      return `
        <button type="button" class="ask-user-option${selected ? " is-selected" : ""}" data-option-id="${escapeHTML(opt.id)}" ${historical || resolved ? "disabled" : ""}>
          <span class="ask-user-option-main">
            <span class="ask-user-option-label">${escapeHTML(opt.label)}</span>
            ${opt.description ? `<span class="ask-user-option-desc">${escapeHTML(opt.description)}</span>` : ""}
          </span>
          ${key ? `<span class="ask-user-option-key">${key}</span>` : ""}
        </button>
      `;
    })
    .join("");

  const otherHTML = question.allowOther
    ? `
      <div class="ask-user-option is-other${otherSelected ? " is-selected" : ""}" data-option-id="__other__">
        <button type="button" class="ask-user-other-toggle" ${historical || resolved ? "disabled" : ""}>
          <span class="ask-user-option-main">
            <span class="ask-user-option-label">Other</span>
          </span>
          <span class="ask-user-option-key">${Math.min(question.options.length + 1, 9)}</span>
        </button>
        <textarea class="ask-user-other-input${otherSelected ? "" : " hidden"}" rows="2" placeholder="Type your own answer here" ${historical || resolved ? "disabled" : ""}>${escapeHTML(selection.otherText || "")}</textarea>
      </div>
    `
    : "";

  const previousOtherInput = els.askUserHost.querySelector(".ask-user-other-input");
  const previousCaret = previousOtherInput && document.activeElement === previousOtherInput
    ? { start: previousOtherInput.selectionStart, end: previousOtherInput.selectionEnd }
    : null;

  els.askUserHost.classList.remove("hidden");
  els.askUserHost.innerHTML = `
    <div class="ask-user-card${collapsed ? " is-collapsed" : ""}" role="dialog" aria-label="Follow-up questions">
      <div class="ask-user-header">
        <span class="ask-user-progress">${escapeHTML(progress)}</span>
        <div class="ask-user-title-wrap">
          <h3 class="ask-user-title">${escapeHTML(question.prompt)}</h3>
          ${total > 1 ? `<p class="ask-user-subtitle">Question ${index + 1} of ${total}</p>` : ""}
        </div>
        <div class="ask-user-header-actions">
          <button type="button" class="ask-user-icon-btn" data-ask-collapse title="${collapsed ? "Expand" : "Minimize"}" aria-label="${collapsed ? "Expand" : "Minimize"}">
            <span class="codicon codicon-chevron-${collapsed ? "up" : "down"}" aria-hidden="true"></span>
          </button>
          ${historical || resolved ? "" : `<button type="button" class="ask-user-icon-btn" data-ask-dismiss title="Dismiss" aria-label="Dismiss"><span class="codicon codicon-close" aria-hidden="true"></span></button>`}
        </div>
      </div>
      <div class="ask-user-body">
        ${optionsHTML}
        ${otherHTML}
      </div>
      ${historical || resolved ? "" : `
        <div class="ask-user-footer">
          <button type="button" class="ask-user-btn ask-user-btn-ghost" data-ask-back ${canGoBack ? "" : "disabled"}>Back</button>
          <div class="ask-user-footer-right">
            <button type="button" class="ask-user-btn ask-user-btn-secondary" data-ask-skip>Skip</button>
            <button type="button" class="ask-user-btn ask-user-btn-primary" data-ask-next ${hasSelection ? "" : "disabled"}>
              ${isLast ? "Submit" : "Next"}
              <span class="ask-enter-hint">Enter</span>
            </button>
          </div>
        </div>
      `}
    </div>
  `;

  const card = els.askUserHost.querySelector(".ask-user-card");
  card?.querySelector("[data-ask-collapse]")?.addEventListener("click", () => {
    activeAskUser.collapsed = !activeAskUser.collapsed;
    renderAskUserCard();
  });
  card?.querySelector("[data-ask-dismiss]")?.addEventListener("click", () => {
    void submitAskUserAnswers({ cancelled: true });
  });
  card?.querySelector("[data-ask-back]")?.addEventListener("click", () => {
    if (activeAskUser.index > 0) {
      activeAskUser.index -= 1;
      renderAskUserCard();
    }
  });
  card?.querySelector("[data-ask-skip]")?.addEventListener("click", () => {
    advanceAskUser({ skipped: true });
  });
  card?.querySelector("[data-ask-next]")?.addEventListener("click", () => {
    advanceAskUser({});
  });

  card?.querySelectorAll(".ask-user-option").forEach((btn) => {
    btn.addEventListener("click", (event) => {
      if (event.target.closest(".ask-user-other-input")) return;
      const optionId = btn.getAttribute("data-option-id");
      toggleAskUserOption(optionId);
    });
  });

  const otherInput = card?.querySelector(".ask-user-other-input");
  otherInput?.addEventListener("input", () => {
    const sel = currentAskSelection();
    if (!sel) return;
    sel.otherText = otherInput.value;
    sel.skipped = false;
    if (!sel.optionIds.includes("__other__")) {
      if (question.allowMultiple) {
        sel.optionIds.push("__other__");
      } else {
        sel.optionIds = ["__other__"];
        sel.labels = [];
      }
    }
    const nextBtn = card.querySelector("[data-ask-next]");
    if (nextBtn) {
      const ready = sel.optionIds.length > 0 || Boolean(String(sel.otherText || "").trim());
      nextBtn.disabled = !ready;
    }
  });
  otherInput?.addEventListener("click", (event) => event.stopPropagation());
  otherInput?.addEventListener("keydown", (event) => event.stopPropagation());

  if (otherSelected && otherInput && !historical && !resolved) {
    requestAnimationFrame(() => {
      // Preserve the caret across re-renders so typing never jumps to the start.
      if (previousCaret) {
        otherInput.focus();
        try {
          otherInput.setSelectionRange(previousCaret.start, previousCaret.end);
        } catch {
          // Selection range is not supported for this input type; focus alone is enough.
        }
        return;
      }
      if (document.activeElement === otherInput) return;
      otherInput.focus();
      const len = otherInput.value.length;
      try {
        otherInput.setSelectionRange(len, len);
      } catch {
        // Selection range is not supported for this input type; focus alone is enough.
      }
    });
  }
}

function toggleAskUserOption(optionId) {
  if (!activeAskUser || activeAskUser.historical || activeAskUser.resolved) return;
  const question = activeAskUser.questions[activeAskUser.index];
  const sel = currentAskSelection();
  if (!question || !sel) return;

  sel.skipped = false;
  if (optionId === "__other__") {
    if (question.allowMultiple) {
      if (sel.optionIds.includes("__other__")) {
        sel.optionIds = sel.optionIds.filter((id) => id !== "__other__");
        sel.otherText = "";
      } else {
        sel.optionIds.push("__other__");
      }
    } else {
      sel.optionIds = ["__other__"];
      sel.labels = [];
    }
    renderAskUserCard();
    return;
  }

  const opt = question.options.find((o) => o.id === optionId);
  if (!opt) return;

  if (question.allowMultiple) {
    const idx = sel.optionIds.indexOf(optionId);
    if (idx >= 0) {
      sel.optionIds.splice(idx, 1);
      sel.labels = sel.labels.filter((label) => label !== opt.label);
    } else {
      sel.optionIds.push(optionId);
      sel.labels.push(opt.label);
    }
  } else {
    sel.optionIds = [optionId];
    sel.labels = [opt.label];
    sel.otherText = "";
  }
  renderAskUserCard();
}

function advanceAskUser({ skipped = false } = {}) {
  if (!activeAskUser || activeAskUser.historical || activeAskUser.resolved) return;
  const question = activeAskUser.questions[activeAskUser.index];
  const sel = currentAskSelection();
  if (!question || !sel) return;

  if (skipped) {
    sel.skipped = true;
    sel.optionIds = [];
    sel.labels = [];
    sel.otherText = "";
  } else {
    const otherOnly = sel.optionIds.includes("__other__");
    const hasOtherText = Boolean(String(sel.otherText || "").trim());
    if (!sel.optionIds.length && !hasOtherText) return;
    if (otherOnly && !hasOtherText) return;

    const labels = [];
    for (const id of sel.optionIds) {
      if (id === "__other__") continue;
      const opt = question.options.find((o) => o.id === id);
      if (opt) labels.push(opt.label);
    }
    sel.labels = labels;
    sel.skipped = false;
  }

  if (activeAskUser.index >= activeAskUser.questions.length - 1) {
    void submitAskUserAnswers({ cancelled: false });
    return;
  }
  activeAskUser.index += 1;
  renderAskUserCard();
}

function handleAskUserKeydown(event) {
  if (!activeAskUser || activeAskUser.historical || activeAskUser.resolved || activeAskUser.collapsed) return;
  const tag = String(event.target?.tagName || "").toLowerCase();
  const inOther = event.target?.classList?.contains("ask-user-other-input");
  if ((tag === "textarea" || tag === "input") && !inOther && tag !== "button") return;

  if (event.key === "Escape") {
    event.preventDefault();
    void submitAskUserAnswers({ cancelled: true });
    return;
  }
  if (event.key === "Enter" && !event.shiftKey) {
    if (inOther && !String(event.target.value || "").trim() && !currentAskSelection()?.optionIds.some((id) => id !== "__other__")) {
      return;
    }
    event.preventDefault();
    advanceAskUser({});
    return;
  }
  if (inOther) return;

  const question = activeAskUser.questions[activeAskUser.index];
  if (!question) return;
  const num = Number(event.key);
  if (!Number.isInteger(num) || num < 1) return;
  const otherSlot = question.allowOther ? question.options.length + 1 : null;
  if (otherSlot && num === otherSlot) {
    event.preventDefault();
    toggleAskUserOption("__other__");
    return;
  }
  if (num <= question.options.length) {
    event.preventDefault();
    toggleAskUserOption(question.options[num - 1].id);
  }
}

async function submitAskUserAnswers({ cancelled = false } = {}) {
  if (!activeAskUser || activeAskUser.resolved) return;
  const { approvalId, questions, answers } = activeAskUser;
  activeAskUser.resolved = true;

  const payloadAnswers = answers.map((ans, index) => {
    const q = questions[index];
    const optionIds = (ans.optionIds || []).filter((id) => id !== "__other__");
    const labels = [...(ans.labels || [])];
    const otherText = String(ans.otherText || "").trim();
    if (otherText && !labels.some((l) => l.toLowerCase().startsWith("other"))) {
      // keep other text separate; labels stay as selected option labels
    }
    return {
      questionId: ans.questionId || q?.id || `q${index + 1}`,
      optionIds,
      labels,
      otherText,
      skipped: Boolean(ans.skipped) && !optionIds.length && !otherText,
    };
  });


  clearAskUserCard();
  if (!cancelled) {
    addAskUserSummaryCard(questions, payloadAnswers);
  }

  try {
    await fetch("/api/ask/answer", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        approvalId,
        approved: !cancelled,
        cancelled,
        answers: payloadAnswers,
      }),
    });
  } catch (err) {
    console.error("Failed to submit ask_user answers", err);
  }
}

function addAskUserSummaryCard(questions, answers) {
  const feed = getActivityFeed();
  if (!feed) return;
  const items = (questions || [])
    .map((q, index) => {
      const ans = answers[index];
      if (!ans) return "";
      let value = "(skipped)";
      if (!ans.skipped) {
        const parts = [...(ans.labels || [])];
        if (ans.otherText) parts.push(ans.otherText);
        value = parts.filter(Boolean).join(" · ") || "(no selection)";
      }
      return `<li><span class="ask-user-summary-q">${escapeHTML(q.prompt)}</span><span class="ask-user-summary-a">${escapeHTML(value)}</span></li>`;
    })
    .join("");

  const card = document.createElement("div");
  card.className = "ask-user-summary";
  card.innerHTML = `
    <div class="ask-user-summary-head">
      <span class="codicon codicon-comment-discussion" aria-hidden="true"></span>
      <span>Answers recorded</span>
    </div>
    <ul class="ask-user-summary-list">${items}</ul>
  `;
  feed.appendChild(card);
}

function addAskUserOutputSummary(output, questions) {
  const parsed = safeJSONParse(output);
  if (parsed?.answers && questions?.length) {
    addAskUserSummaryCard(questions, parsed.answers);
    return;
  }
  // Fall back: parse the human-readable tool output lines.
  const lines = String(output || "").split("\n").map((l) => l.trim()).filter(Boolean);
  const answers = (questions || []).map((q) => ({
    questionId: q.id,
    labels: [],
    otherText: "",
    skipped: false,
  }));
  let qi = -1;
  for (const line of lines) {
    const qMatch = line.match(/^\d+\.\s+(.+)$/);
    if (qMatch) {
      qi += 1;
      continue;
    }
    const aMatch = line.match(/^\u2192\s+(.+)$/) || line.match(/^->\s+(.+)$/);
    if (aMatch && qi >= 0 && answers[qi]) {
      const text = aMatch[1];
      if (text === "(skipped)") {
        answers[qi].skipped = true;
      } else if (text.toLowerCase().startsWith("other:")) {
        answers[qi].otherText = text.slice(6).trim();
      } else {
        answers[qi].labels.push(text);
      }
    }
  }
  if (questions?.length) {
    addAskUserSummaryCard(questions, answers);
  } else {
    addActivityItem("Follow-up answers recorded", "done");
  }
}

// Fits the command box to the command: one line is one line tall, a script
// grows up to 160px and then scrolls. A line too long for the card scrolls
// sideways; where scrollbars take room (not the overlay kind), the box grows
// by the scrollbar's height so it doesn't cover the text.
function configureCommandInput(input) {
  if (!input) return;
  const hasNewline = (input.value || "").includes("\n");
  input.classList.toggle("multiline", hasNewline);
  input.setAttribute("wrap", hasNewline ? "soft" : "off");
  if (!input.isConnected) return; // nothing to measure yet

  input.style.height = "0px";
  input.style.height = `${input.scrollHeight}px`;
  const scrollbar = input.offsetHeight - input.clientHeight;
  input.style.height = `${Math.min(input.scrollHeight + scrollbar, 160)}px`;
}

function setCommandCardRunning(card, command) {
  card.dataset.command = command;
  card.className = "command-card state-running resolved";
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">${escapeHTML(truncateCommand(command))}</span>
        <span class="change-badge badge-modified">Running</span>
      </div>
      <span class="codicon codicon-loading command-spinner"></span>
    </div>
    <div class="command-terminal">
      <div class="command-body">
        <pre class="command-line">${formatCommandPromptHTML(command)}</pre>
      </div>
    </div>
  `;
}

function setCommandCardCancelled(card, command) {
  card.dataset.command = command;
  card.className = "command-card state-cancelled resolved";
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">${escapeHTML(commandCardTitle(command))}</span>
        <span class="change-badge badge-deleted">Cancelled</span>
      </div>
    </div>
  `;
}

// refusalReason is why SpinUI didn't carry out a call the model made ("Not
// run: there is no package.json here…"), as one sentence for the user, or
// "" when the call really failed. A refusal is SpinUI working, not breaking.
function refusalReason(error) {
  const m = String(error || "").match(/^Not (?:run|saved|deleted):\s*([\s\S]*)$/);
  if (!m) return "";
  const first = m[1].trim().split(/(?<=[.!?])\s+/)[0];
  // "there is no package.json…" gets a capital; a path such as
  // "site/index.html ends with </html>…" stays as it is.
  return /^[a-z]+(\s|$)/.test(first) ? first.charAt(0).toUpperCase() + first.slice(1) : first;
}

// userCancelled reports whether a command's error is the run saying the user
// cancelled it (the agent's "command cancelled by user"), not a failure.
function userCancelled(error) {
  return /cancelled by user/.test(String(error || ""));
}

function setCommandCardResult(card, { isError, output, error }) {
  const command = card.dataset.command || "";
  if (isError && userCancelled(error || output)) {
    setCommandCardCancelled(card, command);
    return;
  }
  const skipped = isError ? refusalReason(error || output) : "";
  if (skipped) {
    card.className = "command-card state-done resolved is-skipped";
    card.innerHTML = `
      <div class="command-card-head">
        <span class="codicon codicon-debug-step-over command-card-icon"></span>
        <div class="command-card-meta">
          <span class="command-card-title">${escapeHTML(!command ? "Shell command" : command.length > 60 ? `${command.slice(0, 59)}…` : command)}</span>
          <span class="command-card-badges"><span class="change-badge badge-skipped">Skipped</span></span>
        </div>
      </div>
      <div class="card-skip-reason">${escapeHTML(skipped)}</div>`;
    return;
  }
  const badge = isError
    ? `<span class="change-badge badge-error">Failed</span>`
    : `<span class="change-badge badge-created">Done</span>`;
  const resultText = isError ? [error, output].filter(Boolean).join("\n") : output || "";
  const hasOutput = Boolean(String(resultText).trim());

  const showOutputByDefault = isError && hasOutput;
  const showTerminal = Boolean(command || showOutputByDefault);

  card.className = `command-card state-done resolved${isError ? " is-error" : " is-success"}`;
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">${escapeHTML(commandCardTitle(command))}</span>
        <span class="command-card-badges">${badge}</span>
      </div>
      ${hasOutput ? `<button class="output-toggle" type="button" aria-expanded="${showOutputByDefault}">${showOutputByDefault ? "Hide" : "Output"}</button>` : ""}
    </div>
    <div class="command-terminal${showTerminal ? "" : " hidden"}">
      ${command ? `<div class="command-body"><pre class="command-line">${formatCommandPromptHTML(command)}</pre></div>` : ""}
      ${hasOutput ? `<pre class="command-output-panel${showOutputByDefault ? "" : " hidden"}">${hasANSI(resultText) ? ansiToHTML(resultText) : escapeHTML(resultText)}</pre>` : ""}
    </div>
  `;

  const toggle = card.querySelector(".output-toggle");
  const panel = card.querySelector(".command-output-panel");
  const terminal = card.querySelector(".command-terminal");

  toggle?.addEventListener("click", () => {
    const isHidden = panel.classList.toggle("hidden");
    const open = !isHidden;
    toggle.setAttribute("aria-expanded", String(open));
    toggle.textContent = open ? "Hide" : "Output";
    
    if (terminal && !command) {
      terminal.classList.toggle("hidden", isHidden);
    }
  });
}

function truncateCommand(command, max = 48) {
  const text = String(command || "").trim();
  if (!text) return "Shell command";

  const lower = text.toLowerCase();
  if (lower.includes("_readlines.py") || (lower.includes("python") && lower.includes("readlines"))) {
    return "Reading file lines";
  }
  if (lower.includes("npm install") || lower.includes("npm i ") || lower.includes("pnpm install") || lower.includes("yarn install") || lower.includes("pip install")) {
    return "Installing dependencies";
  }
  if (lower.includes("npm run build") || lower.includes("npm run dev") || lower.includes("go build") || lower.includes("cargo build")) {
    return "Building project";
  }
  if (lower.includes("npm test") || lower.includes("go test") || lower.includes("cargo test") || lower.includes("pytest")) {
    return "Running tests";
  }
  if (lower.includes("git ")) {
    return "Git operation";
  }

  if (lower.startsWith("python") || lower.startsWith("python3")) {
    return "Running Python script";
  }

  const parts = text.split(/\s+/);
  const binary = parts[0] || "command";
  const binaryName = binary.split(/[\\/]/).pop() || binary;

  return `Running ${binaryName}`;
}

// commandCardTitle names a command whose card has settled (done, failed or
// cancelled) by what it does, "Run touch", where truncateCommand says what is
// happening, "Running touch". The card's badge says how it went.
function commandCardTitle(command) {
  const settled = { Running: "Run", Installing: "Install", Building: "Build", Reading: "Read" };
  return truncateCommand(command).replace(/^(Running|Installing|Building|Reading) /, (_, verb) => `${settled[verb]} `);
}

function formatCommandPrompt(command) {
  const text = String(command || "").trim();
  return text.startsWith("$") ? text : `$ ${text}`;
}

/** Prompt-prefixed command as syntax-highlighted HTML (for command cards). */
function formatCommandPromptHTML(command) {
  const text = String(command || "").trim().replace(/^\$\s*/, "");
  return `<span class="sh-prompt">$</span> ${highlightShell(text)}`;
}

// A page check (check_page): the page opened in a browser, its desktop and
// phone screenshots, and the problems found. A running card is drawn on
// tool_call and filled in on tool_result.
function pageCheckProblems(output) {
  return String(output || "")
    .split("\n")
    .map((line) => line.match(/^\d+\. \[([\w-]+)\] (.*)$/))
    .filter(Boolean)
    .map((m) => ({ kind: m[1], text: m[2] }));
}

// What each kind of problem is called on the card, and whether it breaks the
// page (red) or only spoils it (amber).
const PAGE_CHECK_KINDS = {
  load: ["Page didn't load", "bad"],
  blank: ["Blank page", "bad"],
  "js-error": ["Script error", "bad"],
  "broken-image": ["Broken image", "bad"],
  hidden: ["Never shows", "bad"],
  "failed-request": ["File didn't load", "bad"],
  "broken-link": ["Broken link", "bad"],
  action: ["Step", "bad"],
  covered: ["Covered", "bad"],
  overlap: ["Overlap", "warn"],
  clipped: ["Cut off", "warn"],
  stretched: ["Stretched", "warn"],
  "low-contrast": ["Low contrast", "warn"],
  "tap-target": ["Small target", "warn"],
  "small-text": ["Small text", "warn"],
  icon: ["Icon", "warn"],
  viewport: ["Phone layout", "warn"],
  overflow: ["Too wide", "warn"],
  repeat: ["Repeated", "warn"],
  font: ["Font", "warn"],
  contrast: ["Hard to read", "warn"],
};

// pageCheckRichText escapes text and sets the code in it (tags such as
// </body>, calls such as lucide.createIcons()) in a code font.
function pageCheckRichText(text) {
  const s = String(text || "");
  // Tags to paste, calls like AOS.init(), and the file and line of the CSS
  // to change (css/style.css:12).
  const re = /<[^<>]+>(?:[^<>\s]*<[^<>]+>)*|\b[\w$.]+\(\)|\b[\w./-]+\.(?:css|scss|less|html?)(?::\d+)?\b/g;
  let out = "";
  let last = 0;
  for (const m of s.matchAll(re)) {
    // A long snippet (two <script> tags to paste) gets a line of its own
    // instead of wrapping chip by chip.
    const block = m[0].length > 36;
    const code = block ? m[0].replace(/(<\/[a-z]+>)(?=<[a-z])/gi, "$1\n") : m[0];
    out += escapeHTML(s.slice(last, m.index)) + `<code${block ? ' class="is-block"' : ""}>${escapeHTML(code)}</code>`;
    last = m.index + m[0].length;
  }
  return out + escapeHTML(s.slice(last));
}

// pageCheckList is the card's list of problems: the event's own list, or, for
// a check saved before it carried one, the numbered lines of its report.
function pageCheckList(event) {
  if (Array.isArray(event.problems)) return event.problems;
  return pageCheckProblems(event.output).map((p) => {
    const [title, where] = p.text.split(" — at ");
    return { kind: p.kind, title: title.trim(), where: (where || "").trim() };
  });
}

// pageCheckReason turns why a check couldn't run into a plain sentence.
function pageCheckReason(error) {
  const text = String(error || "");
  if (/did not start in time|deadline exceeded|websocket|connect to the browser/i.test(text)) {
    return "The browser didn't start in time. The computer may have been busy; the next check tries again.";
  }
  if (/no (chromium|chrome|browser)|not installed|install (google )?chrome/i.test(text)) {
    return "No Chrome, Edge, Brave or Chromium is installed to check pages with.";
  }
  if (/ERR_CONNECTION_REFUSED|connection refused/i.test(text)) {
    return "The page's server isn't running.";
  }
  const first = text.split("\n")[0].replace(/^couldn't check [^:]+:\s*/i, "");
  return first ? first.charAt(0).toUpperCase() + first.slice(1) : "The check couldn't run.";
}

// pageCheckPages lists the pages a check of several (pages "all") opened, in
// order, from its screenshots and problems. A check of one page has none.
function pageCheckPages(shots, problems) {
  const pages = [];
  for (const item of [...shots, ...problems]) {
    if (item.page && !pages.includes(item.page)) pages.push(item.page);
  }
  return pages;
}

// pageCheckSetup is what a check did besides opening the page (check_page's
// actions, dark and selector): from its arguments while it runs, and from
// its report once done.
function pageCheckSetup(args, output = "") {
  const text = String(output || "");
  let actions = args.actions;
  if (typeof actions === "string") actions = safeJSONParse(actions);
  const did = text.match(/^Before checking it did, in order: (.+?)\. The screenshots and problems are of the page after that\.$/m);
  const steps = did ? did[1].split("; then ") : [];
  const count = steps.length || (Array.isArray(actions) ? actions.length : 0);
  const dark = args.dark === true || String(args.dark).toLowerCase() === "true" || /^Dark mode was on/m.test(text);
  const crop = text.match(/^The screenshots show only (.+)\.$/m)?.[1] || (typeof args.selector === "string" ? args.selector.trim() : "");
  const parts = [];
  if (dark) parts.push("in dark mode");
  if (count) parts.push(`after ${count === 1 ? "1 step" : `${count} steps`}`);
  return {
    steps,
    after: text.match(/^The steps led to another page: (.+)$/m)?.[1] || "",
    crop,
    tail: parts.join(" "),
  };
}

function pageCheckShotURL(file) {
  return `/api/image/serve?session=${encodeURIComponent(currentSessionId)}&filename=${encodeURIComponent(file)}`;
}

function addPageCheckCard(event, { running = false } = {}) {
  const feed = getActivityFeed();
  if (!feed) return;
  const args = safeJSONParse(event.args) || {};
  const page = args.url ? String(args.url).replace(/^https?:\/\//, "") : args.path ? fileNameFromPath(args.path) : "the page";
  const who = args.auto ? "SpinUI checked" : "Checked";
  const wholeSite = String(args.pages || "").toLowerCase() === "all";
  const setup = pageCheckSetup(args, event.output);
  // The words after the page's name. "in a browser" folds away in a narrow
  // panel; dark mode and the steps stay, as they say what the check saw.
  const tail = (plain, lead = "") => setup.tail
    ? `${lead ? `<span class="page-check-tail"> ${lead}</span>` : ""}<span class="page-check-state"> ${escapeHTML(setup.tail)}</span>`
    : `<span class="page-check-tail"> ${[lead, plain].filter(Boolean).join(" ")}</span>`;

  let card = running ? null : feed.querySelector(".page-check-card.state-running");
  if (!card) {
    card = document.createElement("div");
    feed.appendChild(card);
  }

  const head = (icon, title, chip, { toggle = true } = {}) => `
    <${toggle ? 'button type="button"' : "div"} class="page-check-head"${toggle ? ' aria-expanded="true"' : ""}>
      <span class="page-check-status">${icon}</span>
      <span class="page-check-title">${title}</span>
      ${chip}
      ${toggle ? '<span class="codicon codicon-chevron-down page-check-chevron" aria-hidden="true"></span>' : ""}
    </${toggle ? "button" : "div"}>`;
  const wireToggle = () => {
    card.querySelector(".page-check-head[aria-expanded]")?.addEventListener("click", (e) => {
      const open = card.classList.toggle("is-open");
      e.currentTarget.setAttribute("aria-expanded", String(open));
    });
  };

  if (running) {
    card.className = "command-card page-check-card state-running is-open";
    card.innerHTML = `
      ${head('<span class="codicon codicon-loading page-check-spin"></span>', `Opening <code>${escapeHTML(page)}</code>${wholeSite ? tail("", "and the pages it links to") : tail("in a browser")}`, `<span class="page-check-chip is-muted">${wholeSite ? "Whole site" : "Desktop · Phone"}</span>`, { toggle: false })}
      <div class="page-check-body">
        <div class="page-check-shots">
          <div class="page-check-frame is-desktop is-loading"><span class="page-check-device"><span class="page-check-bar"><i></i><i></i><i></i></span><span class="page-check-screen"></span></span><span class="page-check-frame-label"><span class="codicon codicon-device-desktop"></span>Desktop</span></div>
          <div class="page-check-frame is-phone is-loading"><span class="page-check-device"><span class="page-check-screen"></span></span><span class="page-check-frame-label"><span class="codicon codicon-device-mobile"></span>Phone</span></div>
        </div>
      </div>`;
    return;
  }

  if (event.error) {
    card.className = "command-card page-check-card state-done is-failed";
    card.innerHTML = `
      ${head('<span class="codicon codicon-circle-slash"></span>', `Couldn't check <code>${escapeHTML(page)}</code><span class="page-check-tail"> in a browser</span>`, '<span class="page-check-chip is-muted">Not checked</span>', { toggle: false })}
      <div class="page-check-note">${escapeHTML(pageCheckReason(event.error))}</div>
      <details class="page-check-details"><summary>Details</summary><pre>${escapeHTML(String(event.error))}</pre></details>`;
    return;
  }

  const problems = pageCheckList(event);
  const opened = String(event.output || "").match(/^Opened (.+?) in a browser/);
  const shown = opened ? fileNameFromPath(opened[1]) : page;
  const shots = Array.isArray(event.shots) ? event.shots : [];
  const pages = pageCheckPages(shots, problems);
  const site = pages.length > 0;
  const found = problems.length === 1 ? "1 problem" : `${problems.length} problems`;
  const chip = problems.length
    ? `<span class="page-check-chip is-warn">${found}</span>`
    : '<span class="page-check-chip is-ok"><span class="codicon codicon-check"></span>No problems</span>';
  const icon = problems.length
    ? '<span class="codicon codicon-warning"></span>'
    : '<span class="codicon codicon-pass-filled"></span>';
  const show = 4;

  // A screenshot cropped to one element (selector) is shown whole, not cut
  // to the top of the frame like a page.
  const zoomed = setup.crop ? " is-zoomed" : "";
  const frame = (shot, i, name) => {
    const label = shot.label === "phone" ? "Phone" : "Desktop";
    const img = `<img src="${pageCheckShotURL(shot.file)}" alt="${escapeHTML(setup.crop || name)} on a ${label.toLowerCase()}" loading="lazy" decoding="async">`;
    return `
      <button type="button" class="page-check-frame is-${shot.label === "phone" ? "phone" : "desktop"}${zoomed}" data-shot="${i}" title="Open the ${label.toLowerCase()} screenshot${setup.crop ? ` of ${escapeHTML(setup.crop)}` : ""}">
        <span class="page-check-device">
          ${shot.label === "phone" || zoomed ? "" : `<span class="page-check-bar"><i></i><i></i><i></i><span class="page-check-url">${escapeHTML(name)}</span></span>`}
          <span class="page-check-screen">${img}</span>
        </span>
        <span class="page-check-frame-label"><span class="codicon codicon-device-${shot.label === "phone" ? "mobile" : "desktop"}"></span>${label}</span>
      </button>`;
  };

  const row = (p, i, list) => {
    const [name, tone] = PAGE_CHECK_KINDS[p.kind] || [String(p.kind || "Problem").replace(/-/g, " "), "warn"];
    const views = Array.isArray(p.views) ? p.views : [];
    const hasMore = Boolean(p.detail || p.where || p.fix);
    return `
      <li class="page-check-item${i >= show ? " is-extra" : ""}${list.length === 1 ? " is-open" : ""}">
        <${hasMore ? 'button type="button"' : "div"} class="page-check-item-head"${hasMore ? ` aria-expanded="${list.length === 1}"` : ""}>
          <span class="page-check-tag is-${tone}">${escapeHTML(name)}</span>
          <span class="page-check-item-title">${pageCheckRichText(p.title)}</span>
          <span class="page-check-views">${views.map((v) => `<span class="codicon codicon-device-${v === "phone" ? "mobile" : "desktop"}" title="Seen on ${v === "phone" ? "a phone" : "desktop"}"></span>`).join("")}</span>
          ${hasMore ? '<span class="codicon codicon-chevron-right page-check-item-chevron" aria-hidden="true"></span>' : ""}
        </${hasMore ? "button" : "div"}>
        ${hasMore ? `<div class="page-check-item-body">
          ${p.detail ? `<p class="page-check-detail">${pageCheckRichText(p.detail)}</p>` : ""}
          ${p.where ? `<p class="page-check-where"><span>Where</span><code>${escapeHTML(p.where)}</code></p>` : ""}
          ${p.fix ? `<p class="page-check-fix"><span>Fix</span><span>${pageCheckRichText(p.fix.charAt(0).toUpperCase() + p.fix.slice(1))}</span></p>` : ""}
        </div>` : ""}
      </li>`;
  };

  // One page's screenshots and problems. A check of several pages shows
  // one page at a time, picked from a row of tabs.
  const pageView = (name) => {
    const pageShots = site ? shots.filter((shot) => shot.page === name) : shots;
    const list = site ? problems.filter((p) => p.page === name) : problems;
    const label = site ? name : shown;
    return {
      shots: pageShots,
      label,
      html: `
        ${steps}
        ${pageShots.length ? `<div class="page-check-shots">${pageShots.map((shot, i) => frame(shot, i, label)).join("")}</div>` : ""}
        ${list.length ? `<ol class="page-check-list">${list.map((p, i) => row(p, i, list)).join("")}</ol>` : ""}
        ${list.length > show ? `<button type="button" class="page-check-more">Show ${list.length - show} more</button>` : ""}
        ${site && !list.length ? '<p class="page-check-clean"><span class="codicon codicon-check"></span>Nothing wrong on this page</p>' : ""}`,
    };
  };
  // The steps the check did before looking, where they led, and the one
  // element the screenshots show.
  const steps = [
    setup.steps.length
      ? `<p class="page-check-steps"><span>Steps</span><span>${setup.steps.map((s) => `<code>${escapeHTML(s)}</code>`).join('<span class="page-check-then" aria-label="then">→</span>')}${setup.after ? '<span class="page-check-then">→</span>' + `on <code>${escapeHTML(setup.after)}</code>` : ""}</span></p>`
      : "",
    setup.crop && !site ? `<p class="page-check-steps"><span>Shows</span><span><code>${escapeHTML(setup.crop)}</code> only</span></p>` : "",
  ].join("");
  const tab = (name) => {
    const n = problems.filter((p) => p.page === name).length;
    return `
      <button type="button" role="tab" class="page-check-page" data-page="${escapeHTML(name)}" aria-selected="false" title="${escapeHTML(name)}${n ? ` · ${n === 1 ? "1 problem" : `${n} problems`}` : " · no problems"}">
        <span class="page-check-page-name">${escapeHTML(name)}</span>
        ${n ? `<span class="page-check-page-count">${n}</span>` : '<span class="codicon codicon-check" aria-hidden="true"></span>'}
      </button>`;
  };

  card.className = `command-card page-check-card state-done is-open ${problems.length ? "has-problems" : "is-success"}`;
  card.innerHTML = `
    ${head(icon, site
      ? `${who} <code>${pages.length === 1 ? "1 page" : `${pages.length} pages`}</code>${tail("in a browser", "of the site")}`
      : `${who} <code>${escapeHTML(shown)}</code>${tail("in a browser")}`, chip)}
    <div class="page-check-body">
      ${site ? `<div class="page-check-pages" role="tablist" aria-label="Pages checked">${pages.map(tab).join("")}</div>` : ""}
      <div class="page-check-page-view"></div>
    </div>`;

  // Only the newest check in this answer stays open; earlier rounds fold to
  // their header. A fix round starts a new feed, so look across the turn.
  const turn = card.closest(".turn-content") || feed;
  for (const older of turn.querySelectorAll(".page-check-card.state-done.is-open")) {
    if (older === card) continue;
    older.classList.remove("is-open");
    older.querySelector(".page-check-head[aria-expanded]")?.setAttribute("aria-expanded", "false");
  }

  wireToggle();
  // A narrow panel cuts the head short ("in dark m…"): the whole of it on hover.
  const titleEl = card.querySelector(".page-check-title");
  titleEl.title = titleEl.textContent.replace(/\s+/g, " ").trim();
  const viewEl = card.querySelector(".page-check-page-view");
  const showPage = (name) => {
    const view = pageView(name);
    viewEl.innerHTML = view.html;
    card.classList.remove("show-all");
    card.querySelectorAll(".page-check-page").forEach((t) => t.setAttribute("aria-selected", String(t.dataset.page === name)));
    viewEl.querySelectorAll(".page-check-frame[data-shot]").forEach((btn) => {
      btn.addEventListener("click", () => openPageCheckViewer(view.shots, Number(btn.dataset.shot), view.label, { zoomed: Boolean(setup.crop) }));
    });
    viewEl.querySelectorAll("button.page-check-item-head").forEach((btn) => {
      btn.addEventListener("click", () => {
        const open = btn.parentElement.classList.toggle("is-open");
        btn.setAttribute("aria-expanded", String(open));
      });
    });
    viewEl.querySelector(".page-check-more")?.addEventListener("click", (e) => {
      card.classList.add("show-all");
      e.currentTarget.remove();
    });
  };
  card.querySelectorAll(".page-check-page").forEach((t) => t.addEventListener("click", () => showPage(t.dataset.page)));
  // Open on the first page with problems.
  showPage(site ? pages.find((name) => problems.some((p) => p.page === name)) || pages[0] : null);
}

// openPageCheckViewer shows a check's screenshots full size, with a tab for
// each screen size. Esc, the close button or a click outside closes it. A
// screenshot cropped to one element (zoomed) is shown at its own size.
function openPageCheckViewer(shots, index, page, { zoomed = false } = {}) {
  if (!shots.length) return;
  document.querySelector(".page-check-viewer")?.remove();
  const viewer = document.createElement("div");
  viewer.className = "page-check-viewer";
  viewer.setAttribute("role", "dialog");
  viewer.setAttribute("aria-modal", "true");
  viewer.setAttribute("aria-label", `Screenshots of ${page}`);
  viewer.innerHTML = `
    <div class="page-check-viewer-panel">
      <div class="page-check-viewer-head">
        <span class="page-check-viewer-title"><span class="codicon codicon-browser"></span><code>${escapeHTML(page)}</code></span>
        <div class="page-check-viewer-tabs" role="tablist">${shots
          .map((s, i) => `<button type="button" role="tab" data-shot="${i}"><span class="codicon codicon-device-${s.label === "phone" ? "mobile" : "desktop"}"></span>${s.label === "phone" ? "Phone" : "Desktop"}</button>`)
          .join("")}</div>
        <a class="page-check-viewer-btn" target="_blank" rel="noopener" title="Open in a new tab"><span class="codicon codicon-link-external"></span></a>
        <button type="button" class="page-check-viewer-btn is-close" title="Close (Esc)"><span class="codicon codicon-close"></span></button>
      </div>
      <div class="page-check-viewer-body"><img alt=""></div>
    </div>`;
  const img = viewer.querySelector(".page-check-viewer-body img");
  const body = viewer.querySelector(".page-check-viewer-body");
  const link = viewer.querySelector("a.page-check-viewer-btn");
  const select = (i) => {
    const shot = shots[i];
    img.src = pageCheckShotURL(shot.file);
    img.alt = `${page} on a ${shot.label === "phone" ? "phone" : "desktop"}`;
    img.className = zoomed ? "is-zoomed" : shot.label === "phone" ? "is-phone" : "is-desktop";
    link.href = img.src;
    body.scrollTop = 0;
    viewer.querySelectorAll("[role=tab]").forEach((tab) => tab.setAttribute("aria-selected", String(Number(tab.dataset.shot) === i)));
    current = i;
  };
  let current = index;
  const close = () => {
    viewer.remove();
    document.removeEventListener("keydown", onKey, true);
  };
  const onKey = (e) => {
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
    } else if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      select((current + (e.key === "ArrowRight" ? 1 : shots.length - 1)) % shots.length);
    }
  };
  viewer.addEventListener("click", (e) => {
    if (e.target === viewer || e.target.closest(".is-close")) close();
  });
  viewer.querySelectorAll("[role=tab]").forEach((tab) => tab.addEventListener("click", () => select(Number(tab.dataset.shot))));
  document.addEventListener("keydown", onKey, true);
  document.body.appendChild(viewer);
  select(Math.min(Math.max(index, 0), shots.length - 1));
  viewer.querySelector(".is-close").focus();
}

function addCommandResultCard(message, output, isError) {
  const feed = getActivityFeed();
  if (!feed) return;

  // The result of a command the user cancelled belongs on the card they
  // cancelled it on, the newest one, wherever it is in the feed.
  const cancelledCard = isError && userCancelled(message || output)
    ? [...feed.querySelectorAll(".command-card.state-cancelled")].pop()
    : null;
  // A command with neither, one that ran without asking, gets a card of its
  // own: an earlier command's finished card is never reused.
  const card = feed.querySelector(".command-card.state-running") || cancelledCard;

  if (card) {
    // A failed command shows what it printed under its error, as it does
    // when the chat is reopened, not only "exit status 1".
    setCommandCardResult(card, {
      isError,
      output: isError ? (output !== message ? output : "") : output || message,
      error: isError ? message || output : "",
    });
    return;
  }

  const fallback = document.createElement("div");
  fallback.className = `command-card state-done resolved${isError ? " is-error" : " is-success"}`;
  setCommandCardResult(fallback, { isError, output, error: isError ? message : "" });
  feed.appendChild(fallback);
}

function addRunCompleteBanner() {
  const feed = getActivityFeed();
  if (!feed) return;
  
  if (feed.querySelector(".run-complete-banner")) return; // Prevent duplicates
  
  const changes = turnFileChanges(feed);
  // A page check is drawn as a command card, but on its own it isn't work
  // to report: it runs after the answer, in a group of its own.
  const commands = feed.querySelectorAll(".command-card:not(.page-check-card)").length;
  const errors = feed.querySelectorAll(".error-card, .file-change-card.is-error").length;
  
  // Don't show the banner if no tools were used (just a text response)
  if (changes === 0 && commands === 0 && errors === 0) {
    return;
  }
  
  // Refresh explorer if changes were made
  if (window.explorerNeedsRefresh && currentProject) {
    void refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
    window.explorerNeedsRefresh = false;
  }
  
  const subtext =
    changes > 0
      ? `${changes} file change${changes === 1 ? "" : "s"} applied`
      : "Ready";
      
  const card = document.createElement("div");
  card.className = "run-complete-banner";
  card.innerHTML = `
    <div class="run-complete-head">
      <span class="run-complete-icon-wrap">${BUILD_COMPLETE_ICON_SVG}</span>
      <div class="run-complete-meta">
        <span class="run-complete-title">Task Complete</span>
        <span class="run-complete-sub">${escapeHTML(subtext)}</span>
      </div>
      <span class="change-badge badge-created">Done</span>
    </div>
  `;
  feed.appendChild(card);
}

// turnFileChanges counts the files a run changed. The run's steps can each
// have a feed of their own, so it counts across the whole turn, not only the
// feed the banner goes in.
function turnFileChanges(feed) {
  return (feed.closest(".turn-content") || feed).querySelectorAll(".file-change-card:not(.is-error)").length;
}

function addPartialCompleteBanner(maxSteps) {
  const feed = getActivityFeed();
  if (!feed) return;
  if (feed.querySelector(".run-partial-banner")) return;
  const changes = turnFileChanges(feed);
  const limit = Number(maxSteps) > 0 ? Number(maxSteps) : null;
  const title = limit ? `Step limit reached (${limit} rounds)` : "Step limit reached";
  // Refresh explorer if changes were made
  if (window.explorerNeedsRefresh && currentProject) {
    void refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
    window.explorerNeedsRefresh = false;
  }
  
  // Like Claude's end of turn: the summary above says what was done, and the
  // card asks one question with the answer as a button, so picking the work
  // up again is a click rather than typing "continue".
  const saved = changes > 0 ? `${changes} file change${changes === 1 ? "" : "s"} saved. ` : "";
  const card = document.createElement("div");
  card.className = "run-partial-banner";
  card.innerHTML = `
    <div class="run-partial-head">
      <span class="run-partial-icon-wrap">${PAUSE_ICON_SVG}</span>
      <div class="run-partial-meta">
        <span class="run-partial-title">${escapeHTML(title)}</span>
        <span class="run-partial-sub">${escapeHTML(`${saved}Pick up where it left off?`)}</span>
      </div>
      <span class="change-badge badge-stopped">Paused</span>
    </div>
    <div class="run-partial-actions">
      <button type="button" class="run-partial-continue">Continue</button>
      <button type="button" class="run-partial-dismiss">Not now</button>
    </div>
  `;
  const sub = card.querySelector(".run-partial-sub");
  card.querySelector(".run-partial-continue").addEventListener("click", () => {
    if (isRunning) return;
    settlePartialBanners();
    void runTask("continue");
  });
  card.querySelector(".run-partial-dismiss").addEventListener("click", () => {
    settlePartialBanners();
    sub.textContent = `${saved}Send "continue" when you want to pick it up.`;
  });
  // Only the latest pause can be continued.
  settlePartialBanners();
  feed.appendChild(card);
  scrollChat();
}

// settlePartialBanners takes the buttons off paused cards once they've been
// answered or a newer message has moved the chat on.
function settlePartialBanners() {
  document.querySelectorAll("#messages .run-partial-actions").forEach((el) => el.remove());
}

function addStoppedBanner() {
  const feed = getActivityFeed();
  if (!feed) return;

  feed.querySelectorAll(".agent-stopped-banner").forEach((el) => el.remove());
  clearPendingActivity();

  // Refresh explorer if changes were made
  if (window.explorerNeedsRefresh && currentProject) {
    void refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
    window.explorerNeedsRefresh = false;
  }

  const changes = turnFileChanges(feed);
  let detail = "Ready when you are";
  if (assistantHasContent && changes > 0) {
    detail = `Kept partial reply · ${changes} file change${changes === 1 ? "" : "s"}`;
  } else if (assistantHasContent) {
    detail = "Kept partial reply";
  } else if (changes > 0) {
    detail = `${changes} file change${changes === 1 ? "" : "s"} kept`;
  }

  const card = document.createElement("div");
  card.className = "agent-stopped-banner";
  card.setAttribute("role", "status");
  card.innerHTML = `
    <div class="agent-stopped-row">
      <span class="agent-stopped-glyph" aria-hidden="true">
        <svg viewBox="0 0 16 16" fill="none" xmlns="http://www.w3.org/2000/svg">
          <rect x="4" y="4" width="8" height="8" rx="1.5" fill="currentColor"/>
        </svg>
      </span>
      <span class="agent-stopped-label">Stopped</span>
      <span class="agent-stopped-sep" aria-hidden="true"></span>
      <span class="agent-stopped-detail">${escapeHTML(detail)}</span>
    </div>
  `;
  feed.appendChild(card);
  scrollChat();
}

function buildErrorCard(detail, text) {
  const friendly = friendlyError(detail || text);
  const technical = detail ? formatErrorDetail(detail) : "";
  const card = document.createElement("div");
  card.className = "error-card";
  card.innerHTML = `
    <div class="error-card-head">
      <span class="error-icon-wrap">${ERROR_ICON_SVG}</span>
      <div class="error-card-meta">
        <span class="error-card-title">${escapeHTML(friendly.title)}</span>
        <span class="error-card-hint">${escapeHTML(friendly.hint)}</span>
      </div>
      <span class="change-badge badge-error">Failed</span>
    </div>
    ${technical ? `<div class="error-card-foot">
      <button class="error-details-toggle" type="button">Technical details</button>
      <pre class="error-details">${escapeHTML(technical)}</pre>
    </div>` : ""}
  `;
  if (technical) {
    card.querySelector(".error-details-toggle").addEventListener("click", (event) => {
      const btn = event.currentTarget;
      const details = card.querySelector(".error-details");
      const open = details.classList.toggle("open");
      btn.textContent = open ? "Hide details" : "Technical details";
    });
  }
  return card;
}

// -- Auto-test reporting ------------------------------------------------
//
// SPINUI_AUTO_ROLLBACK is on by default, so a failed test suite can reset the
// project with `git reset --hard`. That has to be visible: the card below is
// the only place the user finds out their files were reverted.

function addTestPassedCard(event) {
  const feed = getActivityFeed();
  if (!feed) return;

  const item = document.createElement("div");
  item.className = "activity-item test-passed-item";
  const label = `Tests passed${event.name ? ` in ${event.name}` : ""}: ${event.content || ""}`.trim();
  item.innerHTML = `
    <span class="test-passed-icon" aria-hidden="true">${TEST_PASSED_ICON_SVG}</span>
    <span class="activity-label">${escapeHTML(label)}</span>
  `;
  feed.appendChild(item);
  scrollChat();
}

function addTestFailureCard(event) {
  const feed = getActivityFeed();
  if (!feed) return;

  const card = document.createElement("div");
  card.className = `activity-card test-failure-card${event.rolledBack ? " rolled-back" : ""}`;

  const project = event.name ? escapeHTML(event.name) : "project";
  const command = event.content ? escapeHTML(event.content) : "tests";
  const output = (event.output || "").trim();

  card.innerHTML = `
    <div class="test-failure-head">
      <span class="codicon codicon-beaker-stop" aria-hidden="true"></span>
      <span class="test-failure-title">Tests failed in ${project}</span>
      <code class="test-failure-cmd">${command}</code>
    </div>
    ${
      event.rolledBack
        ? `<div class="test-failure-rollback">
             <span class="codicon codicon-discard" aria-hidden="true"></span>
             <span>Project was reset to the last commit — changes from this turn were discarded.
             Set <code>SPINUI_AUTO_ROLLBACK=0</code> to keep them.</span>
           </div>`
        : ""
    }
    ${output ? `<pre class="test-failure-output"><code></code></pre>` : ""}
  `;

  if (output) {
    // textContent, not innerHTML: test output is arbitrary program output.
    card.querySelector(".test-failure-output code").textContent = output;
  }

  feed.appendChild(card);
  scrollChat();
}
