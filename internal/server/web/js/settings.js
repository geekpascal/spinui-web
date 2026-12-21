/**
 * settings.js — Settings: SpinUI updates, web search, MCP servers, skills, the model and
 * provider pickers (in Settings and under the composer) and the Settings tabs.
 * Moved from app.js; uses app.js globals at runtime.
 */
// ── SpinUI updates ──────────────────────────────────────────────────────────
// The server checks GitHub about once an hour (when the setting is on) and
// installs a newer release by itself, then this card offers Restart now: the
// user picks the moment, so no agent run is cut off. With
// SPINUI_NO_AUTO_UPDATE it only says a release is available, and installs it
// when the user clicks Update and confirms.

let updateState = null;
const updateDismissedKey = "spinui.updateDismissed";

async function loadUpdateStatus() {
  try {
    const res = await fetch("/api/update");
    if (!res.ok) return;
    updateState = await res.json();
    renderUpdates();
  } catch {
    // Offline or blocked: say nothing.
  }
}

function renderUpdates() {
  const s = updateState;
  if (!s) return;
  if (els.updateCheckInput) els.updateCheckInput.checked = Boolean(s.enabled);
  if (els.updateCheckHint) {
    const when = s.enabled && !s.auto && !s.sourceBuild ? "Hourly check only" : "Hourly";
    els.updateCheckHint.textContent = s.sourceBuild
      ? `${when} · ${s.current}, built from source`
      : s.latest && s.latest !== s.current
        ? `${when} · ${s.current} · ${s.latest} available`
        : `${when} · ${s.current}${s.latest ? ", up to date" : ""}`;
  }
  const card = els.updateCard;
  if (!card) return;
  let text = "";
  let action = ""; // "install" or "restart"
  if (s.restartNeeded && localStorage.getItem(updateDismissedKey) !== `restart:${s.restartNeeded}`) {
    text = `SpinUI ${s.restartNeeded} is installed. Restart to switch to it; this page reloads by itself.`;
    action = "restart";
  } else if (s.notify && localStorage.getItem(updateDismissedKey) !== s.latest) {
    text = `SpinUI ${s.latest} is available. You have ${s.current}.`;
    action = "install";
  }
  card.classList.toggle("hidden", !text);
  if (els.updateCardText) els.updateCardText.textContent = text;
  if (els.updateCardInstall) {
    els.updateCardInstall.hidden = !action;
    els.updateCardInstall.disabled = false;
    els.updateCardInstall.dataset.action = action;
    els.updateCardInstall.textContent = action === "restart" ? "Restart now" : "Update";
  }
  const canInstall = action === "install";
  if (els.updateCardNotes) {
    els.updateCardNotes.hidden = !s.url || !canInstall;
    if (s.url) els.updateCardNotes.href = s.url;
  }
}

async function installSpinUIUpdate() {
  const s = updateState;
  if (!s?.latest) return;
  // SpinUI's own dialog: the browser's confirm() shows as "localhost:8080 says".
  const ok = await showConfirmDialog({
    title: `Update to SpinUI ${s.latest}?`,
    subtitle: s.current ? `You have ${s.current}` : "",
    lines: [
      "SpinUI downloads it from GitHub, checks it against its published checksum, and replaces the spinui program on this computer.",
      "Restart SpinUI afterwards to use it.",
    ],
    confirmLabel: "Update",
  });
  if (!ok) return;
  const button = els.updateCardInstall;
  if (button) {
    button.disabled = true;
    button.textContent = "Updating…";
  }
  try {
    const res = await fetch("/api/update", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ version: s.latest }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `Update failed (${res.status})`);
    updateState = data;
    showToast(`SpinUI ${data.restartNeeded} installed. Click Restart now to switch to it.`, "success");
  } catch (err) {
    showToast(err.message, "error");
  }
  renderUpdates();
}

/**
 * Switch the running IDE to the spinui now on disk. The server stops cleanly
 * and comes back on the same port; the page waits for it, then reloads to
 * pick up the new version's interface.
 */
async function restartSpinUI() {
  if (typeof isRunning !== "undefined" && isRunning) {
    showToast("The agent is still working. Restart when it has finished.", "info");
    return;
  }
  if (typeof isDirty !== "undefined" && isDirty && !(await flushAutosave())
    && !window.confirm("Your last edits couldn't be saved. Restart anyway? They will be lost.")) {
    return;
  }
  const button = els.updateCardInstall;
  if (button) {
    button.disabled = true;
    button.textContent = "Restarting…";
  }
  let from = updateState?.current || "";
  try {
    const res = await fetch("/api/restart", { method: "POST" });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `Restart failed (${res.status})`);
    from = data.from || from;
  } catch (err) {
    showToast(err.message, "error");
    renderUpdates();
    return;
  }
  if (els.updateCardText) els.updateCardText.textContent = "Restarting SpinUI on the new version…";
  const deadline = Date.now() + 45000;
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 700));
    try {
      const res = await fetch("/api/health", { cache: "no-store" });
      if (!res.ok) continue;
      const health = await res.json();
      if (health.version && health.version !== from) {
        window.location.reload();
        return;
      }
    } catch {
      // The server is between processes; keep waiting.
    }
  }
  if (els.updateCardText) {
    els.updateCardText.textContent = "SpinUI didn't come back on its own. Start it again in its terminal.";
  }
}

