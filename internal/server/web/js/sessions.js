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

/**
 * The repository the open project's folder is a checkout of (tools.RepoOf on
 * the server), or "". Its other folders' agents, a task's worktree or the
 * main checkout, share the tab bar with the project's own.
 */
let openProjectRepo = "";

/**
 * The agents the tab bar shows: the open project's, and those of the other
 * folders of its repository, so an agent waiting in the main checkout stays
 * in view from a task's folder. Other projects' agents show when their
 * project is open. With no project open, the agents that have none. The
 * open tab always shows.
 */
function agentsForOpenProject() {
  const open = currentProject || "";
  return agentThreads.filter(
    (agent) =>
      agent.id === currentAgentId ||
      (agent.project || "") === open ||
      Boolean(open && openProjectRepo && agent.repo === openProjectRepo),
  );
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

/**
 * Agents whose tab was closed on this page. A list of agents read before the
 * server had deleted one (another tab's run ending reads it) mustn't bring
 * its tab back.
 */
const closedAgentIds = new Set();

function mergeAgentLists(serverAgents) {
  serverAgents = serverAgents.filter((agent) => !closedAgentIds.has(agent.id));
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
      repo: agent.repo || "",
      updatedAt: agent.updatedAt || "",
    });
  }

  // An agent the server doesn't know is still the open tab when it's one of
  // this page's own (new, or its run was refused before anything was saved):
  // switching the id here wouldn't redraw the chat. Another tab's run ending
  // refreshes this list while such a tab is open.
  const localCurrent = agentThreads.some((a) => a.id === currentAgentId);
  if (serverAgents.length > 0 && !byId.has(currentAgentId) && !localCurrent) {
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
      repo: existingLocal?.repo || "",
      updatedAt: existingLocal?.updatedAt || "",
    });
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
      repo: existingLocal?.repo || "",
      updatedAt: existingLocal?.updatedAt || "",
    });
  }
  saveAgentOrder();
}

async function loadAgents() {
  const project = currentProject || "";
  try {
    const params = new URLSearchParams({ session: currentSessionId, project });
    const res = await fetch(`/api/agents?${params}`);
    const data = await res.json();
    // Only for the project it was asked about: another may be open by now.
    if (project === (currentProject || "")) openProjectRepo = data.openRepo || "";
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

  for (const agent of agentsForOpenProject()) {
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
    main.innerHTML = `<span class="session-tab-badge" hidden></span><span class="session-tab-label">${escapeHTML(label)}</span>`;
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

  paintRunBadges();
  scrollActiveSessionChipIntoView();
}

// ── Runs in the tabs ────────────────────────────────────────────────────
// Each agent tab's run goes on when another tab is open. Its tab says how
// it's doing: working, needs you (an approval or a question waits), and,
// until the tab is opened, done or failed.

let agentRuns = new Map(); // agent id → { state, seen, project, ended }
let runPollTimer = null;
const RUN_POLL_MS = 1500;

const RUN_BADGES = {
  running: { label: "Working", cls: "is-running" },
  waiting: { label: "Needs you", cls: "is-waiting" },
  done: { label: "Done", cls: "is-done" },
  failed: { label: "Failed", cls: "is-failed" },
};

function runIsLive(run) {
  return run?.state === "running" || run?.state === "waiting";
}

/** What an agent tab's badge shows, or null. Ends show until the tab is opened. */
function runBadgeFor(agentId) {
  const run = agentRuns.get(agentId);
  if (!run) return null;
  if (runIsLive(run)) return RUN_BADGES[run.state];
  if (run.seen || agentId === currentAgentId) return null;
  return RUN_BADGES[run.state] || null;
}

function paintRunBadges() {
  els.sessionNavTrack?.querySelectorAll(".session-tab[data-agent-id]").forEach((tab) => {
    const badge = tab.querySelector(".session-tab-badge");
    if (!badge) return;
    const shown = runBadgeFor(tab.dataset.agentId);
    tab.dataset.run = shown ? shown.cls.slice(3) : "";
    if (!shown) {
      badge.hidden = true;
      badge.className = "session-tab-badge";
      badge.removeAttribute("title");
      badge.removeAttribute("aria-label");
      return;
    }
    badge.hidden = false;
    badge.className = `session-tab-badge ${shown.cls}`;
    badge.title = shown.label;
    badge.setAttribute("aria-label", shown.label);
    badge.setAttribute("role", "img");
  });
}

/**
 * Reads how the session's runs stand and paints the badges; it asks again
 * while any run is going. A run that ended in another tab brings its title.
 */
async function refreshRunBadges() {
  clearTimeout(runPollTimer);
  runPollTimer = null;
  let runs = [];
  try {
    const res = await fetch(`/api/agent/runs?session=${encodeURIComponent(currentSessionId)}`);
    if (!res.ok) return;
    runs = (await res.json()).runs || [];
  } catch {
    return;
  }
  const before = agentRuns;
  agentRuns = new Map(runs.map((run) => [run.agentId, run]));
  const endedElsewhere = runs.some(
    (run) => !runIsLive(run) && runIsLive(before.get(run.agentId)) && run.agentId !== currentAgentId,
  );
  paintRunBadges();
  if (endedElsewhere) {
    void refreshAgents();
    // That agent may have committed in this project.
    window.FileHistory?.onCommit?.(currentProject);
  }
  if (runs.some(runIsLive)) {
    runPollTimer = setTimeout(() => void refreshRunBadges(), RUN_POLL_MS);
  }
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
  // Closing a tab stops its run.
  if (runIsLive(agentRuns.get(agentId)) && !window.confirm("This agent is still working. Closing its tab stops it.")) {
    return;
  }
  const wasOpen = agentId === currentAgentId;
  if (wasOpen) detachFromRun();

  closedAgentIds.add(agentId);
  agentThreads = agentThreads.filter((agent) => agent.id !== agentId);
  saveAgentOrder();

  // The server's delete stops the run first, which can take a while. The
  // next tab opens meanwhile, so the page never stays on a closed agent.
  const deleted = fetch(
    `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(agentId)}`,
    { method: "DELETE" }
  ).catch(() => {
    /* the tab is closed here either way */
  });

  if (wasOpen) {
    // The project's next tab: closing one never opens another folder.
    const next = agentsForOpenProject().find((agent) => (agent.project || "") === (currentProject || ""));
    if (next) {
      await switchAgent(next.id);
    } else {
      await createNewAgent();
    }
  } else {
    renderSessionBar();
  }
  await deleted;
}
