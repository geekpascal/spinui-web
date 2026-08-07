/**
 * sessions.js — Session & Agent management helper module
 * Handles session bar tabs, agent order loading/saving/merging,
 * session scrolling, and agent thread deletions.
 */

function initSessionNav() {
  els.sessionNavScroll?.addEventListener(
    "wheel",
    (event) => {
      if (!els.sessionNavScroll || event.deltaY === 0) return;
      event.preventDefault();
      els.sessionNavScroll.scrollLeft += event.deltaY;
    },
    { passive: false }
  );

  els.sessionTabAdd?.addEventListener("click", () => void createNewAgent(true));
}

function loadAgentOrder() {
  try {
    return JSON.parse(localStorage.getItem(`${storage.agentOrder}.${currentSessionId}`)) || [];
  } catch {
    return [];
  }
}

function saveAgentOrder() {
  localStorage.setItem(
    `${storage.agentOrder}.${currentSessionId}`,
    JSON.stringify(agentThreads.map((agent) => agent.id))
  );
  localStorage.setItem(
    `spinui.agentThreads.${currentSessionId}`,
    JSON.stringify(agentThreads)
  );
}

function mergeAgentLists(serverAgents) {
  const byId = new Map();
  for (const agent of serverAgents) {
    const serverTitle = defaultSessionTitle(agent.title);
    // If the server has a placeholder title but the local thread already has a
    // real derived title (set optimistically in runTask), keep the local one.
    // This prevents a failed run (no disk persist yet) from reverting the tab
    // label back to "Untitled agent" after refreshAgents() is called.
    const localEntry = agentThreads.find((a) => a.id === agent.id);
    let resolvedTitle = serverTitle;
    if (!isPlaceholderSessionTitle(serverTitle)) {
      resolvedTitle = serverTitle;
    } else if (!isPlaceholderSessionTitle(localEntry?.title)) {
      resolvedTitle = localEntry.title;
    } else {
      resolvedTitle = DEFAULT_SESSION_TITLE;
    }

    byId.set(agent.id, {
      id: agent.id,
      title: resolvedTitle,
      project: agent.project || "",
      updatedAt: agent.updatedAt || "",
    });
  }

  if (serverAgents.length > 0 && !byId.has(currentAgentId)) {
    currentAgentId = serverAgents[0].id;
    persistActiveAgentId(currentAgentId);
  }

  if (!byId.has(currentAgentId)) {
    // Preserve whatever title the local thread already has (e.g. derived from
    // the first user message before the run completed or was persisted).
    const existingLocal = agentThreads.find((a) => a.id === currentAgentId);
    byId.set(currentAgentId, {
      id: currentAgentId,
      title: existingLocal?.title || DEFAULT_SESSION_TITLE,
      project: existingLocal?.project || currentProject || "",
      updatedAt: existingLocal?.updatedAt || "",
    });
  }

  // Keep the assessment project on the primary agent, but do not force the
  // challenge title onto the tab before the candidate has sent a message.
  if (
    typeof Assessment !== "undefined" &&
    Assessment.run?.agentId &&
    byId.has(Assessment.run.agentId)
  ) {
    const primary = byId.get(Assessment.run.agentId);
    primary.project = Assessment.run.project || primary.project || "";
  }

  const order = loadAgentOrder();
  const ordered = [];
  for (const id of order) {
    if (byId.has(id)) {
      ordered.push(byId.get(id));
      byId.delete(id);
    }
  }

  const rest = [...byId.values()].sort((a, b) => {
    if (a.updatedAt && b.updatedAt) return b.updatedAt.localeCompare(a.updatedAt);
    return 0;
  });

  agentThreads = [...ordered, ...rest];
  if (!agentThreads.some((agent) => agent.id === currentAgentId)) {
    const existingLocal = agentThreads.find((a) => a.id === currentAgentId);
    agentThreads.unshift({
      id: currentAgentId,
      title: existingLocal?.title || DEFAULT_SESSION_TITLE,
      project: existingLocal?.project || currentProject || "",
      updatedAt: existingLocal?.updatedAt || "",
    });
  }
  saveAgentOrder();
}

async function loadAgents() {
  try {
    const res = await fetch(`/api/agents?session=${encodeURIComponent(currentSessionId)}`);
    const data = await res.json();
    mergeAgentLists(data.agents || []);
  } catch {
    mergeAgentLists([]);
  }
  renderSessionBar();
}

async function refreshAgents() {
  await loadAgents();
}

function renderSessionBar() {
  const track = els.sessionNavTrack;
  if (!track) return;

  track.innerHTML = "";

  // Hide legacy sticky add control — "New agent" lives in the track.
  if (els.sessionTabAdd) {
    els.sessionTabAdd.classList.add("hidden");
    els.sessionTabAdd.disabled = true;
  }

  const newTab = document.createElement("button");
  newTab.type = "button";
  newTab.className = "session-tab-new";
  newTab.title = NEW_AGENT_ACTION_LABEL;
  newTab.setAttribute("aria-label", NEW_AGENT_ACTION_LABEL);
  newTab.innerHTML = `<span class="codicon codicon-add" aria-hidden="true"></span><span>${NEW_AGENT_ACTION_LABEL}</span>`;
  newTab.addEventListener("click", () => void createNewAgent(true));
  track.appendChild(newTab);

  for (const agent of agentThreads) {
    const tab = document.createElement("div");
    tab.className = `session-tab${agent.id === currentAgentId ? " active" : ""}`;
    tab.dataset.agentId = agent.id;

    const main = document.createElement("button");
    main.type = "button";
    main.className = "session-tab-main";
    const label = isPlaceholderSessionTitle(agent.title)
      ? DEFAULT_SESSION_TITLE
      : defaultSessionTitle(agent.title);
    main.title = label;
    main.innerHTML = `<span class="session-tab-label">${escapeHTML(label)}</span>`;
    main.addEventListener("click", () => void switchAgent(agent.id));
    tab.appendChild(main);

    const close = document.createElement("button");
    close.type = "button";
    close.className = "session-tab-close";
    close.title = "Close agent";
    close.setAttribute("aria-label", `Close ${label}`);
    close.innerHTML = `<span class="codicon codicon-close" aria-hidden="true"></span>`;
    close.addEventListener("click", (event) => {
      event.stopPropagation();
      void deleteAgent(agent.id);
    });
    tab.appendChild(close);

    track.appendChild(tab);
  }

  scrollActiveSessionChipIntoView();
}

function scrollActiveSessionChipIntoView() {
  const scroll = els.sessionNavScroll;
  const active = els.sessionNavTrack?.querySelector(".session-tab.active");
  if (!scroll || !active) return;

  const left = active.offsetLeft - 4;
  const right = left + active.offsetWidth + 8;
  if (left < scroll.scrollLeft) {
    scroll.scrollLeft = left;
  } else if (right > scroll.scrollLeft + scroll.clientWidth) {
    scroll.scrollLeft = right - scroll.clientWidth;
  }
}

async function deleteAgent(agentId) {
  if (isRunning) return;

  agentThreads = agentThreads.filter((agent) => agent.id !== agentId);
  saveAgentOrder();

  try {
    await fetch(
      `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(agentId)}`,
      { method: "DELETE" }
    );
  } catch {
    /* continue with local cleanup */
  }

  if (agentId === currentAgentId) {
    if (agentThreads.length > 0) {
      await switchAgent(agentThreads[0].id);
    } else {
      await createNewAgent();
    }
    return;
  }

  renderSessionBar();
}