let lastUpdateCheck = 0;
function recheckUpdates() {
  if (Date.now() - lastUpdateCheck < 30000) return;
  lastUpdateCheck = Date.now();
  void loadUpdateStatus();
}

// ── Suggested next message ──────────────────────────────────────────────────
// After a finished turn the composer suggests the message the person is most
// likely to send next (app.js fetchComposerSuggestion). The switch lives in
// SpinUI's settings file, which the terminal app (/suggestions) shares.

async function loadSuggestionSetting() {
  try {
    const res = await fetch("/api/suggestions");
    if (!res.ok) return;
    const data = await res.json();
    if (els.suggestNextInput) els.suggestNextInput.checked = Boolean(data.enabled);
  } catch {
    // Offline: the switch shows its last state.
  }
}

function bindSuggestionSetting() {
  void loadSuggestionSetting();
  els.suggestNextInput?.addEventListener("change", async () => {
    const enabled = els.suggestNextInput.checked;
    try {
      const res = await fetch("/api/suggestions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `Could not save (${res.status})`);
      els.suggestNextInput.checked = Boolean(data.enabled);
      if (!data.enabled) clearComposerSuggestion();
    } catch (err) {
      els.suggestNextInput.checked = !enabled;
      showToast(err.message, "error");
    }
  });
}

function bindUpdates() {
  els.updateCardInstall?.addEventListener("click", () => {
    if (els.updateCardInstall.dataset.action === "restart") void restartSpinUI();
    else void installSpinUIUpdate();
  });
  els.updateCardDismiss?.addEventListener("click", () => {
    const key = updateState?.restartNeeded ? `restart:${updateState.restartNeeded}` : updateState?.latest;
    if (key) localStorage.setItem(updateDismissedKey, key);
    els.updateCard?.classList.add("hidden");
  });
  // An update from a terminal (`spinui update`) replaces the program while
  // this page is open: look again when the tab comes back, and now and then.
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") recheckUpdates();
  });
  setInterval(recheckUpdates, 5 * 60 * 1000);
  els.updateCheckInput?.addEventListener("change", async () => {
    const enabled = els.updateCheckInput.checked;
    try {
      const res = await fetch("/api/update/settings", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `Could not save (${res.status})`);
      updateState = data;
      renderUpdates();
      showToast(
        !enabled
          ? "Automatic updates are off."
          : data.auto
            ? "SpinUI will install new releases by itself and offer Restart now."
            : "SpinUI will check for updates every hour.",
        "success"
      );
    } catch (err) {
      els.updateCheckInput.checked = !enabled;
      showToast(err.message, "error");
    }
  });
}

/**
 * Say plainly in Settings whether the web_search tool is usable. Without this
 * the only way to find out TAVILY_API_KEY is missing was to watch the agent
 * call web_search and fail.
 */
function updateWebSearchStatus() {
  const host = els.webSearchStatus;
  if (!host) return;
  host.classList.toggle("ok", webSearchAvailable);
  const text = host.querySelector(".integration-text");
  if (text) {
    text.textContent = webSearchAvailable ? "On" : "Off";
  }
  const hint = document.getElementById("webSearchHint");
  if (hint) {
    hint.innerHTML = webSearchAvailable
      ? "Key saved privately on this computer"
      : '<a href="https://tavily.com" target="_blank" rel="noopener">Get a free key</a>';
  }
  const input = document.getElementById("tavilyKeyInput");
  if (input) input.placeholder = webSearchAvailable ? "Paste a new key to replace it" : "Tavily API key (tvly-…)";
  const remove = document.getElementById("tavilyRemoveButton");
  if (remove) remove.hidden = !webSearchAvailable;
  updateSettingsBadges();
}

/** Save or remove the Tavily key; web search switches on or off immediately. */
async function setWebSearchKey(apiKey) {
  const remove = apiKey === null;
  try {
    const res = await fetch("/api/settings/websearch", {
      method: remove ? "DELETE" : "POST",
      headers: { "Content-Type": "application/json" },
      body: remove ? undefined : JSON.stringify({ apiKey }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `Could not update web search (${res.status})`);
    webSearchAvailable = Boolean(data.webSearch);
    updateWebSearchStatus();
    const input = document.getElementById("tavilyKeyInput");
    if (input) input.value = "";
    showToast(remove ? "Web search turned off." : "Web search is on.", "success");
  } catch (err) {
    showToast(err.message, "error");
  }
}

// ── MCP servers (Settings) ────────────────────────────────────────────────

let mcpPollTimer = null;

/** Refresh every integration section in Settings. */
async function loadIntegrations() {
  await Promise.all([loadMCPSettings(), typeof loadSkillsSettings === "function" ? loadSkillsSettings() : null]);
}

async function mcpRequest(method, body, query = "") {
  const res = await fetch(`/api/mcp${query}`, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `MCP request failed (${res.status})`);
  return data;
}

async function loadMCPSettings(data) {
  const list = document.getElementById("mcpList");
  if (!list) return;
  try {
    data = data || (await mcpRequest("GET"));
  } catch (err) {
    list.replaceChildren(settingsHint(err.message));
    return;
  }
  renderMCPList(list, data);
  updateSettingsBadges({ mcp: data.servers || [] });
  // Servers start in the background; keep the list current while any starts.
  clearTimeout(mcpPollTimer);
  const starting = (data.servers || []).some((s) => s.state === "starting");
  if (starting && els.settingsDialog?.open) {
    mcpPollTimer = setTimeout(() => void loadMCPSettings(), 1500);
  }
}

function settingsHint(text) {
  const el = document.createElement("span");
  el.className = "settings-hint";
  el.textContent = text;
  return el;
}

function renderMCPList(list, data) {
  const servers = data.servers || [];
  const rows = [];
  if (data.error) rows.push(settingsHint(data.error));
  if (!servers.length) rows.push(settingsHint("No servers yet"));
  for (const server of servers) {
    const row = document.createElement("div");
    row.className = `integration-row state-${server.state}`;

    const dot = document.createElement("span");
    dot.className = "integration-dot";
    dot.setAttribute("aria-hidden", "true");

    const main = document.createElement("div");
    main.className = "integration-main";
    const name = document.createElement("span");
    name.className = "integration-name";
    name.textContent = server.name;
    const meta = document.createElement("span");
    meta.className = "integration-meta";
    const stateText = {
      ready: `${server.tools.length} tool${server.tools.length === 1 ? "" : "s"}`,
      starting: "starting…",
      off: "off",
      error: "error",
    }[server.state] || server.state;
    meta.textContent = `${stateText} · ${server.transport === "stdio" ? "local" : "remote"}`;
    meta.title = server.target;
    main.append(name, meta);
    if (server.error) {
      const err = document.createElement("span");
      err.className = "integration-error";
      err.textContent = server.error;
      main.append(err);
    }
    if (server.tools.length) main.title = server.tools.join(", ");

    const toggle = (label, checked, onChange) => {
      const wrap = document.createElement("label");
      wrap.className = "integration-toggle";
      const box = document.createElement("input");
      box.type = "checkbox";
      box.checked = checked;
      box.addEventListener("change", () => onChange(box.checked));
      wrap.append(box, document.createTextNode(label));
      return wrap;
    };
    const update = async (patch) => {
      try {
        await loadMCPSettings(await mcpRequest("PUT", { name: server.name, ...patch }));
      } catch (err) {
        showToast(err.message, "error");
      }
    };
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "integration-remove codicon codicon-trash";
    remove.title = `Remove ${server.name}`;
    remove.setAttribute("aria-label", `Remove ${server.name}`);
    remove.addEventListener("click", async () => {
      const ok = await showConfirmDialog({
        title: `Remove ${server.name}?`,
        lines: ["The agent will no longer be able to use its tools."],
        confirmLabel: "Remove",
      });
      if (!ok) return;
      try {
        await loadMCPSettings(await mcpRequest("DELETE", null, `?name=${encodeURIComponent(server.name)}`));
      } catch (err) {
        showToast(err.message, "error");
      }
    });

    row.append(
      dot,
      main,
      toggle("Trusted", server.trusted, (v) => update({ trusted: v })),
      toggle("On", server.enabled, (v) => update({ enabled: v })),
      remove,
    );
    rows.push(row);
  }
  list.replaceChildren(...rows);
}

function bindMCPSettings() {
  document.getElementById("mcpAddButton")?.addEventListener("click", async () => {
    const json = document.getElementById("mcpJsonInput");
    const name = document.getElementById("mcpNameInput");
    if (!json?.value.trim()) {
      json?.focus();
      return;
    }
    try {
      const data = await mcpRequest("POST", { json: json.value, name: name?.value.trim() || "" });
      json.value = "";
      if (name) name.value = "";
      document.getElementById("mcpAdd")?.removeAttribute("open");
      showToast("MCP server added — connecting…", "success");
      await loadMCPSettings(data);
    } catch (err) {
      showToast(err.message, "error");
    }
  });
}

// ── Skills (Settings) ─────────────────────────────────────────────────────

async function skillsRequest(method, body, query = "") {
  const scope = new URLSearchParams({ session: currentSessionId, project: currentProject || "" });
  const res = await fetch(`/api/skills?${scope}${query}`, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Skills request failed (${res.status})`);
  return data;
}

async function loadSkillsSettings(data) {
  const list = document.getElementById("skillsList");
  if (!list) return;
  try {
    data = data || (await skillsRequest("GET"));
  } catch (err) {
    list.replaceChildren(settingsHint(err.message));
    return;
  }
  const skills = data.skills || [];
  updateSettingsBadges({ skills });
  if (!skills.length) {
    list.replaceChildren(settingsHint("No skills yet"));
    return;
  }
  list.replaceChildren(
    ...skills.map((skill) => {
      const row = document.createElement("div");
      row.className = "integration-row integration-row-skill state-ready";
      const dot = document.createElement("span");
      dot.className = "integration-dot";
      dot.setAttribute("aria-hidden", "true");
      const main = document.createElement("div");
      main.className = "integration-main";
      const name = document.createElement("span");
      name.className = "integration-name";
      name.textContent = skill.name;
      const meta = document.createElement("span");
      meta.className = "integration-meta";
      meta.textContent = skill.description;
      meta.title = skill.description;
      main.append(name, meta);
      const scope = document.createElement("span");
      scope.className = "integration-toggle";
      scope.textContent = skill.scope === "project" ? "This project" : "All projects";
      row.append(dot, main, scope);
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "integration-remove codicon codicon-trash";
      remove.title = `Remove ${skill.name}`;
      remove.setAttribute("aria-label", `Remove ${skill.name}`);
      remove.addEventListener("click", async () => {
        const isProject = skill.scope === "project";
        const ok = await showConfirmDialog({
          title: `Remove ${skill.name}?`,
          lines: [isProject ? "Removed from this project's .spinui/skills/ folder." : "The skill's folder is deleted."],
          confirmLabel: "Remove",
        });
        if (!ok) return;
        try {
          const scopeQuery = isProject ? "&scope=project" : "&scope=global";
          await loadSkillsSettings(await skillsRequest("DELETE", null, `&name=${encodeURIComponent(skill.name)}${scopeQuery}`));
          if (isProject) void refreshBrain();
        } catch (err) {
          showToast(err.message, "error");
        }
      });
      row.append(remove);
      return row;
    }),
  );
}

function bindSkillsSettings() {
  const input = document.getElementById("skillSourceInput");
  const install = async () => {
    const source = (input?.value || "").trim();
    if (!source) {
      input?.focus();
      return;
    }
    try {
      const data = await skillsRequest("POST", { source });
      if (input) input.value = "";
      showToast("Skill installed.", "success");
      await loadSkillsSettings(data);
    } catch (err) {
      showToast(err.message, "error");
    }
  };
  document.getElementById("skillInstallButton")?.addEventListener("click", () => void install());
  input?.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      void install();
    }
  });
}

function bindWebSearchSettings() {
  const input = document.getElementById("tavilyKeyInput");
  document.getElementById("tavilySaveButton")?.addEventListener("click", () => {
    const key = (input?.value || "").trim();
    if (!key) {
      input?.focus();
      return;
    }
    void setWebSearchKey(key);
  });
  input?.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      document.getElementById("tavilySaveButton")?.click();
    }
  });
  document.getElementById("tavilyRemoveButton")?.addEventListener("click", () => void setWebSearchKey(null));
}

function initComposerModelPicker() {
  if (!els.composerModelButton || !els.composerModelMenu) return;

  els.composerModelButton.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    toggleComposerModelMenu();
  });

  els.composerModelMenu.addEventListener("click", (event) => {
    const option = event.target.closest(".composer-model-option");
    if (!option) return;
    event.preventDefault();
    const effort = option.getAttribute("data-effort");
    if (effort) {
      saveConfig({
        ...currentConfig,
        reasoningEffort: normalizeReasoningEffort(effort),
      });
      renderComposerModelMenu();
      showToast?.(`Thinking effort: ${reasoningEffortLabel(effort)}`, "success");
      return;
    }
    const providerId = option.getAttribute("data-provider");
    const model = option.getAttribute("data-model");
    if (!providerId || !model) return;
    selectComposerModel(providerId, model);
  });

  document.addEventListener("click", (event) => {
    if (!els.composerModelPicker?.classList.contains("is-open")) return;
    if (els.composerModelPicker.contains(event.target)) return;
    closeComposerModelMenu();
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && els.composerModelPicker?.classList.contains("is-open")) {
      closeComposerModelMenu();
    }
  });

  window.addEventListener("resize", () => {
    if (els.composerModelPicker?.classList.contains("is-open")) {
      positionComposerModelMenu();
    }
  });

  updateComposerModelLabel();
}

function renderProviderOptions() {
  els.providerSelect.innerHTML = "";
  for (const provider of providers) {
    const option = document.createElement("option");
    option.value = provider.id;
    option.textContent = provider.name;
    els.providerSelect.appendChild(option);
  }
  renderProviderGrid();
  syncSettingsForm();
}

// The provider picker in Settings: a card per provider with its logo, and a
// dot on those that already have a key. The hidden <select> stays the
// source of truth, so choosing a card works like choosing an option.
function renderProviderGrid() {
  const grid = document.getElementById("providerGrid");
  if (!grid) return;
  grid.innerHTML = providers
    .map((provider) => {
      const keyed = provider.needsKey && provider.configured;
      return `<button class="provider-card" type="button" role="radio" aria-checked="false" data-provider="${escapeHTML(provider.id)}"${keyed ? ' title="Key saved"' : ""}>
        ${providerLogoHTML(provider.id, "")}
        <span class="provider-card-name">${escapeHTML(provider.name)}</span>
        ${keyed ? '<span class="provider-card-key" aria-label="key saved"></span>' : ""}
      </button>`;
    })
    .join("");
  if (!grid.dataset.bound) {
    grid.dataset.bound = "1";
    grid.addEventListener("click", (event) => {
      const card = event.target.closest(".provider-card");
      if (!card || card.dataset.provider === els.providerSelect.value) return;
      els.providerSelect.value = card.dataset.provider;
      els.providerSelect.dispatchEvent(new Event("change"));
    });
    // Arrow keys move the choice, as in any radio group.
    grid.addEventListener("keydown", (event) => {
      const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
      if (!step) return;
      event.preventDefault();
      const ids = providers.map((p) => p.id);
      const next = ids[(ids.indexOf(els.providerSelect.value) + step + ids.length) % ids.length];
      els.providerSelect.value = next;
      els.providerSelect.dispatchEvent(new Event("change"));
      grid.querySelector(`[data-provider="${CSS.escape(next)}"]`)?.focus();
    });
  }
  syncProviderGrid(els.providerSelect.value);
}

function syncProviderGrid(id) {
  for (const card of document.querySelectorAll("#providerGrid .provider-card")) {
    const selected = card.dataset.provider === id;
    card.setAttribute("aria-checked", String(selected));
    card.tabIndex = selected ? 0 : -1;
  }
}

// The theme picker in Settings → Appearance: a card per theme, each with a
// small editor drawn in the theme's own colours, as GitHub's Appearance
// settings show theirs. A choice applies at once, like the rest of the tab.
function themeSwatchHTML(theme) {
  const [bg, side, accent, keyword, string, fn] = theme.swatch || [];
  const css = (value) => escapeHTML(String(value || "transparent"));
  return `<span class="theme-swatch" aria-hidden="true" style="background:${css(bg)}">
    <span class="theme-swatch-side" style="background:${css(side)}"><i style="background:${css(accent)}"></i></span>
    <span class="theme-swatch-code">
      <i style="background:${css(keyword)};width:30%"></i><i style="background:${css(fn)};width:44%"></i>
      <i style="background:${css(string)};width:58%"></i>
      <i style="background:${css(keyword)};width:20%"></i><i style="background:${css(string)};width:34%"></i>
    </span>
  </span>`;
}

function renderThemeGrid() {
  const grid = document.getElementById("colorThemeGrid");
  if (!grid || typeof colorThemes !== "function") return;
  grid.innerHTML = colorThemes()
    .map(
      (theme) => `<button class="provider-card theme-card" type="button" role="radio" aria-checked="false" data-theme-id="${escapeHTML(theme.id)}">
        ${themeSwatchHTML(theme)}
        <span class="theme-card-text">
          <span class="provider-card-name">${escapeHTML(theme.name)}</span>
          <span class="theme-card-author">${escapeHTML(theme.author || "")}</span>
        </span>
      </button>`,
    )
    .join("");
  if (!grid.dataset.bound) {
    grid.dataset.bound = "1";
    grid.addEventListener("click", (event) => {
      const card = event.target.closest(".theme-card");
      if (card) setColorTheme(card.dataset.themeId);
    });
    // Arrow keys move the choice, as in any radio group.
    grid.addEventListener("keydown", (event) => {
      const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
      if (!step) return;
      event.preventDefault();
      const ids = colorThemes().map((theme) => theme.id);
      const next = ids[(ids.indexOf(getColorTheme()) + step + ids.length) % ids.length];
      setColorTheme(next);
      grid.querySelector(`[data-theme-id="${CSS.escape(next)}"]`)?.focus();
    });
    // The palette's picker changes the theme too.
    window.addEventListener("spinui:color-theme", () => syncThemeGrid());
  }
  syncThemeGrid();
}

function syncThemeGrid() {
  const id = getColorTheme();
  for (const card of document.querySelectorAll("#colorThemeGrid .theme-card")) {
    const selected = card.dataset.themeId === id;
    card.setAttribute("aria-checked", String(selected));
    card.tabIndex = selected ? 0 : -1;
  }
}

function syncSettingsForm() {
  const provider = providerByID(currentConfig.provider) || providers[0];
  if (!provider) return;

  syncingSettings = true;
  try {
    els.providerSelect.value = currentConfig.provider || provider.id;
    const model = resolveModelForSettings(provider);
    populateModelOptions(provider, model);
    updateSettingsBaseUrlHint(provider);
    updateReasoningEffortVisibility(provider, model);
    if (els.apiKeyField) els.apiKeyField.hidden = !provider.needsKey;
    if (els.reasoningEffortSelect) {
      els.reasoningEffortSelect.value = normalizeReasoningEffort(currentConfig.reasoningEffort);
    }
    els.apiKeyInput.value = "";
    els.autoApproveInput.checked = !!currentConfig.autoApprove;
  } finally {
    syncingSettings = false;
  }
  updateSettingsBadges();
}

function normalizeReasoningEffort(value) {
  const v = String(value || "").toLowerCase().trim();
  return v === "high" || v === "max" || v === "low" ? v : "low";
}

function providerSupportsReasoningEffort(provider, model) {
  const id = String(provider?.id || provider || "").toLowerCase();
  const m = String(model || "").toLowerCase();
  if (m.includes("kimi-k3") || m.includes("moonshotai/kimi-k3")) return true;
  if (id === "moonshot" && !m.includes("kimi-k2")) return true;
  return false;
}

function updateReasoningEffortVisibility(provider, model) {
  const show = providerSupportsReasoningEffort(provider, model);
  if (els.reasoningEffortField) els.reasoningEffortField.hidden = !show;
}

function reasoningEffortLabel(effort) {
  switch (normalizeReasoningEffort(effort)) {
    case "high":
      return "Balanced";
    case "max":
      return "Max";
    default:
      return "Fast";
  }
}

function populateModelOptions(provider, selectedModel) {
  if (!els.modelSelect || !provider) return;
  const models = modelsForProvider(provider);
  const preferred = normalizeModelName(selectedModel) || provider.defaultModel || models[0] || "";
  if (preferred && !models.includes(preferred)) {
    models.unshift(preferred);
  }
  els.modelSelect.innerHTML = "";
  const noTools = new Set(provider.noTools || []);
  for (const model of models) {
    const option = document.createElement("option");
    option.value = model;
    // The agent needs tool calling; flag local models that lack it.
    option.textContent = shortModelLabel(model) + (noTools.has(model) ? " (can't use tools)" : "");
    option.title = model;
    els.modelSelect.appendChild(option);
  }
  if (preferred && models.includes(preferred)) {
    els.modelSelect.value = preferred;
  } else if (models.length) {
    els.modelSelect.value = models[0];
  }
}

// updateSettingsBaseUrlHint describes the chosen provider under the pickers,
// and says in the key field whether a key is already saved for it.
function updateSettingsBaseUrlHint(provider) {
  syncProviderGrid(provider?.id);
  if (!els.settingsBaseUrlHint) return;
  els.settingsBaseUrlHint.textContent = "";
  if (els.apiKeyInput) {
    els.apiKeyInput.placeholder = provider?.configured
      ? "Key saved · paste a new one to replace it"
      : `${provider?.name || "Provider"} API key`;
  }
}

function resolveModelForSettings(provider) {
  const fromConfig = normalizeModelName(currentConfig.model);
  if (fromConfig) return fromConfig;
  if (
    serverDefaultConfig?.provider === provider.id &&
    serverDefaultConfig.model
  ) {
    return normalizeModelName(serverDefaultConfig.model);
  }
  return provider.defaultModel;
}

function providerByID(id) {
  return providers.find((provider) => provider.id === id);
}

function renderModelLabel(_fallback) {
  updateComposerModelLabel();
}

function shortModelLabel(model) {
  const raw = String(model || "").trim();
  if (!raw) return "Select model";
  if (raw.toLowerCase() === "auto") return "Auto";
  const parts = raw.split("/");
  return parts[parts.length - 1];
}

function updateComposerModelLabel() {
  if (!els.composerModelLabel) return;
  const provider = providerByID(currentConfig.provider);
  const model = normalizeModelName(currentConfig.model) || provider?.defaultModel || "Model";
  const short = shortModelLabel(model);
  if (els.composerModelLogo) {
    els.composerModelLogo.innerHTML = providerLogoHTML(currentConfig.provider, model);
  }
  if (provider?.id === "suicode") {
    els.composerModelLabel.textContent = "SuiCode · Auto";
  } else if (providerSupportsReasoningEffort(provider, model)) {
    els.composerModelLabel.textContent = `${short} · ${reasoningEffortLabel(currentConfig.reasoningEffort)}`;
  } else {
    els.composerModelLabel.textContent = short;
  }
  if (els.composerModelButton) {
    const providerName = provider?.name || currentConfig.provider || "Provider";
    const effort = providerSupportsReasoningEffort(provider, model)
      ? ` · thinking ${normalizeReasoningEffort(currentConfig.reasoningEffort)}`
      : "";
    els.composerModelButton.title = `${providerName} · ${model}${effort}`;
  }
}

function closeComposerModelMenu() {
  if (!els.composerModelMenu || !els.composerModelPicker) return;
  els.composerModelMenu.classList.add("hidden");
  els.composerModelPicker.classList.remove("is-open");
  els.composerModelButton?.setAttribute("aria-expanded", "false");
  els.composerModelMenu.style.top = "";
  els.composerModelMenu.style.left = "";
  els.composerModelMenu.style.right = "";
  els.composerModelMenu.style.bottom = "";
}

function positionComposerModelMenu() {
  const btn = els.composerModelButton;
  const menu = els.composerModelMenu;
  if (!btn || !menu) return;

  const rect = btn.getBoundingClientRect();
  const gap = 6;
  const width = Math.min(300, window.innerWidth - 24);
  let left = rect.left;
  if (left + width > window.innerWidth - 12) {
    left = Math.max(12, window.innerWidth - width - 12);
  }

  menu.style.width = `${width}px`;
  menu.style.left = `${left}px`;
  menu.style.right = "auto";

  // Prefer opening upward (above the composer). Fall back below if needed.
  menu.style.top = "auto";
  menu.style.bottom = "auto";
  menu.classList.remove("hidden");
  const menuHeight = menu.offsetHeight || 280;
  const spaceAbove = rect.top - 12;
  const spaceBelow = window.innerHeight - rect.bottom - 12;

  if (spaceAbove >= Math.min(menuHeight, 180) || spaceAbove >= spaceBelow) {
    const top = Math.max(12, rect.top - gap - menuHeight);
    menu.style.top = `${top}px`;
  } else {
    menu.style.top = `${Math.min(window.innerHeight - menuHeight - 12, rect.bottom + gap)}px`;
  }
}

function openComposerModelMenu() {
  if (!els.composerModelMenu || !els.composerModelPicker) return;
  renderComposerModelMenu();
  els.composerModelPicker.classList.add("is-open");
  els.composerModelButton?.setAttribute("aria-expanded", "true");
  positionComposerModelMenu();
}

function toggleComposerModelMenu() {
  if (!els.composerModelMenu) return;
  if (els.composerModelMenu.classList.contains("hidden")) {
    openComposerModelMenu();
  } else {
    closeComposerModelMenu();
  }
}

function modelsForProvider(provider) {
  const list = Array.isArray(provider?.models) ? provider.models.filter(Boolean) : [];
  const def = provider?.defaultModel;
  if (def && !list.includes(def)) list.unshift(def);
  return list.length ? list : (def ? [def] : []);
}

function renderComposerModelMenu() {
  if (!els.composerModelMenu) return;
  const activeProvider = currentConfig.provider;
  const activeModel = normalizeModelName(currentConfig.model);
  const list = providers.length ? providers : [];

  if (!list.length) {
    els.composerModelMenu.innerHTML = `<div class="composer-model-group-label">No providers loaded</div>`;
    return;
  }

  const effortSection = providerSupportsReasoningEffort(activeProvider, activeModel)
    ? `
      <div class="composer-model-group">
        <div class="composer-model-group-label">Thinking effort</div>
        ${["low", "high", "max"].map((effort) => {
          const isActive = normalizeReasoningEffort(currentConfig.reasoningEffort) === effort;
          const label = effort === "low" ? "Fast" : effort === "high" ? "Balanced" : "Max";
          const hint = effort === "low" ? "Quicker tools" : effort === "high" ? "More reasoning" : "Slowest / deepest";
          return `
            <button type="button" class="composer-model-option composer-effort-option${isActive ? " is-active" : ""}"
              data-effort="${effort}"
              role="option"
              aria-selected="${isActive ? "true" : "false"}"
              title="${hint}">
              <span>${label}</span>
              ${isActive ? `<span class="codicon codicon-check" aria-hidden="true"></span>` : ""}
            </button>
          `;
        }).join("")}
      </div>
    `
    : "";

  els.composerModelMenu.innerHTML = effortSection + list.map((provider) => {
    const models = modelsForProvider(provider);
    const ready = provider.configured || !provider.needsKey;
    const status = ready
      ? `<span class="is-ready">ready</span>`
      : `<span class="needs-key">needs key</span>`;
    const noTools = new Set(provider.noTools || []);
    const emptyLocal = provider.id === "local" && !models.length
      ? `<div class="composer-model-group-label">No local model server running. Start Ollama or LM Studio, then reopen this menu.</div>`
      : "";
    const options = emptyLocal + models.map((model) => {
      const isActive = provider.id === activeProvider && model === activeModel;
      const toolsNote = noTools.has(model) ? " · can't use tools" : "";
      return `
        <button type="button" class="composer-model-option${isActive ? " is-active" : ""}${ready ? "" : " needs-setup"}"
          data-provider="${escapeHTML(provider.id)}"
          data-model="${escapeHTML(model)}"
          role="option"
          aria-selected="${isActive ? "true" : "false"}"
          title="${ready ? escapeHTML(model + toolsNote) : "Add an API key in Settings to use this model"}">
          <span class="composer-model-option-main">
            ${providerLogoHTML(provider.id, model)}
            <span>${escapeHTML(shortModelLabel(model) + toolsNote)}</span>
          </span>
          ${isActive ? `<span class="codicon codicon-check" aria-hidden="true"></span>` : ""}
        </button>
      `;
    }).join("");
    return `
      <div class="composer-model-group">
        <div class="composer-model-group-label">
          <span class="composer-model-group-title">
            ${providerLogoHTML(provider.id, "")}
            <span>${escapeHTML(provider.name)}</span>
          </span>
          ${status}
        </div>
        ${options || `<div class="composer-model-group-label">No models</div>`}
      </div>
    `;
  }).join("");
}

// ── Settings tabs ─────────────────────────────────────────────────────────
// One section at a time. The Model tab's changes wait for Save; every other
// tab applies a change the moment it is made, so it shows Done instead.

const SETTINGS_TABS = ["model", "general", "appearance", "websearch", "mcp", "skills"];
let settingsTab = SETTINGS_TABS.includes(sessionStorage.getItem("spinui.settingsTab"))
  ? sessionStorage.getItem("spinui.settingsTab")
  : "model";

function setSettingsTab(name, { focus = false } = {}) {
  if (!SETTINGS_TABS.includes(name)) name = "model";
  settingsTab = name;
  sessionStorage.setItem("spinui.settingsTab", name);
  for (const tab of document.querySelectorAll(".settings-tab")) {
    const selected = tab.dataset.tab === name;
    tab.setAttribute("aria-selected", String(selected));
    tab.tabIndex = selected ? 0 : -1;
    if (selected && focus) tab.focus();
  }
  for (const panel of document.querySelectorAll(".settings-panel")) {
    panel.hidden = panel.dataset.panel !== name;
  }
  const saving = name === "model";
  document.getElementById("saveSettingsButton")?.toggleAttribute("hidden", !saving);
  document.getElementById("settingsCancelButton")?.toggleAttribute("hidden", !saving);
  document.getElementById("settingsDoneButton")?.toggleAttribute("hidden", saving);
  const note = document.getElementById("settingsFooterNote");
  if (note) note.textContent = "";
  document.querySelector(".settings-panels")?.scrollTo({ top: 0 });
}

// API keys go in text fields shown as dots (.secret-input), not password
// fields: Chrome offers to save a password field to its password manager
// when Settings closes, and ignores autocomplete="off" on one. A browser that
// can't show a text field as dots gets a password field back.
function maskSecretInputs() {
  if (globalThis.CSS?.supports?.("-webkit-text-security", "disc")) return;
  document.querySelectorAll("input.secret-input").forEach((input) => {
    input.type = "password";
  });
}

function initSettingsTabs() {
  const nav = document.querySelector(".settings-nav");
  if (!nav) return;
  nav.addEventListener("click", (event) => {
    const tab = event.target.closest(".settings-tab");
    if (tab) setSettingsTab(tab.dataset.tab);
  });
  // Arrow keys move between sections, as in any tab list.
  nav.addEventListener("keydown", (event) => {
    const i = SETTINGS_TABS.indexOf(settingsTab);
    const next = {
      ArrowDown: SETTINGS_TABS[(i + 1) % SETTINGS_TABS.length],
      ArrowRight: SETTINGS_TABS[(i + 1) % SETTINGS_TABS.length],
      ArrowUp: SETTINGS_TABS[(i - 1 + SETTINGS_TABS.length) % SETTINGS_TABS.length],
      ArrowLeft: SETTINGS_TABS[(i - 1 + SETTINGS_TABS.length) % SETTINGS_TABS.length],
      Home: SETTINGS_TABS[0],
      End: SETTINGS_TABS[SETTINGS_TABS.length - 1],
    }[event.key];
    if (!next) return;
    event.preventDefault();
    setSettingsTab(next, { focus: true });
  });
  // YOLO mode applies at once, like the other switches on its tab.
  els.autoApproveInput?.addEventListener("change", () => {
    if (syncingSettings) return;
    const on = els.autoApproveInput.checked;
    saveConfig({ ...currentConfig, autoApprove: on });
    updateSettingsBadges();
    showToast(on ? "YOLO mode is on: commands and MCP tools run without asking." : "YOLO mode is off: the agent asks before commands and MCP tools.", on ? "warning" : "success");
  });
}

// updateSettingsBadges shows each section's state on its tab: YOLO on, web
// search on or off, and how many MCP servers and skills there are.
function updateSettingsBadges({ mcp, skills } = {}) {
  const yolo = document.getElementById("settingsBadge-general");
  if (yolo) yolo.hidden = !currentConfig.autoApprove;
  document.getElementById("settingsBadge-websearch")?.classList.toggle("on", Boolean(webSearchAvailable));
  const count = (id, items, failing) => {
    const badge = document.getElementById(id);
    if (!badge || !items) return;
    badge.hidden = items.length === 0;
    badge.textContent = String(items.length);
    badge.classList.toggle("error", Boolean(failing));
    badge.title = failing ? "A server has a problem" : "";
  };
  if (mcp) count("settingsBadge-mcp", mcp, mcp.some((s) => s.state === "error"));
  if (skills) count("settingsBadge-skills", skills, false);
}

function openSettingsForProviderSetup(provider, model) {
  const nextModel = normalizeModelName(model) || provider.defaultModel;
  syncingSettings = true;
  try {
    if (els.providerSelect) els.providerSelect.value = provider.id;
    populateModelOptions(provider, nextModel);
    updateSettingsBaseUrlHint(provider);
    updateReasoningEffortVisibility(provider, nextModel);
    if (els.apiKeyField) els.apiKeyField.hidden = !provider.needsKey;
    if (els.apiKeyInput) els.apiKeyInput.value = "";
    if (els.reasoningEffortSelect) {
      els.reasoningEffortSelect.value = normalizeReasoningEffort(currentConfig.reasoningEffort);
    }
    if (els.autoApproveInput) els.autoApproveInput.checked = !!currentConfig.autoApprove;
  } finally {
    syncingSettings = false;
  }
  setSettingsTab("model");
  updateSettingsBadges();
  els.settingsDialog?.showModal();
  if (provider.needsKey) {
    // Next frame so the dialog is painted before focus.
    requestAnimationFrame(() => els.apiKeyInput?.focus());
  }
}

function selectComposerModel(providerId, model) {
  const provider = providerByID(providerId);
  if (!provider) return;
  const ready = provider.configured || !provider.needsKey;
  if (!ready) {
    closeComposerModelMenu();
    openSettingsForProviderSetup(provider, model);
    showToast?.(`Add a ${provider.name} API key in Model settings to use this model.`, "warning");
    return;
  }
  const nextModel = normalizeModelName(model) || provider.defaultModel;
  saveConfig({
    ...currentConfig,
    provider: provider.id,
    model: nextModel,
    baseUrl: currentConfig.provider === provider.id
      ? (currentConfig.baseUrl || provider.baseUrl)
      : provider.baseUrl,
    reasoningEffort: providerSupportsReasoningEffort(provider, nextModel)
      ? normalizeReasoningEffort(currentConfig.reasoningEffort)
      : currentConfig.reasoningEffort,
  });
  syncSettingsForm();
  closeComposerModelMenu();
  showToast?.(`${provider.name}: ${shortModelLabel(nextModel)}`, "success");
}
