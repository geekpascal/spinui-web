/**
 * app.js  -  SpinUi IDE main script
 *
 * Architecture: Classic multi-script (non-module) approach.
 * Extracted modules loaded BEFORE this file (see index.html):
 *   /js/utils.js   -  escapeHTML, debounce, clamp, formatFileSize, truncate,
 *                   SVG icon constants, renderStatusIcon, setCopyActionIcon
 *   /js/theme.js   -  getTheme, applyTheme, initTheme
 *   /js/toast.js   -  showToast, toastMeta, toastContent, dismissToast, addSystemNotice
 *
 * Remaining module candidates (high cross-dependency  -  extract carefully):
 *   sessions.js    -  initSessionNav, renderSessionBar, loadAgentOrder, mergeAgentLists
 *   agent.js       -  handleChatStream, setRunning, renderActivePlan
 *   explorer.js    -  renderExplorer, renderTreeNode, renderExplorerError
 *   editor.js      -  updateSyntaxHighlight, openFile, setEditorView, renderTabs
 *   projects.js    -  selectProjectByName, loadApps
 *   settings.js    -  initSettings, renderProviderOptions
 *   git.js         -  refreshGitFileStatus (explorer M/U/D badges)
 * Note: All remaining candidates call functions across modules. Safe to extract only
 * if all interdependencies are tracked and load order is guaranteed via index.html.
 *
 * To extract a module:
 *   1. Create web/js/<module>.js with the relevant functions.
 *   2. Remove those functions from this file.
 *   3. Add <script src="/js/<module>.js"> BEFORE app.js in index.html.
 */

const els = {
  messages: document.getElementById("messages"),
  chatWelcome: document.getElementById("chatWelcome"),
  taskInput: document.getElementById("taskInput"),
  composer: document.getElementById("composer"),
  sendButton: document.getElementById("sendButton"),
  explorerTree: document.getElementById("explorerTree"),
  explorerFilter: document.getElementById("explorerFilter"),
  newTerminalButton: document.getElementById("newTerminalButton"),
  terminalContainerView: document.getElementById("terminalContainerView"),
  panelTabs: document.getElementById("panelTabs"),
  panelBarActions: document.getElementById("panelBarActions"),
  panelTerminal: document.getElementById("panelTerminal"),
  terminalMain: document.getElementById("terminalMain"),
  terminalRail: document.getElementById("terminalRail"),
  problemsBadge: document.getElementById("problemsBadge"),
  problemsList: document.getElementById("problemsList"),
  problemsFilter: document.getElementById("problemsFilter"),
  problemsFilterMenu: document.getElementById("problemsFilterMenu"),
  problemsFilterMenuButton: document.getElementById("problemsFilterMenuButton"),
  outputChannelSelect: document.getElementById("outputChannelSelect"),
  outputLog: document.getElementById("outputLog"),
  debugTarget: document.getElementById("debugTarget"),
  debugLog: document.getElementById("debugLog"),
  debugInput: document.getElementById("debugInput"),
  portsBadge: document.getElementById("portsBadge"),
  portsList: document.getElementById("portsList"),
  brainBadge: document.getElementById("brainBadge"),
  brainBody: document.getElementById("brainBody"),
  memoryBadge: document.getElementById("memoryBadge"),
  memoryList: document.getElementById("memoryList"),
  usageBody: document.getElementById("usageBody"),
  webSearchStatus: document.getElementById("webSearchStatus"),
  tabBar: document.getElementById("tabBar"),
  editorEmpty: document.getElementById("editorEmpty"),
  planWorkspaceView: document.getElementById("planWorkspaceView"),
  planWorkspaceStatus: document.getElementById("planWorkspaceStatus"),
  planWorkspaceTitle: document.getElementById("planWorkspaceTitle"),
  planWorkspaceSubtitle: document.getElementById("planWorkspaceSubtitle"),
  planWorkspaceMeta: document.getElementById("planWorkspaceMeta"),
  planWorkspaceDocument: document.getElementById("planWorkspaceDocument"),
  editorArea: document.getElementById("editorArea"),
  codeEditor: document.getElementById("codeEditor"),
  codeHighlight: document.getElementById("codeHighlight"),
  lineNumbers: document.getElementById("lineNumbers"),
  editorSelectionToolbar: document.getElementById("editorSelectionToolbar"),
  editorAddToChatBtn: document.getElementById("editorAddToChatBtn"),
  editorQuickEditBtn: document.getElementById("editorQuickEditBtn"),
  planSelectionToolbar: document.getElementById("planSelectionToolbar"),
  planAddToChatBtn: document.getElementById("planAddToChatBtn"),
  terminalSelectionToolbar: document.getElementById("terminalSelectionToolbar"),
  terminalAddToChatBtn: document.getElementById("terminalAddToChatBtn"),
  editorQuickEdit: document.getElementById("editorQuickEdit"),
  editorQuickEditInput: document.getElementById("editorQuickEditInput"),
  editorQuickEditClose: document.getElementById("editorQuickEditClose"),
  editorQuickEditSend: document.getElementById("editorQuickEditSend"),
  openFileLabel: document.getElementById("openFileLabel"),
  openFileIcon: document.getElementById("openFileIcon"),
  saveStatus: document.getElementById("saveStatus"),
  saveFileButton: document.getElementById("saveFileButton"),
  viewTabs: document.getElementById("viewTabs"),
  planTabButton: document.getElementById("planTabButton"),
  planTabStatus: document.getElementById("planTabStatus"),
  editorTabButton: document.getElementById("editorTabButton"),
  previewTabButton: document.getElementById("previewTabButton"),
  terminalTabButton: document.getElementById("terminalTabButton"),
  previewFrame: document.getElementById("previewFrame"),
  openPreviewButton: document.getElementById("openPreviewButton"),
  explorerView: document.getElementById("explorerView"),
  settingsButton: document.getElementById("settingsButton"),
  settingsDialog: document.getElementById("settingsDialog"),
  deleteDialog: document.getElementById("deleteDialog"),
  deleteAppName: document.getElementById("deleteAppName"),
  confirmDialog: document.getElementById("confirmDialog"),
  confirmDialogIcon: document.getElementById("confirmDialogIcon"),
  confirmDialogTitle: document.getElementById("confirmDialogTitle"),
  confirmDialogSubtitle: document.getElementById("confirmDialogSubtitle"),
  confirmDialogBody: document.getElementById("confirmDialogBody"),
  confirmDialogCancel: document.getElementById("confirmDialogCancel"),
  confirmDialogAccept: document.getElementById("confirmDialogAccept"),
  revertDialog: document.getElementById("revertDialog"),
  unsavedDialog: document.getElementById("unsavedDialog"),
  unsavedFileName: document.getElementById("unsavedFileName"),
  promptDialog: document.getElementById("promptDialog"),
  promptForm: document.getElementById("promptForm"),
  promptTitle: document.getElementById("promptTitle"),
  promptSubtitle: document.getElementById("promptSubtitle"),
  promptLabel: document.getElementById("promptLabel"),
  promptIcon: document.getElementById("promptIcon"),
  promptInput: document.getElementById("promptInput"),
  promptTextarea: document.getElementById("promptTextarea"),
  promptConfirmButton: document.getElementById("promptConfirmButton"),
  promptCancelButton: document.getElementById("promptCancelButton"),
  promptCloseButton: document.getElementById("promptCloseButton"),
  promptBrowser: document.getElementById("promptBrowser"),
  promptToggleBrowserButton: document.getElementById("promptToggleBrowserButton"),
  promptBrowseUp: document.getElementById("promptBrowseUp"),
  promptBrowseHome: document.getElementById("promptBrowseHome"),
  promptBrowseCrumbs: document.getElementById("promptBrowseCrumbs"),
  promptBrowseSearch: document.getElementById("promptBrowseSearch"),
  promptBrowseList: document.getElementById("promptBrowseList"),
  promptBrowseHint: document.getElementById("promptBrowseHint"),
  providerSelect: document.getElementById("providerSelect"),
  modelSelect: document.getElementById("modelSelect"),
  settingsBaseUrlHint: document.getElementById("settingsBaseUrlHint"),
  apiKeyField: document.getElementById("apiKeyField"),
  apiKeyInput: document.getElementById("apiKeyInput"),
  saveSettingsButton: document.getElementById("saveSettingsButton"),
  sessionNavScroll: document.getElementById("sessionNavScroll"),
  sessionNavTrack: document.getElementById("sessionNavTrack"),
  sessionTabAdd: document.getElementById("sessionTabAdd"),
  workspace: document.getElementById("workspace"),
  agentPanel: document.getElementById("agentPanel"),
  agentBody: document.getElementById("agentBody"),
  toggleAgentPanel: document.getElementById("toggleAgentPanel"),
  expandAgentPanel: document.getElementById("expandAgentPanel"),
  serverOfflineBanner: document.getElementById("serverOfflineBanner"),
  updateCard: document.getElementById("updateCard"),
  updateCardText: document.getElementById("updateCardText"),
  updateCardInstall: document.getElementById("updateCardInstall"),
  updateCardNotes: document.getElementById("updateCardNotes"),
  updateCardDismiss: document.getElementById("updateCardDismiss"),
  updateCheckInput: document.getElementById("updateCheckInput"),
  updateCheckHint: document.getElementById("updateCheckHint"),
  offlineRetryButton: document.getElementById("offlineRetryButton"),
  previewError: document.getElementById("previewError"),
  previewErrorMessage: document.getElementById("previewErrorMessage"),
  previewLoading: document.getElementById("previewLoading"),
  previewLoadingMessage: document.getElementById("previewLoadingMessage"),
  previewDevButton: document.getElementById("previewDevButton"),
  previewRetryButton: document.getElementById("previewRetryButton"),
  previewOpenExternalButton: document.getElementById("previewOpenExternalButton"),
  filePreviewArea: document.getElementById("filePreviewArea"),
  filePreviewImage: document.getElementById("filePreviewImage"),
  filePreviewVideo: document.getElementById("filePreviewVideo"),
  filePreviewAudio: document.getElementById("filePreviewAudio"),
  filePreviewPdf: document.getElementById("filePreviewPdf"),
  filePreviewFallback: document.getElementById("filePreviewFallback"),
  filePreviewFallbackTitle: document.getElementById("filePreviewFallbackTitle"),
  filePreviewFallbackMessage: document.getElementById("filePreviewFallbackMessage"),
  filePreviewOpenButton: document.getElementById("filePreviewOpenButton"),
  filePreviewDownloadLink: document.getElementById("filePreviewDownloadLink"),
  toastStack: document.getElementById("toastStack"),
  autoApproveInput: document.getElementById("autoApproveInput"),
  reasoningEffortField: document.getElementById("reasoningEffortField"),
  reasoningEffortSelect: document.getElementById("reasoningEffortSelect"),
  imageUploadButton: document.getElementById("imageUploadButton"),
  composerModelPicker: document.getElementById("composerModelPicker"),
  composerModelButton: document.getElementById("composerModelButton"),
  composerModelLogo: document.getElementById("composerModelLogo"),
  composerModelLabel: document.getElementById("composerModelLabel"),
  composerModelMenu: document.getElementById("composerModelMenu"),
  imageUploadInput: document.getElementById("imageUploadInput"),
  activePlanContainer: document.getElementById("activePlanContainer"),
  askUserHost: document.getElementById("askUserHost"),
  messageQueue: document.getElementById("messageQueue"),
  composerHint: document.getElementById("composerHint"),
  composerImageChips: document.getElementById("composerImageChips"),
  imagePreviewDialog: document.getElementById("imagePreviewDialog"),
  imagePreviewImg: document.getElementById("imagePreviewImg"),
  imagePreviewCaption: document.getElementById("imagePreviewCaption"),
  imagePreviewCounter: document.getElementById("imagePreviewCounter"),
  imagePreviewThumbs: document.getElementById("imagePreviewThumbs"),
  imagePreviewPrev: document.getElementById("imagePreviewPrev"),
  imagePreviewNext: document.getElementById("imagePreviewNext"),
  imagePreviewClose: document.getElementById("imagePreviewClose"),
    explorerContextMenu: document.getElementById("explorerContextMenu"),
  };

const storage = {
  sessionId: "spinui.sessionId",
  agentId: "spinui.agentId",
  agentOrder: "spinui.agentOrder",
  config: "spinui.modelConfig",
  // v2: product default flipped to open; ignore stale collapsed prefs from v1.
  agentPanelOpen: "spinui.agentPanelOpen.v2",
  theme: "spinui.theme",
  activeProject: "spinui.activeProject",
  preferStart: "spinui.preferStart",
  // Set once the saved config has been moved onto "ask before running
  // commands". Older builds saved autoApprove: true without anyone choosing it.
  approvalDefaultMigrated: "spinui.approvalDefault.v2",
  // An API key an older build kept in the browser, held here until the server
  // has it (or already has a newer one), so a failed save never loses it.
  pendingKeyMigration: "spinui.pendingKeyMigration",
};

const legacyStorageKeys = {
  [storage.sessionId]: "go-agent.sessionId",
  [storage.agentId]: "go-agent.agentId",
  [storage.agentOrder]: "go-agent.agentOrder",
  [storage.config]: "go-agent.modelConfig",
  // Intentionally omit agentPanelOpen — v2 resets the default to open.
  [storage.theme]: "go-agent.theme",
};

function migrateLegacyStorage() {
  for (const [nextKey, legacyKey] of Object.entries(legacyStorageKeys)) {
    if (localStorage.getItem(nextKey) !== null) continue;
    const legacy = localStorage.getItem(legacyKey);
    if (legacy !== null) localStorage.setItem(nextKey, legacy);
  }

  const legacyOrderPrefix = "go-agent.agentOrder.";
  const nextOrderPrefix = `${storage.agentOrder}.`;
  for (let i = 0; i < localStorage.length; i++) {
    const key = localStorage.key(i);
    if (!key || !key.startsWith(legacyOrderPrefix)) continue;
    const nextKey = `${nextOrderPrefix}${key.slice(legacyOrderPrefix.length)}`;
    if (localStorage.getItem(nextKey) !== null) continue;
    const legacy = localStorage.getItem(key);
    if (legacy !== null) localStorage.setItem(nextKey, legacy);
  }
}

migrateLegacyStorage();

// Served from the binary (web/vendors/highlight), so the IDE works offline.
const HLJS_THEMES = {
  light: "/vendors/highlight/styles/github.min.css",
  dark: "/vendors/highlight/styles/vs2015.min.css",
};

// HLJS_LANG_BASE, HLJS_VENDORED_LANGS, HLJS_EXT_LANG, HLJS_FILENAME_LANG, hljsLangLoads -> extracted to /js/markdown.js
let syntaxHighlightToken = 0;

const DEFAULT_SESSION_TITLE = "Untitled agent";
const NEW_AGENT_ACTION_LABEL = "New agent";

const AGENT_AVATAR_HTML = `<img class="agent-brand-img ai-gif-avatar" src="/images/ai.gif" alt="" width="20" height="20" decoding="async" />`;

// SVG icon constants  ->  extracted to /js/utils.js
// BRIEF_ICON_SVG, BUILD_COMPLETE_ICON_SVG, STOP_ICON_SVG, PAUSE_ICON_SVG, CHECK_ICON_SVG, ERROR_ICON_SVG

// renderStatusIcon, setCopyActionIcon  ->  extracted to /js/utils.js
// renderToastIcon  ->  extracted to /js/toast.js

let providers = [];
let serverDefaultConfig = null;
let syncingSettings = false;
let isRunning = false;
/** Whether TAVILY_API_KEY is set server-side, i.e. whether web_search works. */
let webSearchAvailable = false;
let currentSessionId = localStorage.getItem(storage.sessionId) || crypto.randomUUID();
let currentAgentId =
  localStorage.getItem(`spinui.agentId.${currentSessionId}`) ||
  localStorage.getItem(storage.agentId) ||
  crypto.randomUUID();
let currentConfig = loadConfig();
let currentProject =
  localStorage.getItem(storage.preferStart) === "1"
    ? null
    : localStorage.getItem(storage.activeProject) || null;
let currentActiveFolderPath = "";
/** Last clicked explorer row — drives highlight independently of the open editor file. */
let explorerSelection = null; // { kind: "file"|"folder"|"project", path: string }
let inlineCreateState = null;
let inlineRenameState = null;
let currentFilePath = null;
let currentFileContent = "";
let isDirty = false;
// Autosave state (see saveCurrentFile).
const AUTOSAVE_DELAY_MS = 800;
let autosaveTimer = 0;
let saveInFlight = null;
let saveFailed = false;
let projects = [];
let explorerRenderId = 0;
function deduplicateProjects(projList) {
  if (!Array.isArray(projList)) return [];
  const seen = new Set();
  return projList.filter((p) => {
    if (!p || !p.name) return false;
    const key = p.name.toLowerCase();
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}
let editorView = "editor";

function syncViewTabs() {
  const hasProject = Boolean(currentProject);
  const hasPlan = Boolean(activePlanContent || pendingPlanApproval?.content);
  els.planTabButton?.classList.toggle("hidden", !hasPlan);
  els.planTabStatus?.classList.toggle("hidden", !pendingPlanApproval);
  els.terminalTabButton?.classList.toggle("hidden", !hasProject);
  els.viewTabs.classList.toggle("hidden", !hasProject && !hasPlan);
  if (!hasPlan && editorView === "plan") {
    setEditorView("editor");
  } else if (!hasProject && editorView === "terminal") {
    setEditorView("editor");
  }
}
let currentFileViewMode = "text";
let collapsedFolders = new Set();
let seenFolders = new Set(); // tracks folders already default-collapsed so manual expands survive tree refresh
let expandedProjects = new Set();
let projectTreeCache = {};
let explorerFilterText = "";
let contextMenuTarget = null; // { project, path, isDir }
let openTabs = [];
const fileStates = {}; // { "project/path": "M" | "U" | "D" }
const ICON_BASE = "/icons";
const EXPLORER_ICON_PRELOAD = [
  "default_file",
  "default_folder",
  "default_folder_opened",
  "root_folder",
  "root_folder_opened",
  "folder_type_open",
  "file_type_html",
  "file_type_js",
  "file_type_css",
  "file_type_json",
  "file_type_reactts",
  "file_type_reactjs",
  "file_type_typescript",
  "file_type_markdown",
  "file_type_go",
];
let currentAssistantBody = null;
let currentContentBlock = "";
let lastBlockType = "text";
let currentActivityFeed = null;
let activityItems = new Map();

let pendingWritePaths = [];
let activePlanExpanded = true;
let activePlanAgentId = null; // tracks which agent's plan is currently displayed
let pendingPlanApproval = null; // { approvalId, content, project, planPath }
let pendingPlanReviewPath = null;
let activePlanContent = "";
let lastCandidatePlanContent = "";
let planRevisionMode = false;
let planWorkspaceState = "idle";
let errorShownThisRun = false;
const RECONNECT_ACTIVITY_KEY = "llm-reconnect";
let assistantHasContent = false;
let projectOpenToken = 0;
let agentThreads = loadAgentThreadsForSession(currentSessionId);
let chatAbortController = null;
/** @type {{ id: string, text: string, images: any[], files: any[], selections?: any[] }[]} */
let messageQueue = [];
let drainingMessageQueue = false;
/** When set, the next composer submit updates this queued item instead of appending. */
let editingQueueId = null;
let dragQueueId = null;
// Past this much streamed text, repaint on a timer instead of every frame.
const LARGE_REPLY_CHARS = 20000;
const LARGE_REPLY_RENDER_MS = 250;
const COMPOSER_PLACEHOLDER_IDLE = "Describe your app or ask for changes...";
const COMPOSER_PLACEHOLDER_RUNNING = "Send follow-up...";
const COMPOSER_PLACEHOLDER_EDITING = "Edit queued message…";
const COMPOSER_HINT_IDLE = `<kbd>Enter</kbd> send &middot; <kbd>Shift+Enter</kbd> newline`;
const COMPOSER_HINT_RUNNING = `<kbd>Enter</kbd> queue &middot; <kbd>Esc</kbd> stop`;
const COMPOSER_HINT_EDITING = `<kbd>Enter</kbd> save to queue &middot; <kbd>Esc</kbd> cancel edit`;

localStorage.setItem(storage.sessionId, currentSessionId);
persistActiveAgentId(currentAgentId);
if (typeof marked !== "undefined") {
  marked.setOptions({ gfm: true, breaks: true });
}

function normalizeModelName(model) {
  const trimmed = String(model || "").trim();
  if (!trimmed) return "";
  if (trimmed.length % 2 === 0) {
    const half = trimmed.length / 2;
    if (trimmed.slice(0, half) === trimmed.slice(half)) {
      return trimmed.slice(0, half);
    }
  }
  return trimmed;
}

function loadConfig() {
  try {
    const config = JSON.parse(localStorage.getItem(storage.config)) || {};
    if (config.apiKey && typeof config.apiKey === "string" && config.apiKey.trim()) {
      // Older builds stored LLM keys in the saved config. Move the key aside
      // until migrateLegacyProviderKey has handed it to the server
      // (~/.config/spinui/.env), and take it out of the config.
      localStorage.setItem(
        storage.pendingKeyMigration,
        JSON.stringify({ provider: config.provider || "", apiKey: config.apiKey.trim() })
      );
      delete config.apiKey;
      localStorage.setItem(storage.config, JSON.stringify(config));
    } else if ("apiKey" in config) {
      delete config.apiKey;
    }
    if (config.model) {
      config.model = normalizeModelName(config.model);
    }
    // Auto-migrate Gemini 2.x (blocked for new API keys) onto current models.
    if (config.provider === "gemini" && config.model && /^(gemini-1\.|gemini-2\.|gemini-pro|gemini-flash)/.test(config.model)) {
      config.model = config.model.includes("pro") ? "gemini-4-neon" : "gemini-4-hydrogen";
    }
    if (config.autoApprove === undefined || localStorage.getItem(storage.approvalDefaultMigrated) !== "1") {
      // Shell commands wait for approval unless the user turns it off in
      // Settings. Runs once per browser, so a later explicit choice sticks.
      const hadSavedConfig = Object.keys(config).length > 0;
      config.autoApprove = false;
      if (hadSavedConfig) localStorage.setItem(storage.config, JSON.stringify(config));
      localStorage.setItem(storage.approvalDefaultMigrated, "1");
    }
    if (!config.reasoningEffort) {
      config.reasoningEffort = "low";
    }
    return config;
  } catch {
    return { autoApprove: false, reasoningEffort: "low" };
  }
}

function saveConfig(config) {
  const next = { ...config };
  // Never persist provider API keys in browser localStorage; they live in
  // ~/.config/spinui/.env via /api/settings/provider-key.
  delete next.apiKey;
  if (next.model) {
    next.model = normalizeModelName(next.model);
  }
  currentConfig = next;
  localStorage.setItem(storage.config, JSON.stringify(next));
  renderModelLabel();
  updateComposerSendState();
}

async function saveProviderKey(providerId, apiKey) {
  const res = await fetch("/api/settings/provider-key", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ provider: providerId, apiKey }),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Could not save API key (${res.status})`);
  }
  return data;
}

/**
 * Hand an API key an older build kept in the browser to the server, once.
 * A key the server already has for that provider (from `spinui setup` or
 * Settings) is newer, so it is kept and the browser's copy is dropped. The
 * browser's copy is removed only once the server has a key; a failed save
 * tries again on the next load.
 */
async function migrateLegacyProviderKey() {
  let pending = null;
  try {
    pending = JSON.parse(localStorage.getItem(storage.pendingKeyMigration) || "null");
  } catch {
    pending = null;
  }
  const drop = () => localStorage.removeItem(storage.pendingKeyMigration);
  if (!pending?.apiKey) {
    drop();
    return;
  }
  const provider = providerByID(pending.provider || serverDefaultConfig?.provider || "");
  if (!provider) return; // providers not known yet: try again next load
  if (!provider.needsKey || provider.configured) {
    drop();
    return;
  }
  try {
    await saveProviderKey(provider.id, pending.apiKey);
    drop();
    await loadProviders();
  } catch {
    // Kept for the next load; the user can also enter the key in Settings.
  }
}

function loadAgentThreadsForSession(sessionId) {
  try {
    return JSON.parse(localStorage.getItem(`spinui.agentThreads.${sessionId}`)) || [];
  } catch {
    return [];
  }
}

function persistActiveAgentId(agentId) {
  if (!agentId) return;
  currentAgentId = agentId;
  localStorage.setItem(`spinui.agentId.${currentSessionId}`, agentId);
  localStorage.setItem(storage.agentId, agentId);
}

function preloadExplorerIcons() {
  for (const name of EXPLORER_ICON_PRELOAD) {
    const img = new Image();
    img.decoding = "async";
    img.src = `${ICON_BASE}/${name}.svg`;
  }
}

async function init() {
  configureMarkdown();
  setupCodeBlockCopy();
  initTheme();
  preloadExplorerIcons();
  initServerStatus();
  bindEvents();
  initAgentPanel();
  initSessionNav();
  initDeleteDialog();
  initRevertDialog();
  initConfirmDialog();
  initUnsavedDialog();
  bindWebSearchSettings();
  bindMCPSettings();
  bindSkillsSettings();
  bindUpdates();
  initImageUpload();
  initImagePreview();
  initEditorSelectionActions();
  initPlanAndTerminalSelectionActions();
  window.FileHistory?.bindUI?.();
  window.GitHub?.bindUI?.();
  window.CloneRepo?.bindUI?.();
  preloadCommonHljsLanguages();

  try {
    await Promise.all([checkServerHealth(), loadProviders()]);
    await migrateLegacyProviderKey();

    await loadAgents();

    const healthRes = await fetch("/api/health");
    if (healthRes.ok) {
      const healthData = await healthRes.json();
      if (healthData.configuredProviders && healthData.configuredProviders.length === 0) {
        addSystemNotice(
          "No API key configured. Open <strong>Settings</strong> (gear icon) to add your provider key.",
          "warning"
        );
      }
      webSearchAvailable = Boolean(healthData.webSearch);
      updateWebSearchStatus();
    }

    // Restore the last open project — never the last agent chat's project,
    // and never "whatever is first in the list".
    const preferStart = localStorage.getItem(storage.preferStart) === "1";
    const intendedProject = preferStart ? "" : (localStorage.getItem(storage.activeProject) || "");
    currentProject = intendedProject || null;
    await loadApps(intendedProject, { autoSelect: false, skipAgentSwitch: true });
    if (currentProject && !projects.some((p) => p.name === currentProject)) {
      currentProject = null;
      localStorage.removeItem(storage.activeProject);
      document.documentElement.classList.remove("project-active");
      document.body.classList.remove("project-active");
    }
    await restoreCurrentAgent();

    await window.Start?.init?.();
    loadUpdateStatus(); // not awaited: the check never holds up startup
  } catch (error) {
    console.error("Startup failed:", error);
    addSystemNotice("Some features failed to load. Refresh the page or check the server.", "error");
  }

  renderModelLabel();
  setRunning(false);
  els.taskInput?.focus();
}

// getTheme, applyTheme, initTheme  ->  extracted to /js/theme.js

function initServerStatus() {
  window.addEventListener("online", () => checkServerHealth());
  window.addEventListener("offline", () => setServerOnline(false));
  els.offlineRetryButton?.addEventListener("click", async () => {
    const ok = await checkServerHealth();
    if (ok) {
      await loadProviders();
            await loadApps(currentProject);
    }
  });
}

function setServerOnline(online) {
  els.serverOfflineBanner?.classList.toggle("hidden", online);
  document.body.classList.toggle("has-offline-banner", !online);
}

async function checkServerHealth() {
  if (!navigator.onLine) {
    setServerOnline(false);
    return false;
  }
  try {
    const res = await fetch("/api/health");
    if (!res.ok) throw new Error("health check failed");
    const data = await res.json();
    setServerOnline(true);
    return true;
  } catch {
    setServerOnline(false);
    return false;
  }
}

// ── SpinUI updates ──────────────────────────────────────────────────────────
// The server checks GitHub at most once a day (when the setting is on) and
// installs a release only when the user clicks Update and confirms.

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
    els.updateCheckHint.textContent = s.sourceBuild
      ? `Daily · ${s.current}, built from source`
      : s.latest && s.latest !== s.current
        ? `Daily · ${s.current} · ${s.latest} available`
        : `Daily · ${s.current}${s.latest ? ", up to date" : ""}`;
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
  const ok = window.confirm(
    `Download SpinUI ${s.latest} from GitHub, check it against its published checksum, and replace the spinui program on this computer?\n\nYou'll restart SpinUI afterwards to use it.`
  );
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
      showToast(enabled ? "SpinUI will check for updates once a day." : "Automatic update checks are off.", "success");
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

function markServerUnreachable() {
  setServerOnline(false);
}

function showPreviewError(message, { canDevPreview = false } = {}) {
  hidePreviewLoading();
  if (els.previewErrorMessage) {
    els.previewErrorMessage.textContent = message || "The preview could not be loaded.";
  }
  els.previewDevButton?.classList.toggle("hidden", !canDevPreview);
  els.previewError?.classList.remove("hidden");
  els.previewFrame.classList.add("hidden");
}

function hidePreviewError() {
  els.previewError?.classList.add("hidden");
}

function showPreviewLoading(message = "Starting dev server...") {
  hidePreviewError();
  if (els.previewLoadingMessage) {
    els.previewLoadingMessage.textContent = message;
  }
  els.previewLoading?.classList.remove("hidden");
  els.previewFrame.classList.add("hidden");
}

function hidePreviewLoading() {
  els.previewLoading?.classList.add("hidden");
}

/**
 * Point the preview iframe at a running dev server.
 *
 * The URL is used exactly as the server reported it — no cache-busting query
 * appended. That parameter is invisible to a bundler but not to an app that
 * routes on the raw path: a handler checking `path == "/"` sees `/?_=1712…`
 * instead and falls through to its 404, so the preview showed the error page
 * rather than the site. Reloading is forced by blanking the frame first,
 * which costs nothing and leaves the request the app receives untouched.
 */
// Loopback names that all reach this machine but are *different sites* to the
// browser.
const LOOPBACK_HOSTNAMES = new Set(["localhost", "127.0.0.1", "[::1]", "::1"]);

/**
 * Rewrite a dev-server URL to use the same hostname the page itself is on.
 *
 * The dev server reports http://127.0.0.1:<port>/ while SpinUI is typically
 * browsed at http://localhost:8080. Those are different *sites*, so every
 * request the preview iframe makes counts as cross-site and the browser
 * withholds the app's session cookie — SameSite=Lax is the default. The
 * symptom is that signing in inside the preview appears to work and then
 * bounces straight back to the login page, while the same app works in its own
 * tab. Matching the hostname makes the frame same-site (ports do not affect
 * same-site) so the cookie is sent.
 *
 * Only loopback aliases are swapped: if SpinUI is reached over the network, the
 * dev server may not be listening on that interface, and rewriting would point
 * the frame somewhere that does not answer.
 */
function sameSitePreviewUrl(rawUrl) {
  if (!rawUrl) return rawUrl;
  try {
    const url = new URL(rawUrl, window.location.href);
    if (
      url.hostname !== window.location.hostname &&
      LOOPBACK_HOSTNAMES.has(url.hostname) &&
      LOOPBACK_HOSTNAMES.has(window.location.hostname)
    ) {
      url.hostname = window.location.hostname;
    }
    return url.toString();
  } catch {
    return rawUrl;
  }
}

// Static /preview/… documents are same-origin with Studio, so they stay
// sandboxed. Live dev servers run on another origin (different port); the
// browser already blocks them from reading Studio. The sandbox was also
// blocking logout: SPA sign-out often does await fetch() then
// window.top.location = "/login", and user-activation has expired by then.
const PREVIEW_SANDBOX =
  "allow-scripts allow-same-origin allow-forms allow-popups allow-modals allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation allow-downloads";

function isLivePreviewUrl(url) {
  try {
    return new URL(url, window.location.href).origin !== window.location.origin;
  } catch {
    return false;
  }
}

function onPreviewFrameLoad() {
  debugConsoleHookedFrame = null;
  updateDebugTargetLabel();
}

function applyPreviewFrameSandbox(url) {
  const frame = els.previewFrame;
  if (!frame) return;
  const wantSandbox = !isLivePreviewUrl(url);
  const hasSandbox = frame.hasAttribute("sandbox");
  if (wantSandbox === hasSandbox) {
    if (wantSandbox) frame.setAttribute("sandbox", PREVIEW_SANDBOX);
    return;
  }
  // Toggling sandbox on an existing iframe is ignored until the node is
  // replaced. Live previews are another origin, so the browser already
  // isolates them; keeping sandbox there blocked logout after await fetch().
  const next = document.createElement("iframe");
  next.className = frame.className;
  next.id = frame.id;
  next.title = frame.title;
  if (wantSandbox) next.setAttribute("sandbox", PREVIEW_SANDBOX);
  frame.replaceWith(next);
  els.previewFrame = next;
  next.addEventListener("load", onPreviewFrameLoad);
}

function loadPreviewFrame(url) {
  if (!els.previewFrame) return;
  els.previewFrame.classList.remove("hidden");
  applyPreviewFrameSandbox(url);
  const frame = els.previewFrame;
  frame.src = "about:blank";
  // Let the blank document commit, or assigning the same URL is a no-op.
  // This has to be a timer rather than requestAnimationFrame: rAF does not run
  // while the tab is in the background, which would strand the preview on the
  // blank page until the user came back to it.
  setTimeout(() => {
    applyPreviewFrameSandbox(url);
    if (els.previewFrame) els.previewFrame.src = url;
  }, 0);
}

async function stopDevPreview(sessionId = currentSessionId, project = currentProject) {
  if (!project) return;
  if (project === currentProject) {
    devPreviewUrl = null;
  }
  const params = new URLSearchParams({ session: sessionId, project });
  try {
    await fetch(`/api/project/dev?${params}`, { method: "DELETE" });
  } catch {
    // ignore cleanup errors
  }
}

let devPreviewUrl = null;

/**
 * Serve a static project from its own loopback origin. Returns the origin's
 * root URL and the URL for previewPath, or null when the server will not (it
 * never starts a dev server for this: `static=1` refuses non-static projects).
 */
async function startStaticPreviewOrigin(previewPath) {
  if (!currentProject) return null;
  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject, static: "1" });
    const res = await fetch(`/api/project/dev?${params}`, { method: "POST" });
    const data = await res.json().catch(() => ({}));
    if ((!res.ok && res.status !== 202) || data.state !== "ready" || !data.url) return null;
    const base = sameSitePreviewUrl(data.url);
    if (!previewPath || previewPath === "index.html") return { base, page: base };
    const rel = previewPath.split("/").map(encodeURIComponent).join("/");
    return { base, page: new URL(rel, base).toString() };
  } catch {
    return null;
  }
}

async function startDevPreview({ auto = false, source = "candidate", reason = "" } = {}) {
  if (!currentProject) return false;

  const loadingMsg = reason
    ? reason
    : auto
      ? "Starting live preview server..."
      : "Starting live preview server...";
  showPreviewLoading(loadingMsg);

  try {
    const params = new URLSearchParams({
      session: currentSessionId,
      project: currentProject,
    });
    const startRes = await fetch(`/api/project/dev?${params}`, { method: "POST" });
    const startData = await startRes.json().catch(() => ({}));
    if (!startRes.ok && startRes.status !== 202) {
      showPreviewError(startData.error || `Could not start preview server (${startRes.status})`, {
        canDevPreview: true,
      });
      return false;
    }

    const deadline = Date.now() + 90000;
    while (Date.now() < deadline) {
      const statusRes = await fetch(`/api/project/dev?${params}`);
      const status = await statusRes.json().catch(() => ({}));
      if (status.state === "ready" && status.url) {
        // Normalise once here so the iframe, the "open in new tab" button and
        // the debug labels all agree on one URL — and so a session started in
        // the preview is still valid in the new tab.
        devPreviewUrl = sameSitePreviewUrl(status.url);
        hidePreviewLoading();
        hidePreviewError();
        loadPreviewFrame(devPreviewUrl);
        void refreshPorts();
        return true;
      }
      if (status.state === "failed") {
        const message = status.error || "Preview server failed to start";
        showPreviewError(message, { canDevPreview: true });
        addProblem({ severity: "error", message, source: "Dev Server" });
        void refreshPorts();
        return false;
      }
      await new Promise((resolve) => setTimeout(resolve, 1500));
    }

    showPreviewError("Preview server is taking too long to start. Try again in a moment.", {
      canDevPreview: true,
    });
    return false;
  } catch (error) {
    markServerUnreachable();
    showPreviewError(error.message || "Could not reach the preview server API", { canDevPreview: true });
    return false;
  }
}

function renderExplorerError(message, retryFn) {
  els.explorerTree.innerHTML = `
    <div class="explorer-error">
      <span class="codicon codicon-error explorer-error-icon"></span>
      <div class="explorer-error-copy">
        <strong>Couldn't load files</strong>
        <span>${escapeHTML(message)}</span>
      </div>
      <button class="explorer-error-retry" type="button">Retry</button>
    </div>
  `;
  els.explorerTree.querySelector(".explorer-error-retry")?.addEventListener("click", retryFn);
}

function initAgentPanel() {
  // Open by default. Only stay collapsed if the user closed it after this default flip.
  const saved = localStorage.getItem(storage.agentPanelOpen);
  const open = saved === null ? true : saved === "true";
  setAgentPanelOpen(open);
}

function setAgentPanelOpen(open) {
  els.agentPanel?.classList.toggle("collapsed", !open);
  els.workspace?.classList.toggle("agent-collapsed", !open);
  els.toggleAgentPanel?.setAttribute("aria-expanded", String(open));
  els.toggleAgentPanel?.setAttribute("title", open ? "Collapse agent panel" : "Expand agent panel");
  localStorage.setItem(storage.agentPanelOpen, String(open));
}

function toggleAgentPanel() {
  const isOpen = !els.agentPanel?.classList.contains("collapsed");
  setAgentPanelOpen(!isOpen);
}

async function loadProviders() {
  try {
    const res = await fetch("/api/providers");
    const data = await res.json();
    providers = data.providers || [];
    serverDefaultConfig = data.default || null;

    let configChanged = false;
    const selectedProvider = providerByID(currentConfig.provider);
    if (!selectedProvider) {
      const fallbackProvider = providers.find((provider) => provider.configured)
        || providerByID(serverDefaultConfig?.provider)
        || providers[0];
      currentConfig = {
        provider: fallbackProvider?.id || "deepseek",
        baseUrl: fallbackProvider?.baseUrl || serverDefaultConfig?.baseUrl || "https://api.deepseek.com",
        model: normalizeModelName(fallbackProvider?.defaultModel || serverDefaultConfig?.model || "deepseek-flash"),
        apiKey: "",
        autoApprove: serverDefaultConfig?.autoApprove === true,
      };
      configChanged = true;
    } else if (currentConfig.model) {
      const normalized = normalizeModelName(currentConfig.model);
      if (normalized !== currentConfig.model) {
        currentConfig.model = normalized;
        configChanged = true;
      }
      // The server lists each provider's shut-down models and their
      // replacements; move a saved choice forward instead of failing.
      const replacement = selectedProvider?.retired?.[normalized];
      if (replacement) {
        currentConfig.model = replacement;
        configChanged = true;
      }
    }

    if (configChanged) {
      saveConfig(currentConfig);
    }
    renderProviderOptions();
  } catch {
    renderModelLabel("Offline");
  }
}

let revertConfirmResolver = null;

let unsavedConfirmResolver = null;

function confirmUnsavedChanges(filePath) {
  return new Promise((resolve) => {
    if (!els.unsavedDialog) {
      resolve(window.confirm("You have unsaved changes. Discard modifications?"));
      return;
    }
    if (els.unsavedFileName) {
      els.unsavedFileName.textContent = fileNameFromPath(filePath || "this file");
    }
    unsavedConfirmResolver = resolve;
    els.unsavedDialog.returnValue = "";
    els.unsavedDialog.showModal();
  });
}

function initUnsavedDialog() {
  els.unsavedDialog?.addEventListener("close", () => {
    if (!unsavedConfirmResolver) return;
    unsavedConfirmResolver(els.unsavedDialog.returnValue === "confirm");
    unsavedConfirmResolver = null;
  });
}

let genericConfirmResolver = null;

/**
 * In-app replacement for window.confirm(). A native confirm renders as browser
 * chrome rather than as part of the app, and it blocks the tab's event loop —
 * which is how a confirm raised during a long agent run turns into Chrome's
 * "Page Unresponsive" prompt.
 *
 * Resolves true when the user accepts, false on cancel / Esc / backdrop close.
 * `lines` are rendered as separate paragraphs and are escaped, never parsed.
 */
function showConfirmDialog({
  title = "Are you sure?",
  subtitle = "",
  lines = [],
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  tone = "warning",
} = {}) {
  const dialog = els.confirmDialog;
  if (!dialog || typeof dialog.showModal !== "function") {
    // No dialog in the DOM (or an ancient browser): fall back rather than
    // silently swallow a destructive action the user asked for.
    return Promise.resolve(window.confirm([title, ...lines].filter(Boolean).join("\n\n")));
  }
  // A second request while one is open would strand the first promise forever.
  if (genericConfirmResolver) {
    genericConfirmResolver(false);
    genericConfirmResolver = null;
    dialog.close("cancel");
  }

  els.confirmDialogTitle.textContent = title;
  els.confirmDialogSubtitle.textContent = subtitle;
  els.confirmDialogSubtitle.classList.toggle("hidden", !subtitle);
  els.confirmDialogBody.innerHTML = "";
  for (const line of lines) {
    const p = document.createElement("p");
    p.textContent = line;
    els.confirmDialogBody.appendChild(p);
  }
  els.confirmDialogCancel.textContent = cancelLabel;
  els.confirmDialogAccept.textContent = confirmLabel;
  els.confirmDialogAccept.className = `material-button filled ${tone === "danger" ? "danger" : "warning"}`;
  els.confirmDialogIcon.className = `confirm-icon confirm-icon-${tone === "danger" ? "danger" : "warning"}`;

  return new Promise((resolve) => {
    genericConfirmResolver = resolve;
    // returnValue survives the previous close, so a dialog dismissed with Esc
    // (which sets no value) would otherwise inherit the last "confirm" and run
    // a destructive action the user just backed out of.
    dialog.returnValue = "";
    dialog.showModal();
  });
}

function initConfirmDialog() {
  els.confirmDialog?.addEventListener("close", () => {
    if (!genericConfirmResolver) return;
    const resolve = genericConfirmResolver;
    genericConfirmResolver = null;
    resolve(els.confirmDialog.returnValue === "confirm");
  });
}

function confirmRevertMessage() {
  return new Promise((resolve) => {
    if (!els.revertDialog) {
      resolve(window.confirm("Are you sure you want to revert to this message? This will undo all subsequent AI file changes and erase newer messages."));
      return;
    }
    revertConfirmResolver = resolve;
    els.revertDialog.returnValue = "";
    els.revertDialog.showModal();
  });
}

function initRevertDialog() {
  els.revertDialog?.addEventListener("close", () => {
    if (!revertConfirmResolver) return;
    revertConfirmResolver(els.revertDialog.returnValue === "confirm");
    revertConfirmResolver = null;
  });
}

let deleteConfirmResolver = null;

function initDeleteDialog() {
  els.deleteDialog?.addEventListener("close", () => {
    if (!deleteConfirmResolver) return;
    deleteConfirmResolver(els.deleteDialog.returnValue === "confirm");
    deleteConfirmResolver = null;
  });
}

function confirmDestructiveAction({ title, subtitle, bodyHTML, confirmLabel } = {}) {
  return new Promise((resolve) => {
    if (!els.deleteDialog) {
      resolve(window.confirm(title || "Delete?"));
      return;
    }
    const heading = els.deleteDialog.querySelector(".confirm-header h2");
    const subtitleEl = els.deleteDialog.querySelector(".confirm-subtitle");
    const body = els.deleteDialog.querySelector(".confirm-body p");
    const confirmBtn = els.deleteDialog.querySelector(".settings-footer .danger");
    if (heading && title) heading.textContent = title;
    if (subtitleEl && subtitle) subtitleEl.textContent = subtitle;
    if (body && bodyHTML) body.innerHTML = bodyHTML;
    if (confirmBtn && confirmLabel) confirmBtn.textContent = confirmLabel;
    deleteConfirmResolver = resolve;
    els.deleteDialog.returnValue = "";
    els.deleteDialog.showModal();
  });
}

function formatAppTitle(name) {
  return name
    .split(/[-_]/)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");
}

// Probe endpoint: returns a JSON plan describing how this project should be
// previewed (static, or which dev server to start).
function getPreviewUrl(sessionId, project, path = "index.html") {
  return `/api/project/preview?session=${encodeURIComponent(sessionId)}&project=${encodeURIComponent(project)}&path=${encodeURIComponent(path)}`;
}

// Document URL for the static preview. The session/project live in the path so
// the previewed app can navigate, submit forms and build URLs at runtime
// without falling out of its own origin.
function getPreviewDocUrl(sessionId, project, path = "") {
  const base = `/preview/${encodeURIComponent(sessionId)}/${encodeURIComponent(project)}/`;
  if (!path || path === "index.html" || path === "auto") return base;
  return base + path.split("/").map(encodeURIComponent).join("/");
}

function openPreviewInNewTab() {
  if (!currentProject) return;
  if (devPreviewUrl) {
    window.open(devPreviewUrl, "_blank", "noopener,noreferrer");
    return;
  }
  const previewPath = currentFilePath?.endsWith(".html") ? currentFilePath : "index.html";
  window.open(getPreviewDocUrl(currentSessionId, currentProject, previewPath), "_blank", "noopener,noreferrer");
}

function showExplorerLoading(message = "Opening project...") {
  if (!els.explorerTree) return;
  els.explorerTree.innerHTML = `
    <div class="explorer-loading" role="status" aria-live="polite">
      <span class="codicon codicon-loading explorer-loading-icon" aria-hidden="true"></span>
      <span class="explorer-loading-text">${escapeHTML(message)}</span>
    </div>
  `;
}

function primeProjectSelection(projectName) {
  focusProject(projectName);
  currentProject = projectName;
  localStorage.setItem(storage.activeProject, projectName);
  setProjectPill(projectName);
  updatePreviewAvailability();
}

async function switchToSession(sessionId) {
  await flushAutosave();
  currentSessionId = sessionId;
  localStorage.setItem(storage.sessionId, currentSessionId);
  projectTreeCache = {};
  expandedProjects = new Set();
  collapsedFolders = new Set();
  seenFolders = new Set();
  openTabs = [];
  currentFilePath = null;
  currentFileContent = "";
  isDirty = false;
  clearChatUI();
  resetEditorPanel();
  agentThreads = loadAgentThreadsForSession(sessionId);
  await loadAgents();
  const savedAgentId = localStorage.getItem(`spinui.agentId.${sessionId}`);
  if (savedAgentId && agentThreads.some((agent) => agent.id === savedAgentId)) {
    currentAgentId = savedAgentId;
  } else if (agentThreads.length > 0) {
    currentAgentId = agentThreads[0].id;
  } else {
    currentAgentId = crypto.randomUUID();
    upsertLocalAgent({
      id: currentAgentId,
      title: DEFAULT_SESSION_TITLE,
      project: "",
      updatedAt: "",
    });
  }
  persistActiveAgentId(currentAgentId);
  await restoreChatFromAgent(currentAgentId);
}

async function ensureProjectsLoaded() {
  const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "Could not load projects");
  projects = deduplicateProjects(data.projects || []);
  return projects;
}

async function openApp(sessionId, projectName, { sourceCard = null } = {}) {
  if (isRunning) {
    addSystemNotice("Wait for the agent to finish before opening an app.", "error");
    return;
  }

  const token = ++projectOpenToken;

  showExplorerLoading(`Opening ${formatAppTitle(projectName)}...`);

  try {
    if (sessionId !== currentSessionId) {
      await switchToSession(sessionId);
      if (token !== projectOpenToken) return;
    }

    if (!projects.some((project) => project.name === projectName)) {
      await ensureProjectsLoaded();
      if (token !== projectOpenToken) return;
    }

    const forceSwitch = currentProject !== projectName;
    primeProjectSelection(projectName);
    await selectProjectByName(projectName, true, forceSwitch, { skipAgentSwitch: true });
    if (token !== projectOpenToken) return;

    setEditorView("preview");
    void loadApps(projectName, { autoSelect: false });
  } catch (error) {
    if (token !== projectOpenToken) return;
    console.error(error);
    markServerUnreachable();
    renderExplorerError(error.message || "Could not open project", () => {
      void openApp(sessionId, projectName, { sourceCard });
    });
  }
}
async function loadApps(selectProject = currentProject, { autoSelect = true, skipAgentSwitch = false } = {}) {
  try {
    const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
    const data = await res.json();
    projects = deduplicateProjects(data.projects || []);

    if (selectProject && projects.some((p) => p.name === selectProject)) {
      await selectProjectByName(selectProject, true, false, { skipAgentSwitch });
    } else if (autoSelect && projects.length === 1) {
      await selectProjectByName(projects[0].name, true, false, { skipAgentSwitch });
    } else if (autoSelect && projects.length > 0 && !currentProject) {
      const activeAgent = agentThreads.find((agent) => agent.id === currentAgentId);
      const agentHasNoProject = activeAgent && !activeAgent.project;
      if (!agentHasNoProject) {
        await selectProjectByName(projects[projects.length - 1].name, true, false, { skipAgentSwitch });
      } else {
        await renderExplorer({ preserveScroll: true });
      }
    } else {
      await renderExplorer({ preserveScroll: true });
    }
    
  } catch (error) {
    console.error(error);
  }
}

function fileIconSrc(name, isDir = false, isOpen = false, isRoot = false) {
  if (isDir) {
    if (isRoot) {
      return `${ICON_BASE}/${isOpen ? "root_folder_opened" : "root_folder"}.svg`;
    }
    return `${ICON_BASE}/${isOpen ? "folder_type_open" : "default_folder"}.svg`;
  }
  const ext = name.split(".").pop()?.toLowerCase() || "";
  const icons = {
    html: "file_type_html",
    htm: "file_type_html",
    css: "file_type_css",
    js: "file_type_js",
    mjs: "file_type_js",
    jsx: "file_type_reactjs",
    ts: "file_type_typescript",
    tsx: "file_type_reactts",
    json: "file_type_json",
    md: "file_type_markdown",
    go: "file_type_go",
    py: "file_type_python",
    svg: "file_type_svg",
    png: "file_type_image",
    jpg: "file_type_image",
    jpeg: "file_type_image",
    gif: "file_type_image",
    webp: "file_type_image",
    txt: "file_type_text",
    yml: "file_type_yaml",
    yaml: "file_type_yaml",
    env: "file_type_dotenv",
  };
  return `${ICON_BASE}/${icons[ext] || "default_file"}.svg`;
}

function applyDefaultFolderCollapse(projectName, tree) {
  for (const node of tree || []) {
    if (!node.isDir || node.path === ".") continue;
    const folderKey = `${projectName}:${node.path}`;
    if (seenFolders.has(folderKey)) continue;
    seenFolders.add(folderKey);
    collapsedFolders.add(folderKey);
  }
}

async function ensureProjectTree(projectName, { force = false } = {}) {
  if (!force && projectTreeCache[projectName]) {
    // Switching projects clears the folder state but keeps this cache, so
    // apply the default here too. Without it every folder rendered expanded.
    applyDefaultFolderCollapse(projectName, projectTreeCache[projectName]);
    return projectTreeCache[projectName];
  }
  const res = await fetch(
    `/api/project/tree?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(projectName)}`
  );
  const data = await res.json();
  const tree = data.tree || [];
  projectTreeCache[projectName] = tree;
  applyDefaultFolderCollapse(projectName, tree);
  return tree;
}

function saveExplorerScroll() {
  return els.explorerTree?.scrollTop || 0;
}

function restoreExplorerScroll(scrollTop) {
  if (els.explorerTree) {
    els.explorerTree.scrollTop = scrollTop;
  }
}

function expandExplorerPath(project, filePath) {
  if (!project || !filePath) return;
  expandedProjects.add(project);
  const parts = filePath.split("/");
  for (let i = 1; i < parts.length; i++) {
    const folderKey = `${project}:${parts.slice(0, i).join("/")}`;
    collapsedFolders.delete(folderKey);
    // Seen, so the default collapse doesn't close a folder revealed just now.
    seenFolders.add(folderKey);
  }
}

function setExplorerSelection(kind, path = "") {
  explorerSelection = { kind, path: path || "" };
  if (kind === "folder") {
    currentActiveFolderPath = path || "";
  } else if (kind === "project") {
    currentActiveFolderPath = "";
  } else if (kind === "file") {
    currentActiveFolderPath = path.includes("/")
      ? path.substring(0, path.lastIndexOf("/"))
      : "";
  }
}

function updateExplorerSelection() {
  const container = els.explorerTree;
  if (!container) return;
  container.querySelectorAll(".tree-item.selected").forEach((row) => row.classList.remove("selected"));
  
  if (!currentProject) return;

  const sel = explorerSelection;
  if (sel?.kind === "folder") {
    const folderRow = container.querySelector(
      `.tree-item.folder-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(sel.path)}"]`
    );
    if (folderRow) {
      folderRow.classList.add("selected");
      return;
    }
  }

  if (sel?.kind === "project") {
    const projectRow = container.querySelector(".tree-item.project-root");
    projectRow?.classList.add("selected");
    return;
  }

  const filePath = sel?.kind === "file" ? sel.path : currentFilePath;
  if (filePath) {
    const row = container.querySelector(
      `.tree-item.file-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(filePath)}"]`
    );
    if (row) {
      row.classList.add("selected");
      return;
    }
  }

  if (currentActiveFolderPath) {
    const folderRow = container.querySelector(
      `.tree-item.folder-item[data-project="${CSS.escape(currentProject)}"][data-path="${CSS.escape(currentActiveFolderPath)}"]`
    );
    if (folderRow) {
      folderRow.classList.add("selected");
      return;
    }
  }

  const projectRow = container.querySelector(".tree-item.project-root");
  projectRow?.classList.add("selected");
}

async function refreshProjectTreeInExplorer(project, { preserveScroll = true, expandPath = null } = {}) {
  if (expandPath) {
    expandExplorerPath(project, expandPath);
  }
  delete projectTreeCache[project];
  await ensureProjectTree(project, { force: true });
  await renderExplorer({ preserveScroll });
}

async function syncProjectListCounts() {
  try {
    const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
    const data = await res.json();
    projects = deduplicateProjects(data.projects || projects);
  } catch {
    /* keep existing list */
  }
}

async function renderExplorer({ preserveScroll = false } = {}) {
  const renderId = ++explorerRenderId;
  recomputeDirtyFolders();
  projects = deduplicateProjects(projects);
  const scrollTop = preserveScroll ? saveExplorerScroll() : 0;
  const container = els.explorerTree;
  container.innerHTML = "";
  const filter = explorerFilterText.trim().toLowerCase();

  if (projects.length === 0) {
    container.innerHTML = `<div class="explorer-empty">Your project files will appear here.</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  // Heal a stale selection only when the saved name still exists. Never pick
  // an arbitrary project — that is how restart opened the wrong app.
  if (currentProject && !projects.some((p) => p.name === currentProject)) {
    const saved = localStorage.getItem(storage.activeProject);
    if (saved && projects.some((p) => p.name === saved)) {
      currentProject = saved;
      window.Start?.setProjectLabel?.(saved);
      expandedProjects.add(saved);
    } else {
      currentProject = null;
      localStorage.removeItem(storage.activeProject);
      window.Start?.setProjectLabel?.("");
    }
  }

  if (!currentProject) {
    container.innerHTML = `<div class="explorer-empty">No files match your filter.</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  const visibleProjects = projects.filter((project) => project.name === currentProject);

  if (visibleProjects.length === 0) {
    container.innerHTML = `<div class="explorer-empty">Project "${escapeHTML(currentProject)}" is not in this workspace</div>`;
    if (preserveScroll) restoreExplorerScroll(scrollTop);
    else updateExplorerSelection();
    return;
  }

  const expanded = visibleProjects.filter((project) => expandedProjects.has(project.name));
  await Promise.all(expanded.map((project) => ensureProjectTree(project.name)));

  if (renderId !== explorerRenderId) {
    return;
  }

  for (const project of visibleProjects) {
    const isActive = project.name === currentProject;
    const isExpanded = expandedProjects.has(project.name);
    appendProjectRow(container, project, isActive, isExpanded);

    if (isExpanded) {
      const tree = projectTreeCache[project.name] || [];
      const root = buildPathTreeFromNodes(tree);
      renderTreeNode(root, 1, container, project.name, filter);
    }
  }

  if (preserveScroll) {
    restoreExplorerScroll(scrollTop);
  }
  updateExplorerSelection();
}

function buildPathTreeFromNodes(tree) {
  const root = { name: "", children: new Map(), isDir: true, path: "" };
  for (const node of tree) {
    if (!node?.path || node.path === ".") continue;
    // Agent memory is implementation detail, not part of the user's project surface.
    if (isAgentMemoryPath(node.path)) continue;
    const parts = node.path.split("/");
    let current = root;
    let currentPath = "";
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      const isLast = i === parts.length - 1;
      const isDir = isLast ? Boolean(node.isDir) : true;
      if (!current.children.has(part)) {
        current.children.set(part, {
          name: part,
          path: currentPath,
          isDir,
          children: new Map(),
        });
      } else if (isLast && node.isDir) {
        current.children.get(part).isDir = true;
      }
      current = current.children.get(part);
    }
  }
  return root;
}

function focusProject(name, { expand = true } = {}) {
  if (expand) {
    expandedProjects = new Set([name]);
  }
}

function refreshExplorerTree() {
  projectTreeCache = {};
  void loadApps(currentProject);
}

function collapseExplorerFolders() {
  expandedProjects = new Set(currentProject ? [currentProject] : []);
  collapsedFolders = new Set();
  for (const [project, tree] of Object.entries(projectTreeCache)) {
    for (const node of tree) {
      if (node.isDir && node.path !== ".") {
        const folderKey = `${project}:${node.path}`;
        collapsedFolders.add(folderKey);
        seenFolders.add(folderKey);
      }
    }
  }
  renderExplorer({ preserveScroll: true });
}

function appendProjectRow(container, project, isActive, isExpanded) {
  const row = document.createElement("div");
  const highlightProject =
    isActive &&
    (explorerSelection?.kind === "project" ||
      (!explorerSelection && !currentFilePath && !currentActiveFolderPath));
  row.className = `tree-item project-root${highlightProject ? " selected" : ""}`;
  row.style.setProperty("--depth", "0");
  row.innerHTML = `
    <button class="tree-twistie" type="button" aria-label="Toggle project">
      <span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span>
    </button>
    <img class="tree-icon-img" src="${fileIconSrc(project.name, true, isExpanded, true)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_folder.svg'" />
    <span class="tree-name">${escapeHTML(project.name)}</span>
    ${project.external ? `<span class="tree-local-badge" title="${escapeHTML(project.localPath || "Opened from your computer")}">local</span>` : ""}
    <span class="tree-badge">${project.fileCount}</span>
    <div class="tree-actions explorer-root-actions">
      <button class="tree-action-btn new-file-btn" type="button" title="New File..." aria-label="New File">
        <span class="codicon codicon-new-file"></span>
      </button>
      <button class="tree-action-btn new-folder-btn" type="button" title="New Folder..." aria-label="New Folder">
        <span class="codicon codicon-new-folder"></span>
      </button>
      <button class="tree-action-btn refresh-btn" type="button" title="Refresh Explorer" aria-label="Refresh Explorer">
        <span class="codicon codicon-refresh"></span>
      </button>
      <button class="tree-action-btn collapse-btn" type="button" title="Collapse Folders in Explorer" aria-label="Collapse Folders in Explorer">
        <span class="codicon codicon-collapse-all"></span>
      </button>
    </div>
  `;

  row.querySelector(".tree-twistie").addEventListener("click", async (event) => {
    event.stopPropagation();
    if (expandedProjects.has(project.name)) {
      expandedProjects.delete(project.name);
      await renderExplorer({ preserveScroll: true });
      return;
    }
    focusProject(project.name);
    await selectProjectByName(project.name, true);
  });

  row.addEventListener("click", async () => {
    focusProject(project.name);
    await selectProjectByName(project.name, true);
  });

  row.querySelector(".new-file-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    void promptNewFile();
  });

  row.querySelector(".new-folder-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    void promptNewFolder();
  });

  row.querySelector(".refresh-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    refreshExplorerTree();
  });

  row.querySelector(".collapse-btn")?.addEventListener("click", (event) => {
    event.stopPropagation();
    collapseExplorerFolders();
  });


  row.addEventListener("contextmenu", (event) => {
    event.preventDefault();
    event.stopPropagation();
    showExplorerContextMenu(event, { path: "" }, project.name, true);
  });

  container.appendChild(row);
}

function matchesFilter(name, filter) {
  if (!filter) return true;
  return name.toLowerCase().includes(filter);
}

function renderTreeNode(node, depth, container, projectName, filter) {
  if (inlineCreateState && inlineCreateState.parentPath === node.path) {
    const isDir = inlineCreateState.type === "folder";
    const row = document.createElement("div");
    row.className = `tree-item inline-create-item${isDir ? " folder-item" : " file-item"}`;
    row.style.setProperty("--depth", String(depth));
    
    const iconSrc = fileIconSrc(isDir ? "folder" : "file", isDir, false);
    
    row.innerHTML = `
      ${isDir ? `<button class="tree-twistie hidden" type="button"><span class="codicon codicon-chevron-right"></span></button>` : `<span class="tree-twistie hidden"></span>`}
      <img class="tree-icon-img" src="${iconSrc}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/${isDir ? "default_folder.svg" : "default_file.svg"}'" />
      <input type="text" class="inline-create-input" placeholder="${isDir ? "Folder name" : "File name"}" />
    `;
    
    const input = row.querySelector(".inline-create-input");
    
    const commit = async () => {
      const name = input.value.trim();
      if (!name) {
        cancel();
        return;
      }
      
      const fullPath = inlineCreateState.parentPath ? `${inlineCreateState.parentPath}/${name}` : name;
      const normalizedPath = normalizeRelativeProjectPath(fullPath);
      
      if (!normalizedPath) {
        cancel();
        return;
      }
      
      inlineCreateState = null;
      
      if (isDir) {
        try {
          const res = await fetch("/api/project/mkdir", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              sessionId: currentSessionId,
              project: currentProject,
              path: normalizedPath,
            }),
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || "Could not create folder");

          await syncProjectListCounts();
          await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true, expandPath: normalizedPath });
          showToast(`Created folder ${normalizedPath}`, "success", { duration: 2000 });
        } catch (error) {
          showToast(error.message, "error");
        }
      } else {
        try {
          const res = await fetch("/api/project/file", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              sessionId: currentSessionId,
              project: currentProject,
              path: normalizedPath,
              content: "",
            }),
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || "Could not create file");

          await syncProjectListCounts();
          await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true, expandPath: normalizedPath });
          await openFile(normalizedPath, true, { source: "created_file" });
          showToast(`Created ${normalizedPath}`, "success", { duration: 2000 });
        } catch (error) {
          showToast(error.message, "error");
        }
      }
    };
    
    const cancel = () => {
      inlineCreateState = null;
      renderExplorer({ preserveScroll: true });
    };
    
    input.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        commit();
      } else if (event.key === "Escape") {
        event.preventDefault();
        cancel();
      }
    });
    
    input.addEventListener("blur", () => {
      setTimeout(() => {
        if (inlineCreateState) {
          commit();
        }
      }, 150);
    });
    
    container.appendChild(row);
    
    setTimeout(() => {
      input.focus();
      input.select();
    }, 50);
  }

  const entries = [...node.children.values()].sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
    return a.name.localeCompare(b.name);
  });

  for (const entry of entries) {
    const isDir = entry.isDir;
    const folderKey = `${projectName}:${entry.path}`;
    const isExpanded = isDir && !collapsedFolders.has(folderKey);
    const isSelected = (() => {
      if (projectName !== currentProject) return false;
      if (explorerSelection?.kind === "folder") {
        return isDir && entry.path === explorerSelection.path;
      }
      if (explorerSelection?.kind === "file") {
        return !isDir && entry.path === explorerSelection.path;
      }
      if (explorerSelection?.kind === "project") return false;
      if (currentFilePath) {
        return !isDir && entry.path === currentFilePath;
      }
      return isDir && entry.path === currentActiveFolderPath;
    })();

    if (!isDir && filter && !matchesFilter(entry.name, filter) && !matchesFilter(entry.path, filter)) {
      continue;
    }

    if (isDir && filter) {
      const hasMatch = hasMatchingDescendant(entry, filter);
      if (!hasMatch) continue;
    }

    const row = document.createElement("div");
    row.className = `tree-item${isDir ? " folder-item" : " file-item"}${isSelected ? " selected" : ""}`;
    row.style.setProperty("--depth", String(depth));
    row.dataset.project = projectName;
    row.dataset.path = entry.path;

    const state = !isDir ? fileStates[`${projectName}/${entry.path}`] : null;
    const stateBadge = state ? `<span class="tree-status-badge status-${state.toLowerCase()}">${state}</span>` : "";
    // Folders carry a dot when something beneath them changed, so collapsing a
    // branch never hides the fact that it holds edits.
    const folderDot =
      isDir && dirtyFolderPaths.has(`${projectName}/${entry.path}`)
        ? `<span class="tree-folder-dot" title="Contains changed files"></span>`
        : "";

    const isBeingRenamed = inlineRenameState && inlineRenameState.project === projectName && inlineRenameState.path === entry.path;

    if (isBeingRenamed) {
      row.innerHTML = `
        ${isDir ? `<button class="tree-twistie" type="button"><span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span></button>` : `<span class="tree-twistie hidden"></span>`}
        <img class="tree-icon-img" src="${fileIconSrc(entry.name, isDir, isExpanded)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_file.svg'" />
        <input type="text" class="inline-rename-input" value="${escapeHTML(entry.name)}" style="
          background: var(--bg-editor, #1e1e1e);
          color: var(--fg-default, #cccccc);
          border: 1px solid var(--border-accent, #555);
          border-radius: 4px;
          padding: 2px 6px;
          font-family: inherit;
          font-size: 13px;
          outline: none;
          width: calc(100% - 32px);
          margin-left: 4px;
        " />
      `;

      const input = row.querySelector(".inline-rename-input");
      
      const commit = async () => {
        const newName = input.value.trim();
        if (!newName || newName === entry.name) {
          cancel();
          return;
        }
        
        inlineRenameState = null;
        try {
          const res = await fetch('/api/project/file/rename', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ sessionId: currentSessionId, project: projectName, path: entry.path, newName })
          });
          const data = await res.json();
          if (!res.ok) throw new Error(data.error || 'Rename failed');
          const lastSlash = entry.path.lastIndexOf('/');
          let newPath = '';
          if (lastSlash >= 0) {
            newPath = entry.path.substring(0, lastSlash) + '/' + newName;
          } else {
            newPath = newName;
          }

          let tabsChanged = false;
          
          if (isDir) {
            const prefix = entry.path + '/';
            const newPrefix = newPath + '/';
            
            for (let i = 0; i < openTabs.length; i++) {
              if (openTabs[i].startsWith(prefix)) {
                openTabs[i] = newPrefix + openTabs[i].substring(prefix.length);
                tabsChanged = true;
              }
            }
            if (currentFilePath && currentFilePath.startsWith(prefix)) {
              currentFilePath = newPrefix + currentFilePath.substring(prefix.length);
              tabsChanged = true;
            }
          } else {
            const tabIndex = openTabs.indexOf(entry.path);
            if (tabIndex !== -1) {
              openTabs[tabIndex] = newPath;
              tabsChanged = true;
            }
            if (currentFilePath === entry.path) {
              currentFilePath = newPath;
              tabsChanged = true;
            }
          }
          
          if (tabsChanged) {
            renderTabs();
          }
          await refreshProjectTreeInExplorer(projectName, { preserveScroll: true, expandPath: newPath });
        } catch(e) {
          showToast(e.message, 'error');
          await refreshProjectTreeInExplorer(projectName, { preserveScroll: true });
        }
      };
      
      const cancel = () => {
        inlineRenameState = null;
        renderExplorer({ preserveScroll: true });
      };
      
      input.addEventListener("keydown", (event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          commit();
        } else if (event.key === "Escape") {
          event.preventDefault();
          cancel();
        }
      });
      
      input.addEventListener("blur", () => {
        setTimeout(() => {
          if (inlineRenameState) {
            commit();
          }
        }, 150);
      });

      container.appendChild(row);

      setTimeout(() => {
        input.focus();
        const dotIndex = entry.name.lastIndexOf('.');
        if (dotIndex > 0) {
          input.setSelectionRange(0, dotIndex);
        } else {
          input.select();
        }
      }, 50);

      if (isDir && isExpanded) {
        renderTreeNode(entry, depth + 1, container, projectName, filter);
      }
      
      continue;
    }

    row.innerHTML = `
      ${isDir ? `<button class="tree-twistie" type="button"><span class="codicon codicon-chevron-${isExpanded ? "down" : "right"}"></span></button>` : `<span class="tree-twistie hidden"></span>`}
      <img class="tree-icon-img" src="${fileIconSrc(entry.name, isDir, isExpanded)}" alt="" width="16" height="16" decoding="async" onerror="this.onerror=null;this.src='${ICON_BASE}/default_file.svg'" />
      <span class="tree-name">${escapeHTML(entry.name)}</span>
      ${stateBadge}${folderDot}
    `;

    if (isDir) {
      row.querySelector(".tree-twistie").addEventListener("click", (event) => {
        event.stopPropagation();
        if (collapsedFolders.has(folderKey)) {
          collapsedFolders.delete(folderKey);
        } else {
          collapsedFolders.add(folderKey);
        }
        renderExplorer({ preserveScroll: true });
      });

      row.addEventListener("click", () => {
        setExplorerSelection("folder", entry.path);
        if (collapsedFolders.has(folderKey)) {
          collapsedFolders.delete(folderKey);
        } else {
          collapsedFolders.add(folderKey);
        }
        renderExplorer({ preserveScroll: true });
      });
    } else {
      row.addEventListener("click", async () => {
        setExplorerSelection("file", entry.path);
        if (currentProject !== projectName) {
          await selectProjectByName(projectName, false);
        }

        const opened = await openFile(entry.path, false, { source: "explorer" });
        if (opened) {
          setEditorView("editor");
        } else {
          updateExplorerSelection();
        }
      });
    }

    row.addEventListener("contextmenu", (event) => {
      event.preventDefault();
      event.stopPropagation();
      showExplorerContextMenu(event, entry, projectName, isDir);
    });

    container.appendChild(row);

    if (isDir && isExpanded) {
      renderTreeNode(entry, depth + 1, container, projectName, filter);
    }
  }
}

function hasMatchingDescendant(node, filter) {
  for (const child of node.children.values()) {
    if (child.isDir) {
      if (hasMatchingDescendant(child, filter)) return true;
    } else if (matchesFilter(child.name, filter) || matchesFilter(child.path, filter)) {
      return true;
    }
  }
  return false;
}

async function selectProjectByName(name, reloadTree = true, forceSwitch = false, options = {}) {
  const { skipAgentSwitch = false } = options;
  const switching = forceSwitch || currentProject !== name;
  if (switching) {
    await flushAutosave();
    if (currentProject) {
      void stopDevPreview(currentSessionId, currentProject);
    }
    currentFilePath = null;
    currentActiveFolderPath = "";
    currentFileContent = "";
    isDirty = false;
    collapsedFolders = new Set();
    seenFolders = new Set();
    openTabs = [];
    els.codeEditor.value = "";
    currentFileViewMode = "text";
    clearFilePreviewMedia();
    els.filePreviewArea?.classList.add("hidden");
    els.editorEmpty.classList.remove("hidden");
    els.editorArea.classList.add("hidden");
    els.previewFrame.classList.add("hidden");
    els.viewTabs.classList.add("hidden");
    els.tabBar.classList.add("hidden");
    els.tabBar.innerHTML = "";
    setOpenFileLabel("");
    setDirty(false);
  }

  currentProject = name;
  window.Start?.setProjectLabel?.(name);
  if (name) {
    localStorage.setItem(storage.activeProject, name);
  } else {
    localStorage.removeItem(storage.activeProject);
  }

  if (switching && !skipAgentSwitch) {
    const currentAgent = agentThreads.find((item) => item.id === currentAgentId);
    const isEmpty = currentAgent && isPlaceholderSessionTitle(currentAgent.title) && !els.messages.querySelector(".chat-turn");
    
    if (isEmpty) {
      // Reuse the current empty agent for the new project
      upsertLocalAgent({
        id: currentAgentId,
        title: currentAgent.title,
        project: name || "",
        updatedAt: currentAgent.updatedAt || new Date().toISOString(),
      });
    } else if (name) {
      const projectAgent = agentThreads.find((item) => item.project === name);
      if (projectAgent && projectAgent.id !== currentAgentId) {
        await switchAgent(projectAgent.id);
      } else if (!projectAgent) {
        // Look for any existing empty agent to reuse before creating a new one
        const reuseAgent = agentThreads.find(a => a.id !== currentAgentId && isPlaceholderSessionTitle(a.title));
        if (reuseAgent) {
          upsertLocalAgent({ ...reuseAgent, project: name });
          await switchAgent(reuseAgent.id);
        } else {
          await createNewAgent(true);
        }
      }
    } else {
      await createNewAgent(true);
    }
  }

  focusProject(name);
  setProjectPill(name);
  if (reloadTree) {
    await loadProjectTree(name);
  } else {
    await renderExplorer();
  }

  void refreshActivePlan();
  void refreshMemory();
  window.FileHistory?.onProjectChange?.(name);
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

async function loadProjectTree(projectName) {
  try {
    const tree = await ensureProjectTree(projectName);
    await renderExplorer();

    const files = tree.filter((node) => !node.isDir && node.path !== "." && !isAgentMemoryPath(node.path));
    const preferred = files.find((f) => f.path.endsWith("index.html")) || files[0];
    if (preferred && !currentFilePath) {
      void openFile(preferred.path, true);
    }
  } catch (error) {
    console.error(error);
    markServerUnreachable();
    renderExplorerError(error.message || "Could not load project files", () => loadProjectTree(projectName));
  }
}

function buildPathTree(paths) {
  const root = { name: "", children: new Map(), isDir: true, path: "" };
  for (const fullPath of paths) {
    const parts = fullPath.split("/");
    let node = root;
    let currentPath = "";
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      currentPath = currentPath ? `${currentPath}/${part}` : part;
      const isFile = i === parts.length - 1;
      if (!node.children.has(part)) {
        node.children.set(part, {
          name: part,
          path: currentPath,
          isDir: !isFile,
          children: new Map(),
        });
      }
      node = node.children.get(part);
    }
  }
  return root;
}

function setOpenFileLabel(relativePath) {
  if (!els.openFileLabel) return;
  if (!relativePath) {
    els.openFileLabel.textContent = "Select a file";
    els.openFileLabel.title = "Select a file";
    syncOpenFileIcon();
    return;
  }
  const full = currentProject ? `${currentProject} / ${relativePath}` : relativePath;
  els.openFileLabel.textContent = relativePath;
  els.openFileLabel.title = full;
  syncOpenFileIcon();
}

function syncOpenFileIcon() {
  const icon = els.openFileIcon;
  if (!icon) return;
  const panelIcons = {
    problems: "codicon-warning",
    output: "codicon-output",
    debug: "codicon-debug-console",
    terminal: "codicon-terminal",
    ports: "codicon-plug",
    memory: "codicon-book",
    usage: "codicon-graph",
  };
  let kind = "codicon-file";
  if (editorView === "plan") kind = "codicon-checklist";
  else if (editorView === "preview") kind = "codicon-open-preview";
  else if (editorView === "terminal") kind = panelIcons[activePanelTab] || "codicon-terminal";
  icon.className = `codicon ${kind}`;
}

function displayFileInEditor(relativePath, content) {
  currentFilePath = relativePath;
  setExplorerSelection("file", relativePath);
  currentFileContent = content;
  currentFileViewMode = "text";
  els.codeEditor.value = content;
  setOpenFileLabel(relativePath);
  els.editorEmpty.classList.add("hidden");
  addOrActivateTab(relativePath);
  setDirty(false);
  updateLineNumbers();
  updateSyntaxHighlight();
  updatePreviewAvailability();
  window.SpinDiff?.onFileChanged();
  updateEditorPanels();
  requestAnimationFrame(syncEditorLayers);
}

function fileExtension(path) {
  const base = String(path || "").split("/").pop() || "";
  const dot = base.lastIndexOf(".");
  if (dot <= 0) return "";
  return base.slice(dot + 1).toLowerCase();
}

const FILE_PREVIEW_KINDS = {
  image: new Set(["png", "jpg", "jpeg", "gif", "webp", "svg", "ico", "bmp", "avif"]),
  video: new Set(["mp4", "webm", "ogv", "mov"]),
  audio: new Set(["mp3", "wav", "ogg", "aac", "m4a", "flac"]),
  pdf: new Set(["pdf"]),
};

const TEXT_FILE_EXTENSIONS = new Set([
  "txt", "md", "markdown", "html", "htm", "css", "js", "mjs", "jsx", "ts", "tsx",
  "json", "xml", "yaml", "yml", "go", "py", "rb", "rs", "java", "c", "cpp", "h",
  "hpp", "cs", "php", "sql", "sh", "bash", "bat", "ps1", "env", "toml", "ini",
  "cfg", "conf", "log", "csv", "vue", "svelte", "scss", "sass", "less", "graphql",
  "lua", "swift", "kt", "r", "pl", "ex", "exs", "erl", "clj", "fs", "fsx", "dart",
  "zig", "v", "mod", "sum", "lock", "gitignore", "dockerignore", "editorconfig",
  "example", "sample", "template", "tpl", "local", "properties", "prettierrc",
  "eslintrc", "npmrc", "nvmrc", "tf", "hcl", "proto", "gradle", "cmake", "mk",
]);

const TEXT_FILE_BASENAMES = new Set([
  "dockerfile", "makefile", "license", "readme", "changelog", "procfile", "gemfile",
]);

// Extensions that are never text, so the editor shows the download card
// without asking the server.
const BINARY_FILE_EXTENSIONS = new Set([
  "zip", "gz", "tgz", "tar", "bz2", "xz", "7z", "rar", "jar", "war", "exe", "dll",
  "so", "dylib", "a", "o", "obj", "class", "pyc", "wasm", "bin", "dat", "db",
  "sqlite", "sqlite3", "dmg", "iso", "pkg", "deb", "rpm", "apk", "ipa", "woff",
  "woff2", "ttf", "otf", "eot", "psd", "ai", "sketch", "fig", "xls", "xlsx", "doc",
  "docx", "ppt", "pptx", "odt", "ods", "heic", "tif", "tiff", "mkv", "avi", "wmv",
]);

// Files with an extension we don't recognise that the server found to be text
// ("project/path"), so they open in the editor and save like any other.
const sniffedTextFiles = new Set();

/**
 * How the editor shows a file: "text", a preview kind, "binary" (a download
 * card), or "unknown" when only the file's content can tell (openFile asks the
 * server, which reports binary files).
 */
function getFileViewMode(path) {
  const ext = fileExtension(path);
  if (FILE_PREVIEW_KINDS.image.has(ext)) return "image";
  if (FILE_PREVIEW_KINDS.video.has(ext)) return "video";
  if (FILE_PREVIEW_KINDS.audio.has(ext)) return "audio";
  if (FILE_PREVIEW_KINDS.pdf.has(ext)) return "pdf";

  const base = String(path || "").split("/").pop()?.toLowerCase() || "";
  if (TEXT_FILE_BASENAMES.has(base) || TEXT_FILE_EXTENSIONS.has(ext)) {
    return "text";
  }
  if (!ext) return "text";
  if (currentProject && sniffedTextFiles.has(`${currentProject}/${path}`)) return "text";
  if (BINARY_FILE_EXTENSIONS.has(ext)) return "binary";
  return "unknown";
}

function isEditableTextFile(path) {
  return getFileViewMode(path) === "text";
}

function getRawFileUrl(project, path) {
  return `/api/project/raw?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}&path=${encodeURIComponent(path)}`;
}

function clearFilePreviewMedia() {
  if (els.filePreviewImage) {
    els.filePreviewImage.removeAttribute("src");
    els.filePreviewImage.classList.add("hidden");
  }
  if (els.filePreviewVideo) {
    els.filePreviewVideo.pause();
    els.filePreviewVideo.removeAttribute("src");
    els.filePreviewVideo.load();
    els.filePreviewVideo.classList.add("hidden");
  }
  if (els.filePreviewAudio) {
    els.filePreviewAudio.pause();
    els.filePreviewAudio.removeAttribute("src");
    els.filePreviewAudio.load();
    els.filePreviewAudio.classList.add("hidden");
  }
  if (els.filePreviewPdf) {
    els.filePreviewPdf.removeAttribute("src");
    els.filePreviewPdf.classList.add("hidden");
  }
  els.filePreviewFallback?.classList.add("hidden");
}

function displayFilePreview(relativePath, viewMode = getFileViewMode(relativePath)) {
  currentFilePath = relativePath;
  setExplorerSelection("file", relativePath);
  currentFileContent = "";
  currentFileViewMode = viewMode;
  els.codeEditor.value = "";
  setOpenFileLabel(relativePath);
  els.editorEmpty.classList.add("hidden");
  addOrActivateTab(relativePath);
  setDirty(false);

  clearFilePreviewMedia();

  const url = getRawFileUrl(currentProject, relativePath);
  const cacheBust = `${url}&_=${Date.now()}`;

  switch (viewMode) {
    case "image":
      if (els.filePreviewImage) {
        els.filePreviewImage.src = cacheBust;
        els.filePreviewImage.alt = relativePath.split("/").pop() || relativePath;
        els.filePreviewImage.classList.remove("hidden");
      }
      break;
    case "video":
      if (els.filePreviewVideo) {
        els.filePreviewVideo.src = cacheBust;
        els.filePreviewVideo.classList.remove("hidden");
      }
      break;
    case "audio":
      if (els.filePreviewAudio) {
        els.filePreviewAudio.src = cacheBust;
        els.filePreviewAudio.classList.remove("hidden");
      }
      break;
    case "pdf":
      if (els.filePreviewPdf) {
        els.filePreviewPdf.src = cacheBust;
        els.filePreviewPdf.classList.remove("hidden");
      }
      break;
    default:
      if (els.filePreviewFallback) {
        const fileName = relativePath.split("/").pop() || relativePath;
        if (els.filePreviewFallbackTitle) {
          els.filePreviewFallbackTitle.textContent = fileName;
        }
        if (els.filePreviewFallbackMessage) {
          els.filePreviewFallbackMessage.textContent =
            "This file can't be edited in the text editor. Open or download it instead.";
        }
        if (els.filePreviewOpenButton) {
          els.filePreviewOpenButton.onclick = () => {
            window.open(url, "_blank", "noopener,noreferrer");
          };
        }
        if (els.filePreviewDownloadLink) {
          els.filePreviewDownloadLink.href = url;
          els.filePreviewDownloadLink.download = fileName;
        }
        els.filePreviewFallback.classList.remove("hidden");
      }
      break;
  }

  updatePreviewAvailability();
  updateEditorPanels();
  updateSaveButtonState();
}

function updateEditorPanels() {
  const isLegacyTerminalTab = Boolean(currentFilePath && currentFilePath.startsWith("terminal://"));
  const isTerminal = editorView === "terminal" || isLegacyTerminalTab;
  const hasFile = Boolean(currentProject && currentFilePath) && !isLegacyTerminalTab;
  const inAppPreview = editorView === "preview" && Boolean(currentProject);
  const inPlan = editorView === "plan" && Boolean(activePlanContent || pendingPlanApproval?.content);
  const showText = hasFile && editorView === "editor" && currentFileViewMode === "text";
  const showDiff = showText && Boolean(window.SpinDiff?.isOpen?.());
  const showFilePreview = hasFile && editorView === "editor" && currentFileViewMode !== "text";

  els.planWorkspaceView?.classList.toggle("hidden", !inPlan);
  els.editorArea?.classList.toggle("hidden", !showText || showDiff);
  document.getElementById("editorDiffArea")?.classList.toggle("hidden", !showDiff);
  els.filePreviewArea?.classList.toggle("hidden", !showFilePreview);
  window.SpinDiff?.syncButton?.();
  els.terminalContainerView?.classList.toggle("hidden", !isTerminal);
  if (isTerminal) {
    void refreshMemory();
    void refreshUsage();
  }

  if (inPlan || isTerminal) {
    hidePreviewLoading();
    hidePreviewError();
  }

  const showEmpty = !hasFile && !isTerminal && !inPlan && !inAppPreview;
  if (showEmpty) {
    els.editorEmpty?.classList.remove("hidden");
  } else {
    els.editorEmpty?.classList.add("hidden");
  }

  if (!inAppPreview) {
    els.previewFrame?.classList.add("hidden");
    hidePreviewError();
  }
}

function splitWorkspacePath(workspacePath) {
  const clean = String(workspacePath || "")
    .replace(/\\/g, "/")
    .replace(/^\.\//, "")
    .trim();
  if (!clean || clean === "file") return null;

  const isKnownProject = (name) =>
    Boolean(name) &&
    (name === currentProject || (Array.isArray(projects) && projects.some((p) => p.name === name)));

  const idx = clean.indexOf("/");
  // Project-scoped short path from the agent (e.g. "index.html").
  if (idx <= 0) {
    if (!currentProject) return null;
    return { project: currentProject, filePath: clean };
  }

  const first = clean.slice(0, idx);
  const rest = clean.slice(idx + 1);

  if (isKnownProject(first)) {
    return { project: first, filePath: rest };
  }

  // Paths like ".spinui/design.md" or "src/app.js" are relative to the open
  // project — never treat hidden folders (or unknown first segments) as project names.
  if (currentProject) {
    return { project: currentProject, filePath: clean };
  }

  if (first.startsWith(".")) return null;
  return { project: first, filePath: rest };
}

function isIndexPath(filePath) {
  return filePath === "index.html" || filePath === "index.htm" || filePath.endsWith("/index.html") || filePath.endsWith("/index.htm");
}

function isPreviewAffectingPath(filePath) {
  if (!filePath) return false;
  const lower = filePath.toLowerCase();
  return (
    isIndexPath(filePath) ||
    lower.endsWith(".html") ||
    lower.endsWith(".htm") ||
    lower.endsWith(".css") ||
    lower.endsWith(".scss") ||
    lower.endsWith(".sass") ||
    lower.endsWith(".less") ||
    lower.endsWith(".js") ||
    lower.endsWith(".mjs") ||
    lower.endsWith(".cjs") ||
    lower.endsWith(".jsx") ||
    lower.endsWith(".ts") ||
    lower.endsWith(".tsx") ||
    lower.endsWith(".vue") ||
    lower.endsWith(".svelte") ||
    lower.endsWith(".json")
  );
}

async function maybeRefreshPreview(project, filePath) {
  if (currentProject !== project || editorView !== "preview") return;
  if (!isPreviewAffectingPath(filePath)) return;
  // Live preview servers (Vite/Next/Express) already hot-reload; just nudge the iframe.
  if (devPreviewUrl) {
    loadPreviewFrame(devPreviewUrl);
    return;
  }
  await refreshPreview({ source: "auto" });
}

function workspacePathFor(project, filePath) {
  return `${project}/${filePath}`;
}

function markFileState(workspacePath, change) {
  if (!workspacePath) return;
  if (change === "deleted") {
    fileStates[workspacePath] = "D";
    return;
  }
  if (change === "modified" || change === "appended") {
    fileStates[workspacePath] = "M";
    return;
  }
  if (change === "created" && fileStates[workspacePath] !== "M") {
    fileStates[workspacePath] = "U";
  }
  
  // The optimistic state above is a placeholder; git is the authority on
  // whether a file reads as new, modified or deleted.
  void refreshGitFileStatus();
  // Immediately refresh explorer tree to load newly created/deleted files
  if (change === "created" || change === "deleted") {
    window.explorerNeedsRefresh = true;
  }
}

/**
 * Workspace paths of folders holding a changed file somewhere beneath them.
 *
 * Keyed the same way as fileStates ("project/rel/path"), so a folder row can
 * check membership directly. Rebuilt whenever fileStates changes — it is a walk
 * over the changed files only, not the tree.
 */
let dirtyFolderPaths = new Set();

function recomputeDirtyFolders() {
  dirtyFolderPaths = new Set();
  for (const [key, state] of Object.entries(fileStates)) {
    if (!state) continue;
    const parts = key.split("/");
    // Walk up from the file's own folder to the project root, marking each
    // ancestor so the change stays visible however deeply the tree is collapsed.
    for (let i = parts.length - 1; i > 1; i--) {
      dirtyFolderPaths.add(parts.slice(0, i).join("/"));
    }
  }
}

/** Sync folder dots against the current fileStates without a full re-render. */
function updateExplorerFolderDots() {
  if (!els.explorerTree) return;
  recomputeDirtyFolders();
  els.explorerTree.querySelectorAll(".tree-item.folder-item").forEach((row) => {
    const key = `${row.dataset.project}/${row.dataset.path}`;
    const shouldShow = dirtyFolderPaths.has(key);
    const dot = row.querySelector(".tree-folder-dot");
    if (shouldShow && !dot) {
      const marker = document.createElement("span");
      marker.className = "tree-folder-dot";
      marker.title = "Contains changed files";
      row.appendChild(marker);
    } else if (!shouldShow && dot) {
      dot.remove();
    }
  });
}

function updateExplorerFileBadge(projectName, filePath) {
  const key = workspacePathFor(projectName, filePath);
  const state = fileStates[key];
  if (!els.explorerTree) return;

  const row = els.explorerTree.querySelector(
    `.tree-item.file-item[data-project="${CSS.escape(projectName)}"][data-path="${CSS.escape(filePath)}"]`
  );

  // The file's own row may be scrolled out of an unexpanded branch, but its
  // ancestors still have to pick the change up.
  if (row) {
    let badge = row.querySelector(".tree-status-badge");
    if (!state) {
      badge?.remove();
    } else {
      if (!badge) {
        badge = document.createElement("span");
        row.appendChild(badge);
      }
      badge.className = `tree-status-badge status-${state.toLowerCase()}`;
      badge.textContent = state;
    }
  }

  updateExplorerFolderDots();
}

async function liveSyncProjectFiles(workspacePath, change, newContent = "") {
  // Internal agent memory must not steal the active project (".spinui/..." used
  // to parse as a project name and blank the explorer).
  if (isAgentMemoryPath(workspacePath)) return;

  const parsed = splitWorkspacePath(workspacePath);
  if (!parsed) return;

  const { project, filePath } = parsed;
  if (!project) return;

  markFileState(workspacePathFor(project, filePath), change);

  if (change === "deleted") {
    if (currentProject === project) {
      for (const tab of [...openTabs]) {
        if (tab === filePath || tab.startsWith(`${filePath}/`)) {
          await closeTab(tab);
        }
      }
    }
    delete projectTreeCache[project];
    await loadApps(currentProject || project);
    return;
  }

  if (currentProject !== project) {
    currentProject = project;
    localStorage.setItem(storage.activeProject, project);
    window.Start?.setProjectLabel?.(project);
  }
  expandedProjects.add(project);
  setProjectPill(project);
  updatePreviewAvailability();
  void refreshGitFileStatus();

  expandExplorerPath(project, filePath);
  await syncProjectListCounts();
  await refreshProjectTreeInExplorer(project, { preserveScroll: true, expandPath: filePath });

  const truncated = typeof newContent === "string" && newContent.endsWith("... (truncated)");
  const refreshOpenFile = currentProject === project && currentFilePath === filePath;

  if (refreshOpenFile) {
    if (newContent && !truncated && isEditableTextFile(filePath)) {
      displayFileInEditor(filePath, newContent);
    } else {
      await openFile(filePath, true);
    }
    await maybeRefreshPreview(project, filePath);
    return;
  }

  if (isIndexPath(filePath)) {
    if (newContent && !truncated) {
      displayFileInEditor(filePath, newContent);
    } else {
      await openFile(filePath, true);
    }
    setEditorView("preview", { previewSource: "auto" });
    return;
  }

  await maybeRefreshPreview(project, filePath);
}

async function openFileFromWorkspacePath(workspacePath) {
  const parsed = splitWorkspacePath(workspacePath);
  if (!parsed) return;
  const { project, filePath } = parsed;
  if (currentProject !== project) {
    currentProject = project;
    expandedProjects.add(project);
    setProjectPill(project);
    delete projectTreeCache[project];
    await refreshProjectTreeInExplorer(project, { preserveScroll: true });
  }
  setEditorView("editor");
  await openFile(filePath, true, { source: "activity_feed" });
}

async function openFile(path, force = false, { silent = false, source = "system" } = {}) {
  // Save the open file's edits before replacing it. A forced reload of the same
  // file (the agent just changed it) keeps the agent's version instead.
  if (isDirty && !(force && path === currentFilePath)) {
    const saved = await flushAutosave();
    if (!saved && !force && !(await confirmUnsavedChanges(currentFilePath))) {
      return false;
    }
  }

  if (path && path.startsWith("terminal://")) {
    openTerminalView();
    updateExplorerSelection();
    return true;
  }

  const viewMode = getFileViewMode(path);
  if (viewMode !== "text" && viewMode !== "unknown") {
    displayFilePreview(path, viewMode);
    if (source !== "system") {
    }
    updateExplorerSelection();
    return true;
  }

  try {
    const res = await fetch(
      `/api/project/file?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}&path=${encodeURIComponent(path)}&agent=${encodeURIComponent(currentAgentId)}`
    );
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Failed to open file");
    if (data.binary) {
      displayFilePreview(path, "binary");
      updateExplorerSelection();
      return true;
    }
    if (viewMode === "unknown") sniffedTextFiles.add(`${currentProject}/${path}`);

    displayFileInEditor(path, data.content || "");
    if (source !== "system") {
    }
    updateExplorerSelection();
    return true;
  } catch (error) {
    if (!silent) {
      addSystemNotice(error.message, "error");
    }
    return false;
  }
}

// toastMeta, toastContent, dismissToast, showToast, addSystemNotice, renderToastIcon  ->  extracted to /js/toast.js

// languageForPath, languageFromShebang, resolveHljsLanguage, ensureHljsLanguage,
// preloadCommonHljsLanguages  ->  extracted to /js/markdown.js

function renderPlainHighlight(code) {
  if (!els.codeHighlight) return;
  els.codeHighlight.textContent = code.endsWith("\n") ? code : `${code}\n`;
}

function applyHighlightedCode(code, lang) {
  if (!els.codeHighlight) return;
  try {
    if (window.hljs && lang) {
      els.codeHighlight.innerHTML =
        hljs.highlight(code, { language: lang, ignoreIllegals: true }).value + "\n";
    } else {
      renderPlainHighlight(code);
    }
  } catch {
    renderPlainHighlight(code);
  }
  syncEditorLayers();
}

function updateSyntaxHighlight() {
  if (!els.codeHighlight) return;
  const code = els.codeEditor?.value ?? "";
  const requested = languageForPath(currentFilePath || "", code);
  const token = ++syntaxHighlightToken;

  const immediate = resolveHljsLanguage(requested);
  if (immediate) {
    applyHighlightedCode(code, immediate);
    return;
  }
  if (!requested || requested === "plaintext" || !window.hljs) {
    renderPlainHighlight(code);
    syncEditorLayers();
    return;
  }

  // Show plain text immediately, then upgrade once the grammar loads.
  renderPlainHighlight(code);
  syncEditorLayers();
  void ensureHljsLanguage(requested).then((resolved) => {
    if (token !== syntaxHighlightToken) return;
    if (languageForPath(currentFilePath || "", els.codeEditor?.value ?? "") !== requested) return;
    if ((els.codeEditor?.value ?? "") !== code) return;
    applyHighlightedCode(code, resolved);
  });
}

function syncEditorLayers() {
  const ta = els.codeEditor;
  if (!ta) return;
  const pre = els.codeHighlight?.closest?.("pre.code-highlight") || els.codeHighlight?.parentElement;
  if (pre) {
    // Match the textarea content box (excludes its scrollbar) so glyphs line up.
    pre.style.transform = "";
    pre.style.width = `${ta.clientWidth}px`;
    pre.style.height = `${ta.clientHeight}px`;
    if (pre.scrollTop !== ta.scrollTop) pre.scrollTop = ta.scrollTop;
    if (pre.scrollLeft !== ta.scrollLeft) pre.scrollLeft = ta.scrollLeft;
  }
  if (els.lineNumbers && els.lineNumbers.scrollTop !== ta.scrollTop) {
    els.lineNumbers.scrollTop = ta.scrollTop;
  }
}

let editorSelectionState = null; // { start, end, text }
let editorCharWidthCache = 0;
let selectionUiRaf = 0;

function measureEditorCharWidth() {
  if (editorCharWidthCache) return editorCharWidthCache;
  const probe = document.createElement("span");
  probe.textContent = "MMMMMMMMMM";
  probe.style.cssText = "position:absolute;visibility:hidden;white-space:pre;font:400 13px/20px var(--font-mono),monospace";
  document.body.appendChild(probe);
  editorCharWidthCache = probe.getBoundingClientRect().width / 10 || 7.8;
  probe.remove();
  return editorCharWidthCache;
}

function getEditorSelection() {
  const ta = els.codeEditor;
  if (!ta) return null;
  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  if (start === end) return null;
  return {
    start,
    end,
    text: ta.value.slice(start, end),
  };
}

function lineColFromOffset(value, offset) {
  const before = String(value || "").slice(0, offset);
  const lines = before.split("\n");
  return { line: lines.length - 1, col: lines[lines.length - 1].length };
}

function hideEditorSelectionToolbar() {
  els.editorSelectionToolbar?.classList.add("hidden");
}

function hideEditorQuickEdit() {
  els.editorQuickEdit?.classList.add("hidden");
  if (els.editorQuickEditInput) els.editorQuickEditInput.value = "";
}

function positionEditorFloatingUi(anchorEnd = true) {
  const ta = els.codeEditor;
  const stack = ta?.closest(".editor-stack");
  if (!ta || !stack || !editorSelectionState) return { top: 12, left: 12 };

  const padding = 16;
  const lineHeight = 20;
  const ch = measureEditorCharWidth();
  const anchor = lineColFromOffset(ta.value, anchorEnd ? editorSelectionState.end : editorSelectionState.start);
  const top = padding + (anchor.line + 1) * lineHeight - ta.scrollTop + 6;
  const left = padding + anchor.col * ch - ta.scrollLeft;
  return {
    top: Math.max(8, Math.min(top, Math.max(8, ta.clientHeight - 52))),
    left: Math.max(8, Math.min(left, Math.max(8, ta.clientWidth - 300))),
  };
}

function showEditorSelectionToolbar() {
  const toolbar = els.editorSelectionToolbar;
  if (!toolbar || !editorSelectionState?.text?.trim()) {
    hideEditorSelectionToolbar();
    return;
  }
  if (!els.editorQuickEdit?.classList.contains("hidden")) return;

  const pos = positionEditorFloatingUi(true);
  toolbar.style.top = `${pos.top}px`;
  toolbar.style.left = `${pos.left}px`;
  toolbar.classList.remove("hidden");
}

function showEditorQuickEdit() {
  const panel = els.editorQuickEdit;
  if (!panel || !editorSelectionState?.text?.trim()) return;
  hideEditorSelectionToolbar();
  const pos = positionEditorFloatingUi(false);
  panel.style.top = `${Math.max(8, pos.top - 8)}px`;
  panel.style.left = `${Math.min(pos.left, Math.max(8, (els.codeEditor?.clientWidth || 400) - 420))}px`;
  panel.classList.remove("hidden");
  els.editorQuickEditInput?.focus();
}

function refreshEditorSelectionUi() {
  const sel = getEditorSelection();
  if (!sel || !String(sel.text).trim()) {
    editorSelectionState = null;
    hideEditorSelectionToolbar();
    if (document.activeElement !== els.editorQuickEditInput) {
      hideEditorQuickEdit();
    }
    return;
  }
  editorSelectionState = sel;
  if (els.editorQuickEdit && !els.editorQuickEdit.classList.contains("hidden")) {
    const pos = positionEditorFloatingUi(false);
    els.editorQuickEdit.style.top = `${Math.max(8, pos.top - 8)}px`;
    return;
  }
  showEditorSelectionToolbar();
}

function scheduleEditorSelectionUi() {
  if (selectionUiRaf) return;
  selectionUiRaf = requestAnimationFrame(() => {
    selectionUiRaf = 0;
    refreshEditorSelectionUi();
  });
}

function attachSelectionToChat({ path, text, startLine, endLine, language, source }) {
  const clipped = String(text || "").replace(/\n$/, "");
  if (!clipped.trim()) return false;
  const existing = attachedContext.findIndex(
    (item) =>
      item.type === "selection" &&
      item.path === path &&
      item.startLine === startLine &&
      item.endLine === endLine &&
      item.text === clipped
  );
  if (existing >= 0) {
    attachedContext.splice(existing, 1);
  }
  attachedContext.push({
    type: "selection",
    project: currentProject || "",
    path,
    startLine,
    endLine,
    text: clipped,
    language: language || "",
    source: source || "file",
  });
  renderImageChips();
  updateComposerSendState();
  setAgentPanelOpen(true);
  els.taskInput?.focus();
  showToast("Added selection to chat", "success", { duration: 1800 });
  return true;
}

function addEditorSelectionToChat() {
  const sel = editorSelectionState || getEditorSelection();
  if (!sel?.text?.trim()) return;
  const path = currentFilePath || "selection";
  const startMeta = lineColFromOffset(els.codeEditor.value, sel.start);
  const endMeta = lineColFromOffset(els.codeEditor.value, Math.max(sel.start, sel.end - 1));
  attachSelectionToChat({
    path,
    startLine: startMeta.line + 1,
    endLine: endMeta.line + 1,
    text: sel.text,
    language: languageForPath(path),
    source: "file",
  });
  hideEditorSelectionToolbar();
}

async function submitEditorQuickEdit() {
  const instruction = String(els.editorQuickEditInput?.value || "").trim();
  const sel = editorSelectionState || getEditorSelection();
  if (!instruction || !sel?.text?.trim()) return;
  if (!currentFilePath) {
    showToast("Open a file before quick-editing", "error");
    return;
  }
  if (isRunning) {
    showToast("Wait for the current agent run to finish", "error");
    return;
  }

  const startMeta = lineColFromOffset(els.codeEditor.value, sel.start);
  const endMeta = lineColFromOffset(els.codeEditor.value, Math.max(sel.start, sel.end - 1));
  const startLine = startMeta.line + 1;
  const endLine = endMeta.line + 1;
  const lang = languageForPath(currentFilePath);
  const fence = lang && lang !== "plaintext" ? lang : "";
  const prompt = `Edit the selected code in \`${currentFilePath}\` (lines ${startLine}-${endLine}).

Instruction: ${instruction}

Selected code:
\`\`\`${fence}
${sel.text.replace(/\n$/, "")}
\`\`\`

Apply the change directly in the file with your editing tools. Keep unrelated code unchanged.`;


  hideEditorQuickEdit();
  hideEditorSelectionToolbar();
  setAgentPanelOpen(true);
  await runTask(prompt);
}

function initEditorSelectionActions() {
  const ta = els.codeEditor;
  if (!ta) return;

  const onMaybeSelection = () => scheduleEditorSelectionUi();
  ta.addEventListener("select", onMaybeSelection);
  ta.addEventListener("keyup", onMaybeSelection);
  ta.addEventListener("mouseup", onMaybeSelection);
  ta.addEventListener("scroll", () => {
    if (editorSelectionState) scheduleEditorSelectionUi();
  });
  document.addEventListener("selectionchange", () => {
    if (document.activeElement === ta) scheduleEditorSelectionUi();
  });

  els.editorAddToChatBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    addEditorSelectionToChat();
  });
  els.editorQuickEditBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    showEditorQuickEdit();
  });
  els.editorSelectionToolbar?.addEventListener("mousedown", (event) => {
    // Keep the textarea selection while clicking toolbar actions.
    event.preventDefault();
  });
  els.editorQuickEditClose?.addEventListener("click", () => hideEditorQuickEdit());
  els.editorQuickEditSend?.addEventListener("click", () => void submitEditorQuickEdit());
  els.editorQuickEditInput?.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      hideEditorQuickEdit();
      return;
    }
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      void submitEditorQuickEdit();
    }
  });

  document.addEventListener("mousedown", (event) => {
    const t = event.target;
    if (
      t instanceof Element &&
      (t.closest("#editorSelectionToolbar") ||
        t.closest("#editorQuickEdit") ||
        t === ta)
    ) {
      return;
    }
    hideEditorSelectionToolbar();
    if (!(t instanceof Element && t.closest("#editorQuickEdit"))) {
      hideEditorQuickEdit();
    }
  });

  document.addEventListener("keydown", (event) => {
    if (!(event.ctrlKey || event.metaKey)) return;
    const key = event.key.toLowerCase();
    if (key === "l") {
      const editorSel = getEditorSelection() || editorSelectionState;
      const inEditor = document.activeElement === ta || editorSelectionState;
      if (inEditor && editorSel?.text?.trim()) {
        event.preventDefault();
        editorSelectionState = editorSel;
        addEditorSelectionToChat();
        return;
      }
      if (addPlanSelectionToChat() || addTerminalSelectionToChat()) {
        event.preventDefault();
      }
      return;
    }
    const inEditor = document.activeElement === ta || editorSelectionState;
    if (!inEditor) return;
    if (key === "k") {
      const sel = getEditorSelection() || editorSelectionState;
      if (!sel?.text?.trim()) return;
      event.preventDefault();
      editorSelectionState = sel;
      showEditorQuickEdit();
    }
  });
}

function getDomTextSelection(container) {
  if (!container || container.classList.contains("hidden") || container.offsetParent === null) {
    return null;
  }
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null;
  const range = sel.getRangeAt(0);
  const node = range.commonAncestorContainer;
  const el = node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
  if (!el || !container.contains(el)) return null;
  const text = String(sel.toString() || "").replace(/\u00a0/g, " ");
  if (!text.trim()) return null;
  return { text, range };
}

function hideSelectionToolbar(toolbar) {
  toolbar?.classList.add("hidden");
}

function positionSelectionToolbar(toolbar, host, range) {
  if (!toolbar || !host || !range) return false;
  const hostRect = host.getBoundingClientRect();
  const r = range.getBoundingClientRect();
  if (!r.width && !r.height) return false;
  toolbar.classList.remove("hidden");
  const tbw = toolbar.offsetWidth || 168;
  const tbh = toolbar.offsetHeight || 36;
  let top = r.bottom - hostRect.top + 8;
  let left = r.left - hostRect.left;
  top = Math.max(8, Math.min(top, Math.max(8, hostRect.height - tbh - 8)));
  left = Math.max(8, Math.min(left, Math.max(8, hostRect.width - tbw - 8)));
  toolbar.style.top = `${top}px`;
  toolbar.style.left = `${left}px`;
  return true;
}

function refreshPlanSelectionUi() {
  const host = els.planWorkspaceView;
  const toolbar = els.planSelectionToolbar;
  const sel = getDomTextSelection(host);
  if (!sel) {
    hideSelectionToolbar(toolbar);
    return;
  }
  if (!positionSelectionToolbar(toolbar, host, sel.range)) {
    hideSelectionToolbar(toolbar);
  }
}

function refreshTerminalSelectionUi() {
  const host = els.panelTerminal;
  const toolbar = els.terminalSelectionToolbar;
  if (!host?.classList.contains("active")) {
    hideSelectionToolbar(toolbar);
    return;
  }
  const sel = getDomTextSelection(els.terminalMain || host);
  if (!sel) {
    hideSelectionToolbar(toolbar);
    return;
  }
  if (!positionSelectionToolbar(toolbar, host, sel.range)) {
    hideSelectionToolbar(toolbar);
  }
}

function addPlanSelectionToChat() {
  const sel = getDomTextSelection(els.planWorkspaceView);
  if (!sel) return false;
  const path = agentPlanRelativePath();
  const lines = sel.text.replace(/\n$/, "").split("\n");
  const added = attachSelectionToChat({
    path,
    text: sel.text,
    startLine: 1,
    endLine: Math.max(1, lines.length),
    language: "markdown",
    source: "plan",
  });
  hideSelectionToolbar(els.planSelectionToolbar);
  return added;
}

function addTerminalSelectionToChat() {
  const host = els.terminalMain || els.panelTerminal;
  const sel = getDomTextSelection(host);
  if (!sel) return false;
  const term = typeof getActiveTerminal === "function" ? getActiveTerminal() : null;
  const path = term?.title || "Terminal";
  const lines = sel.text.replace(/\n$/, "").split("\n");
  const added = attachSelectionToChat({
    path,
    text: sel.text,
    startLine: 1,
    endLine: Math.max(1, lines.length),
    language: "shell",
    source: "terminal",
  });
  hideSelectionToolbar(els.terminalSelectionToolbar);
  return added;
}

function initPlanAndTerminalSelectionActions() {
  let raf = 0;
  const schedule = () => {
    if (raf) return;
    raf = requestAnimationFrame(() => {
      raf = 0;
      refreshPlanSelectionUi();
      refreshTerminalSelectionUi();
    });
  };

  document.addEventListener("selectionchange", schedule);
  els.planWorkspaceView?.addEventListener("mouseup", schedule);
  els.planWorkspaceScroll = els.planWorkspaceView?.querySelector(".plan-workspace-scroll");
  els.planWorkspaceScroll?.addEventListener("scroll", () => {
    if (!els.planSelectionToolbar?.classList.contains("hidden")) schedule();
  });
  els.terminalMain?.addEventListener("mouseup", schedule);
  els.terminalMain?.addEventListener("scroll", () => {
    if (!els.terminalSelectionToolbar?.classList.contains("hidden")) schedule();
  }, true);

  els.planAddToChatBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    addPlanSelectionToChat();
  });
  els.terminalAddToChatBtn?.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    addTerminalSelectionToChat();
  });
  els.planSelectionToolbar?.addEventListener("mousedown", (event) => event.preventDefault());
  els.terminalSelectionToolbar?.addEventListener("mousedown", (event) => event.preventDefault());

  document.addEventListener("mousedown", (event) => {
    const t = event.target;
    if (!(t instanceof Element)) return;
    if (!t.closest("#planSelectionToolbar") && !t.closest("#planWorkspaceView")) {
      hideSelectionToolbar(els.planSelectionToolbar);
    }
    if (!t.closest("#terminalSelectionToolbar") && !t.closest("#panelTerminal")) {
      hideSelectionToolbar(els.terminalSelectionToolbar);
    }
  });
}

function updatePreviewAvailability() {
  syncViewTabs();
  const canPreview = Boolean(currentProject);
  els.openPreviewButton?.classList.toggle("hidden", !canPreview);
  if (!canPreview) {
    if (editorView === "preview" || editorView === "terminal") {
      setEditorView("editor");
    }
  }
}

function resetEditorPanel() {
  editorView = "editor";
  currentFileViewMode = "text";
  els.editorEmpty.classList.remove("hidden");
  els.planWorkspaceView?.classList.add("hidden");
  els.editorArea.classList.add("hidden");
  clearFilePreviewMedia();
  els.filePreviewArea?.classList.add("hidden");
  els.previewFrame.classList.add("hidden");
  els.previewFrame.src = "about:blank";
  hidePreviewError();
  els.viewTabs.classList.add("hidden");
  els.openPreviewButton?.classList.add("hidden");
  els.editorTabButton.classList.add("active");
  els.previewTabButton.classList.remove("active");
  els.planTabButton?.classList.remove("active");
  els.terminalTabButton?.classList.remove("active");
  els.tabBar.classList.add("hidden");
  els.tabBar.innerHTML = "";
  setOpenFileLabel("");
  updateSaveButtonState();
}

function updateSaveButtonState() {
  if (!els.saveFileButton) return;
  const hasFile = Boolean(currentProject && currentFilePath);
  const canSave = hasFile && isEditableTextFile(currentFilePath);
  els.saveFileButton.disabled = !canSave;
  els.saveFileButton.classList.toggle("is-dirty", canSave && isDirty);
  els.saveFileButton.classList.toggle("is-ready", canSave && !isDirty);
}

function setEditorView(view, { previewSource = "candidate" } = {}) {
  editorView = view;
  const showEditor = view === "editor";
  const showPreview = view === "preview";
  const showPlan = view === "plan";
  const showTerminal = view === "terminal";
  els.editorTabButton.classList.toggle("active", showEditor);
  els.previewTabButton.classList.toggle("active", showPreview);
  els.planTabButton?.classList.toggle("active", showPlan);
  els.terminalTabButton?.classList.toggle("active", showTerminal);
  els.editorTabButton?.setAttribute("aria-selected", showEditor ? "true" : "false");
  els.previewTabButton?.setAttribute("aria-selected", showPreview ? "true" : "false");
  els.planTabButton?.setAttribute("aria-selected", showPlan ? "true" : "false");
  els.terminalTabButton?.setAttribute("aria-selected", showTerminal ? "true" : "false");
  updateEditorPanels();
  if (showEditor) {
    setOpenFileLabel(currentFilePath || "");
    hidePreviewError();
  } else if (showPlan) {
    setOpenFileLabel("Implementation plan");
    renderPlanWorkspace(activePlanContent || pendingPlanApproval?.content || "");
  } else if (showPreview) {
    refreshPreview({ source: previewSource });
  } else if (showTerminal) {
    openTerminalView({ focusOnly: true });
  }
  syncOpenFileIcon();
}

function setEditorViewFromCandidate(view) {
  const previousView = editorView;
  setEditorView(view);
  if (previousView !== view) {
  }
}

async function refreshPreview({ source = "candidate" } = {}) {
  if (!currentProject) return;

  updateEditorPanels();

  const previewPath =
    currentFilePath?.endsWith(".html") || currentFilePath?.endsWith(".htm")
      ? currentFilePath
      : "index.html";
  const url = getPreviewUrl(currentSessionId, currentProject, previewPath);
  hidePreviewError();
  hidePreviewLoading();
  devPreviewUrl = null;

  try {
    const res = await fetch(url, { headers: { Accept: "application/json" } });
    const contentType = res.headers.get("content-type") || "";
    if (!res.ok || contentType.includes("application/json")) {
      const data = await res.json().catch(() => ({}));
      if (data.canDevPreview) {
        const started = await startDevPreview({
          auto: true,
          source,
          reason: data.reason || data.error || "Starting live preview server...",
        });
        if (!started) {
          showPreviewError(data.error || data.reason || `Preview failed (${res.status})`, {
            canDevPreview: true,
          });
        }
        return;
      }
      showPreviewError(data.error || data.reason || `Preview failed (${res.status})`, {
        canDevPreview: Boolean(data.canDevPreview),
      });
      return;
    }
    // Static sites are served from their own loopback port, a different
    // origin from SpinUI, so the page cannot read SpinUI's storage or call its
    // API. The same-origin /preview/ URL (CSP-sandboxed) is only a fallback.
    const origin = await startStaticPreviewOrigin(previewPath);
    if (origin) {
      devPreviewUrl = origin.base;
      loadPreviewFrame(origin.page);
      return;
    }
    els.previewFrame.classList.remove("hidden");
    const docUrl = getPreviewDocUrl(currentSessionId, currentProject, previewPath);
    applyPreviewFrameSandbox(docUrl);
    els.previewFrame.src = `${docUrl}?_=${Date.now()}`;
  } catch (error) {
    markServerUnreachable();
    showPreviewError(error.message || "Could not reach the preview server");
  }
}

async function fetchTree() {
  if (!currentProject) return [];
  return ensureProjectTree(currentProject);
}

function addOrActivateTab(path) {
  if (!openTabs.includes(path)) {
    openTabs.push(path);
  }
  renderTabs();
}

async function closeTab(path) {
  const index = openTabs.indexOf(path);
  if (index < 0) return;

  if (path === currentFilePath && isDirty) {
    const saved = await flushAutosave();
    if (!saved && !(await confirmUnsavedChanges(path))) {
      return;
    }
  }

  openTabs.splice(index, 1);

  if (path === currentFilePath) {
    if (openTabs.length > 0) {
      const next = openTabs[Math.min(index, openTabs.length - 1)];
      const opened = await openFile(next, true);
      if (opened) {
        setEditorView("editor");
      }
    } else {
      currentFilePath = null;
      currentFileContent = "";
      currentFileViewMode = "text";
      isDirty = false;
      els.codeEditor.value = "";
      clearFilePreviewMedia();
      els.filePreviewArea?.classList.add("hidden");
      els.editorEmpty.classList.remove("hidden");
      els.editorArea.classList.add("hidden");
      els.tabBar.classList.add("hidden");
      setOpenFileLabel("");
      setDirty(false);
      renderTabs();
      renderExplorer({ preserveScroll: true });
    }
    return;
  }

  renderTabs();
}

function renderTabs() {
  if (openTabs.length === 0) {
    els.tabBar.classList.add("hidden");
    els.tabBar.innerHTML = "";
    return;
  }

  els.tabBar.classList.remove("hidden");
  els.tabBar.innerHTML = "";

  let activeTabElement = null;

  for (const path of openTabs) {
    if (path.startsWith("terminal://")) continue;
    const fileName = path.split("/").pop() || path;
    const isActive = path === currentFilePath;
    const tab = document.createElement("button");
    tab.type = "button";
    tab.className = `file-tab${isActive ? " active" : ""}${isActive && isDirty ? " dirty" : ""}`;
    tab.setAttribute("role", "tab");
    tab.setAttribute("aria-selected", String(isActive));
    tab.innerHTML = `
      <img class="tab-icon" src="${fileIconSrc(fileName)}" alt="" width="16" height="16" />
      <span class="tab-label">${escapeHTML(fileName)}</span>
      <span class="tab-dirty" aria-hidden="true"></span>
      <span class="tab-close codicon codicon-close" role="button" aria-label="Close ${escapeHTML(fileName)}"></span>
    `;

    tab.addEventListener("click", async () => {
      if (path !== currentFilePath) {
        const opened = await openFile(path, false, { source: "file_tab" });
        if (opened) {
          setEditorView("editor");
        }
      } else {
        setEditorView("editor");
      }
    });

    tab.querySelector(".tab-close").addEventListener("click", async (event) => {
      event.stopPropagation();
      await closeTab(path);
    });

    els.tabBar.appendChild(tab);

    if (isActive) {
      activeTabElement = tab;
    }
  }

  if (activeTabElement) {
    requestAnimationFrame(() => {
      const scroll = els.tabBar;
      const left = activeTabElement.offsetLeft - 4;
      const right = left + activeTabElement.offsetWidth + 8;
      if (left < scroll.scrollLeft) {
        scroll.scrollTo({ left, behavior: "smooth" });
      } else if (right > scroll.scrollLeft + scroll.clientWidth) {
        scroll.scrollTo({ left: right - scroll.clientWidth, behavior: "smooth" });
      }
    });
  }
}

// Autosave: the editor saves on its own shortly after typing stops, and at
// once before anything replaces the open file (another file or tab, another
// project or session, a restart, leaving the page). Ctrl/Cmd+S saves at once.
// The discard prompt is left only for a save that failed.
function scheduleAutosave() {
  clearTimeout(autosaveTimer);
  autosaveTimer = setTimeout(() => {
    autosaveTimer = 0;
    void saveCurrentFile();
  }, AUTOSAVE_DELAY_MS);
}

function cancelAutosave() {
  clearTimeout(autosaveTimer);
  autosaveTimer = 0;
}

/** Save pending edits now. Resolves true once nothing is left unsaved. */
async function flushAutosave() {
  cancelAutosave();
  if (saveInFlight) await saveInFlight;
  if (!isDirty) return true;
  return saveCurrentFile();
}

function showSaveFailed(path, message) {
  els.saveStatus.textContent = "Not saved";
  els.saveStatus.className = "save-status error";
  els.saveStatus.title = message;
  if (!saveFailed) {
    // Once per failure streak: autosave retries on the next edit or switch.
    showToast(`Couldn't save ${fileNameFromPath(path)}: ${message}`, "error");
  }
  saveFailed = true;
}

async function saveCurrentFile() {
  if (!currentProject || !currentFilePath || !isEditableTextFile(currentFilePath)) return true;
  cancelAutosave();
  // One save at a time; a later one picks up whatever was typed meanwhile.
  while (saveInFlight) await saveInFlight;
  if (!isDirty) return true;

  const project = currentProject;
  const path = currentFilePath;
  const content = els.codeEditor.value;
  const run = (async () => {
    try {
      const res = await fetch("/api/project/file", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          sessionId: currentSessionId,
          project,
          path,
          content,
          agentId: currentAgentId,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `Save failed (${res.status})`);

      saveFailed = false;
      els.saveStatus.title = "";
      if (currentProject === project && currentFilePath === path) {
        currentFileContent = content;
        setDirty(els.codeEditor.value !== content);
      }
      window.SpinDiff?.onFileSaved?.();
      void refreshGitFileStatus();
      void maybeRefreshPreview(project, path);
      return true;
    } catch (error) {
      showSaveFailed(path, error.message || "Save failed");
      return false;
    }
  })();
  saveInFlight = run;
  try {
    return await run;
  } finally {
    if (saveInFlight === run) saveInFlight = null;
  }
}

/** Last-chance save while the page goes away; a keepalive request outlives it. */
function saveOnLeave() {
  if (!isDirty || !currentProject || !currentFilePath || !isEditableTextFile(currentFilePath)) return;
  cancelAutosave();
  try {
    void fetch("/api/project/file", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      keepalive: true,
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        path: currentFilePath,
        content: els.codeEditor.value,
        agentId: currentAgentId,
      }),
    });
  } catch {
    /* too large for a keepalive request; the 0.8s autosave normally got there first */
  }
}

function normalizeRelativeProjectPath(raw) {
  return String(raw || "")
    .trim()
    .replace(/\\/g, "/")
    .replace(/^\/+/, "")
    .replace(/\/+$/, "");
}

function requireActiveProject() {
  if (!currentProject) {
    showToast("Select or import a project first", "error");
    return false;
  }
  return true;
}

let promptDialogResolver = null;

function initPromptDialog() {
  els.promptForm?.addEventListener("submit", (event) => {
    event.preventDefault();
    const multiline = !els.promptTextarea?.classList.contains("hidden");
    const field = multiline ? els.promptTextarea : els.promptInput;
    const value = String(field?.value || "").trim();
    if (!value) {
      field?.classList.add("is-invalid");
      field?.focus();
      return;
    }
    closePromptDialog(value);
  });

  const cancel = () => closePromptDialog(null);
  els.promptCancelButton?.addEventListener("click", cancel);
  els.promptCloseButton?.addEventListener("click", cancel);
  els.promptDialog?.addEventListener("cancel", (event) => {
    event.preventDefault();
    cancel();
  });
  els.promptInput?.addEventListener("input", () => els.promptInput?.classList.remove("is-invalid"));
  els.promptTextarea?.addEventListener("input", () => els.promptTextarea?.classList.remove("is-invalid"));

  els.promptToggleBrowserButton?.addEventListener("click", () => {
    if (promptBrowserState.active) {
      hidePromptBrowser();
    } else {
      showPromptBrowser();
    }
  });

  // Folder browser navigation (Open folder dialog).
  els.promptBrowseUp?.addEventListener("click", () => {
    if (promptBrowserState.loading) return;
    void loadPromptBrowser(promptBrowserState.parent || "");
  });
  els.promptBrowseHome?.addEventListener("click", () => {
    if (promptBrowserState.loading) return;
    if (promptBrowserState.home) {
      void loadPromptBrowser(promptBrowserState.home);
    } else {
      void loadPromptBrowser("");
    }
  });
  els.promptBrowseSearch?.addEventListener("input", (e) => {
    const term = e.target.value.toLowerCase();
    const rows = els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [];
    let visibleCount = 0;
    for (const row of rows) {
      const name = row.querySelector(".prompt-browser-row-name")?.textContent.toLowerCase() || "";
      if (name.includes(term)) {
        row.style.display = "";
        visibleCount++;
      } else {
        row.style.display = "none";
      }
    }
    const total = promptBrowserState.entries.length;
    setPromptBrowserHint(
      promptBrowserState.current === "" 
        ? "Pick a drive, then browse into it."
        : `Showing ${visibleCount} of ${total} folder${total === 1 ? "" : "s"}`
    );
  });

  els.promptBrowseSearch?.addEventListener("keydown", (event) => {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
      if (rows.length > 0) rows[0].focus();
    } else if (event.key === "Enter") {
      event.preventDefault();
      const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
      if (rows.length > 0) {
        navigatePromptBrowser(rows[0].dataset.path);
      }
    }
  });

  els.promptBrowseList?.addEventListener("keydown", (event) => {
    const rows = [...(els.promptBrowseList?.querySelectorAll(".prompt-browser-row") || [])].filter(r => r.style.display !== "none");
    if (rows.length === 0) return;
    const idx = rows.indexOf(document.activeElement);
    if (event.key === "ArrowDown") {
      event.preventDefault();
      rows[(idx + 1) % rows.length].focus();
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      rows[(idx - 1 + rows.length) % rows.length].focus();
    }
    // Enter is handled by each row's own keydown (navigates into the folder).
  });
}

function closePromptDialog(result) {
  els.promptDialog?.close();
  els.promptInput?.classList.remove("is-invalid");
  els.promptTextarea?.classList.remove("is-invalid");
  hidePromptBrowser();
  if (promptDialogResolver) {
    promptDialogResolver(result);
    promptDialogResolver = null;
  }
}

function showPromptDialog({
  title,
  subtitle = "",
  label = "Path",
  placeholder = "",
  defaultValue = "",
  confirmLabel = "Create",
  iconClass = "codicon-new-file",
  multiline = false,
  browser = false,
} = {}) {
  return new Promise((resolve) => {
    if (!els.promptDialog) {
      resolve(null);
      return;
    }

    promptDialogResolver = resolve;
    if (els.promptTitle) els.promptTitle.textContent = title;
    if (els.promptSubtitle) {
      els.promptSubtitle.textContent = subtitle;
      els.promptSubtitle.style.display = subtitle ? "" : "none";
    }
    if (els.promptLabel) els.promptLabel.textContent = label;
    if (els.promptConfirmButton) els.promptConfirmButton.textContent = confirmLabel;
    if (els.promptIcon) {
      els.promptIcon.innerHTML = `<span class="codicon ${iconClass}"></span>`;
    }

    const useTextarea = Boolean(multiline);
    els.promptInput?.classList.toggle("hidden", useTextarea);
    els.promptTextarea?.classList.toggle("hidden", !useTextarea);

    const field = useTextarea ? els.promptTextarea : els.promptInput;
    if (field) {
      field.placeholder = placeholder;
      field.value = defaultValue;
      field.classList.remove("is-invalid");
    }

    // Optional host-filesystem folder browser (Open folder dialog only).
    // Use the .hidden class ... .material-button sets display and overrides [hidden].
    if (els.promptToggleBrowserButton) {
      els.promptToggleBrowserButton.hidden = !browser;
      els.promptToggleBrowserButton.classList.toggle("hidden", !browser);
    }
    hidePromptBrowser();

    els.promptDialog.showModal();
    requestAnimationFrame(() => {
      field?.focus();
      if (!useTextarea && field?.setSelectionRange) {
        field.setSelectionRange(field.value.length, field.value.length);
      }
    });
  });
}

// ?? Prompt dialog: host filesystem browser ????????????????????
// Lets the user navigate the machine's folders and select a directory to
// open. The chosen folder path is written into the prompt input; the dialog
// submit flow (validation + /api/project/open) is untouched.

const promptBrowserState = {
  active: false,
  current: "",
  parent: "",
  home: "",
  entries: [],
  selected: null,
  requestId: 0,
  loading: false,
};

async function loadPromptBrowser(path) {
  const requestId = ++promptBrowserState.requestId;
  promptBrowserState.loading = true;
  setPromptBrowserBusy(true);
  setPromptBrowserHint("Loading…");

  try {
    const url = "/api/fs/list?path=" + encodeURIComponent(path || "");
    const res = await fetch(url);
    const data = await res.json();
    if (requestId !== promptBrowserState.requestId) return; // stale response
    if (!res.ok || !data.ok) {
      throw new Error(data.error || "Could not read folder");
    }

    promptBrowserState.current = data.path || "";
    promptBrowserState.parent = data.parent || "";
    promptBrowserState.home = data.home || "";
    promptBrowserState.entries = data.entries || [];
    promptBrowserState.selected = null;
    if (els.promptBrowseSearch) els.promptBrowseSearch.value = "";
    renderPromptBrowser();
    setPromptBrowserBusy(false);

    // Keep the path input in sync with the browsed location.
    if (els.promptInput) {
      els.promptInput.value = promptBrowserState.current || "";
      els.promptInput.classList.remove("is-invalid");
    }
    if (els.promptBrowseUp) {
      els.promptBrowseUp.disabled = !data.parent;
    }
    setPromptBrowserHint(
      data.isRoot
        ? "Pick a drive, then browse into it."
        : `Showing ${promptBrowserState.entries.length} folder${promptBrowserState.entries.length === 1 ? "" : "s"}`
    );
  } catch (err) {
    if (requestId !== promptBrowserState.requestId) return;
    promptBrowserState.loading = false;
    setPromptBrowserBusy(false);
    setPromptBrowserHint("");
    renderPromptBrowserError(err.message);
  }
}

function renderPromptBrowser() {
  if (!els.promptBrowseList) return;
  els.promptBrowseList.innerHTML = "";
  els.promptBrowseList.classList.remove("is-error", "is-empty");

  if (promptBrowserState.entries.length === 0) {
    els.promptBrowseList.classList.add("is-empty");
    const empty = document.createElement("div");
    empty.className = "prompt-browser-empty";
    empty.textContent = "No folders here";
    els.promptBrowseList.append(empty);
    renderPromptBrowserCrumbs();
    return;
  }

  for (const entry of promptBrowserState.entries) {
    const row = document.createElement("div");
    row.className = "prompt-browser-row";
    row.setAttribute("role", "option");
    row.dataset.path = entry.path;
    row.tabIndex = -1;

    const icon = document.createElement("span");
    icon.className = "codicon codicon-folder";
    icon.setAttribute("aria-hidden", "true");
    const name = document.createElement("span");
    name.className = "prompt-browser-row-name";
    name.textContent = entry.name;
    name.title = entry.path;

    row.append(icon, name);
    row.addEventListener("click", () => selectPromptBrowserRow(row, entry));
    row.addEventListener("dblclick", () => navigatePromptBrowser(entry.path));
    row.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        navigatePromptBrowser(entry.path);
      }
    });
    els.promptBrowseList.append(row);
  }
  renderPromptBrowserCrumbs();
}

function renderPromptBrowserCrumbs() {
  if (!els.promptBrowseCrumbs) return;
  els.promptBrowseCrumbs.innerHTML = "";

  if (!promptBrowserState.current) {
    const root = document.createElement("button");
    root.type = "button";
    root.className = "prompt-browser-crumb is-current";
    root.textContent = "This PC";
    root.disabled = true;
    els.promptBrowseCrumbs.append(root);
    return;
  }

  // Split "C:\Users\you\app" into ["C:", "Users", "you", "app"].
  const parts = promptBrowserState.current
    .replace(/\\/g, "/")
    .replace(/^\/+/, "")
    .split("/")
    .filter(Boolean);

  const rootCrumb = document.createElement("button");
  rootCrumb.type = "button";
  rootCrumb.className = "prompt-browser-crumb";
  rootCrumb.textContent = parts[0] && /^[A-Za-z]:$/.test(parts[0]) ? parts[0] : "This PC";
  rootCrumb.title = "Go to volume roots";
  rootCrumb.addEventListener("click", () => navigatePromptBrowser(""));
  els.promptBrowseCrumbs.append(rootCrumb);

  let acc = "";
  for (let i = 1; i < parts.length; i++) {
    acc = acc ? `${acc}/${parts[i]}` : parts[i];
    const full = /^[A-Za-z]:$/.test(parts[0])
      ? `${parts[0]}\\${acc.replace(/\//g, "\\")}`
      : `/${acc}`;
    const crumb = document.createElement("button");
    crumb.type = "button";
    crumb.className = "prompt-browser-crumb" + (i === parts.length - 1 ? " is-current" : "");
    crumb.textContent = parts[i];
    crumb.title = full;
    const isLast = i === parts.length - 1;
    crumb.disabled = isLast;
    if (!isLast) {
      crumb.addEventListener("click", () => navigatePromptBrowser(full));
    }
    els.promptBrowseCrumbs.append(crumb);
  }
}

function selectPromptBrowserRow(row, entry) {
  if (promptBrowserState.selected) {
    promptBrowserState.selected.classList.remove("is-selected");
  }
  promptBrowserState.selected = row;
  row.classList.add("is-selected");
  row.focus();
  if (els.promptInput) {
    els.promptInput.value = entry.path;
    els.promptInput.classList.remove("is-invalid");
  }
}

function navigatePromptBrowser(path) {
  if (promptBrowserState.loading) return;
  void loadPromptBrowser(path);
}

function setPromptBrowserBusy(busy) {
  promptBrowserState.loading = busy;
  els.promptBrowseList?.classList.toggle("is-busy", busy);
  els.promptBrowseUp?.toggleAttribute("disabled", busy);
  els.promptBrowseHome?.toggleAttribute("disabled", busy);
}

function setPromptBrowserHint(message) {
  if (els.promptBrowseHint) els.promptBrowseHint.textContent = message;
}

function renderPromptBrowserError(message) {
  if (!els.promptBrowseList) return;
  els.promptBrowseList.innerHTML = "";
  els.promptBrowseList.classList.add("is-error");
  const error = document.createElement("div");
  error.className = "prompt-browser-error";
  const icon = document.createElement("span");
  icon.className = "codicon codicon-error";
  icon.setAttribute("aria-hidden", "true");
  const text = document.createElement("span");
  text.textContent = message;
  error.append(icon, text);
  els.promptBrowseList.append(error);
  renderPromptBrowserCrumbs();
}

function showPromptBrowser() {
  promptBrowserState.active = true;
  promptBrowserState.requestId = 0;
  els.promptBrowser?.classList.remove("hidden");
  if (els.promptToggleBrowserButton) els.promptToggleBrowserButton.textContent = "Hide";
  void loadPromptBrowser(els.promptInput?.value || "");
}

function hidePromptBrowser() {
  promptBrowserState.active = false;
  promptBrowserState.requestId++; // invalidate in-flight loads
  els.promptBrowser?.classList.add("hidden");
  if (els.promptToggleBrowserButton) els.promptToggleBrowserButton.textContent = "Browse...";
  els.promptBrowseList && (els.promptBrowseList.innerHTML = "");
  els.promptBrowseCrumbs && (els.promptBrowseCrumbs.innerHTML = "");
  els.promptBrowseHint && (els.promptBrowseHint.textContent = "");
  if (els.promptBrowseUp) els.promptBrowseUp.disabled = true;
  if (els.promptBrowseHome) els.promptBrowseHome.disabled = true;
  promptBrowserState.current = "";
  promptBrowserState.parent = "";
  promptBrowserState.home = "";
  promptBrowserState.entries = [];
  promptBrowserState.selected = null;
  promptBrowserState.loading = false;
}

async function promptNewFile() {
  if (!requireActiveProject()) return;

  let parentPath = "";
  if (currentActiveFolderPath) {
    parentPath = currentActiveFolderPath;
  } else if (currentFilePath) {
    parentPath = currentFilePath.includes("/") ? currentFilePath.substring(0, currentFilePath.lastIndexOf("/")) : "";
  }

  if (parentPath) {
    collapsedFolders.delete(`${currentProject}:${parentPath}`);
  }

  inlineCreateState = {
    type: "file",
    parentPath: parentPath,
  };

  await renderExplorer({ preserveScroll: true });
}

async function promptNewFolder() {
  if (!requireActiveProject()) return;

  let parentPath = "";
  if (currentActiveFolderPath) {
    parentPath = currentActiveFolderPath;
  } else if (currentFilePath) {
    parentPath = currentFilePath.includes("/") ? currentFilePath.substring(0, currentFilePath.lastIndexOf("/")) : "";
  }

  if (parentPath) {
    collapsedFolders.delete(`${currentProject}:${parentPath}`);
  }

  inlineCreateState = {
    type: "folder",
    parentPath: parentPath,
  };

  await renderExplorer({ preserveScroll: true });
}

// setDirty records whether the editor holds edits that aren't on disk yet and
// schedules the autosave for them. The explorer's M/U/D badges come from git
// status alone (refreshGitFileStatus), so an unsaved edit doesn't mark a file,
// and an ignored file such as .env never gets a badge.
function setDirty(dirty) {
  isDirty = dirty;
  const hasFile = Boolean(currentProject && currentFilePath);
  if (hasFile && dirty) {
    scheduleAutosave();
  } else {
    cancelAutosave();
    if (!saveFailed) {
      els.saveStatus.textContent = "";
      els.saveStatus.className = "save-status hidden";
    }
  }
  updateSaveButtonState();
  renderTabs();
}

function updateLineNumbers() {
  const lines = els.codeEditor.value.split("\n").length || 1;
  els.lineNumbers.textContent = Array.from({ length: lines }, (_, i) => i + 1).join("\n");
}

function bindEvents() {
  document.getElementById("collapseAllButton")?.addEventListener("click", () => collapseExplorerFolders());
  initChatScrollBehavior();
  els.composer.addEventListener("submit", (event) => {
    event.preventDefault();
    const task = els.taskInput.value.trim();
    if (pendingPlanApproval) {
      if (!task) {
        beginPlanRevision();
        return;
      }
      if (attachedContext.length > 0) {
        showToast("Describe plan changes with text; attachments can be sent after review.", "warning");
        return;
      }
      els.taskInput.value = "";
      resizeTextarea();
      addPlanFeedbackMessage(task);
      void resolvePlanApproval(false, { feedback: task });
      return;
    }
    if (editingQueueId) {
      if (!task && attachedContext.length === 0) return;
      saveEditedQueuedMessage(task);
      return;
    }
    if (isRunning) {
      if (!task && attachedContext.length === 0) return;
      enqueueComposerFollowUp(task);
      return;
    }
    if (!task && attachedContext.length === 0) return;
    els.taskInput.value = "";
    resizeTextarea();
    els.chatWelcome?.classList.add("hidden");
    els.messages.querySelector(".session-loading-spinner")?.remove();
    runTask(task);
  });

  els.sendButton.addEventListener("click", (event) => {
    // While running, the send button is a Stop control — unless we're editing a queued item.
    if (isRunning && !editingQueueId && !pendingPlanApproval) {
      event.preventDefault();
      stopAgent();
    }
  });

  els.taskInput.addEventListener("input", () => {
    updateComposerSendState();
    resizeTextarea();
  });

  els.taskInput.addEventListener("paste", (event) => {
    void handleComposerPaste(event);
  });
  els.codeEditor?.addEventListener("paste", (event) => {
    handleEditorPaste(event);
  });

  els.taskInput.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      if (editingQueueId) {
        event.preventDefault();
        cancelQueueEdit();
        return;
      }
      if (isRunning) {
        event.preventDefault();
        stopAgent();
        return;
      }
    }
    // Cmd/Ctrl+Enter while running: promote typed text to front and interrupt.
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey) && !event.shiftKey) {
      event.preventDefault();
      const task = els.taskInput.value.trim();
      if (isRunning && (task || attachedContext.length > 0)) {
        enqueueComposerFollowUp(task, { sendNow: true });
      } else {
        els.composer.requestSubmit();
      }
      return;
    }
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      els.composer.requestSubmit();
    }
  });

  els.messageQueue?.addEventListener("click", (event) => {
    const removeBtn = event.target.closest("[data-queue-remove]");
    if (removeBtn) {
      event.preventDefault();
      removeQueuedMessage(removeBtn.getAttribute("data-queue-remove"));
      return;
    }
    const editBtn = event.target.closest("[data-queue-edit]");
    if (editBtn) {
      event.preventDefault();
      beginEditQueuedMessage(editBtn.getAttribute("data-queue-edit"));
      return;
    }
    const sendBtn = event.target.closest("[data-queue-send-now]");
    if (sendBtn) {
      event.preventDefault();
      sendQueuedMessageNow(sendBtn.getAttribute("data-queue-send-now"));
      return;
    }
    const textEl = event.target.closest("[data-queue-edit-text]");
    if (textEl) {
      event.preventDefault();
      beginEditQueuedMessage(textEl.getAttribute("data-queue-edit-text"));
    }
  });

  els.messageQueue?.addEventListener("dragstart", (event) => {
    const item = event.target.closest(".message-queue-item[draggable='true']");
    if (!item) return;
    dragQueueId = item.getAttribute("data-queue-id");
    item.classList.add("is-dragging");
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", dragQueueId || "");
  });

  els.messageQueue?.addEventListener("dragend", (event) => {
    const item = event.target.closest(".message-queue-item");
    item?.classList.remove("is-dragging");
    dragQueueId = null;
    els.messageQueue?.querySelectorAll(".message-queue-item.is-drop-target").forEach((el) => {
      el.classList.remove("is-drop-target");
    });
  });

  els.messageQueue?.addEventListener("dragover", (event) => {
    const item = event.target.closest(".message-queue-item[data-queue-id]");
    if (!item || !dragQueueId || item.getAttribute("data-queue-id") === dragQueueId) return;
    event.preventDefault();
    els.messageQueue?.querySelectorAll(".message-queue-item.is-drop-target").forEach((el) => {
      el.classList.remove("is-drop-target");
    });
    item.classList.add("is-drop-target");
  });

  els.messageQueue?.addEventListener("drop", (event) => {
    const item = event.target.closest(".message-queue-item[data-queue-id]");
    if (!item || !dragQueueId) return;
    event.preventDefault();
    const targetId = item.getAttribute("data-queue-id");
    reorderQueuedMessage(dragQueueId, targetId);
    dragQueueId = null;
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && isRunning && document.activeElement !== els.taskInput) {
      event.preventDefault();
      stopAgent();
    }
    if ((event.ctrlKey || event.metaKey) && event.key === "`") {
      const tag = document.activeElement?.tagName?.toLowerCase();
      if (tag === "textarea" || tag === "input") return;
      event.preventDefault();
      if (event.shiftKey) {
        createNewTerminal();
      } else {
        openTerminalView();
      }
    }
  });

  els.codeEditor.addEventListener("input", () => {
    updateLineNumbers();
    updateSyntaxHighlight();
    setDirty(els.codeEditor.value !== currentFileContent);
    window.SpinDiff?.onEditorInput?.();
  });

  window.SpinEditorEnhancements?.init({
    getFilePath: () => currentFilePath,
  });

  window.SpinDiff?.init({
    getSessionId: () => currentSessionId,
    getProject: () => currentProject,
    getFilePath: () => currentFilePath,
    getEditorValue: () => els.codeEditor?.value ?? "",
    getSavedValue: () => currentFileContent ?? "",
    isDirty: () => isDirty,
    isTextFile: () => currentFileViewMode === "text",
    isEditorView: () => editorView === "editor",
    updateEditorPanels: () => updateEditorPanels(),
  });

  window.SpinPalette?.init({
    getFiles: () =>
      currentProject ? window.SpinPalette.flattenFiles(projectTreeCache[currentProject] || []) : [],
    openFile: async (filePath) => {
      if (!filePath) return;
      const opened = await openFile(filePath, false, { source: "quick_open" });
      if (opened) setEditorView("editor");
    },
    getCommands: () => [
      { label: "Toggle File Diff View", icon: "codicon-diff", keywords: "git changes compare", run: () => window.SpinDiff?.toggle?.() },
      { label: "Save File", shortcut: "Ctrl+S", icon: "codicon-save", run: () => void saveCurrentFile() },
      { label: "Open Terminal", shortcut: "Ctrl+`", icon: "codicon-terminal", run: () => openTerminalView() },
      { label: "New Terminal", icon: "codicon-add", run: () => createNewTerminal() },
      { label: "Show Editor", icon: "codicon-code", run: () => setEditorView("editor") },
      { label: "Show Live Preview", icon: "codicon-browser", run: () => setEditorView("preview") },
      { label: "Open Git History", icon: "codicon-history", run: () => document.getElementById("historyButton")?.click() },
      { label: "Toggle Agent Panel", icon: "codicon-comment-discussion", run: () => toggleAgentPanel() },
      { label: "Open Settings", icon: "codicon-settings-gear", run: () => els.settingsButton?.click() },
    ],
  });

  let editorScrollRaf = 0;
  els.codeEditor.addEventListener("scroll", () => {
    if (editorScrollRaf) return;
    editorScrollRaf = requestAnimationFrame(() => {
      editorScrollRaf = 0;
      syncEditorLayers();
    });
  });

  els.codeEditor.addEventListener("keydown", (event) => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      void saveCurrentFile();
    }
    if (event.key === "Tab") {
      event.preventDefault();
      const start = els.codeEditor.selectionStart;
      const end = els.codeEditor.selectionEnd;
      els.codeEditor.value = els.codeEditor.value.slice(0, start) + "  " + els.codeEditor.value.slice(end);
      els.codeEditor.selectionStart = els.codeEditor.selectionEnd = start + 2;
      updateLineNumbers();
      updateSyntaxHighlight();
      setDirty(true);
    }
  });

  els.editorTabButton.addEventListener("click", () => setEditorViewFromCandidate("editor"));
  els.planTabButton?.addEventListener("click", () => setEditorViewFromCandidate("plan"));
  els.previewTabButton.addEventListener("click", () => setEditorViewFromCandidate("preview"));
  els.terminalTabButton?.addEventListener("click", () => setEditorViewFromCandidate("terminal"));
  els.openPreviewButton?.addEventListener("click", openPreviewInNewTab);
  els.previewRetryButton?.addEventListener("click", () => refreshPreview());
  els.previewDevButton?.addEventListener("click", () => startDevPreview());
  els.previewOpenExternalButton?.addEventListener("click", openPreviewInNewTab);
  els.saveFileButton?.addEventListener("click", () => void saveCurrentFile());
  window.addEventListener("pagehide", saveOnLeave);
  els.newTerminalButton?.addEventListener("click", () => void createNewTerminal());

  els.toggleAgentPanel?.addEventListener("click", toggleAgentPanel);
  els.expandAgentPanel?.addEventListener("click", () => setAgentPanelOpen(true));

  initPromptDialog();

  els.explorerFilter.addEventListener("input", () => {
    explorerFilterText = els.explorerFilter.value;
    renderExplorer({ preserveScroll: true });
  });

  els.settingsButton?.addEventListener("click", () => {
    syncSettingsForm();
    setSettingsTab(settingsTab);
    els.settingsDialog.showModal();
    document.querySelector('.settings-tab[aria-selected="true"]')?.focus();
    void loadIntegrations();
  });
  initSettingsTabs();

  els.providerSelect.addEventListener("change", () => {
    if (syncingSettings) return;
    const provider = providerByID(els.providerSelect.value);
    if (!provider) return;
      populateModelOptions(provider, provider.defaultModel);
      updateSettingsBaseUrlHint(provider);
      updateReasoningEffortVisibility(provider, provider.defaultModel);
      if (els.apiKeyField) els.apiKeyField.hidden = !provider.needsKey;
      els.apiKeyInput.value = "";
    });

  els.modelSelect?.addEventListener("change", () => {
    if (syncingSettings) return;
    const provider = providerByID(els.providerSelect.value);
    updateReasoningEffortVisibility(provider, els.modelSelect.value);
  });

  els.saveSettingsButton.addEventListener("click", async () => {
    const provider = providerByID(els.providerSelect.value);
    const model = normalizeModelName(els.modelSelect?.value) || provider?.defaultModel || "";
    const enteredKey = els.apiKeyInput?.value.trim() || "";
    if (enteredKey && provider?.needsKey) {
      els.saveSettingsButton.disabled = true;
      try {
        await saveProviderKey(provider.id, enteredKey);
        if (els.apiKeyInput) els.apiKeyInput.value = "";
        await loadProviders();
      } catch (err) {
        showToast?.(err.message || "Could not save API key", "error");
        return;
      } finally {
        els.saveSettingsButton.disabled = false;
      }
    }
    saveConfig({
      provider: els.providerSelect.value,
      model,
      baseUrl: provider?.baseUrl || "",
      autoApprove: els.autoApproveInput.checked,
      reasoningEffort: normalizeReasoningEffort(
        providerSupportsReasoningEffort(provider, model)
          ? els.reasoningEffortSelect?.value
          : currentConfig.reasoningEffort
      ),
    });
    els.settingsDialog.close();
  });

  initComposerModelPicker();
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
    syncEditorLayers();
  });

  if (typeof ResizeObserver !== "undefined" && els.codeEditor) {
    const editorResizeObserver = new ResizeObserver(() => syncEditorLayers());
    editorResizeObserver.observe(els.codeEditor);
  }

  updateComposerModelLabel();
}

function canSendComposerMessage() {
  const hasText = Boolean(els.taskInput.value.trim());
  const hasImages = attachedContext.some((item) => item.type === "image" || !item.type);
  const hasOther = attachedContext.some((item) => item.type === "file" || item.type === "selection");
  if (hasImages && !providerSupportsVision()) return false;
  return hasText || hasImages || hasOther;
}

function updateComposerSendState() {
  syncComposerSendButton();
}

function syncComposerSendButton() {
  const btn = els.sendButton;
  if (!btn) return;

  if (editingQueueId) {
    btn.type = "submit";
    btn.classList.remove("is-stop");
    btn.disabled = !canSendComposerMessage();
    btn.setAttribute("aria-label", "Save queued message");
    btn.title = "Save to queue";
    btn.innerHTML = `<span class="codicon codicon-check" aria-hidden="true"></span>`;
    return;
  }

  if (pendingPlanApproval) {
    btn.type = "submit";
    btn.classList.remove("is-stop");
    btn.setAttribute("aria-label", "Send plan feedback");
    btn.title = "Send plan feedback";
    btn.innerHTML = `<span class="codicon codicon-arrow-up" aria-hidden="true"></span>`;
    btn.disabled = !canSendComposerMessage();
    return;
  }

  if (isRunning) {
    btn.type = "button";
    btn.disabled = false;
    btn.classList.add("is-stop");
    btn.setAttribute("aria-label", "Stop agent");
    btn.title = "Stop agent";
    btn.innerHTML = `<span class="composer-stop-icon">${STOP_ICON_SVG}</span>`;
    return;
  }

  btn.type = "submit";
  btn.classList.remove("is-stop");
  btn.setAttribute("aria-label", "Send message");
  btn.title = "";
  btn.innerHTML = `<span class="codicon codicon-arrow-up" aria-hidden="true"></span>`;
  btn.disabled = !canSendComposerMessage();
}

function updateComposerChrome() {
  if (els.taskInput) {
    if (editingQueueId) {
      els.taskInput.placeholder = COMPOSER_PLACEHOLDER_EDITING;
    } else if (pendingPlanApproval) {
      els.taskInput.placeholder = "Ask for changes, or click Build…";
    } else {
      els.taskInput.placeholder = isRunning ? COMPOSER_PLACEHOLDER_RUNNING : COMPOSER_PLACEHOLDER_IDLE;
    }
  }
  els.composer?.classList.toggle("is-editing-queue", Boolean(editingQueueId));
}

function selectionChipLabel(item) {
  if (item.source === "plan") return "Plan";
  if (item.source === "terminal") return item.path || "Terminal";
  const name = item.path ? item.path.split("/").pop() : "selection";
  if (item.startLine && item.endLine) {
    return item.startLine === item.endLine
      ? `${name} (${item.startLine})`
      : `${name} (${item.startLine}-${item.endLine})`;
  }
  return name;
}

function buildSelectionContextPrefix(selections) {
  if (!selections?.length) return "";
  return (
    selections
      .map((sel) => {
        const text = String(sel.text || "").replace(/\n$/, "");
        if (sel.source === "plan") {
          return (
            "The user highlighted this excerpt from the implementation plan — treat it as the part they want changed or discussed:\n\n" +
            "```markdown\n" +
            text +
            "\n```"
          );
        }
        if (sel.source === "terminal") {
          const title = sel.path && sel.path !== "terminal" ? sel.path : "Terminal";
          return (
            `The user highlighted this output from ${title} — use it as context for the change they want:\n\n` +
            "```\n" +
            text +
            "\n```"
          );
        }
        const path = sel.path || "selection";
        const lang = sel.language && sel.language !== "plaintext" ? sel.language : "";
        const range =
          sel.startLine === sel.endLine
            ? `line ${sel.startLine}`
            : `lines ${sel.startLine}-${sel.endLine}`;
        return `Regarding this selection in \`${path}\` (${range}):\n\n\`\`\`${lang}\n${text}\n\`\`\``;
      })
      .join("\n\n") + "\n\n"
  );
}

function partitionAttachedContext() {
  return {
    images: attachedContext.filter((item) => item.type === "image" || !item.type).map((img) => ({ ...img })),
    files: attachedContext.filter((item) => item.type === "file").map((f) => ({ ...f })),
    selections: attachedContext.filter((item) => item.type === "selection").map((s) => ({ ...s })),
  };
}

function enqueueComposerFollowUp(task, { sendNow = false } = {}) {
  const { images, files, selections } = partitionAttachedContext();
  if (images.length > 0 && !providerSupportsVision()) {
    showToast(visionUnsupportedHint(), "error", { duration: 6000 });
    return;
  }
  if (!task && files.length === 0 && images.length === 0 && selections.length === 0) return;

  const item = {
    id: crypto.randomUUID(),
    text: task || "",
    images,
    files,
    selections,
  };
  if (sendNow) {
    messageQueue.unshift(item);
  } else {
    messageQueue.push(item);
  }
  attachedContext.length = 0;
  renderImageChips();
  els.taskInput.value = "";
  resizeTextarea();
  renderMessageQueue();
  els.taskInput.focus();

  if (sendNow) {
    if (isRunning) stopAgent();
    else void drainMessageQueue();
  }
}

function removeQueuedMessage(id) {
  if (editingQueueId === id) {
    cancelQueueEdit({ keepComposer: false });
  }
  messageQueue = messageQueue.filter((item) => item.id !== id);
  renderMessageQueue();
}

function clearMessageQueue() {
  editingQueueId = null;
  messageQueue = [];
  updateComposerChrome();
  renderMessageQueue();
}

function beginEditQueuedMessage(id) {
  const item = messageQueue.find((entry) => entry.id === id);
  if (!item) return;

  editingQueueId = id;
  attachedContext.length = 0;
  for (const img of item.images || []) attachedContext.push({ ...img });
  for (const file of item.files || []) attachedContext.push({ ...file });
  for (const sel of item.selections || []) attachedContext.push({ ...sel });
  renderImageChips();

  els.taskInput.value = item.text || "";
  resizeTextarea();
  updateComposerChrome();
  syncComposerSendButton();
  renderMessageQueue();
  els.taskInput.focus();
  els.taskInput.setSelectionRange(els.taskInput.value.length, els.taskInput.value.length);
}

function saveEditedQueuedMessage(task) {
  const index = messageQueue.findIndex((item) => item.id === editingQueueId);
  if (index < 0) {
    editingQueueId = null;
    enqueueComposerFollowUp(task);
    return;
  }

  const { images, files, selections } = partitionAttachedContext();
  if (images.length > 0 && !providerSupportsVision()) {
    showToast(visionUnsupportedHint(), "error", { duration: 6000 });
    return;
  }

  messageQueue[index] = {
    ...messageQueue[index],
    text: task || "",
    images,
    files,
    selections,
  };

  editingQueueId = null;
  attachedContext.length = 0;
  renderImageChips();
  els.taskInput.value = "";
  resizeTextarea();
  updateComposerChrome();
  syncComposerSendButton();
  renderMessageQueue();
  els.taskInput.focus();
}

function cancelQueueEdit({ keepComposer = false } = {}) {
  if (!editingQueueId) return;
  editingQueueId = null;
  if (!keepComposer) {
    attachedContext.length = 0;
    renderImageChips();
    els.taskInput.value = "";
    resizeTextarea();
  }
  updateComposerChrome();
  syncComposerSendButton();
  renderMessageQueue();
  els.taskInput?.focus();
}

function reorderQueuedMessage(fromId, toId) {
  if (!fromId || !toId || fromId === toId) return;
  const fromIndex = messageQueue.findIndex((item) => item.id === fromId);
  const toIndex = messageQueue.findIndex((item) => item.id === toId);
  if (fromIndex < 0 || toIndex < 0) return;
  const [item] = messageQueue.splice(fromIndex, 1);
  messageQueue.splice(toIndex, 0, item);
  renderMessageQueue();
}

function sendQueuedMessageNow(id) {
  const index = messageQueue.findIndex((item) => item.id === id);
  if (index < 0) return;
  if (editingQueueId === id) {
    cancelQueueEdit({ keepComposer: false });
  }
  const [item] = messageQueue.splice(index, 1);
  messageQueue.unshift(item);
  renderMessageQueue();
  if (isRunning) {
    stopAgent();
    return;
  }
  void drainMessageQueue();
}

function queuedMessagePreview(item) {
  if (item.text.trim()) return item.text.trim();
  if (item.selections?.length) {
    return item.selections.map((sel) => selectionChipLabel(sel)).join(", ");
  }
  if (item.files?.length) {
    return `Attached: ${item.files.map((f) => (f.path ? f.path.split("/").pop() : f.project)).join(", ")}`;
  }
  if (item.images?.length) {
    return `${item.images.length} image${item.images.length === 1 ? "" : "s"}`;
  }
  return "Follow-up";
}

function renderMessageQueue() {
  const root = els.messageQueue;
  if (!root) return;

  if (messageQueue.length === 0) {
    root.classList.add("hidden");
    root.innerHTML = "";
    return;
  }

  const countLabel = messageQueue.length === 1 ? "1 queued" : `${messageQueue.length} queued`;
  root.classList.remove("hidden");
  root.innerHTML = `
    <div class="message-queue-header">
      <div class="message-queue-status">
        <span class="message-queue-icon codicon codicon-list-ordered" aria-hidden="true"></span>
        <span class="message-queue-count">${escapeHTML(countLabel)}</span>
        <span class="message-queue-hint">Runs after the current task · drag to reorder</span>
      </div>
      <button type="button" class="message-queue-clear" data-queue-clear title="Clear queue">Clear</button>
    </div>
    <div class="message-queue-list" role="list">
      ${messageQueue
        .map((item, index) => {
          const preview = queuedMessagePreview(item);
          const attachCount =
            (item.images?.length || 0) + (item.files?.length || 0) + (item.selections?.length || 0);
          const isEditing = editingQueueId === item.id;
          return `
        <div class="message-queue-item${isEditing ? " is-editing" : ""}" data-queue-id="${escapeHTML(item.id)}" draggable="true" role="listitem">
          <span class="message-queue-handle" title="Drag to reorder" aria-hidden="true">
            <span class="codicon codicon-gripper"></span>
          </span>
          <span class="message-queue-index">${index + 1}</span>
          ${attachCount > 0 ? `<span class="message-queue-attach codicon codicon-attach" title="${attachCount} attachment${attachCount === 1 ? "" : "s"}" aria-hidden="true"></span>` : ""}
          <button type="button" class="message-queue-text" data-queue-edit-text="${escapeHTML(item.id)}" title="Edit queued message">${escapeHTML(preview)}</button>
          <div class="message-queue-actions">
            <button type="button" class="message-queue-action" data-queue-edit="${escapeHTML(item.id)}" title="Edit">Edit</button>
            <button type="button" class="message-queue-action message-queue-send-now" data-queue-send-now="${escapeHTML(item.id)}" title="Stop current and send this next">Send now</button>
            <button type="button" class="message-queue-action message-queue-remove" data-queue-remove="${escapeHTML(item.id)}" aria-label="Remove queued message" title="Remove">
              <span class="codicon codicon-close" aria-hidden="true"></span>
            </button>
          </div>
        </div>`;
        })
        .join("")}
    </div>
  `;

  root.querySelector("[data-queue-clear]")?.addEventListener("click", (event) => {
    event.preventDefault();
    clearMessageQueue();
    els.taskInput?.focus();
  });
}

async function drainMessageQueue() {
  if (isRunning || drainingMessageQueue || messageQueue.length === 0) return;
  drainingMessageQueue = true;
  try {
    while (messageQueue.length > 0) {
      if (isRunning) break;
      const next = messageQueue.shift();
      renderMessageQueue();
      if (!next) continue;

      attachedContext.length = 0;
      for (const img of next.images || []) attachedContext.push(img);
      for (const file of next.files || []) attachedContext.push(file);
      for (const sel of next.selections || []) attachedContext.push(sel);
      renderImageChips();
      els.chatWelcome?.classList.add("hidden");
      els.messages.querySelector(".session-loading-spinner")?.remove();
      await runTask(next.text || "");
    }
  } finally {
    drainingMessageQueue = false;
  }
}

function resizeTextarea() {
  els.taskInput.style.height = "auto";
  els.taskInput.style.height = Math.min(els.taskInput.scrollHeight, 120) + "px";
  updateComposerSendState();
}

function setRunning(running) {
  isRunning = running;
  // Keep the composer editable while running so follow-ups can be queued.
  els.taskInput.disabled = false;
  updateComposerChrome();
  syncComposerSendButton();
  if (!running) {
    void refreshGitFileStatus();
  }
  // Refresh Created Plan status (Building… / Build / Complete) when run state flips.
  if (activePlanContent && !pendingPlanApproval) {
    const items = parsePlanChecklist(activePlanContent);
    const complete = items.length > 0 && items.every((item) => item.done);
    renderActivePlan(activePlanContent, {
      mode: running ? "progress" : complete ? "progress" : "paused",
    });
  }
}

function stopAgent() {
  if (activeAskUser && !activeAskUser.resolved && !activeAskUser.historical) {
    void submitAskUserAnswers({ cancelled: true });
  }
  chatAbortController?.abort();
}

function defaultSessionTitle(title) {
  const trimmed = String(title || "").trim();
  if (!trimmed || trimmed === "New chat") return DEFAULT_SESSION_TITLE;
  return trimmed;
}

function deriveAgentTitleFromTask(task) {
  const text = String(task || "")
    .trim()
    .replace(/\n/g, " ")
    .replace(/\s+/g, " ");
  if (!text) return "";
  const chars = [...text];
  const max = 42;
  if (chars.length <= max) return text;
  return `${chars.slice(0, max - 1).join("")}…`;
}

function resolveAgentTitleClient(serverTitle, localTitle, firstUserContent) {
  const local = defaultSessionTitle(localTitle);
  const server = defaultSessionTitle(serverTitle);
  if (!isPlaceholderSessionTitle(local) && isPlaceholderSessionTitle(server)) return local;
  if (!isPlaceholderSessionTitle(server)) return server;
  if (!isPlaceholderSessionTitle(local)) return local;
  const fromTask = deriveAgentTitleFromTask(firstUserContent);
  if (fromTask && !isPlaceholderSessionTitle(fromTask)) {
    return fromTask;
  }
  return DEFAULT_SESSION_TITLE;
}

async function syncProjectForAgent(meta) {
  if (meta?.project) {
    if (meta.project !== currentProject) {
      await selectProjectByName(meta.project, true);
    }
    return;
  }
  if (currentProject) {
    await selectProjectByName("", true);
  }
}

function isPlaceholderSessionTitle(title) {
  const trimmed = String(title || "").trim();
  return (
    !trimmed ||
    trimmed === "New chat" ||
    trimmed === DEFAULT_SESSION_TITLE
  );
}

/** Empty-tab cleanup: only true untitled placeholders, not renameable leftovers. */
function isEmptyAgentPlaceholderTitle(title) {
  const trimmed = String(title || "").trim();
  return !trimmed || trimmed === "New chat" || trimmed === DEFAULT_SESSION_TITLE;
}

async function runTask(task, opts = {}) {
  const { images: imagesToSend, files: filesToSend, selections: selectionsToSend } = partitionAttachedContext();
  if (imagesToSend.length > 0 && !providerSupportsVision()) {
    showToast(visionUnsupportedHint(), "error", { duration: 6000 });
    return;
  }

  const selectionPrefix = buildSelectionContextPrefix(selectionsToSend);
  let taskPayload = `${selectionPrefix}${task || ""}`.trim();
  if (!taskPayload && filesToSend.length > 0) {
    const names = filesToSend.map((f) => (f.path ? f.path.split("/").pop() : f.project)).join(", ");
    taskPayload = `Please review and work with the attached file(s): ${names}`;
  }
  if (!taskPayload && selectionsToSend.length > 0) {
    taskPayload = `${selectionPrefix}Please review the attached selection(s).`.trim();
  }

  const currentAgent = agentThreads.find((agent) => agent.id === currentAgentId);
  const keepExistingTitle = currentAgent?.title && !isPlaceholderSessionTitle(currentAgent.title);
  const selectionTitle = selectionsToSend[0]
    ? `Selection · ${selectionsToSend[0].path ? selectionsToSend[0].path.split("/").pop() : "code"}`
    : "";
  const firstMessageTitle =
    deriveAgentTitleFromTask(task) ||
    selectionTitle ||
    deriveAgentTitleFromTask(taskPayload);
  upsertLocalAgent({
    id: currentAgentId,
    title: keepExistingTitle
      ? currentAgent.title
      : (!isPlaceholderSessionTitle(firstMessageTitle) ? firstMessageTitle : DEFAULT_SESSION_TITLE),
    project: currentProject || "",
    updatedAt: new Date().toISOString(),
  });
  renderSessionBar();
  hideWelcome();
  const currentTurnCount = els.messages.querySelectorAll(".chat-turn").length;
  addMessage("user", task, {
    images: imagesToSend,
    files: filesToSend,
    selections: selectionsToSend,
    index: currentTurnCount,
  });

  currentAssistantBody = addMessage("assistant", "", { index: currentTurnCount + 1 });
  currentActivityFeed = currentAssistantBody.closest(".turn-content")?.querySelector(".activity-feed");

  await executeChatRun(taskPayload, imagesToSend, filesToSend, opts);
}

async function executeChatRun(task, images, files = [], opts = {}) {
  activityItems = new Map();
  pendingWritePaths = [];
  errorShownThisRun = false;
  assistantHasContent = false;
  currentContentBlock = "";
  lastBlockType = "text";
  chatAbortController = new AbortController();
  // Show initial Thinking indicator in the chat bubble
  showWorkingPlaceholderIfNeeded(currentAssistantBody, "thinking", "");

  if (opts.preservePlan && activePlanContent) {
    // Build kickoff: keep the approved plan card and flip it to Building…
    planWorkspaceState = "building";
    planRevisionMode = false;
  } else {
    const checklist = parsePlanChecklist(activePlanContent || "");
    const planStillOpen =
      activePlanAgentId === currentAgentId &&
      checklist.some((item) => !item.done);
    if (planStillOpen && activePlanContent) {
      planWorkspaceState = "building";
      planRevisionMode = false;
    } else {
      // Clear the active plan widget at the start of each new run.
      // Todos from a previous turn must not bleed into a new request  -  they'll
      // reappear only if this run emits its own manage_plan / plan.md event.
      activePlanAgentId = null;
      activePlanContent = "";
      planWorkspaceState = "idle";
      planRevisionMode = false;
      syncViewTabs();
      if (els.activePlanContainer) {
        els.activePlanContainer.classList.add("hidden");
        els.activePlanContainer.innerHTML = "";
      }
    }
  }

  setRunning(true);

  try {
    const res = await fetch("/api/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        task,
        sessionId: currentSessionId,
        agentId: currentAgentId,
        activeProject: currentProject || "",
        config: currentConfig,
        autoApprove: !!currentConfig.autoApprove,
        images: images.map((img) => ({ dataUrl: img.dataUrl, mimeType: img.mimeType })),
        files: files.map((f) => ({ project: f.project || currentProject || "", path: f.path || "", isDir: !!f.isDir })),
      }),
      signal: chatAbortController.signal,
    });

    attachedContext.length = 0;
    renderImageChips();

    if (!res.ok || !res.body) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `Request failed (${res.status})`);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";

    // Coalesce streamed-token re-renders into at most one paint per animation
    // frame. Re-parsing the whole markdown + re-highlighting code on EVERY
    // token is O(n^2) and freezes the page on long responses ("Page
    // Unresponsive"). rAF batching keeps the UI responsive.
    let renderScheduled = false;
    const flushRender = (final = false) => {
      renderScheduled = false;
      if (currentAssistantBody) {
        currentAssistantBody.innerHTML = renderMarkdown(currentContentBlock);
        // Syntax highlighting re-walks and re-tokenizes every code block in the
        // message. Doing that on each frame costs more than the markdown parse
        // itself and is pure waste while the code is still being written — the
        // final flush (and the finally block) highlight the finished message.
        if (final) enhanceMessageCode(currentAssistantBody);
      }
      scrollChat();
    };
    const scheduleRender = () => {
      if (renderScheduled) return;
      renderScheduled = true;
      // Each flush re-parses the whole block, so per-frame repaints are O(n)
      // per frame — fine for a normal reply, quadratic for the 100k-token
      // answers Kimi can produce with a large completion budget. Past a few
      // screenfuls, step down to a fixed interval so the main thread stays free
      // for input and scrolling.
      if (currentContentBlock.length > LARGE_REPLY_CHARS) {
        setTimeout(() => flushRender(false), LARGE_REPLY_RENDER_MS);
      } else {
        requestAnimationFrame(() => flushRender(false));
      }
    };
    const appendToken = (content) => {
      if (content.trim()) {
        assistantHasContent = true;
        beginAssistantResponse(currentAssistantBody);
      }
      if (lastBlockType !== "text" && currentAssistantBody) {
        const turnContent = currentAssistantBody.closest(".turn-content");
        if (turnContent) {
          if (currentAssistantBody) {
            stopAllStreamingIndicators(turnContent);
            currentAssistantBody.classList.remove("streaming");
          }
          const newBody = document.createElement("div");
          newBody.className = "turn-body agent-response streaming";
          turnContent.appendChild(newBody);
          currentAssistantBody = newBody;
          currentContentBlock = "";
          lastBlockType = "text";
        }
      }
      currentContentBlock += content;
      scheduleRender();
    };

    while (true) {
      const { done, value } = await reader.read();
      if (done) break;

      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = lines.pop() || "";

      for (const line of lines) {
        if (!line.trim()) continue;
        handleEvent(JSON.parse(line), currentAssistantBody, appendToken);
      }
    }

    if (buffer.trim()) {
      handleEvent(JSON.parse(buffer), currentAssistantBody, appendToken);
    }

    flushRender(true);
  } catch (error) {
    if (error.name === "AbortError") {
      if (currentAssistantBody && !assistantHasContent) {
        currentAssistantBody.innerHTML = "";
        currentAssistantBody.classList.remove("streaming");
        setTurnStreaming(currentAssistantBody, false);
      }
      addStoppedBanner();
      errorShownThisRun = true;
    } else {
      markServerUnreachable();
      if (!errorShownThisRun) {
        addActivityItem(error.message, "error", null, error.message);
        errorShownThisRun = true;
      }
    }
  } finally {
    chatAbortController = null;
    if (currentAssistantBody) {
      const turnContent = currentAssistantBody.closest(".turn-content");
      if (turnContent) {
        cleanupFinishedTurnPlaceholders(turnContent);
      }
      stopAllStreamingIndicators(currentAssistantBody.closest(".turn-content"));
      currentAssistantBody.classList.remove("streaming");
      setTurnStreaming(currentAssistantBody, false);
      enhanceMessageCode(currentAssistantBody);
    } else {
      const lastTurnContent = els.messages?.querySelector(".chat-turn:last-of-type .turn-content");
      if (lastTurnContent) {
        cleanupFinishedTurnPlaceholders(lastTurnContent);
      }
    }
    currentAssistantBody = null;
    currentActivityFeed = null;
    setRunning(false);
    const openPath = currentFilePath;
    projectTreeCache = {};
    await loadApps(currentProject);
    if (currentProject && openPath) {
      await openFile(openPath, true, { silent: true });
    }
    await refreshAgents();
    scheduleBrainPanelRefresh();
    scheduleMemoryPanelRefresh();
    scheduleUsagePanelRefresh();
    els.taskInput.focus();
    if (!drainingMessageQueue) {
      void drainMessageQueue();
    }
  }
}

function handleEvent(event, assistantBody, appendToken) {
  switch (event.type) {
    case "agent_title": {
      // Rename untitled agents from the truncated first user message.
      const title = String(event.content || "").trim();
      if (title) {
        const current = agentThreads.find((agent) => agent.id === currentAgentId);
        const resolvedTitle = resolveAgentTitleClient(title, current?.title, "");
        upsertLocalAgent({
          id: currentAgentId,
          title: resolvedTitle,
          project: current?.project || currentProject || "",
          updatedAt: new Date().toISOString(),
        });
        renderSessionBar();
      }
      break;
    }
    case "retry":
      showReconnectingState(assistantBody, event.content || "Reconnecting to AI provider...");
      addActivityItem(event.content || "Reconnecting to AI provider...", "retry", RECONNECT_ACTIVITY_KEY);
      break;
    case "retry_ok":
      resolveActivityItem(RECONNECT_ACTIVITY_KEY, "Connection restored  -  continuing...", "done", "reconnect-ok");
      clearReconnectRetryItems(assistantBody);
      break;
    case "token":
      appendToken(event.content || "");
      break;
    case "reasoning":
      if (event.content) appendReasoningDelta(assistantBody, event.content);
      break;
    case "route": {
      const provider = String(event.content || "").trim();
      const model = String(event.output || "").trim();
      const modelLabel = shortModelLabel(model) || model;
      if (provider || model) {
        const feed = getActivityFeed();
        if (feed) {
          const item = document.createElement("div");
          item.className = "activity-item sui-route-item";
          item.innerHTML = `
            ${providerLogoHTML(provider, model)}
            <span class="activity-label">SuiCode routed to ${escapeHTML(modelLabel || "model")}</span>
          `;
          feed.appendChild(item);
        }
      }
      break;
    }
    case "failover": {
      const toProvider = String(event.output || "").trim();
      const toModel = String(event.args || "").trim();
      const toLabel = shortModelLabel(toModel) || toModel || toProvider;
      const feed = getActivityFeed();
      if (feed && (toProvider || toModel)) {
        const item = document.createElement("div");
        item.className = "activity-item sui-failover-item";
        item.innerHTML = `
          ${providerLogoHTML(toProvider, toModel)}
          <span class="activity-label">SuiCode failover to ${escapeHTML(toLabel || "model")}</span>
        `;
        feed.appendChild(item);
      }
      break;
    }
    case "continue": {
      // The agent nudged itself on after a cut-off or stalled reply: a quiet
      // status row, not text inside the answer.
      const feed = getActivityFeed();
      if (feed) {
        const item = document.createElement("div");
        item.className = "activity-item sui-continue-item";
        item.innerHTML = `
          <span class="codicon codicon-debug-continue"></span>
          <span class="activity-label">${escapeHTML(String(event.content || "Continuing"))}</span>
        `;
        feed.appendChild(item);
      }
      break;
    }
    case "budget": {
      const feed = getActivityFeed();
      if (feed) {
        const item = document.createElement("div");
        item.className = "activity-item sui-budget-item";
        const total = typeof event.costUSD === "number" ? ` (total $${event.costUSD.toFixed(4)})` : "";
        item.innerHTML = `
          <span class="codicon codicon-warning"></span>
          <span class="activity-label">${escapeHTML(String(event.content || "Spend budget exceeded"))}${total}</span>
        `;
        feed.appendChild(item);
      }
      break;
    }
    case "tool_call":
      showWorkingPlaceholderIfNeeded(assistantBody, event.name, event.args);
      if (isFileTool(event.name)) {
        const path = extractPath(event.args);
        pendingWritePaths.push(path);
        if (!isSpinuiPath(path)) {
          addPendingFileActivity(event.name, path);
        }
      } else if (event.name === "run_command") {
        if (currentConfig.autoApprove) {
          addAutoApprovedCommandCard(
            extractCommand(event.args),
            extractCwd(event.args),
          );
        } else {
          addActivityItem("Waiting for command approval...", "pending", `cmd-${Date.now()}`);
        }
      } else if (event.name === "ask_user") {
        // Interactive card arrives via user_question; no pending activity row.
      } else if (event.name === "check_page") {
        addPageCheckCard({ args: event.args }, { running: true });
      }
      break;
    case "command_approval":
      if (!event.approvalId) break;
      getActivityFeed()?.querySelectorAll(".activity-item.pending").forEach((el) => {
        if (el.textContent?.includes("command approval")) el.remove();
      });
      {
        // In YOLO mode tool_call already drew a "running" card, but a command
        // the checker can't vouch for still asks: the approval card replaces it.
        const command = event.command || extractCommand(event.args);
        const asCalled = extractCommand(event.args);
        const early = [...(getActivityFeed()?.querySelectorAll('.command-card.state-running[data-auto-approved="true"]') || [])]
          .reverse()
          .find((card) => card.dataset.command === command || card.dataset.command === asCalled);
        early?.remove();
        addCommandApprovalCard(event.approvalId, command, event.name || extractCwd(event.args), event.content || "");
      }
      break;
    case "tool_approval":
      if (!event.approvalId) break;
      addToolApprovalCard(event.approvalId, event.content, event.name, event.args, { summary: event.summary || "" });
      break;
    case "user_question":
      if (!event.approvalId) break;
      {
        const questions = parseAskUserQuestions(event);
        if (questions.length) {
          showAskUserQuestions(event.approvalId, questions);
        }
      }
      break;
    case "plan_approval":
      if (!event.approvalId) break;
      activePlanAgentId = currentAgentId;
      activePlanExpanded = true;
      activePlanContent = event.content || "";
      planWorkspaceState = "review";
      planRevisionMode = false;
      {
        const planPath = event.path || agentPlanRelativePath(currentAgentId);
        const project = event.name || currentProject || "";
        const content = event.content || "";
        pendingPlanApproval = {
          approvalId: event.approvalId,
          content,
          project,
          planPath,
        };
        pendingPlanReviewPath = planPath;
        // Open a first-class plan review instead of exposing internal memory files.
        void openPlanForReview(planPath, project);
        renderActivePlan(content, { mode: "review", approvalId: event.approvalId, planPath });
        setPlanReviewLock(true);
        pauseTurnForApprovalGate(assistantBody);
      }
      break;
    case "tool_result":
      if (isFileTool(event.name)) {
        const path = event.path || extractPath(event.args) || pendingWritePaths.shift() || extractPathFromOutput(event.output);
        if (event.error) {
          addFileChangeCard({
            path,
            change: "error",
            error: event.error,
            tool: event.name,
          });
          if (path) {
            pendingWritePaths = pendingWritePaths.filter((p) => p !== path);
          }
        } else {
          const change = event.change || changeFromTool(event.name);
          addFileChangeCard({
            path,
            change,
            oldContent: event.oldContent || "",
            newContent: event.newContent || "",
            linesAdded: event.linesAdded || 0,
            linesRemoved: event.linesRemoved || 0,
            tool: event.name,
          });
          if (change !== "deleted") {
            void liveSyncProjectFiles(path, change, event.newContent || "");
          } else {
            void liveSyncProjectFiles(path, change);
          }
        }
      } else if (event.name === "run_command") {
        if (event.error) {
          addCommandResultCard(event.error, event.output, true);
        } else {
          addCommandResultCard(event.output || "Command completed", event.output, false);
          // Successful builds are also written into project memory.
          scheduleMemoryPanelRefresh();
        }
      } else if (event.name === "manage_plan") {
        if (!event.error && event.output) {
          activePlanAgentId = currentAgentId;
          // After an approved set (or append progress), show progress mode.
          if (!pendingPlanApproval) {
            activePlanExpanded = false;
          }
          renderActivePlan(event.output, { mode: pendingPlanApproval ? "review" : "progress" });
        }
      } else if (event.name === "ask_user") {
        // Summary card is added when the user submits; avoid duplicates on stream resume.
        if (event.error) {
          addActivityItem(event.error, "error");
        }
      } else if (event.name === "remember") {
        if (!event.error) {
          scheduleMemoryPanelRefresh();
        }
      } else if (event.name === "project_brain" || event.name === "spinui_skills") {
        if (!event.error) {
          scheduleBrainPanelRefresh();
        }
      } else if (event.name === "check_page") {
        addPageCheckCard(event);
      }
      // Revert to "Thinking of next steps..." placeholder while model decides next action
      showWorkingPlaceholderIfNeeded(assistantBody, "thinking_next_steps", "");
      break;
    case "skills": {
      const skills = (event.content || "").split(",").filter(Boolean);
      if (skills.length > 0) {
        setTurnSkillBadges(assistantBody, skills);
      }
      break;
    }
    case "git_commit": {
      const feed = getActivityFeed();
      if (feed) {
        const item = document.createElement("div");
        item.className = "activity-item git-commit-item";
        item.innerHTML = `
          <span class="codicon codicon-git-commit"></span>
          <span class="activity-label">${escapeHTML(event.content || `Committed ${event.name || ""}`)}</span>
          ${event.output ? `<code class="git-commit-mini-hash">${escapeHTML(event.output.slice(0, 7))}</code>` : ""}
        `;
        feed.appendChild(item);
      }
      window.FileHistory?.onCommit?.(event.name || currentProject);
      void refreshGitFileStatus();
      break;
    }
    case "lint": {
      const feed = getActivityFeed();
      if (feed && event.content) {
        const item = document.createElement("div");
        item.className = "activity-item lint-feedback-item";
        const issueCount = (event.content.match(/### /g) || []).length;
        item.innerHTML = `
          <span class="codicon codicon-warning"></span>
          <span class="activity-label">Lint: ${issueCount} file${issueCount !== 1 ? "s" : ""} with issues  -  auto-fixing...</span>
        `;
        feed.appendChild(item);
      }
      break;
    }
    // "context" (which system-prompt profile was picked) and "prefetch"
    // (read-only tool cache warm-up) are internal tuning details. They say
    // nothing the user can act on and prefetch fires repeatedly within a
    // single turn, so they are deliberately not rendered. Do not add them
    // back as activity rows.
    case "context":
    case "prefetch":
      break;
    case "config":
      // Provider/model for this run. Recorded on the turn rather than the feed
      // so it stays available for the usage badge without adding a row.
      setTurnRunConfig(assistantBody, event.content, event.name);
      break;
    case "usage":
      recordTurnUsage(assistantBody, event);
      break;
    case "test":
      addTestPassedCard(event);
      break;
    case "test_failure":
      addTestFailureCard(event);
      break;
    case "error_pattern":
      if (event.content) {
        addActivityItem("Recurring failure detected — correcting approach", "retry", `errpat-${event.step || 0}`, event.content);
      }
      break;
    case "done":
      if (event.answer?.trim()) {
        assistantHasContent = true;
        assistantBody.innerHTML = renderMarkdown(event.answer);
        assistantBody.classList.remove("streaming");
        setTurnStreaming(assistantBody, false);
        enhanceMessageCode(assistantBody);
      } else if (!assistantHasContent) {
        assistantBody.innerHTML = "";
        assistantBody.classList.remove("streaming");
        setTurnStreaming(assistantBody, false);
      }
      if (assistantBody) {
        cleanupFinishedTurnPlaceholders(assistantBody.closest(".turn-content"));
      }
      if (event.partial) {
        addPartialCompleteBanner(event.step);
      } else {
        addRunCompleteBanner();
      }
      break;
    case "error":
      resolveActivityItem(RECONNECT_ACTIVITY_KEY, "Connection failed", "error", "reconnect-failed");
      if (!errorShownThisRun) {
        addActivityItem(event.error || "Unknown error", "error", null, event.error);
        errorShownThisRun = true;
      }
      break;
  }
  scrollChat();
}

function isFileTool(name) {
  return ["write_file", "append_file", "edit_file", "delete_file", "delete_dir"].includes(name);
}

function agentPlanRelativePath(agentId = currentAgentId) {
  return `.spinui/plan.md`;
}

function isAgentMemoryPath(path) {
  if (!path) return false;
  const norm = path.replace(/\\/g, "/");
  // Hide the folder itself (".spinui") and anything under it.
  return norm
    .split("/")
    .some((segment) => segment === ".spinui");
}

function isSpinuiPath(path) {
  return isAgentMemoryPath(path);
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

/** Stream Kimi / thinking-model reasoning into a collapsible block (not the answer). */
// A reasoning stream is the single highest-volume thing the UI receives: Kimi
// K3 on high/max thinks for tens of thousands of characters, delivered as
// thousands of few-character deltas. Writing each one straight to the DOM meant
// a full read-modify-write of the accumulated transcript plus a layout
// invalidation per delta — quadratic work that pinned the main thread and
// produced Chrome's "Page Unresponsive". Deltas are buffered and appended once
// per frame instead, and the retained transcript is capped.
const REASONING_MAX_CHARS = 200000;
const pendingReasoning = { body: null, assistantBody: null, text: "", scheduled: false };

function flushReasoning() {
  pendingReasoning.scheduled = false;
  const { body, assistantBody, text } = pendingReasoning;
  pendingReasoning.text = "";
  if (!body || !text) return;
  // The turn can be torn down mid-stream (session switch, chat cleared); don't
  // pour deltas into a detached node and don't keep it alive via the fast path.
  if (!body.isConnected) {
    pendingReasoning.body = null;
    pendingReasoning.assistantBody = null;
    return;
  }

  // appendChild of a new text node is O(delta); `textContent +=` is O(total).
  body.appendChild(document.createTextNode(text));
  let len = Number(body.dataset.reasoningLen || "0") + text.length;
  // Drop the oldest chunks rather than let a long run grow the node without
  // bound — the tail is what tells the user what the agent is doing now.
  while (len > REASONING_MAX_CHARS && body.childNodes.length > 1) {
    const first = body.firstChild;
    len -= first.length || 0;
    body.removeChild(first);
    body.dataset.trimmed = "true";
  }
  // A single burst can exceed the cap on its own, leaving one oversized node
  // that the loop above cannot shrink. Cut from the front of it.
  const only = body.firstChild;
  if (len > REASONING_MAX_CHARS && only && typeof only.deleteData === "function") {
    only.deleteData(0, len - REASONING_MAX_CHARS);
    len = REASONING_MAX_CHARS;
    body.dataset.trimmed = "true";
  }
  body.dataset.reasoningLen = String(len);

  if (assistantBody) showWorkingPlaceholderIfNeeded(assistantBody, "thinking", "");
}

function appendReasoningDelta(assistantBody, delta) {
  if (!assistantBody || !delta) return;
  // Fast path for the overwhelming majority of deltas: same turn as the last
  // one, so skip the DOM walk and just extend the buffer.
  if (pendingReasoning.body && pendingReasoning.assistantBody === assistantBody) {
    pendingReasoning.text += delta;
    if (!pendingReasoning.scheduled) {
      pendingReasoning.scheduled = true;
      requestAnimationFrame(flushReasoning);
    }
    return;
  }
  const turn = assistantBody.closest(".chat-turn") || assistantBody.closest(".turn-content")?.parentElement;
  const host = turn?.querySelector(".turn-content") || assistantBody.parentElement;
  if (!host) {
    showWorkingPlaceholderIfNeeded(assistantBody, "thinking", "");
    return;
  }

  let details = host.querySelector(".agent-reasoning");
  if (!details) {
    details = document.createElement("details");
    details.className = "agent-reasoning";
    details.open = false;
    const summary = document.createElement("summary");
    summary.className = "agent-reasoning-summary";
    const label = document.createElement("span");
    label.className = "text-shimmer";
    label.style.setProperty("--spread", `${"Agent thinking traces".length * 2}px`);
    label.textContent = "Agent thinking traces";
    summary.append(label);
    const body = document.createElement("pre");
    body.className = "agent-reasoning-body";
    details.append(summary, body);
    // Place before the current assistant body / first response block.
    const anchor = host.querySelector(".turn-body.agent-response") || assistantBody;
    host.insertBefore(details, anchor);
  }

  const body = details.querySelector(".agent-reasoning-body");
  if (!body) return;
  // A new turn owns a new <pre>; land whatever is buffered on the old one first.
  if (pendingReasoning.body && pendingReasoning.body !== body) flushReasoning();
  pendingReasoning.body = body;
  pendingReasoning.assistantBody = assistantBody;
  pendingReasoning.text += delta;
  if (!pendingReasoning.scheduled) {
    pendingReasoning.scheduled = true;
    requestAnimationFrame(flushReasoning);
  }
}

function showWorkingPlaceholderIfNeeded(assistantBody, toolName, argsStr) {
  if (!assistantBody) return;
  // A pending plan review means the agent is parked on the user, not working.
  // Tool results can still land after the gate opens; don't let them repaint a
  // progress indicator underneath the "Plan ready" card.
  if (pendingPlanApproval) return;
  if (activeAskUser && !activeAskUser.resolved && !activeAskUser.historical) return;

  let icon = "codicon-gear";
  let text = "Working...";
  let showAnimatedDots = true;

  if (["read_file", "list_dir", "list_projects", "git_history", "diff_files", "list_images"].includes(toolName)) {
    icon = "codicon-book";
    const path = extractPath(argsStr);
    text = path ? `Reading ${fileNameFromPath(path)}...` : "Reading files...";
  } else if (toolName === "grep_files") {
    icon = "codicon-search";
    text = "Searching files...";
  } else if (toolName === "web_search" || toolName === "fetch_url") {
    icon = "codicon-globe";
    text = "Searching web...";
  } else if (toolName === "explore") {
    icon = "codicon-telescope";
    text = "Exploring the codebase...";
  } else if (toolName === "fan_out") {
    icon = "codicon-type-hierarchy";
    text = "Running parallel lookups...";
  } else if (toolName === "remember") {
    icon = "codicon-lightbulb";
    text = "Saving to project memory...";
  } else if (toolName === "recall") {
    icon = "codicon-history";
    text = "Recalling project memory...";
  } else if (toolName === "rename_project") {
    icon = "codicon-symbol-file";
    text = "Renaming project...";
  } else if (toolName === "lint_code") {
    icon = "codicon-checklist";
    text = "Checking code quality...";
  } else if (toolName === "undo") {
    icon = "codicon-discard";
    text = "Undoing changes...";
  } else if (toolName === "manage_plan") {
    icon = "codicon-checklist";
    text = "Planning...";
  } else if (toolName === "ask_user") {
    icon = "codicon-comment-discussion";
    text = "Asking a follow-up...";
    showAnimatedDots = false;
  } else if (toolName === "design_tool") {
    icon = "codicon-paintcan";
    text = "Designing UI...";
  } else if (toolName === "project_brain") {
    icon = "codicon-book";
    text = "Updating project brain (.spinui)...";
  } else if (toolName === "use_skill") {
    icon = "codicon-extensions";
    text = "Loading skill...";
  } else if (toolName === "check_page") {
    icon = "codicon-browser";
    text = "Checking the page in a browser...";
  } else if (toolName === "look_at_site") {
    icon = "codicon-eye";
    let site = "";
    try {
      const parsed = typeof argsStr === "string" ? JSON.parse(argsStr || "{}") : argsStr;
      site = String(parsed?.url || "").replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "");
    } catch {}
    text = site ? `Looking at ${site}...` : "Looking at a website...";
  } else if (toolName === "run_command") {
    icon = "codicon-terminal";
    const cmd = extractCommand(argsStr);
    text = cmd ? `${truncateCommand(cmd)}...` : "Running command...";
  } else if (isFileTool(toolName)) {
    icon = "codicon-file-code";
    const path = extractPath(argsStr);
    text = path ? `Writing ${fileNameFromPath(path)}...` : "Writing file...";
  } else if (toolName === "edit_file") {
    icon = "codicon-edit";
    const path = extractPath(argsStr);
    text = path ? `Editing ${fileNameFromPath(path)}...` : "Editing file...";
  } else if (toolName === "lint_code") {
    icon = "codicon-check";
    text = "Linting code...";
  } else if (toolName === "thinking") {
    // No spinner icon for thinking; use animated text dots instead.
    icon = "";
    text = "Thinking";
  } else if (toolName === "thinking_next_steps") {
    // Keep this lightweight and text-only while the model decides next action.
    icon = "";
    text = "Thinking of next steps";
  } else if (toolName === "connection_restored") {
    icon = "codicon-pass-filled";
    text = "Connection restored  -  continuing...";
    showAnimatedDots = false;
  }

  // Show a thinking indicator in the body if no content yet
  if (!assistantHasContent) {
    const extraRowClass = toolName === "connection_restored" ? " connection-restored" : "";
    const iconHtml = icon ? `<span class="tool-state-icon codicon ${icon}"></span>` : "";
    // Strip static ellipsis; animated trailing dots sit as normal punctuation on the baseline.
    const label = showAnimatedDots ? String(text).replace(/\.+$/, "") : text;
    const dotsHtml = showAnimatedDots ? `<span class="typing-dots" aria-hidden="true"></span>` : "";
    const html = `<div class="agent-tool-state-row${extraRowClass}">${iconHtml}<span class="tool-state-text">${escapeHTML(label)}${dotsHtml}</span></div>`;
    assistantBody.innerHTML = html;
    beginAssistantResponse(assistantBody);
  }
}

function changeFromTool(name) {
  if (name === "delete_file" || name === "delete_dir") return "deleted";
  if (name === "append_file") return "appended";
  return "modified";
}

function extractCommand(args) {
  try {
    const parsed = typeof args === "string" ? JSON.parse(args || "{}") : args;
    return parsed?.command || "";
  } catch {
    const match = String(args).match(/"command"\s*:\s*"([^"]+)"/);
    return match ? match[1] : "";
  }
}

function extractCwd(args) {
  try {
    const parsed = typeof args === "string" ? JSON.parse(args || "{}") : args;
    return parsed?.cwd || "";
  } catch {
    const match = String(args).match(/"cwd"\s*:\s*"([^"]+)"/);
    return match ? match[1] : "";
  }
}

function fileNameFromPath(path) {
  return path.split("/").pop() || path;
}

function changeBadge(change) {
  switch (change) {
    case "created":
      return { label: "Created", className: "badge-created" };
    case "modified":
      return { label: "Modified", className: "badge-modified" };
    case "appended":
      return { label: "Updated", className: "badge-modified" };
    case "deleted":
      return { label: "Deleted", className: "badge-deleted" };
    case "error":
      return { label: "Failed", className: "badge-error" };
    default:
      return { label: "Changed", className: "badge-modified" };
  }
}

function addPendingFileActivity(toolName, path) {
  const feed = getActivityFeed();
  if (!feed) return;
  const label =
    toolName === "delete_file" || toolName === "delete_dir"
      ? `Removing ${path}`
      : toolName === "append_file"
        ? `Appending to ${path}`
        : toolName === "edit_file"
          ? `Editing ${path}`
          : `Writing ${path}`;
  addActivityItem(label, "pending", path);
}

function truncationErrorHint(error) {
  const raw = String(error || "").toLowerCase();
  if (!raw.includes("truncated") && !raw.includes("incomplete")) {
    return "";
  }
  return `<p class="file-change-hint">The agent usually recovers on its own. If the run stops, send: <em>continue  -  write the file in smaller parts using append_file</em></p>`;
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
    review: ["Ready for review", "View the plan, then click Build in chat to start implementing."],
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
      ? "Ask for changes, or click Build…"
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
    showToast(feedback ? "Feedback sent. The agent is revising the plan." : "Plan rejected.", "info", { duration: 3200 });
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
    // The agent revising an approved plan keeps its ticked steps, so say how
    // much is already done instead of presenting finished work as new.
    const stepLabel = `${total} step${total === 1 ? "" : "s"}`;
    const meta = completed > 0
      ? `${stepLabel} · ${completed} already done · review the rest`
      : `${stepLabel} · review, then build`;
    const card = document.createElement("div");
    card.className = "plan-ready-notice";
    card.innerHTML = `
      <span class="plan-ready-icon"><span class="codicon codicon-checklist" aria-hidden="true"></span></span>
      <span class="plan-ready-copy">
        <strong>Plan ready</strong>
        <span>${meta}</span>
      </span>
      <span class="plan-ready-actions">
        <button type="button" class="plan-ready-open">View plan</button>
        <button type="button" class="plan-ready-revise">Request changes</button>
        <button type="button" class="plan-ready-approve">Approve plan <span class="codicon codicon-thumbsup" aria-hidden="true"></span></button>
      </span>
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
  card.className = "command-card state-cancelled resolved";
  card.innerHTML = `
    <div class="command-card-head">
      <span class="codicon codicon-terminal command-card-icon"></span>
      <div class="command-card-meta">
        <span class="command-card-title">${escapeHTML(truncateCommand(command))}</span>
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

function setCommandCardResult(card, { isError, output, error }) {
  const command = card.dataset.command || "";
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
        <span class="command-card-title">${escapeHTML(truncateCommand(command))}</span>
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

  const capitalized = binaryName.charAt(0).toUpperCase() + binaryName.slice(1);
  return `Running ${capitalized}`;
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

  const card =
    feed.querySelector(".command-card.state-running") ||
    feed.querySelector(".command-card.resolved:last-of-type");

  if (card) {
    setCommandCardResult(card, {
      isError,
      output: isError ? "" : output || message,
      error: isError ? message || output : "",
    });
    return;
  }

  const fallback = document.createElement("div");
  fallback.className = `command-card state-done resolved${isError ? " is-error" : " is-success"}`;
  setCommandCardResult(fallback, { isError, output, error: isError ? message : "" });
  feed.appendChild(fallback);
}

function setProjectPill(name) {
  void refreshGitFileStatus();
}

function addRunCompleteBanner() {
  const feed = getActivityFeed();
  if (!feed) return;
  
  if (feed.querySelector(".run-complete-banner")) return; // Prevent duplicates
  
  const changes = feed.querySelectorAll(".file-change-card:not(.is-error)").length;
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

function addPartialCompleteBanner(maxSteps) {
  const feed = getActivityFeed();
  if (!feed) return;
  if (feed.querySelector(".run-partial-banner")) return;
  const changes = feed.querySelectorAll(".file-change-card:not(.is-error)").length;
  const limit = Number(maxSteps) > 0 ? Number(maxSteps) : null;
  const title = limit ? `Step limit reached (${limit} rounds)` : "Step limit reached";
  // Refresh explorer if changes were made
  if (window.explorerNeedsRefresh && currentProject) {
    void refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
    window.explorerNeedsRefresh = false;
  }
  
  const subtext =
    changes > 0
      ? `${changes} file change${changes === 1 ? "" : "s"} already saved. Send "continue" or describe what's left to keep building.`
      : 'Send "continue" or describe what is left to keep building.';
  const card = document.createElement("div");
  card.className = "run-partial-banner";
  card.innerHTML = `
    <div class="run-partial-head">
      <span class="run-partial-icon-wrap">${PAUSE_ICON_SVG}</span>
      <div class="run-partial-meta">
        <span class="run-partial-title">${escapeHTML(title)}</span>
        <span class="run-partial-sub">${escapeHTML(subtext)}</span>
      </div>
      <span class="change-badge badge-stopped">Paused</span>
    </div>
  `;
  feed.appendChild(card);
  scrollChat();
}

function clearPendingActivity() {
  const feed = getActivityFeed();
  if (!feed) return;
  feed.querySelectorAll(".activity-item.pending").forEach((el) => el.remove());
  activityItems.clear();
  pendingWritePaths = [];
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

  const changes = feed.querySelectorAll(".file-change-card:not(.is-error)").length;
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

function extractPath(args) {
  if (!args) return "file";
  if (typeof args === "object" && args.path) {
    return String(args.path);
  }
  try {
    const parsed = typeof args === "string" ? JSON.parse(args || "{}") : args;
    return parsed?.path || "file";
  } catch {
    const match = String(args).match(/"path"\s*:\s*"([^"]+)"/);
    return match ? match[1] : "file";
  }
}

function extractPathFromOutput(output) {
  const match = String(output || "").match(/to\s+(.+)$/i);
  return match ? match[1] : "file";
}

function hideWelcome() {
  els.chatWelcome?.classList.add("hidden");
}

function showWelcome() {
  els.chatWelcome?.classList.remove("hidden");
}

function formatTimeMarkup(date = new Date()) {
  const label = date.toLocaleTimeString(undefined, {
    hour: "numeric",
    minute: "2-digit",
    hour12: true,
  });
  const title = date.toLocaleString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    hour12: true,
  });
  return `<time class="turn-time" datetime="${date.toISOString()}" title="${escapeHTML(title)}">${escapeHTML(label)}</time>`;
}

function setTurnStreaming(body, isStreaming) {
  const turn = body?.closest(".chat-turn");
  if (turn) {
    turn.classList.toggle("is-streaming", isStreaming);
    if (!isStreaming) {
      turn.classList.remove("is-waiting");
    }
  }
}

async function handleRevert(turnEl) {
  if (!currentAgentId) return;

  // Retrieve message index from data attribute assigned on load, falling back to DOM queries
  let turnIndex = parseInt(turnEl.dataset.messageIndex, 10);
  if (isNaN(turnIndex)) {
    const turns = Array.from(els.messages.querySelectorAll(".chat-turn"));
    turnIndex = turns.indexOf(turnEl);
  }
  if (turnIndex === -1) return;

  const confirmed = await confirmRevertMessage();
  if (!confirmed) {
    return;
  }

  showGlobalLoading("Reverting chat and files...");
  
  try {
    const res = await fetch(`/api/agent/revert?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(currentAgentId)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ turnIndex })
    });
    
    hideGlobalLoading();
    
    if (!res.ok) {
      const data = await res.json();
      showToast(data.error || "Failed to revert", "error");
      return;
    }
    
    const data = await res.json();
    if (data.problems?.length) {
      const shown = data.problems.slice(0, 3).join("; ");
      const more = data.problems.length > 3 ? ` (and ${data.problems.length - 3} more)` : "";
      showToast(`Chat reverted, but some files were left as they are: ${shown}${more}`, "warning", {
        duration: 10000,
      });
    } else if (data.skipped?.length) {
      showToast(
        `Chat reverted, but files in ${data.skipped.join(", ")} could not be rolled back — that commit no longer exists.`,
        "warning",
        { duration: 7000 }
      );
    } else {
      showToast("Reverted successfully", "success");
    }
    const fallbackText = turnEl.querySelector('.user-brief-text')?.textContent || "";
    
    // Put the reverted prompt back in the composer so it can be edited and resent.
    // The server truncated history to this point, so the resend is an ordinary turn.
    if (data.revertedText || fallbackText) {
      els.taskInput.value = data.revertedText || fallbackText;
      resizeTextarea();
      els.taskInput.focus();
    }
    
    // Reload the agent to refresh UI and state
    await restoreChatFromAgent(currentAgentId);
  } catch (err) {
    hideGlobalLoading();
    console.error("Revert error:", err);
    showToast("Network error during revert", "error");
  }
}

function beginAssistantResponse(body) {
  if (!body) return;
  const turn = body.closest(".chat-turn");
  if (turn) {
    turn.classList.remove("is-waiting");
    turn.classList.add("is-streaming");
  }
  body.classList.add("streaming");
  setTurnStreaming(body, true);
}

function imagePreviewSrc(img) {
  return img?.dataUrl || img?.url || "";
}

function renderUserBriefFiles(files) {
  if (!files?.length) return "";
  return `
    <div class="user-brief-files">
      ${files.map((file) => {
        const name = escapeHTML(file.path ? file.path.split("/").pop() : file.project);
        const icon = fileIconSrc(file.path ? file.path.split("/").pop() : file.project, file.isDir, false);
        return `
          <span class="image-chip" title="${escapeHTML(file.path || file.project || "")}">
            <span class="image-chip-fallback"><img src="${icon}" alt="" width="16" height="16" decoding="async" /></span>
            <span class="image-chip-name">${name}</span>
          </span>
        `;
      }).join("")}
    </div>
  `;
}

function renderUserBriefSelections(selections) {
  if (!selections?.length) return "";
  return `
    <div class="user-brief-files">
      ${selections.map((sel) => {
        const label = escapeHTML(selectionChipLabel(sel));
        const icon = fileIconSrc(sel.path ? sel.path.split("/").pop() : "selection", false, false);
        return `
          <span class="image-chip" title="${escapeHTML(sel.path || "selection")}">
            <span class="image-chip-fallback"><img src="${icon}" alt="" width="16" height="16" decoding="async" /></span>
            <span class="image-chip-name">${label}</span>
          </span>
        `;
      }).join("")}
    </div>
  `;
}

function renderUserBriefImages(images) {
  if (!images?.length) return "";
  return `
    <div class="user-brief-images">
      ${images.map((img) => {
        const src = escapeHTML(imagePreviewSrc(img));
        const name = escapeHTML(img.filename || "image");
        if (!src) return "";
        return `
          <button type="button" class="image-preview-trigger user-brief-image-btn" data-image-src="${src}" title="Preview ${name}" aria-label="Preview ${name}">
            <img class="user-brief-image" src="${src}" alt="" loading="lazy" />
          </button>`;
      }).join("")}
    </div>`;
}

function setupUserBriefCollapse(turn) {
  const clip = turn?.querySelector(".user-brief-clip");
  if (!clip) return;

  // A fade alone doesn't tell anyone the text is clickable, so a clipped brief
  // also gets an explicit toggle button underneath it.
  const toggleBtn = document.createElement("button");
  toggleBtn.type = "button";
  toggleBtn.className = "user-brief-toggle hidden";
  const setToggleLabel = (expanded) => {
    toggleBtn.innerHTML = `
      <span class="codicon codicon-chevron-${expanded ? "up" : "down"}" aria-hidden="true"></span>
      <span>${expanded ? "Show less" : "Show more"}</span>
    `;
    toggleBtn.setAttribute("aria-expanded", String(expanded));
  };
  setToggleLabel(false);
  clip.insertAdjacentElement("afterend", toggleBtn);

  const applyCollapseState = () => {
    clip.classList.remove("is-expanded", "is-collapsible");
    clip.classList.add("is-collapsed");
    const needsCollapse = clip.scrollHeight > clip.clientHeight + 1;
    if (!needsCollapse) {
      clip.classList.remove("is-collapsed");
      clip.removeAttribute("role");
      clip.removeAttribute("tabindex");
      clip.removeAttribute("aria-expanded");
      clip.removeAttribute("aria-label");
      toggleBtn.classList.add("hidden");
      return;
    }

    clip.classList.add("is-collapsible");
    clip.setAttribute("role", "button");
    clip.tabIndex = 0;
    clip.setAttribute("aria-expanded", "false");
    clip.setAttribute("aria-label", "Show full message");
    toggleBtn.classList.remove("hidden");
    setToggleLabel(false);
  };

  const toggle = () => {
    if (!clip.classList.contains("is-collapsible")) return;
    const selection = window.getSelection?.();
    if (selection && String(selection).trim()) return;

    const expanded = !clip.classList.contains("is-expanded");
    clip.classList.toggle("is-expanded", expanded);
    clip.classList.toggle("is-collapsed", !expanded);
    clip.setAttribute("aria-expanded", String(expanded));
    clip.setAttribute("aria-label", expanded ? "Hide full message" : "Show full message");
    setToggleLabel(expanded);
  };

  toggleBtn.addEventListener("click", (event) => {
    event.stopPropagation();
    toggle();
  });
  clip.addEventListener("click", toggle);
  clip.addEventListener("keydown", (event) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      toggle();
    }
  });

  requestAnimationFrame(applyCollapseState);
}

async function handleCopyBrief(turnEl, button) {
  const text = turnEl?.querySelector(".user-brief-text")?.textContent?.trim() || "";
  if (!text) {
    showToast?.("Nothing to copy", "warning");
    return;
  }
  const copied = await copyTextToClipboard(text);
  if (!copied) {
    showToast?.("Could not copy to clipboard", "error");
    return;
  }
  const icon = button?.querySelector(".copy-action-icon, .codicon");
  setCopyActionIcon(icon, "check");
  button?.classList.add("is-copied");
  button?.setAttribute("title", "Copied");
  setTimeout(() => {
    setCopyActionIcon(icon, "copy");
    button?.classList.remove("is-copied");
    button?.setAttribute("title", "Copy prompt");
  }, 1600);
}

function addMessage(role, content, { images = [], files = [], selections = [], index = null } = {}) {
  hideWelcome();

  const turn = document.createElement("article");
  turn.className = `chat-turn ${role}`;
  if (index !== null) {
    turn.dataset.messageIndex = index;
  }
  const time = formatTimeMarkup();

  if (role === "user") {
    const textBlock = content
      ? `<div class="user-brief-clip"><p class="user-brief-text">${escapeHTML(content)}</p></div>`
      : "";
    turn.innerHTML = `
      <div class="turn-rail" aria-hidden="true">
        <span class="rail-node user-node">${BRIEF_ICON_SVG}</span>
        <span class="rail-line"></span>
      </div>
      <div class="turn-content">
        <header class="turn-header">
          <span class="turn-kicker">Your brief</span>
          <div class="turn-header-meta">
            <button type="button" class="copy-brief-btn" title="Copy prompt" aria-label="Copy prompt">
              <span class="codicon codicon-copy copy-action-icon" aria-hidden="true"></span>
            </button>
            <button type="button" class="revert-btn" title="Edit and resend (reverts subsequent changes)" aria-label="Edit message">
              <span class="svg-icon revert-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" width="14" height="14"><path d="M3 7v6h6M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"/></svg></span>
            </button>
            ${time}
          </div>
        </header>
        <div class="turn-body user-brief">
          ${renderUserBriefSelections(selections)}
          ${renderUserBriefFiles(files)}
          ${textBlock}
          ${renderUserBriefImages(images)}
        </div>
      </div>
    `;
    let group = document.createElement("div");
    group.className = "chat-turn-group";
    els.messages.appendChild(group);
    group.appendChild(turn);
    setupUserBriefCollapse(turn);
    scrollChat({ force: true });

    const revertBtn = turn.querySelector(".revert-btn");
    revertBtn.addEventListener("click", () => handleRevert(turn));

    const copyBtn = turn.querySelector(".copy-brief-btn");
    copyBtn?.addEventListener("click", () => handleCopyBrief(turn, copyBtn));

    return turn.querySelector(".turn-body");
  }

  turn.innerHTML = `
    <div class="turn-rail" aria-hidden="true">
      <span class="rail-node agent-node">${AGENT_AVATAR_HTML}</span>
      <span class="rail-line"></span>
    </div>
    <div class="turn-content">
      <header class="turn-header">
        <span class="turn-kicker">SpinUI</span>
        <span class="streaming-pill" aria-label="Loading">
          <span class="loading-dots"><span></span><span></span><span></span></span>
        </span>
        <div class="turn-header-meta">
          <span class="turn-badges" aria-label="Run context"></span>
          ${time}
        </div>
      </header>
      <div class="turn-body agent-response${content ? " streaming" : ""}">${content ? renderMarkdown(content) : ""}</div>
    </div>
  `;

  const lastGroup = els.messages.querySelector(".chat-turn-group:last-of-type");
  if (lastGroup) {
    lastGroup.appendChild(turn);
  } else {
    const group = document.createElement("div");
    group.className = "chat-turn-group";
    els.messages.appendChild(group);
    group.appendChild(turn);
  }
  const body = turn.querySelector(".turn-body");
  if (!content) {
    turn.classList.add("is-waiting");
  } else {
    turn.classList.add("is-streaming");
  }
  if (content) enhanceMessageCode(body);
  scrollChat();
  return body;
}

function stopAllStreamingIndicators(turnContent) {
  if (!turnContent) return;
  turnContent.querySelectorAll(".turn-body.agent-response.streaming").forEach(el => {
    el.classList.remove("streaming");
  });
  turnContent.querySelectorAll(".turn-body.agent-response").forEach(el => {
    el.classList.remove("streaming");
  });
}

// An approval gate hands control back to the user, so the turn must stop
// advertising progress: the animated dots and header pill otherwise keep
// running and read as "still generating". Bodies stay attached so the stream
// can resume into them once the gate is resolved.
function pauseTurnForApprovalGate(body) {
  const target = body || currentAssistantBody;
  if (!target) return;
  const turnContent = target.closest(".turn-content");
  (turnContent || target).querySelectorAll(".agent-tool-state-row, .typing-dots").forEach((el) => el.remove());
  stopAllStreamingIndicators(turnContent);
  target.classList.remove("streaming");
  setTurnStreaming(target, false);
}

function cleanupFinishedTurnPlaceholders(turnContent) {
  if (!turnContent) return;
  const bodies = Array.from(turnContent.querySelectorAll(".turn-body.agent-response"));
  const hasActivityFeed = !!turnContent.querySelector(".activity-feed-wrapper");
  const hasActualText = bodies.some(body => {
    const text = body.textContent.trim();
    const hasPlaceholder = body.querySelector(".agent-tool-state-row") || body.querySelector(".agent-working-placeholder");
    return text.length > 0 && !hasPlaceholder;
  });

  bodies.forEach((body) => {
    const isPlaceholder = !!(body.querySelector(".agent-tool-state-row") || body.querySelector(".agent-working-placeholder"));
    if (isPlaceholder) {
      if (hasActualText || hasActivityFeed) {
        body.remove();
      } else {
        body.innerHTML = "";
      }
    }
  });
}

function getActivityFeed() {
  if (currentActivityFeed && (!isRunning || lastBlockType === "feed")) return currentActivityFeed;

  if (!currentAssistantBody) {
    const feeds = els.messages.querySelectorAll(".activity-feed");
    return feeds[feeds.length - 1] || null;
  }

  const turnContent = currentAssistantBody.closest(".turn-content");
  if (!turnContent) return null;

  if (currentAssistantBody) {
    stopAllStreamingIndicators(turnContent);
    currentAssistantBody.classList.remove("streaming");
  }

  const wrapper = document.createElement("div");
  wrapper.className = "activity-feed-wrapper";
  const feed = document.createElement("div");
  feed.className = "activity-feed";
  wrapper.appendChild(feed);
  
  turnContent.appendChild(wrapper);
  currentActivityFeed = feed;
  lastBlockType = "feed";
  
  return feed;
}

function formatErrorDetail(detail) {
  const raw = String(detail || "").trim();
  const postMatch = raw.match(/^Post\s+"[^"]+":\s*(.+)$/s);
  if (postMatch) {
    return postMatch[1].trim();
  }
  const providerMatch = raw.match(/^[^:]+:\s*connection closed unexpectedly/i);
  if (providerMatch) {
    return "Connection closed before the response finished.";
  }
  return raw;
}

function logoBrandForModel(provider, model) {
  const p = String(provider || "").toLowerCase();
  const m = String(model || "").toLowerCase();
  if (p === "suicode") return "suicode";
  if (m.includes("deepseek") || p === "deepseek") return "deepseek";
  if (m.includes("kimi") || m.includes("moonshot") || p === "moonshot") return "moonshot";
  if (m.includes("gpt-") || m.includes("openai") || p === "openai") return "openai";
  if (m.includes("claude") || p === "anthropic") return "anthropic";
  if (m.includes("gemini") || p === "gemini") return "gemini";
  if (m.includes("qwen")) return "qwen";
  if (m.includes("llama") || m.includes("meta")) return "meta";
  if (m.includes("grok") || p === "xai" || p === "grok") return "grok";
  if (p === "groq") return "groq";
  if (p === "openrouter") return "openrouter";
  return p || "unknown";
}

function providerLogoHTML(provider, model) {
  const brand = logoBrandForModel(provider, model);
  const files = {
    suicode: "/images/spinui_logo.svg",
    deepseek: "/images/providers/deepseek.svg",
    moonshot: "/images/providers/kimi.svg",
    openai: "/images/providers/openai.svg",
    anthropic: "/images/providers/claude.svg",
    gemini: "/images/providers/gemini.svg",
    qwen: "/images/providers/qwen.svg",
    meta: "/images/providers/meta.svg",
    grok: "/images/providers/grok.svg",
    groq: "/images/providers/groq.svg",
    openrouter: "/images/providers/openrouter.svg",
  };
  if (files[brand]) {
    return `<span class="provider-logo" data-brand="${escapeHTML(brand)}" aria-hidden="true"><img src="${files[brand]}" alt="" width="16" height="16"></span>`;
  }
  const paths = {
    deepseek: '<path fill="currentColor" d="M12 2c3.2 0 5.4 1.6 6.8 4.1 1.1 1.9 1.4 4.1.8 6.2-.5 1.9-1.8 3.5-3.5 4.4 1.2.6 2.2 1.6 2.7 2.9.2.6-.2 1.2-.8 1.2H6c-.6 0-1-.6-.8-1.2.5-1.3 1.5-2.3 2.7-2.9-1.7-.9-3-2.5-3.5-4.4-.6-2.1-.3-4.3.8-6.2C6.6 3.6 8.8 2 12 2zm0 2.2c-2.3 0-3.9 1.1-4.9 2.8-.8 1.4-1 3-.5 4.6.5 1.6 1.8 2.9 3.4 3.4.6.2 1.3.3 2 .3s1.4-.1 2-.3c1.6-.5 2.9-1.8 3.4-3.4.5-1.6.3-3.2-.5-4.6C15.9 5.3 14.3 4.2 12 4.2z"/>',
    openai: '<path fill="currentColor" d="M22.28 9.82a6 6 0 0 0-.52-4.91 6.05 6.05 0 0 0-6.51-2.9A6.06 6.06 0 0 0 4.98 4.18a6 6 0 0 0-4 2.9 6.05 6.05 0 0 0 .75 7.1 6 6 0 0 0 .51 4.91 6.05 6.05 0 0 0 6.51 2.9A6 6 0 0 0 13.26 24a6.06 6.06 0 0 0 5.77-4.21 6 6 0 0 0 4-2.9 6.06 6.06 0 0 0-.75-7.07zM13.26 22.43a4.48 4.48 0 0 1-2.88-1.04l.14-.08 4.78-2.76a.8.8 0 0 0 .39-.68v-6.74l2.02 1.17a.07.07 0 0 1 .04.05v5.58a4.5 4.5 0 0 1-4.49 4.5zM3.6 18.3a4.47 4.47 0 0 1-.54-3.01l.15.08 4.78 2.76a.77.77 0 0 0 .78 0l5.84-3.37v2.33a.08.08 0 0 1-.03.06L9.74 19.95a4.5 4.5 0 0 1-6.14-1.65zm-1.26-10.4a4.49 4.49 0 0 1 2.37-1.98V11.6a.77.77 0 0 0 .39.68l5.81 3.35-2.02 1.17a.08.08 0 0 1-.07 0l-4.83-2.79A4.5 4.5 0 0 1 2.34 7.87zm16.6 3.86-5.84-3.39 2.02-1.16a.08.08 0 0 1 .07 0l4.83 2.79a4.49 4.49 0 0 1-.69 8.11v-5.68a.79.79 0 0 0-.4-.67zm2.01-3.03-.14-.08-4.77-2.78a.78.78 0 0 0-.79 0L9.41 9.23V6.9a.07.07 0 0 1 .03-.06l4.83-2.79a4.5 4.5 0 0 1 6.68 4.66zm-12.64 4.14-2.02-1.17a.08.08 0 0 1-.04-.05V6.07a4.5 4.5 0 0 1 7.38-3.45l-.14.08-4.78 2.76a.8.8 0 0 0-.39.68v6.73z"/>',
    anthropic: '<path fill="currentColor" d="M13.83 4.2h-3.66L4.5 19.8h3.07l1.17-3.12h6.52l1.17 3.12h3.07L13.83 4.2zm-3.2 9.6 1.83-4.89h.08l1.83 4.89H10.63z"/>',
    gemini: '<path fill="currentColor" d="M12 2c1.6 4.4 5.6 8.4 10 10-4.4 1.6-8.4 5.6-10 10C10.4 17.6 6.4 13.6 2 12 6.4 10.4 10.4 6.4 12 2z"/>',
    moonshot: '<path fill="currentColor" d="M15.2 3.1A9 9 0 1 0 20.9 15 7.2 7.2 0 0 1 15.2 3.1z"/>',
    groq: '<path fill="currentColor" d="M4 7.5A3.5 3.5 0 0 1 7.5 4h9A3.5 3.5 0 0 1 20 7.5v9a3.5 3.5 0 0 1-3.5 3.5h-9A3.5 3.5 0 0 1 4 16.5v-9zM8.2 8.5v7h2.1v-2.6h2.4c1.9 0 3.1-1.1 3.1-2.7s-1.2-1.7-3.2-1.7H8.2zm2.1 1.6h2c.8 0 1.2.3 1.2.9s-.4.9-1.2.9h-2V10.1z"/>',
    openrouter: '<path fill="currentColor" d="M3 12.5 12 4l9 8.5-2.1 1.9L12 8.3 5.1 14.4 3 12.5zm0 5.2L12 9.7l9 8-2.1 1.9-6.9-6.1-6.9 6.1L3 17.7z"/>',
    local: '<path fill="currentColor" d="M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1h-6v2h3v1.5H7V19h3v-2H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1zm1 2v8h14V7H5z"/>',
  };
  const inner = paths[brand] || '<path fill="currentColor" d="M12 4a8 8 0 1 1 0 16 8 8 0 0 1 0-16zm0 2.2a5.8 5.8 0 1 0 0 11.6 5.8 5.8 0 0 0 0-11.6z"/>';
  return `<span class="provider-logo" data-brand="${escapeHTML(brand)}" aria-hidden="true"><svg viewBox="0 0 24 24" width="14" height="14" focusable="false">${inner}</svg></span>`;
}

function providerSupportsVision(config = currentConfig) {
  const provider = String(config?.provider || "").toLowerCase();
  const model = String(config?.model || "").toLowerCase();
  if (provider === "suicode") return true;
  const visionHints = [
    "gpt-4o",
    "gpt-4-turbo",
    "gpt-4-vision",
    "gpt-5",
    "gpt-6",
    "gemini",
    "claude-", // every current Claude model reads images
    "kimi-k3",
    "deepseek-flash",
    "deepseek-v4.1-flash",
    "vision",
    "llava",
    "bakllava",
    "pixtral",
    "qwen-vl",
    "qwen2-vl",
    "llama-3.2",
    "llama-4",
  ];
  const nonVisionHints = [
    "deepseek-chat",
    "deepseek-reasoner",
    "deepseek-coder",
    "deepseek-v4-pro",
    "gpt-oss",
    "llama-3.3",
    "llama3.3",
    "qwen2.5-coder",
    "qwen2.5",
    "mistral",
    "mixtral",
    "codellama",
  ];

  if (visionHints.some((hint) => model.includes(hint))) return true;
  if (provider === "deepseek") return model.includes("vl") || model.includes("vision");
  if (provider === "gemini" || provider === "openai" || provider === "anthropic") return true;
  if (provider === "moonshot") return model.includes("kimi-k3") || model.includes("vision") || model.includes("vl");
  if (nonVisionHints.some((hint) => model.includes(hint)) && !model.includes("gemini")) return false;
  return false;
}

function visionUnsupportedHint(config = currentConfig) {
  const provider = providerByID(config?.provider);
  const label = provider?.name || config?.provider || "This provider";
  const model = config?.model ? ` (${config.model})` : "";
  return `${label}${model} does not support image attachments. Switch to Kimi K3, Gemini, OpenAI, or Anthropic Claude in Settings, or remove the attached image(s).`;
}

function friendlyError(text) {
  const raw = formatErrorDetail(text || "");
  if (
    raw.toLowerCase().includes("does not support image") ||
    raw.includes("image_url") ||
    raw.toLowerCase().includes("unknown variant")
  ) {
    return {
      title: "Images not supported with this model",
      hint: visionUnsupportedHint(),
    };
  }
  if (raw.includes("401") || raw.toLowerCase().includes("api key")) {
    return { title: "Invalid API key", hint: "Check the key in Settings, then try again." };
  }
  if (raw.includes("400") || raw.includes("deserialize")) {
    return { title: "Request failed  -  start a new agent and retry", hint: "This was a message-format issue. A new session should fix it." };
  }
  if (raw.includes("429")) {
    return { title: "Rate limit reached", hint: "Wait a moment, then try again." };
  }
  if (raw.toLowerCase().includes("timeout") || raw.toLowerCase().includes("deadline")) {
    return {
      title: "Request timed out",
      hint: "SpinUI retried automatically but the provider did not respond in time. Check your network, try again, use a smaller prompt, or switch models.",
    };
  }
  if (raw.toLowerCase().includes("failed after") && raw.toLowerCase().includes("attempt")) {
    return {
      title: "Could not reach AI provider",
      hint: "Several reconnect attempts failed. Check your internet connection and API key, then send your message again.",
    };
  }
  if (raw.toLowerCase().includes("truncated") || raw.toLowerCase().includes("incomplete") || raw.toLowerCase().includes("large file")) {
    return {
      title: "File too large for one write",
      hint: "The agent will usually retry automatically. If not, send: continue  -  use append_file in chunks under 4000 characters.",
    };
  }
  if (raw.toLowerCase().includes("max iterations")) {
    return {
      title: "Build ran out of steps",
      hint: "Progress may still be saved  -  send another message in this chat to continue.",
    };
  }
  if (
    raw.toLowerCase().includes("unexpected eof") ||
    raw.toLowerCase().includes("connection reset") ||
    raw.toLowerCase().includes("connection refused") ||
    raw.toLowerCase().includes("bad record mac") ||
    /\beof\b/i.test(raw)
  ) {
    return {
      title: "Connection to AI provider failed",
      hint: "The API closed the connection early. Check your network and API key, then try again.",
    };
  }
  return { title: "Something went wrong", hint: "Try New agent and send your request again." };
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

function showReconnectingState(assistantBody, _message) {
  // Status lives on the activity item so it can flip to "restored".
  // Do not leave a second copy in the turn body — after reconnect, tokens
  // open a new body and the old italic line would stay on screen.
  if (!assistantBody || assistantHasContent) return;
  const stale = assistantBody.querySelector(".agent-working-placeholder, .agent-tool-state-row");
  if (stale) {
    assistantBody.innerHTML = "";
    assistantBody.classList.remove("streaming");
    setTurnStreaming(assistantBody, false);
  }
}

function isReconnectStatusLabel(label) {
  return label.includes("Connection issue") || label.includes("Reconnecting to");
}

function clearReconnectRetryItems(assistantBody) {
  const scope = assistantBody?.closest(".turn-content")
    || currentAssistantBody?.closest(".turn-content")
    || els.messages;
  if (!scope) {
    activityItems.delete(RECONNECT_ACTIVITY_KEY);
    return;
  }

  scope.querySelectorAll(".activity-item.retry").forEach((el) => {
    const label = el.querySelector(".activity-label")?.textContent || "";
    if (isReconnectStatusLabel(label)) {
      el.remove();
    }
  });

  scope.querySelectorAll(".agent-working-placeholder.reconnecting").forEach((el) => {
    const body = el.closest(".turn-body");
    el.remove();
    if (body && !body.textContent.trim() && !body.querySelector(".agent-tool-state-row, .activity-item")) {
      body.remove();
    }
  });

  activityItems.delete(RECONNECT_ACTIVITY_KEY);
}

function resolveActivityItem(key, label, status = "done", extraClass = "") {
  const feed = getActivityFeed();
  if (!feed) return;
  if (activityItems.has(key)) {
    const existing = activityItems.get(key);
    existing.className = `activity-item ${status}${extraClass ? ` ${extraClass}` : ""}`;
    const labelEl = existing.querySelector(".activity-label");
    if (labelEl) labelEl.textContent = label;
    const icon = existing.querySelector(".check-icon, .codicon, .error-icon, .error-icon-wrap");
    if (icon) icon.outerHTML = renderStatusIcon(status);
    activityItems.delete(key);
    scrollChat();
    return;
  }
  addActivityItem(label, status, null, null, extraClass);
}

function addActivityItem(text, status = "done", pathKey = null, detail = null, extraClass = "") {
  const feed = getActivityFeed();
  if (!feed) return;

  const key = pathKey || text;
  if (status !== "pending" && status !== "retry" && activityItems.has(key)) {
    const existing = activityItems.get(key);
    
    if (status === "error") {
      const feed = getActivityFeed();
      if (!feed) return;
      const card = buildErrorCard(detail, text);
      feed.insertBefore(card, existing);
      existing.remove();
      activityItems.delete(key);
      scrollChat();
      return;
    } else {
      existing.className = `activity-item ${status}`;
      const label = existing.querySelector(".activity-label");
      if (label) label.textContent = text;
      const icon = existing.querySelector(".check-icon, .codicon, .error-icon, .error-icon-wrap");
      if (icon) icon.outerHTML = renderStatusIcon(status);
    }
    scrollChat();
    return;
  }

  if ((status === "pending" || status === "retry") && activityItems.has(key)) {
    const existing = activityItems.get(key);
    existing.className = `activity-item ${status}`;
    const labelEl = existing.querySelector(".activity-label");
    if (labelEl) labelEl.textContent = text;
    const icon = existing.querySelector(".check-icon, .codicon, .error-icon, .error-icon-wrap");
    if (icon) icon.outerHTML = renderStatusIcon(status);
    scrollChat();
    return;
  }

  const item = document.createElement("div");
  item.className = `activity-item ${status}${extraClass ? ` ${extraClass}` : ""}`;

  if (status === "error") {
    feed.appendChild(buildErrorCard(detail, text));
    scrollChat();
    return;
  } else {
    item.innerHTML = `
      ${renderStatusIcon(status)}
      <span class="activity-label">${escapeHTML(text)}</span>
    `;
  }

  feed.appendChild(item);
  if (status === "pending" || status === "retry") {
    activityItems.set(key, item);
  }
  scrollChat();
}

// highlight.js is superlinear on very large inputs, so a single giant file
// dumped into a fence can block the main thread for seconds. Leave those as
// plain text and skip blocks that are already highlighted.
const MAX_HIGHLIGHT_CHARS = 100000;

function enhanceMessageCode(container) {
  if (!container || !window.hljs) return;
  container.querySelectorAll("pre code").forEach((block) => {
    if (block.dataset.highlighted === "yes") return;
    if (block.textContent.length > MAX_HIGHLIGHT_CHARS) {
      block.dataset.highlighted = "yes";
      return;
    }
    hljs.highlightElement(block);
  });
}

function clearChatUI() {
  els.messages.querySelectorAll(".chat-turn, .chat-turn-group, .system-notice, .system-action-card, .session-loading-spinner").forEach((el) => el.remove());
  hideWelcome(); // Explicitly hide welcome to avoid flashing between navigations
  
  clearAskUserCard();
  if (els.activePlanContainer) {
    els.activePlanContainer.classList.add("hidden");
    els.activePlanContainer.innerHTML = "";
  }
  activePlanExpanded = false;
  // Reset plan ownership so a new/switched agent doesn't inherit the previous agent's todos
  activePlanAgentId = null;
  pendingPlanApproval = null;
  pendingPlanReviewPath = null;
  activePlanContent = "";
  planRevisionMode = false;
  planWorkspaceState = "idle";
  setPlanReviewLock(false);
  syncViewTabs();

  // Add a spinner while loading
  const spinner = document.createElement("div");
  spinner.className = "session-loading-spinner";
  spinner.innerHTML = `<img src="/images/ai.gif" class="ai-gif-avatar" width="24" height="24" alt="Loading session..." />`;
  els.messages.appendChild(spinner);
}

function resetWorkspaceUI() {
  currentProject = null;
  currentFilePath = null;
  currentFileContent = "";
  isDirty = false;
  openTabs = [];
  projectTreeCache = {};
  expandedProjects = new Set();
  collapsedFolders = new Set();
  seenFolders = new Set();
  explorerFilterText = "";
  Object.keys(fileStates).forEach((k) => delete fileStates[k]);
  els.explorerFilter.value = "";
  els.codeEditor.value = "";
  resetEditorPanel();
  setProjectPill(null);
  setDirty(false);
}

function titleFromAgentMeta(meta) {
  return defaultSessionTitle(meta?.title);
}

async function restoreChatFromAgent(agentId, { adoptProject = true } = {}) {
  clearChatUI();
  try {
    const res = await fetch(
      `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(agentId)}`
    );
    const data = await res.json();
    
    // Remove the spinner once data is fetched
    els.messages.querySelector(".session-loading-spinner")?.remove();
    
    const messages = data.messages || [];
    const meta = data.agent;
    if (meta) {
      const localEntry = agentThreads.find((item) => item.id === agentId);
      const firstUser = messages.find((msg) => msg.role === "user");
      const title = resolveAgentTitleClient(meta.title, localEntry?.title, firstUser?.content || "");
      const resolvedProject = meta.project || localEntry?.project || "";
      meta.project = resolvedProject;
      upsertLocalAgent({
        id: agentId,
        title,
        project: resolvedProject,
        updatedAt: meta.updatedAt || localEntry?.updatedAt || "",
      });
    }
    if (adoptProject) await syncProjectForAgent(meta);
    if (!messages.length) {
      if (currentProject) {
        const spinner = document.createElement("div");
        spinner.className = "session-loading-spinner";
        spinner.innerHTML = `<img src="/images/ai.gif" class="ai-gif-avatar" width="24" height="24" alt="" />`;
        els.messages.appendChild(spinner);
      } else {
        showWelcome();
      }
      return;
    }
    let msgIdx = 0;
    for (const msg of messages) {
      if (msg.role === "user") {
        addMessage("user", msg.content, { index: msgIdx });
      } else if (msg.role === "assistant") {
        const body = addMessage("assistant", msg.content || "", { index: msgIdx });
        enhanceMessageCode(body);
      }
      msgIdx++;
    }
  } catch {
    showWelcome();
  } finally {
    renderSessionBar();
    void refreshActivePlan();
    scrollChat({ force: true });
  }
}

function upsertLocalAgent(agent) {
  const idx = agentThreads.findIndex((item) => item.id === agent.id);
  if (idx >= 0) {
    agentThreads[idx] = { ...agentThreads[idx], ...agent };
  } else {
    agentThreads.unshift(agent);
  }
  saveAgentOrder();
}

async function switchAgent(agentId) {
  if (isRunning) return;
  if (agentId === currentAgentId) return;

  clearMessageQueue();

  const emptyCurrent = agentThreads.find((agent) => agent.id === currentAgentId);
  const isEmptyCurrent =
    emptyCurrent &&
    isEmptyAgentPlaceholderTitle(emptyCurrent.title) &&
    !els.messages.querySelector(".chat-turn");

  const oldAgentId = currentAgentId;

  currentAgentId = agentId;
  persistActiveAgentId(agentId);
  await restoreChatFromAgent(agentId);

  if (isEmptyCurrent) {
    agentThreads = agentThreads.filter((agent) => agent.id !== oldAgentId);
    saveAgentOrder();
    fetch(
      `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(oldAgentId)}`,
      { method: "DELETE" }
    ).catch(() => {});
  }

  renderSessionBar();
  els.taskInput.focus();
}

async function createNewAgent(withProjectContext = true) {
  if (isRunning) return;

  // Don't stack empty agent tabs — reuse the current unused one.
  const current = agentThreads.find((agent) => agent.id === currentAgentId);
  const currentIsEmpty =
    current &&
    isEmptyAgentPlaceholderTitle(current.title) &&
    !els.messages?.querySelector(".chat-turn");
  if (currentIsEmpty) {
    renderSessionBar();
    els.taskInput?.focus();
    return;
  }

  clearMessageQueue();

  const newId = crypto.randomUUID();
  upsertLocalAgent({
    id: newId,
    title: DEFAULT_SESSION_TITLE,
    project: withProjectContext ? (currentProject || "") : "",
    updatedAt: "",
  });
  currentAgentId = newId;
  persistActiveAgentId(newId);
  
  // Clear the active project if we don't want to carry it over.
  if (!withProjectContext && currentProject) {
    await selectProjectByName("", false);
  }
  clearChatUI();
  els.messages.querySelector(".session-loading-spinner")?.remove();
  
  if (!currentProject) {
    showWelcome();
  }
  renderSessionBar();
  els.taskInput.focus();
}

async function restoreCurrentAgent() {
  if (!currentProject) {
    if (!agentThreads.some((agent) => agent.id === currentAgentId)) {
      upsertLocalAgent({
        id: currentAgentId,
        title: DEFAULT_SESSION_TITLE,
        project: "",
        updatedAt: "",
      });
    }
    await restoreChatFromAgent(currentAgentId, { adoptProject: false });
    return;
  }

  const matches = agentThreads.filter((agent) => agent.project === currentProject);
  matches.sort((a, b) => String(b.updatedAt || "").localeCompare(String(a.updatedAt || "")));
  const match = matches[0];
  if (match) {
    currentAgentId = match.id;
    persistActiveAgentId(match.id);
  } else if (!agentThreads.some((agent) => agent.id === currentAgentId)) {
    upsertLocalAgent({
      id: currentAgentId,
      title: DEFAULT_SESSION_TITLE,
      project: currentProject,
      updatedAt: "",
    });
  }
  // Never adopt a different project from chat metadata on boot — the last
  // open folder is the source of truth.
  await restoreChatFromAgent(currentAgentId, { adoptProject: false });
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

const SETTINGS_TABS = ["model", "general", "websearch", "mcp", "skills"];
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

// parseMarkdown, CODE_LANG_LABELS, codeLanguageLabel, configureMarkdown,
// copyTextToClipboard, setupCodeBlockCopy, renderMarkdown  ->  extracted to /js/markdown.js

function scrollChat({ force = false } = {}) {
  const el = els.messages;
  if (!el) return;
  // While the user is reading earlier turns, leave their scroll position alone.
  if (!force && !chatStickToBottom) return;
  el.scrollTop = el.scrollHeight;
  chatStickToBottom = true;
}

function isChatNearBottom(threshold = CHAT_STICK_THRESHOLD_PX) {
  const el = els.messages;
  if (!el) return true;
  return el.scrollHeight - el.scrollTop - el.clientHeight <= threshold;
}

function initChatScrollBehavior() {
  const el = els.messages;
  if (!el || el.dataset.smartScrollBound === "1") return;
  el.dataset.smartScrollBound = "1";

  el.addEventListener(
    "scroll",
    () => {
      chatStickToBottom = isChatNearBottom();
    },
    { passive: true },
  );

  // Unpin immediately on intentional upward scroll so the next streamed token
  // doesn't yank the viewport back down before the scroll event settles.
  el.addEventListener(
    "wheel",
    (event) => {
      if (event.deltaY < 0) chatStickToBottom = false;
      else if (event.deltaY > 0 && isChatNearBottom()) chatStickToBottom = true;
    },
    { passive: true },
  );

  el.addEventListener(
    "touchstart",
    () => {
      chatTouchStartY = null;
    },
    { passive: true },
  );
  el.addEventListener(
    "touchmove",
    (event) => {
      const y = event.touches?.[0]?.clientY;
      if (typeof y !== "number") return;
      if (chatTouchStartY == null) {
        chatTouchStartY = y;
        return;
      }
      if (y > chatTouchStartY + 8) chatStickToBottom = false;
      else if (y < chatTouchStartY - 8 && isChatNearBottom()) chatStickToBottom = true;
    },
    { passive: true },
  );
}

const CHAT_STICK_THRESHOLD_PX = 96;
let chatStickToBottom = true;
let chatTouchStartY = null;

// escapeHTML  ->  extracted to /js/utils.js

async function refreshGitFileStatus() {
  if (!currentProject) return;
  try {
    const statusRes = await fetch(`/api/git/status?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(currentProject)}`);
    if (!statusRes.ok) return;
    const data = await statusRes.json();
    if (!data.status) return;
    Object.keys(fileStates).forEach((k) => {
      if (k.startsWith(currentProject + "/")) delete fileStates[k];
    });
    Object.keys(data.status).forEach((filePath) => {
      const stateCode = data.status[filePath];
      if (stateCode) fileStates[`${currentProject}/${filePath}`] = stateCode;
    });
    await renderExplorer({ preserveScroll: true });
  } catch (err) {
    console.debug("Failed to fetch git status:", err);
  }
}


// -- Turn badge helpers -------------------------------------------------
//
// These used to sit behind a handleEvent wrapper that reassigned the function
// and fell through to the original. Two registration points meant new event
// types kept getting added to one switch and dropped by the other, so the
// cases moved into handleEvent itself and only the helpers remain here.

function getTurnBadgesEl(assistantBody) {
  const turn = assistantBody?.closest(".chat-turn");
  return turn?.querySelector(".turn-badges") || null;
}

function setTurnSkillBadges(assistantBody, skills) {
  const container = getTurnBadgesEl(assistantBody);
  if (!container) return;

  container.querySelectorAll(".turn-badge-skill").forEach((el) => el.remove());
  for (const skill of skills) {
    const badge = document.createElement("span");
    const variant = skillBadgeVariant(skill);
    badge.className = `turn-badge turn-badge-skill${variant ? ` ${variant}` : ""}`;
    badge.title = `Active skill: ${skill}`;
    badge.textContent = skillShortName(skill);
    container.appendChild(badge);
  }
}

// -- Usage / cost reporting ---------------------------------------------
//
// The agent emits one "usage" event per LLM request with token counts, a cost
// estimate and latency. They accumulate onto the turn that produced them and
// render as a single badge, so a turn that took six model calls reads as one
// number rather than six rows in the activity feed.

// Per-turn running totals, keyed by the turn element.
const turnUsageTotals = new WeakMap();
// Provider/model for the current run, recorded from the "config" event.
const turnRunConfig = new WeakMap();

function getTurnEl(assistantBody) {
  return assistantBody?.closest(".chat-turn") || null;
}

function setTurnRunConfig(assistantBody, provider, model) {
  const turn = getTurnEl(assistantBody);
  if (!turn) return;
  turnRunConfig.set(turn, {
    provider: String(provider || "").trim(),
    model: String(model || "").trim(),
  });
  // A usage badge may already exist from a previous step; refresh its tooltip.
  renderTurnUsageBadge(assistantBody);
}

function recordTurnUsage(assistantBody, event) {
  const turn = getTurnEl(assistantBody);
  if (!turn) return;

  const totals = turnUsageTotals.get(turn) || {
    promptTokens: 0,
    completionTokens: 0,
    totalTokens: 0,
    costUSD: 0,
    latencyMs: 0,
    requests: 0,
    estimated: false,
  };

  totals.promptTokens += event.promptTokens || 0;
  totals.completionTokens += event.completionTokens || 0;
  // Providers that omit a total still give the two halves.
  totals.totalTokens +=
    event.totalTokens || (event.promptTokens || 0) + (event.completionTokens || 0);
  totals.costUSD += event.costUSD || 0;
  totals.latencyMs += event.latencyMs || 0;
  totals.requests += 1;
  if (event.usageEstimated) totals.estimated = true;

  turnUsageTotals.set(turn, totals);
  renderTurnUsageBadge(assistantBody);
  scheduleUsagePanelRefresh();
}

function formatTokenCount(n) {
  if (!n) return "0";
  if (n < 1000) return String(n);
  if (n < 1000000) return `${(n / 1000).toFixed(n < 10000 ? 1 : 0)}k`;
  return `${(n / 1000000).toFixed(1)}M`;
}

// Costs run to fractions of a cent, so a fixed 2dp would show every turn as
// $0.00. Widen the precision until the number actually says something.
function formatCostUSD(cost) {
  if (!cost) return "$0.00";
  if (cost >= 0.01) return `$${cost.toFixed(2)}`;
  if (cost >= 0.0001) return `$${cost.toFixed(4)}`;
  return "<$0.0001";
}

function renderTurnUsageBadge(assistantBody) {
  const turn = getTurnEl(assistantBody);
  if (!turn) return;
  const totals = turnUsageTotals.get(turn);
  if (!totals) return;
  const container = getTurnBadgesEl(assistantBody);
  if (!container) return;

  let badge = container.querySelector(".turn-badge-usage");
  if (!badge) {
    badge = document.createElement("span");
    badge.className = "turn-badge turn-badge-usage";
    container.appendChild(badge);
  }

  const cfg = turnRunConfig.get(turn);
  const tokens = formatTokenCount(totals.totalTokens);
  const cost = formatCostUSD(totals.costUSD);

  const tooltip = [
    cfg?.provider ? `${cfg.provider}${cfg.model ? ` · ${cfg.model}` : ""}` : "",
    `${totals.requests} request${totals.requests !== 1 ? "s" : ""}`,
    `${totals.promptTokens.toLocaleString()} in / ${totals.completionTokens.toLocaleString()} out`,
    `${cost}${totals.estimated ? " (estimated)" : ""}`,
    totals.latencyMs ? `${(totals.latencyMs / 1000).toFixed(1)}s model time` : "",
  ]
    .filter(Boolean)
    .join("\n");

  badge.title = tooltip;
  badge.innerHTML = `
    <span class="codicon codicon-dashboard" aria-hidden="true"></span>
    <span>${escapeHTML(tokens)} tok</span>
    <span class="turn-badge-usage-cost">${escapeHTML(cost)}</span>
  `;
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

function setTurnPhaseBadge(assistantBody, phase, detail) {
  const container = getTurnBadgesEl(assistantBody);
  if (!container) return;

  container.querySelectorAll(".turn-badge-phase").forEach((el) => el.remove());
  if (!phase) return;

  const badge = document.createElement("span");
  badge.className = "turn-badge turn-badge-phase";
  badge.textContent = phaseLabel(phase);
  if (detail) badge.title = detail;
  container.prepend(badge);
}

function skillShortName(name) {
  const map = {
    "react-builder": "React",
    "python-backend": "Python",
    "css-stylist": "CSS",
    debugger: "Debug",
    "database-designer": "DB",
    "api-builder": "API",
    "ui-animator": "Motion",
  };
  return map[name] || name.replace(/-/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

function skillBadgeVariant(name) {
  const map = {
    debugger: "turn-badge-debug",
    "react-builder": "turn-badge-react",
    "python-backend": "turn-badge-python",
    "css-stylist": "turn-badge-css",
    "database-designer": "turn-badge-db",
    "api-builder": "turn-badge-api",
    "ui-animator": "turn-badge-motion",
  };
  return map[name] || "";
}

function phaseLabel(phase) {
  const map = {
    planning: "Planning",
    coding: "Building",
    reviewing: "Reviewing",
    summarizing: "Summarizing",
  };
  return map[phase] || String(phase).replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

// -- Image upload (images.go) -------------------------------------------

let attachedContext = [];

function initImageUpload() {
  els.imageUploadButton?.addEventListener("click", (e) => {
    e.preventDefault();
    els.imageUploadInput?.click();
  });

  els.imageUploadInput?.addEventListener("change", async () => {
    const files = [...(els.imageUploadInput.files || [])];
    els.imageUploadInput.value = "";
    for (const file of files) {
      await attachImageFile(file);
    }
  });
}

async function handleComposerPaste(event) {
  const items = [...(event.clipboardData?.items || [])];
  const imageItems = items.filter((item) => item.type.startsWith("image/"));
  if (imageItems.length > 0) {
  event.preventDefault();
  for (const item of imageItems) {
    const file = item.getAsFile();
    if (file) {
      await attachImageFile(file);
    }
    }
    return;
  }

  // Capture candidate paste context for the report; scoring only treats large
  // pastes as an anti-gaming signal.
  const pastedText = event.clipboardData?.getData("text/plain") || "";
  if (pastedText) {
  }
}

function handleEditorPaste(event) {
  const pastedText = event.clipboardData?.getData("text/plain") || "";
  if (!pastedText) return;
}

async function attachImageFile(file) {
  if (!file) return;
  if (file.size > 5 * 1024 * 1024) {
    showToast(`Image ${file.name || "file"} is too large (max 5MB)`, "error");
    return;
  }
  try {
    const dataUrl = await fileToBase64(file);
    const res = await fetch("/api/image/upload", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        data: dataUrl,
        mimeType: file.type || "image/png",
        name: file.name || "pasted-image.png",
      }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "Upload failed");
    addImageChip({
      filename: data.filename || file.name || "image",
      dataUrl,
      mimeType: data.mimeType || file.type || "image/png",
      url: data.url,
    });
    if (!providerSupportsVision()) {
      showToast(visionUnsupportedHint(), "error", { duration: 6000 });
    } else {
      showToast(`Attached ${file.name || "image"}`, "success", { duration: 2000 });
    }
  } catch (error) {
    showToast(`Failed to upload ${file.name || "image"}: ${error.message}`, "error");
  }
}

function fileToBase64(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(new Error("Failed to read file"));
    reader.readAsDataURL(file);
  });
}

function addImageChip(image) {
  attachedContext.push(image);
  renderImageChips();
  updateComposerSendState();
}

function removeImageChip(index) {
  attachedContext.splice(index, 1);
  renderImageChips();
  updateComposerSendState();
}

function renderImageChips() {
  const chipBar = els.composerImageChips;
  if (!chipBar) return;

  if (attachedContext.length === 0) {
    chipBar.classList.add("hidden");
    chipBar.innerHTML = "";
    return;
  }

  chipBar.classList.remove("hidden");
  chipBar.innerHTML = attachedContext.map((item, i) => {
    if (item.type === "selection" || item.type === "file") {
      const isSelection = item.type === "selection";
      const fileName = item.path ? item.path.split("/").pop() : item.project || "selection";
      const label = escapeHTML(isSelection ? selectionChipLabel(item) : fileName);
      const icon = fileIconSrc(fileName, !isSelection && item.isDir, false);
      return `
      <span class="image-chip" title="${escapeHTML(item.path || item.project || "selection")}">
        <span class="image-chip-fallback"><img src="${icon}" alt="" width="16" height="16" decoding="async" /></span>
        <span class="image-chip-name">${label}</span>
        <button type="button" class="image-chip-remove" aria-label="Remove ${label}" data-index="${i}">
          <span class="codicon codicon-close"></span>
        </button>
      </span>`;
    }
    const preview = imagePreviewSrc(item);
    const name = escapeHTML(item.filename || "image");
    const thumb = preview
      ? `<button type="button" class="image-preview-trigger image-chip-thumb" data-image-src="${escapeHTML(preview)}" title="Preview ${name}" aria-label="Preview ${name}">
          <img src="${escapeHTML(preview)}" alt="" width="22" height="22" />
        </button>`
      : `<span class="image-chip-fallback codicon codicon-file-media" aria-hidden="true"></span>`;
    return `
    <span class="image-chip">
      ${thumb}
      <span class="image-chip-name">${name}</span>
      <button type="button" class="image-chip-remove" aria-label="Remove ${name}" data-index="${i}">
        <span class="codicon codicon-close"></span>
      </button>
    </span>`;
  }).join("");

  chipBar.querySelectorAll(".image-chip-remove").forEach((btn) => {
    btn.addEventListener("click", (event) => {
      event.stopPropagation();
      removeImageChip(Number(btn.dataset.index));
    });
  });
}

const imagePreviewState = {
  items: [],
  index: 0,
};

function imagePreviewCaptionFromTrigger(trigger) {
  return (
    trigger.getAttribute("aria-label")?.replace(/^Preview\s+/i, "") ||
    trigger.title?.replace(/^Preview\s+/i, "") ||
    ""
  );
}

function collectImagePreviewItems(trigger) {
  const group = trigger.closest(".composer-image-chips, .user-brief-images");
  const triggers = group
    ? [...group.querySelectorAll(".image-preview-trigger")]
    : [trigger];
  return triggers
    .map((el) => ({
      src: el.dataset.imageSrc || "",
      caption: imagePreviewCaptionFromTrigger(el),
    }))
    .filter((item) => item.src);
}

function renderImagePreviewThumbs() {
  const thumbs = els.imagePreviewThumbs;
  if (!thumbs) return;
  const items = imagePreviewState.items;
  const showThumbs = items.length > 1;
  thumbs.classList.toggle("hidden", !showThumbs);
  thumbs.replaceChildren();
  if (!showThumbs) return;

  items.forEach((item, i) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `image-preview-thumb${i === imagePreviewState.index ? " is-active" : ""}`;
    btn.dataset.index = String(i);
    btn.setAttribute("role", "tab");
    btn.setAttribute("aria-selected", i === imagePreviewState.index ? "true" : "false");
    btn.setAttribute("aria-label", `View ${item.caption || `image ${i + 1}`}`);
    const thumbImg = document.createElement("img");
    thumbImg.src = item.src;
    thumbImg.alt = "";
    btn.appendChild(thumbImg);
    thumbs.appendChild(btn);
  });
}

function showImagePreviewAt(index) {
  const dialog = els.imagePreviewDialog;
  const img = els.imagePreviewImg;
  const items = imagePreviewState.items;
  if (!dialog || !img || !items.length) return;

  const next = ((index % items.length) + items.length) % items.length;
  imagePreviewState.index = next;
  const item = items[next];
  const caption = item.caption || "";
  const hasGallery = items.length > 1;

  img.src = item.src;
  img.alt = caption || "Attached image";
  if (els.imagePreviewCaption) {
    els.imagePreviewCaption.textContent = caption;
    els.imagePreviewCaption.classList.toggle("hidden", !caption);
  }
  if (els.imagePreviewCounter) {
    els.imagePreviewCounter.textContent = `${next + 1} of ${items.length}`;
    els.imagePreviewCounter.classList.toggle("hidden", !hasGallery);
  }
  dialog.classList.toggle("has-gallery", hasGallery);
  els.imagePreviewThumbs?.querySelectorAll(".image-preview-thumb").forEach((thumb) => {
    const active = Number(thumb.dataset.index) === next;
    thumb.classList.toggle("is-active", active);
    thumb.setAttribute("aria-selected", active ? "true" : "false");
  });
}

function stepImagePreview(delta) {
  if (imagePreviewState.items.length < 2) return;
  showImagePreviewAt(imagePreviewState.index + delta);
}

function initImagePreview() {
  const dialog = els.imagePreviewDialog;
  if (!dialog) return;

  const closePreview = () => {
    dialog.close();
    dialog.classList.remove("has-gallery");
    imagePreviewState.items = [];
    imagePreviewState.index = 0;
    if (els.imagePreviewImg) {
      els.imagePreviewImg.removeAttribute("src");
    }
    if (els.imagePreviewCaption) {
      els.imagePreviewCaption.textContent = "";
    }
    if (els.imagePreviewCounter) {
      els.imagePreviewCounter.textContent = "";
      els.imagePreviewCounter.classList.add("hidden");
    }
    if (els.imagePreviewThumbs) {
      els.imagePreviewThumbs.replaceChildren();
      els.imagePreviewThumbs.classList.add("hidden");
    }
  };

  els.imagePreviewClose?.addEventListener("click", closePreview);
  els.imagePreviewPrev?.addEventListener("click", (event) => {
    event.stopPropagation();
    stepImagePreview(-1);
  });
  els.imagePreviewNext?.addEventListener("click", (event) => {
    event.stopPropagation();
    stepImagePreview(1);
  });
  els.imagePreviewThumbs?.addEventListener("click", (event) => {
    const thumb = event.target.closest(".image-preview-thumb");
    if (!thumb) return;
    event.stopPropagation();
    showImagePreviewAt(Number(thumb.dataset.index));
  });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) closePreview();
  });
  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    closePreview();
  });
  dialog.addEventListener("keydown", (event) => {
    if (!dialog.open || imagePreviewState.items.length < 2) return;
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      stepImagePreview(-1);
    } else if (event.key === "ArrowRight") {
      event.preventDefault();
      stepImagePreview(1);
    }
  });

  const handlePreviewClick = (event) => {
    const trigger = event.target.closest(".image-preview-trigger");
    if (!trigger) return;
    event.preventDefault();
    const items = collectImagePreviewItems(trigger);
    if (!items.length) return;
    const startIndex = Math.max(0, items.findIndex((item) => item.src === trigger.dataset.imageSrc));
    imagePreviewState.items = items;
    renderImagePreviewThumbs();
    showImagePreviewAt(startIndex);
    if (typeof dialog.showModal === "function" && !dialog.open) {
      dialog.showModal();
    }
  };

  els.messages?.addEventListener("click", handlePreviewClick);
  els.composerImageChips?.addEventListener("click", handlePreviewClick);
}

/* -- TRACE RESTORE EXTENSION -- */

// Global loading overlay (used by import/revert flows)
Object.assign(els, {
  globalLoading: document.getElementById("globalLoading"),
  globalLoadingMessage: document.getElementById("globalLoadingMessage"),
});

function showGlobalLoading(msg) {
  if (els.globalLoadingMessage) els.globalLoadingMessage.textContent = msg || "Loading...";
  els.globalLoading?.classList.remove("hidden");
}
function hideGlobalLoading() {
  els.globalLoading?.classList.add("hidden");
}



// 4. Trace Restoration Helper
//
// assistantBody is the turn's message body. Usage and config events attach
// badges to the turn rather than rows to the feed, so they need it; it is
// optional only so an older call site cannot break.
function renderPastEvents(feed, events, assistantBody = null) {
  const replayAssistantBody = assistantBody || feed;
  if (!events || !events.length) return;
  
  const oldFeed = currentActivityFeed;
  const oldItems = activityItems;
  const oldPending = pendingWritePaths;
  const pendingCommands = [];
  
  currentActivityFeed = feed;
  activityItems = new Map();
  pendingWritePaths = [];
  
  for (const event of events) {
    switch (event.type) {
      // Internal tuning details — see the note in handleEvent. Not rendered.
      case "context":
      case "prefetch":
        break;
      case "skills":
        addActivityItem(`Loaded skills: ${event.content}`, "done");
        break;
      case "tool_call":
        if (isFileTool(event.name)) {
          const path = event.path || extractPath(event.args);
          pendingWritePaths.push(path);
          if (!isSpinuiPath(path)) {
            addPendingFileActivity(event.name, path);
          }
        } else if (event.name === "run_command") {
          const cmd = extractCommand(event.args);
          const cwd = extractCwd(event.args);
          pendingCommands.push({ cmd, cwd });
          addAutoApprovedCommandCard(cmd, cwd);
        }
        break;
      case "command_approval":
        addCommandApprovalCard(event.approvalId, event.command || extractCommand(event.args), event.name || extractCwd(event.args), event.content || "");
        break;
      case "tool_approval":
        addToolApprovalCard(event.approvalId, event.content, event.name, event.args, { summary: event.summary || "", historical: true });
        break;
      case "user_question":
        // Historical: answers already flowed through as tool_result; skip interactive card.
        break;
      case "tool_result":
        if (event.name === "check_page") {
          addPageCheckCard(event);
        } else if (event.name === "ask_user" && event.output && !event.error) {
          const parsedArgs = safeJSONParse(event.args);
          const questions = parseAskUserQuestions({ args: event.args, content: event.args });
          if (parsedArgs?.answers && questions.length) {
            addAskUserSummaryCard(questions, parsedArgs.answers);
          } else {
            addAskUserOutputSummary(event.output, questions);
          }
        } else if (isFileTool(event.name)) {
          const path = event.path || extractPath(event.args) || pendingWritePaths.shift();
          if (isAgentMemoryPath(path)) {
            const norm = (path || "").replace(/\\/g, "/");
            if ((norm.endsWith(".spinui/plan.md") || /\/\.spinui\/plan-[^/]+\.md$/.test(norm)) && event.newContent) {
              activePlanAgentId = currentAgentId;
              const items = parsePlanChecklist(event.newContent);
              const complete = items.length > 0 && items.every((item) => item.done);
              renderActivePlan(event.newContent, { mode: complete ? "progress" : "paused" });
            }
            break;
          }
          if (event.error) {
            addFileChangeCard({
              path,
              change: "error",
              error: event.error,
              tool: event.name,
            });
          } else {
            const change = event.change || changeFromTool(event.name);
            addFileChangeCard({
              path,
              change,
              oldContent: event.oldContent || "",
              newContent: event.newContent || "",
              linesAdded: event.linesAdded || 0,
              linesRemoved: event.linesRemoved || 0,
              tool: event.name,
            });
          }
        } else if (event.name === "run_command") {
          const hasError = !!event.error;
          const output = event.output || event.error || "";
          const pending = pendingCommands.shift();
          if (pending) {
            // Find the card we just created in tool_call
            const card = feed.querySelector(".command-card.state-running");
            if (card) {
              card.dataset.command = pending.cmd;
              setCommandCardResult(card, { isError: hasError, output, error: event.error || "" });
            } else {
              addCommandResultCard(event.content || "Command output", output, hasError);
            }
          } else {
            addCommandResultCard(event.content || "Command output", output, hasError);
          }
        } else if (event.name === "manage_plan") {
          if (!event.error && event.output) {
            activePlanAgentId = currentAgentId;
            const items = parsePlanChecklist(event.output);
            const complete = items.length > 0 && items.every((item) => item.done);
            renderActivePlan(event.output, { mode: complete ? "progress" : "paused" });
          }
        }
        break;
      case "lint":
        if (event.content) {
          addActivityItem("Auto-linting and formatting files...", "done");
        }
        break;
      case "git_commit":
        if (event.output) {
          addActivityItem(`Committed to Git: ${event.output.substring(0, 7)}`, "success");
        }
        break;
      case "usage":
        // Same accumulation as the live path, so a reloaded turn keeps its
        // token/cost badge instead of losing it on refresh.
        recordTurnUsage(replayAssistantBody, event);
        break;
      case "config":
        setTurnRunConfig(replayAssistantBody, event.content, event.name);
        break;
      case "test":
        addTestPassedCard(event);
        break;
      case "test_failure":
        addTestFailureCard(event);
        break;
      case "error_pattern":
        if (event.content) {
          addActivityItem(
            "Recurring failure detected — corrected approach",
            "done",
            `errpat-${event.step || 0}`,
            event.content
          );
        }
        break;
      case "retry":
        break;
      case "retry_ok":
        addActivityItem("Connection restored  -  continuing...", "done", null, null, "reconnect-ok");
        break;
      case "error":
        addActivityItem(event.error, "error");
        break;
    }
  }
  
  currentActivityFeed = oldFeed;
  activityItems = oldItems;
  pendingWritePaths = oldPending;
}

// Override restoreChatFromAgent to fetch events and render traces on reload!
restoreChatFromAgent = async function(agentId, { adoptProject = true } = {}) {
  clearChatUI();
  try {
    const res = await fetch(
      `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(agentId)}`
    );
    const data = await res.json();
    
    // Remove the spinner once data is fetched
    els.messages.querySelector(".session-loading-spinner")?.remove();
    
    const messages = data.messages || [];
    const meta = data.agent;
    if (meta) {
      const localEntry = agentThreads.find((item) => item.id === agentId);
      const firstUser = messages.find((msg) => msg.role === "user");
      const title = resolveAgentTitleClient(meta.title, localEntry?.title, firstUser?.content || "");
      const resolvedProject = meta.project || localEntry?.project || "";
      meta.project = resolvedProject;
      upsertLocalAgent({
        id: agentId,
        title,
        project: resolvedProject,
        updatedAt: meta.updatedAt || localEntry?.updatedAt || "",
      });
    }
    if (adoptProject) await syncProjectForAgent(meta);
    if (!messages.length) {
      if (currentProject) {
        const spinner = document.createElement("div");
        spinner.className = "session-loading-spinner";
        spinner.innerHTML = `<img src="/images/ai.gif" class="ai-gif-avatar" width="24" height="24" alt="" />`;
        els.messages.appendChild(spinner);
      } else {
        showWelcome();
      }
      return;
    }
    
    let assistantTurnIndex = 0;
    let msgIdx = 0;
    for (const msg of messages) {
      if (msg.role === "user") {
        addMessage("user", msg.content, { index: msgIdx });
      } else if (msg.role === "assistant") {
        const body = addMessage("assistant", msg.content || "", { index: msgIdx });
        setTurnStreaming(body, false);
        enhanceMessageCode(body);
        
        // Restore agent traces
        if (data.events && data.events[assistantTurnIndex]) {
          let feed = body.closest(".turn-content")?.querySelector(".activity-feed");
          if (!feed) {
            feed = document.createElement("div");
            feed.className = "activity-feed";
            body.insertAdjacentElement("beforebegin", feed);
          }
          if (feed) {
            renderPastEvents(feed, data.events[assistantTurnIndex], body);
          }
        }
        assistantTurnIndex++;
      }
      msgIdx++;
    }
  } catch {
    showWelcome();
  } finally {
    renderSessionBar();
    if (currentProject) {
      await refreshGitFileStatus();
      await refreshProjectTreeInExplorer(currentProject, { preserveScroll: true });
      void refreshActivePlan();
    }
    // Land on the latest turn after history load; streaming later still respects unpin.
    scrollChat({ force: true });
  }
}


window.StudioEditor = {
  setView: setEditorView,
  getView: () => editorView,
};

// Run main app initialization after everything is loaded
init();

function addToAgentFiles(project, path, isDir) {
  attachedContext.push({ type: 'file', project, path, isDir });
  renderImageChips();
}

let explorerClipboard = null;

function showExplorerContextMenu(event, entry, project, isDir) {
  const menu = els.explorerContextMenu;
  if (!menu) return;

  const targetPath = entry.path;
  const isRoot = !targetPath;
  
  menu.innerHTML = '';

  const addMenuItem = (icon, label, onClick, className = '') => {
    const btn = document.createElement('button');
    btn.className = `context-menu-item ${className}`;
    btn.type = 'button';
    btn.innerHTML = `<span class="codicon codicon-${icon}"></span><span>${label}</span>`;
    btn.addEventListener('click', () => {
      hideExplorerContextMenu();
      onClick();
    });
    menu.appendChild(btn);
  };

  const addSeparator = () => {
    const sep = document.createElement('div');
    sep.className = 'context-menu-separator';
    menu.appendChild(sep);
  };

  addMenuItem('comment-discussion', 'Add to agent', () => {
    addToAgentFiles(project, targetPath, isDir);
  });

  addSeparator();

  if (!isRoot) {
    addMenuItem('edit', 'Rename', () => {
      promptRenameFile(project, targetPath, isDir);
    });

    addMenuItem('copy', 'Copy', () => {
      explorerClipboard = { type: 'copy', project, path: targetPath, isDir };
    });

    addMenuItem('debug-step-over', 'Cut', () => {
      explorerClipboard = { type: 'cut', project, path: targetPath, isDir };
    });
  }

  if (isDir && explorerClipboard && explorerClipboard.project === project) {
    addMenuItem('clippy', 'Paste', () => {
      executePaste(project, targetPath);
    });
  }

  if (!isRoot) {
    addSeparator();

    addMenuItem("trash", isDir ? "Delete folder" : "Delete", () => {
      promptDeleteFileItem(project, targetPath, isDir);
    }, "danger");
  } else {
    addSeparator();
    const meta = (typeof projects !== "undefined" ? projects : []).find((p) => p.name === project);
    const external = Boolean(meta?.external);
    addMenuItem("trash", external ? "Remove from workspace" : "Delete project", () => {
      void deleteWorkspaceProject(project, { external });
    }, "danger");
  }

  // Position the menu
  menu.style.left = `${event.clientX}px`;
  menu.style.top = `${event.clientY}px`;
  menu.classList.add('visible');
  
  // ensure it doesn't go offscreen
  const rect = menu.getBoundingClientRect();
  if (rect.right > window.innerWidth) {
    menu.style.left = `${window.innerWidth - rect.width - 8}px`;
  }
  if (rect.bottom > window.innerHeight) {
    menu.style.top = `${window.innerHeight - rect.height - 8}px`;
  }
}

function hideExplorerContextMenu() {
  if (els.explorerContextMenu) {
    els.explorerContextMenu.classList.remove('visible');
  }
}

document.addEventListener('click', (e) => {
  if (els.explorerContextMenu && !els.explorerContextMenu.contains(e.target)) {
    hideExplorerContextMenu();
  }
});

async function promptRenameFile(project, targetPath, isDir) {
  inlineRenameState = { project, path: targetPath };
  await renderExplorer({ preserveScroll: true });
}

function confirmDeleteFile(filePath, { isDir = false } = {}) {
  const kind = isDir ? "folder" : "file";
  const label = fileNameFromPath(filePath) || filePath;
  return confirmDestructiveAction({
    title: `Delete ${kind}`,
    subtitle: "This action cannot be undone",
    bodyHTML: `Delete ${kind} <strong id="deleteAppName">${escapeHTML(label)}</strong>? This cannot be undone.`,
    confirmLabel: `Delete ${kind}`,
  });
}

async function deleteWorkspaceProject(projectName, { external = false } = {}) {
  const name = String(projectName || "").trim();
  if (!name) return false;
  const confirmed = await confirmDestructiveAction({
    title: external ? "Remove folder" : "Delete project",
    subtitle: external ? "Files on disk are not deleted" : "This cannot be undone",
    bodyHTML: external
      ? `Remove <strong id="deleteAppName">${escapeHTML(name)}</strong> from the workspace? The folder on disk stays put.`
      : `Delete project <strong id="deleteAppName">${escapeHTML(name)}</strong> and all of its files? This cannot be undone.`,
    confirmLabel: external ? "Remove" : "Delete project",
  });
  if (!confirmed) return false;

  try {
    const params = new URLSearchParams({ session: currentSessionId, project: name });
    const res = await fetch(`/api/project?${params}`, { method: "DELETE" });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "Could not delete project");

    const wasOpen = currentProject === name;
    if (wasOpen) {
      localStorage.removeItem(storage.activeProject);
      resetWorkspaceUI();
      window.Start?.show?.();
    }
    await loadApps("", { autoSelect: false });
    await window.Start?.refreshProjects?.();
    showToast(external ? `Removed ${name}` : `Deleted ${name}`, "success");
    return true;
  } catch (err) {
    showToast(err.message || "Could not delete project", "error");
    return false;
  }
}

async function promptDeleteFileItem(project, targetPath, isDir) {
  const confirmed = await confirmDeleteFile(targetPath, { isDir });
  if (!confirmed) return;

  try {
    const res = await fetch('/api/project/file/delete', {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId: currentSessionId, project, path: targetPath })
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Delete failed');

    const isAffected = (path) =>
      isDir ? path === targetPath || path.startsWith(`${targetPath}/`) : path === targetPath;
    const wasOpen = currentFilePath && isAffected(currentFilePath);
    const prevTabCount = openTabs.length;
    openTabs = openTabs.filter((path) => !isAffected(path));

    if (wasOpen) {
      isDirty = false;
      if (openTabs.length > 0) {
        await openFile(openTabs[0], true);
      } else {
        currentFilePath = null;
        currentFileContent = "";
        currentFileViewMode = "text";
        els.codeEditor.value = "";
        clearFilePreviewMedia();
        els.filePreviewArea?.classList.add("hidden");
        els.editorEmpty.classList.remove("hidden");
        els.editorArea.classList.add("hidden");
        els.tabBar.classList.add("hidden");
        setOpenFileLabel("");
        setDirty(false);
      }
      renderTabs();
    } else if (openTabs.length !== prevTabCount) {
      renderTabs();
    }

    markFileState(workspacePathFor(project, targetPath), "deleted");
    await refreshProjectTreeInExplorer(project, { preserveScroll: true });
  } catch (e) {
    showToast(e.message, 'error');
  }
}

async function executePaste(project, targetPath) {
  if (!explorerClipboard) return;
  const { type, path: srcPath } = explorerClipboard;
  const newPath = targetPath ? `${targetPath}/${srcPath.split('/').pop()}` : srcPath.split('/').pop();

  try {
    const res = await fetch(`/api/project/file/${type === 'cut' ? 'move' : 'copy'}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId: currentSessionId, project, path: srcPath, newPath })
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || 'Paste failed');
    if (type === 'cut') explorerClipboard = null;

    markFileState(workspacePathFor(project, newPath), "created");
    await refreshProjectTreeInExplorer(project, { preserveScroll: true, expandPath: newPath });
  } catch (e) {
    showToast(e.message, 'error');
  }
}

// ?????????????????????????????????????????????????????????????????????????????
// TERMINAL
// ?????????????????????????????????????????????????????????????????????????????

const terminals = {};

function terminalStorageKey() {
  return currentProject || "";
}

/** Collection of terminals for the current project: list + active index. */
function getTerminalCollection() {
  const key = terminalStorageKey();
  if (!key) return null;
  if (!terminals[key]) {
    terminals[key] = { list: [], activeIndex: -1 };
  }
  return terminals[key];
}

function createTerminalObject(project, index) {
  return {
    project,
    cwd: "",
    log: [{ type: "welcome", text: `Terminal ${index + 1} - ${project}` }],
    history: [],
    historyIndex: -1,
    busy: false,
    runId: null,
    live: null,
    stopRequested: false,
    title: `Terminal ${index + 1}`,
  };
}

function ensureProjectTerminal() {
  const col = getTerminalCollection();
  if (!col) return null;
  if (col.list.length === 0) {
    col.list.push(createTerminalObject(currentProject, 0));
    col.activeIndex = 0;
  }
  return col.list[col.activeIndex] || null;
}

function openTerminalView({ focusOnly = false } = {}) {
  if (!currentProject) {
    showToast("Select a project first", "error");
    return;
  }
  const term = ensureProjectTerminal();
  if (focusOnly) {
    // Returning to the view keeps whichever panel tab was last open.
    setPanelTab(activePanelTab);
    return;
  }
  setPanelTab("terminal");
  setOpenFileLabel(term ? term.title : "Terminal");
  setEditorView("terminal");
}

function createNewTerminal() {
  if (!currentProject) {
    showToast("Select a project first", "error");
    return;
  }
  const col = getTerminalCollection();
  if (!col) return;
  const term = createTerminalObject(currentProject, col.list.length);
  col.list.push(term);
  col.activeIndex = col.list.length - 1;
  setPanelTab("terminal");
  setOpenFileLabel(term.title);
  setEditorView("terminal");
  scrollActiveTerminalTabIntoView();
}

function selectTerminal(index) {
  const col = getTerminalCollection();
  if (!col || index < 0 || index >= col.list.length) return;
  col.activeIndex = index;
  setOpenFileLabel(col.list[index].title);
  renderTerminalTabs();
  renderActiveTerminal();
  scrollActiveTerminalTabIntoView();
}

/** Keep the active terminal visible when the rail overflows. */
function scrollActiveTerminalTabIntoView() {
  const active = els.terminalRail?.querySelector(".terminal-rail-item.active");
  if (!active) return;
  active.scrollIntoView({ behavior: "smooth", block: "nearest", inline: "nearest" });
}

async function closeTerminal(index) {
  const col = getTerminalCollection();
  if (!col || col.list.length === 0) return;

  const closing = col.list[index];
  if (closing && closing.busy) {
    const ok = await showConfirmDialog({
      title: "Close running terminal",
      subtitle: closing.title,
      lines: [`"${closing.title}" is still running a command.`, "Closing it stops the command."],
      confirmLabel: "Close anyway",
      tone: "danger",
    });
    if (!ok) return;
    // The list can shift while the dialog is open (a new terminal, another
    // close); re-find the terminal we actually asked about.
    index = col.list.indexOf(closing);
    if (index < 0) return;
  }

  if (col.list.length === 1) {
    // Never leave the project with zero terminals — reset to a fresh one.
    col.list = [createTerminalObject(currentProject, 0)];
    col.activeIndex = 0;
  } else {
    col.list.splice(index, 1);
    if (col.activeIndex >= col.list.length) col.activeIndex = col.list.length - 1;
    else if (index < col.activeIndex) col.activeIndex -= 1;
  }
  renderTerminalTabs();
  renderActiveTerminal();
  updatePanelLabel();
}

function terminalPromptPath(term) {
  const base = currentProject || "project";
  return term.cwd ? `${base}/${term.cwd}` : base;
}

function appendTerminalLines(term, text, type = "output") {
  if (text === undefined || text === null || text === "") return;
  // cmd.exe emits CRLF; a stray \r would render as a blank glyph.
  for (const line of String(text).split("\n")) {
    term.log.push({ type, text: line.replace(/\r$/, "") });
  }
}

/** Render an output line, converting ANSI colour escapes when present. */
function setTerminalOutputText(line, text) {
  if (typeof hasANSI === "function" && hasANSI(text)) {
    line.innerHTML = ansiToHTML(text);
  } else {
    line.textContent = text;
  }
}

function createTerminalLineElement(item) {
    const line = document.createElement("div");
    if (item.type === "welcome") {
      line.className = "terminal-welcome";
      line.innerHTML = `<div class="terminal-welcome-title">${escapeHTML(item.text)}</div>`;
    } else if (item.type === "system") {
      line.className = "terminal-line system";
      line.textContent = item.text;
    } else if (item.type === "prompt") {
      line.className = "terminal-line command-entered";
      line.innerHTML = `
        <span class="terminal-prompt-prefix">$</span>
        <span class="terminal-prompt-cwd">${escapeHTML(item.cwd)}</span>
        <span class="terminal-prompt-char">&gt;</span>
        <span class="terminal-command-text">${highlightShell(item.text)}</span>
      `;
    } else if (item.type === "error") {
      line.className = "terminal-line error-output";
      setTerminalOutputText(line, item.text);
    } else if (item.type === "stderr") {
      line.className = "terminal-line stderr-output";
      setTerminalOutputText(line, item.text);
    } else {
      line.className = "terminal-line output";
      setTerminalOutputText(line, item.text);
    }
  return line;
}

/** Repaint the highlight layer sitting behind the transparent-text input. */
function syncTerminalInputHighlight(inputEl) {
  const ghost = inputEl?._ghost;
  if (!ghost) return;
  ghost.innerHTML = highlightShell(inputEl.value);
  ghost.scrollLeft = inputEl.scrollLeft;
}

function mountTerminalInput(stream, term, container) {
  const inputLine = document.createElement("div");
  inputLine.className = "terminal-input-line";
  const promptPath = terminalPromptPath(term);
  inputLine.innerHTML = `
    <span class="terminal-prompt-prefix">$</span>
    <span class="terminal-prompt-cwd">${escapeHTML(promptPath)}</span>
    <span class="terminal-prompt-char">&gt;</span>
    <div class="terminal-input-wrapper">
      <div class="terminal-input-ghost" aria-hidden="true"></div>
      <input type="text" class="terminal-input" autocomplete="off" spellcheck="false" />
    </div>
  `;
  stream.appendChild(inputLine);
  stream.parentElement.scrollTop = stream.parentElement.scrollHeight;

  const inputEl = inputLine.querySelector(".terminal-input");
  if (!inputEl) return;

  const ghost = inputLine.querySelector(".terminal-input-ghost");
  if (ghost) {
    inputEl._ghost = ghost;
    const sync = () => syncTerminalInputHighlight(inputEl);
    inputEl.addEventListener("input", sync);
    inputEl.addEventListener("scroll", () => {
      ghost.scrollLeft = inputEl.scrollLeft;
    });
    sync();
  }

  inputEl.focus();
    const instanceEl = stream.parentElement;
    instanceEl.onclick = () => {
      if (window.getSelection().toString() === "") {
        inputEl.focus();
      }
    };

  inputEl.addEventListener("keydown", (event) => onTerminalInputKeydown(event, term, inputEl));
}

/**
 * Turn the prompt into a read-only status line for the duration of a command.
 *
 * Keeping it mounted (rather than removing it, as a blocking terminal could
 * afford to) gives the running command a visible state and keeps keyboard
 * focus where Ctrl+C is handled.
 */
function renderTerminalRunningLine(inputEl, label) {
  if (!inputEl) return;
  inputEl.value = "";
  inputEl.readOnly = true;
  inputEl.placeholder = label;
  inputEl.closest(".terminal-input-line")?.classList.add("running");
  syncTerminalInputHighlight(inputEl);
}

/**
 * Classify a chunk of process output for display.
 *
 * Python's http.server (and many CLIs) write normal logs to stderr. That is not
 * an error - only real failures and HTTP 4xx/5xx should read as red.
 */
function classifyTerminalChunk(text, stream) {
  const line = String(text || "");
  const http = /"[A-Z]+\s+\S+\s+HTTP\/[\d.]+"\s+(\d{3})\b/.exec(line);
  if (http) {
    const code = Number(http[1]);
    if (code >= 400) return "error";
    return "output";
  }
  if (stream === "stderr") return "stderr";
  return "output";
}

/**
 * Build a sink that paints output into the live terminal as it arrives.
 *
 * A progress redraw reuses the element it replaces, so a download bar animates
 * in place instead of scrolling hundreds of near-identical rows past the user.
 */
function makeTerminalLiveAppender(stream) {
  let lastLine = null;
  return (item) => {
    // Switching panels/views rebuilds the pane and detaches this stream.
    // Remount when the terminal is visible again; term.log already has the item.
    if (!stream.isConnected) {
      if (activePanelTab === "terminal" && editorView === "terminal") {
        renderActiveTerminal();
      }
      return;
    }

    const instance = stream.parentElement;
    // Only chase the tail if the user has not scrolled up to read something.
    const pinned =
      !instance || instance.scrollHeight - instance.scrollTop - instance.clientHeight < 40;

    const isError = item.type === "error";
    const isStderr = item.type === "stderr";
    if (item.replace && lastLine?.isConnected) {
      lastLine.className = isError
        ? "terminal-line error-output"
        : isStderr
          ? "terminal-line stderr-output"
          : "terminal-line output";
      setTerminalOutputText(lastLine, item.text);
    } else {
      lastLine = createTerminalLineElement(item);
      const inputLine = stream.querySelector(".terminal-input-line");
      if (inputLine) stream.insertBefore(lastLine, inputLine);
      else stream.appendChild(lastLine);
    }

    if (pinned && instance) instance.scrollTop = instance.scrollHeight;
  };
}

function appendTerminalLogItems(stream, items) {
  const inputLine = stream.querySelector(".terminal-input-line");
  for (const item of items) {
    const line = createTerminalLineElement(item);
    if (inputLine) {
      stream.insertBefore(line, inputLine);
    } else {
      stream.appendChild(line);
    }
  }
  stream.parentElement.scrollTop = stream.parentElement.scrollHeight;
}

async function onTerminalInputKeydown(event, term, inputEl) {
      // Ctrl+C interrupts the running command, exactly as in a real shell ...
      // unless there is a selection, where it still has to mean "copy".
      if (event.key === "c" && event.ctrlKey && window.getSelection().toString() === "") {
        if (term.busy) {
          event.preventDefault();
          emitTerminalItem(term, { type: "system", text: "^C" }, term.live);
          renderTerminalRunningLine(inputEl, "Stopping...");
          void stopTerminalRun(term);
        }
        return;
      }

      if (term.busy) {
        // No stdin plumbing yet: swallow keystrokes rather than letting them
        // pile up in an input the command will never see.
        if (event.key.length === 1 || event.key === "Enter") event.preventDefault();
        return;
      }

      if (event.key === "Enter") {
        const cmd = inputEl.value.trim();
        if (!cmd) return;

    const promptPath = terminalPromptPath(term);
        term.history.push(cmd);
        term.historyIndex = term.history.length;

    const promptItem = { type: "prompt", text: cmd, cwd: promptPath };
    term.log.push(promptItem);
        inputEl.value = "";
    syncTerminalInputHighlight(inputEl);

    const stream = inputEl.closest(".terminal-stream");
    const inputLine = inputEl.closest(".terminal-input-line");
    if (stream && inputLine) {
      stream.insertBefore(createTerminalLineElement(promptItem), inputLine);
    }

    // The prompt stays on screen while the command runs so Ctrl+C has
    // somewhere to land, and so output has an anchor to appear above.
    renderTerminalRunningLine(inputEl, "Running... Ctrl+C to stop");

    term.busy = true;
    // Held on the terminal so Ctrl+C can paint into the same live stream.
    term.live = stream ? makeTerminalLiveAppender(stream) : null;
    renderTerminalTabs(); // live "running" spinner on the tab
    renderPanelBarActions(); // reveal the stop button
    await executeTerminalCommand(term, cmd, term.live);
    term.busy = false;
    term.live = null;
    renderTerminalTabs();
    renderPanelBarActions();

    const primary = cmd.split(/\s+/)[0].toLowerCase();
    if (primary === "clear") {
        renderActiveTerminal();
      return;
    }

    if (stream && inputLine?.isConnected) {
      // Output was painted live; just hand the prompt back.
      inputLine.remove();
      mountTerminalInput(stream, term, els.terminalContainerView);
    } else {
      renderActiveTerminal();
    }
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        if (term.history.length > 0 && term.historyIndex > 0) {
          term.historyIndex--;
          inputEl.value = term.history[term.historyIndex];
          syncTerminalInputHighlight(inputEl);
        }
      } else if (event.key === "ArrowDown") {
        event.preventDefault();
        if (term.historyIndex < term.history.length - 1) {
          term.historyIndex++;
          inputEl.value = term.history[term.historyIndex];
        } else {
          term.historyIndex = term.history.length;
          inputEl.value = "";
        }
        syncTerminalInputHighlight(inputEl);
      } else if (event.key === "l" && event.ctrlKey) {
        event.preventDefault();
        term.log = term.log.filter((line) => line.type === "welcome");
        renderActiveTerminal();
      }
}

function getActiveTerminal() {
  return ensureProjectTerminal();
}

/**
 * Build the vertical terminal rail on the right of the panel (VS Code / Cursor
 * layout): one row per terminal.
 *
 * The rail only earns its space once there is something to switch between, so
 * a lone terminal gets the full panel width ... same as VS Code. Its actions
 * live in the panel tab bar, so the rail carries no buttons of its own.
 */
function renderTerminalTabs() {
  const rail = els.terminalRail;
  if (!rail) return;

  const col = getTerminalCollection();
  if (!col) return;

  rail.classList.toggle("hidden", col.list.length < 2);

  let list = rail.querySelector(".terminal-rail-list");
  if (!list) {
    list = document.createElement("div");
    list.className = "terminal-rail-list";
    list.setAttribute("role", "tablist");
    list.setAttribute("aria-label", "Terminals");
    rail.appendChild(list);
  }

  list.innerHTML = "";

  col.list.forEach((term, index) => {
    const item = document.createElement("button");
    item.type = "button";
    item.className = "terminal-rail-item" + (index === col.activeIndex ? " active" : "");
    item.title = `${term.title} · ${term.cwd || term.project}`;
    item.setAttribute("role", "tab");
    item.setAttribute("aria-selected", index === col.activeIndex ? "true" : "false");

    const icon = document.createElement("span");
    icon.className = "terminal-tab-icon";
    icon.innerHTML = `<span class="codicon codicon-terminal" aria-hidden="true"></span>`;
    item.appendChild(icon);

    const name = document.createElement("span");
    name.className = "terminal-tab-name";
    name.textContent = term.title;
    item.appendChild(name);

    if (term.busy) {
      const busy = document.createElement("span");
      busy.className = "terminal-tab-busy";
      busy.title = "Running...";
      busy.innerHTML = `<span class="codicon codicon-loading" aria-hidden="true"></span>`;
      item.appendChild(busy);
    }

    const close = document.createElement("span");
    close.className = "terminal-tab-close";
    close.title = "Close terminal";
    close.innerHTML = `<span class="codicon codicon-close" aria-hidden="true"></span>`;
    close.addEventListener("click", (e) => {
      e.stopPropagation();
      void closeTerminal(index);
    });
    item.appendChild(close);

    item.addEventListener("click", () => selectTerminal(index));
    item.addEventListener("dblclick", (e) => {
      if (e.target.closest(".terminal-tab-close")) return;
      e.stopPropagation();
      beginTerminalRename(item, term);
    });
    list.appendChild(item);
  });
}

/** VS Code-style inline rename: double-click a rail item title. */
function beginTerminalRename(tab, term) {
  const nameEl = tab.querySelector(".terminal-tab-name");
  if (!nameEl) return;
  const input = document.createElement("input");
  input.type = "text";
  input.className = "terminal-tab-rename";
  input.value = term.title;
  input.maxLength = 40;
  nameEl.replaceWith(input);
  input.focus();
  input.select();

  const commit = (save) => {
    const title = save ? input.value.trim() : "";
    if (title) term.title = title;
    renderTerminalTabs();
  };

  input.addEventListener("keydown", (e) => {
    e.stopPropagation();
    if (e.key === "Enter") commit(true);
    else if (e.key === "Escape") commit(false);
  });
  input.addEventListener("blur", () => commit(true));
  input.addEventListener("click", (e) => e.stopPropagation());
}

function renderActiveTerminal() {
  const container = els.terminalMain;
  if (!container) return;

  renderTerminalTabs();

  const term = getActiveTerminal();
  if (!term) {
    container.innerHTML =
      `<div class="terminal-line system" style="padding:16px">Select a project to use the terminal.</div>`;
    return;
  }

  container.innerHTML = "";
  hideSelectionToolbar(els.terminalSelectionToolbar);

  const instance = document.createElement("div");
  instance.className = "terminal-instance";

  const stream = document.createElement("div");
  stream.className = "terminal-stream";

  term.log.forEach((item) => {
    stream.appendChild(createTerminalLineElement(item));
  });

  instance.appendChild(stream);
  container.appendChild(instance);
  instance.scrollTop = instance.scrollHeight;
  instance.addEventListener("scroll", () => {
    if (!els.terminalSelectionToolbar?.classList.contains("hidden")) {
      refreshTerminalSelectionUi();
    }
  });

  mountTerminalInput(stream, term, container);

  // A terminal reopened mid-command keeps its running prompt, so Ctrl+C still
  // has somewhere to land - and rebinds the live sink to this fresh stream.
  if (term.busy) {
    renderTerminalRunningLine(
      stream.querySelector(".terminal-input"),
      "Running... Ctrl+C to stop"
    );
    term.live = makeTerminalLiveAppender(stream);
  }
}

/** Commands that only inspect state ... skip explorer refresh. */
const TERMINAL_READONLY_COMMANDS = new Set([
  "ls", "dir", "cat", "type", "more", "head", "tail", "pwd", "echo", "help", "clear", "cls",
  "which", "where", "grep", "rg", "findstr", "tree", "stat", "file", "wc", "sort", "uniq",
]);

function terminalCommandMayChangeFiles(commandStr) {
  const trimmed = String(commandStr || "").trim();
  if (!trimmed) return false;
  // Redirections / writes always change files.
  if (/(?:^|[^>])>(?!>)|>>/.test(trimmed)) return true;

  const primary = trimmed.split(/\s+/)[0].toLowerCase().replace(/\.(exe|cmd|bat)$/i, "");
  if (TERMINAL_READONLY_COMMANDS.has(primary)) return false;

  // git status/log/diff/show are read-only; other git subcommands may mutate.
  if (primary === "git") {
    const sub = (trimmed.split(/\s+/)[1] || "").toLowerCase();
    return !["status", "log", "diff", "show", "branch", "remote", "rev-parse", "ls-files"].includes(sub);
  }

  return true;
}

function terminalExpandPathHint(term, commandStr) {
  const parts = String(commandStr || "").trim().split(/\s+/).filter(Boolean);
  const primary = (parts[0] || "").toLowerCase();
  const mutating = new Set([
    "touch", "mkdir", "md", "rm", "del", "erase", "cp", "copy", "mv", "move", "rename",
  ]);
  if (!mutating.has(primary) || parts.length < 2) {
    return term.cwd || null;
  }
  // Prefer the last path-like argument (destination for copy/move).
  let target = parts[parts.length - 1].replace(/^["']|["']$/g, "");
  if (!target || target.startsWith("-") || target.startsWith("/")) {
    return term.cwd || null;
  }
  if (term.cwd) {
    target = `${term.cwd}/${target}`.replace(/\\/g, "/");
  }
  return target.replace(/\\/g, "/");
}

async function refreshExplorerFromTerminal(term, commandStr) {
  if (!currentProject || !terminalCommandMayChangeFiles(commandStr)) return;
  const expandPath = terminalExpandPathHint(term, commandStr);
  try {
    await syncProjectListCounts();
    await refreshProjectTreeInExplorer(currentProject, {
      preserveScroll: true,
      expandPath: expandPath || undefined,
    });
    void refreshGitFileStatus();
  } catch {
    /* explorer refresh is best-effort */
  }
}

/** How often a running command is polled for new output. */
const TERMINAL_POLL_MS = 150;

/**
 * Record one line of terminal output and, when the terminal is on screen,
 * paint it immediately.
 *
 * `replace` marks a progress redraw ... pip's download bar, npm's spinner ...
 * which overwrites the previous line the way a carriage return does in a real
 * terminal, instead of leaving hundreds of stale frames behind.
 */
function emitTerminalItem(term, item, onLive) {
  const last = term.log[term.log.length - 1];
  const replaceable =
    last && (last.type === "output" || last.type === "error" || last.type === "stderr");
  if (item.replace && replaceable) {
    term.log[term.log.length - 1] = item;
  } else {
    term.log.push(item);
  }
  // Prefer term.live so a remount mid-command paints into the new DOM.
  // The poll loop may still hold a stale onLive closure from start time.
  (term.live || onLive)?.(item);
}

async function executeTerminalCommand(term, commandStr, onLive) {
  const parts = commandStr.split(/\s+/);
  const primary = parts[0].toLowerCase();

  if (primary === "clear") {
    term.log = term.log.filter((line) => line.type === "welcome");
    return;
  }

  if (primary === "help") {
    for (const text of [
      "Built-in commands:",
      "  clear       Clear output",
      "  help        Show this help",
      "  cd [dir]    Change directory within the project",
      "",
      "Other commands run in the project folder (git, npm, go, python, etc.).",
      "Press Ctrl+C to stop a running command.",
    ]) {
      emitTerminalItem(term, { type: "output", text }, onLive);
    }
    return;
  }

  if (primary === "cd") {
    const target = parts[1] || "";
    if (!target || target === "~" || target === "/") {
      term.cwd = "";
      return;
    }

    if (target === "..") {
      if (term.cwd) {
        const segs = term.cwd.split("/").filter(Boolean);
        segs.pop();
        term.cwd = segs.join("/");
      }
      return;
    }

    const normalized = (term.cwd ? `${term.cwd}/${target}` : target)
      .replace(/\\/g, "/")
      .split("/")
      .filter(Boolean)
      .reduce((acc, seg) => {
        if (seg === ".") return acc;
        if (seg === "..") {
          acc.pop();
          return acc;
        }
        acc.push(seg);
        return acc;
      }, [])
      .join("/");
    term.cwd = normalized;
    return;
  }

  appendOutputChannelLines("terminal", `$ ${commandStr}`, "system");

  try {
    const res = await fetch("/api/terminal/start", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        sessionId: currentSessionId,
        project: currentProject,
        command: commandStr,
        cwd: term.cwd,
      }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok && res.status !== 202) {
      const message = data.error || "Failed to execute command";
      emitTerminalItem(term, { type: "error", text: message }, onLive);
      appendOutputChannelLines("terminal", message, "stderr");
      reportTerminalProblem(term, commandStr, message);
      void refreshExplorerFromTerminal(term, commandStr);
      return;
    }

    term.runId = data.runId || null;
    await streamTerminalRun(term, commandStr, onLive);
  } catch (err) {
    emitTerminalItem(term, { type: "error", text: err.message }, onLive);
    appendOutputChannelLines("terminal", err.message, "stderr");
    reportTerminalProblem(term, commandStr, err.message);
  } finally {
    term.runId = null;
    void refreshExplorerFromTerminal(term, commandStr);
  }
}

// Each open stream holds one of the six connections a browser allows per
// origin (shared by every SpinUI tab), and the chat and every API call need
// the rest. So at most two runs stream at once, and a run that is still going
// after a minute (a dev server, a watcher) hands its connection back and polls.
const MAX_TERMINAL_STREAMS = 2;
const TERMINAL_STREAM_MAX_MS = 60_000;
let openTerminalStreams = 0;

/**
 * Stream a running command's output in real time over Server-Sent Events
 * (/api/terminal/stream), automatically falling back to polling
 * (/api/terminal/output) if SSE disconnects or is unavailable, when two other
 * runs are already streaming, or once the run has streamed for a minute.
 */
async function streamTerminalRun(term, commandStr, onLive) {
  let since = 0;
  let failureText = "";
  let exitCode = 0;

  const ingestChunks = (chunks) => {
    for (const chunk of chunks || []) {
      const type = classifyTerminalChunk(chunk.text, chunk.stream);
      emitTerminalItem(term, { type, text: chunk.text, replace: chunk.replace }, onLive);
      const outStream = type === "error" ? "error" : type === "stderr" ? "stderr" : "stdout";
      appendOutputChannelLines("terminal", chunk.text, outStream);
      if (type === "error" || chunk.stream === "stderr") failureText = chunk.text;
    }
  };

  let finishedViaSSE = false;
  if (typeof EventSource !== "undefined" && term.runId && openTerminalStreams < MAX_TERMINAL_STREAMS) {
    openTerminalStreams++;
    finishedViaSSE = await new Promise((resolve) => {
      let settled = false;
      const url = `/api/terminal/stream?run=${encodeURIComponent(term.runId)}&since=${since}`;
      const es = new EventSource(url);
      const handBack = setTimeout(() => finish(false), TERMINAL_STREAM_MAX_MS);
      const finish = (done) => {
        if (settled) return;
        settled = true;
        clearTimeout(handBack);
        es.close();
        openTerminalStreams--;
        resolve(done);
      };

      es.addEventListener("chunk", (event) => {
        try {
          const data = JSON.parse(event.data || "{}");
          ingestChunks(data.chunks);
          if (typeof data.nextSeq === "number") since = data.nextSeq;
        } catch {
          /* ignore malformed frame */
        }
      });

      es.addEventListener("done", (event) => {
        try {
          const data = JSON.parse(event.data || "{}");
          if (typeof data.nextSeq === "number") since = data.nextSeq;
          exitCode = typeof data.exitCode === "number" ? data.exitCode : 0;
          if (data.error) {
            emitTerminalItem(term, { type: "error", text: data.error }, onLive);
            appendOutputChannelLines("terminal", data.error, "error");
            failureText = data.error;
          }
        } catch {
          /* ignore malformed frame */
        }
        finish(true);
      });

      es.onerror = () => {
        // Fall back seamlessly to polling from the last seen sequence number.
        finish(false);
      };
    });
  }

  if (!finishedViaSSE) {
    for (;;) {
      const res = await fetch(`/api/terminal/output?run=${encodeURIComponent(term.runId)}&since=${since}`);
      if (res.status === 404) break; // run was reaped
      const data = await res.json().catch(() => ({}));

      ingestChunks(data.chunks);
      if (typeof data.nextSeq === "number") since = data.nextSeq;

      if (data.state !== "running") {
        exitCode = typeof data.exitCode === "number" ? data.exitCode : 0;
        if (data.error) {
          emitTerminalItem(term, { type: "error", text: data.error }, onLive);
          appendOutputChannelLines("terminal", data.error, "error");
          failureText = data.error;
        }
        break;
      }
      await new Promise((resolve) => setTimeout(resolve, TERMINAL_POLL_MS));
    }
  }

  if (exitCode !== 0 && !term.stopRequested) {
    // A non-zero exit with no separate error text means the diagnostic is in
    // the output itself ... that is what belongs in Problems.
    reportTerminalProblem(term, commandStr, failureText || `exited with code ${exitCode}`, exitCode);
  }
  term.stopRequested = false;
}

/** Ask the server to kill the command this terminal is running. */
async function stopTerminalRun(term) {
  if (!term?.runId) return;
  term.stopRequested = true;
  try {
    await fetch(`/api/terminal/stop?run=${encodeURIComponent(term.runId)}`, { method: "POST" });
  } catch {
    /* the poll loop ends on its own when the run disappears */
  }
}

// ?????????????????????????????????????????????????????????????????????????????
// PANEL ... Problems / Output / Debug Console / Terminal / Ports
//
// The bottom panel is a single view (#terminalContainerView) with a tab bar and
// one pane per tab. Terminal keeps its own vertical rail of terminals on the
// right, the way VS Code and Cursor lay it out.
// ?????????????????????????????????????????????????????????????????????????????

const PANEL_TABS = ["problems", "output", "debug", "terminal", "ports", "brain", "memory", "usage"];
let activePanelTab = "terminal";
let panelPollTimer = null;

/**
 * Per-tab action buttons rendered at the right edge of the panel tab bar.
 *
 * This bar is the only place panel actions live ... panes carry their own
 * filter/channel controls but never a second copy of these buttons.
 */
const PANEL_ACTIONS = {
  problems: [
    { icon: "codicon-refresh", title: "Re-check problems", run: () => void refreshPanelData({ force: true }) },
    {
      icon: "codicon-collapse-all",
      title: "Collapse all",
      run: () => {
        problemsGroupsCollapsed = !problemsGroupsCollapsed;
        renderProblems();
      },
    },
    { icon: "codicon-clear-all", title: "Clear all problems", run: () => clearProblems() },
  ],
  output: [
    { icon: "codicon-clear-all", title: "Clear output", run: () => clearActiveOutputChannel() },
  ],
  debug: [
    { icon: "codicon-clear-all", title: "Clear console", run: () => clearDebugConsole() },
  ],
  terminal: [
    {
      icon: "codicon-debug-stop",
      title: "Stop running command (Ctrl+C)",
      // Only meaningful while something is running, so it appears then.
      visible: () => Boolean(getActiveTerminal()?.busy),
      run: () => void stopTerminalRun(getActiveTerminal()),
    },
    { icon: "codicon-add", title: "New terminal (Ctrl+Shift+`)", run: () => createNewTerminal() },
    { icon: "codicon-clear-all", title: "Clear terminal (Ctrl+L)", run: () => clearActiveTerminal() },
    { icon: "codicon-trash", title: "Kill active terminal", run: () => killActiveTerminal() },
  ],
  ports: [
    { icon: "codicon-refresh", title: "Refresh ports", run: () => void refreshPorts() },
  ],
  brain: [
    { icon: "codicon-refresh", title: "Reload project brain", run: () => void refreshBrain() },
  ],
  memory: [
    { icon: "codicon-refresh", title: "Reload memory", run: () => void refreshMemory() },
    { icon: "codicon-clear-all", title: "Forget everything in this project", run: () => void clearProjectMemory() },
  ],
  usage: [
    { icon: "codicon-refresh", title: "Refresh usage", run: () => void refreshUsage() },
  ],
};

function setPanelTab(name) {
  if (!PANEL_TABS.includes(name)) return;
  activePanelTab = name;

  els.panelTabs?.querySelectorAll(".panel-tab").forEach((tab) => {
    const active = tab.dataset.panel === name;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", active ? "true" : "false");
  });
  els.terminalContainerView?.querySelectorAll(".panel-pane").forEach((pane) => {
    pane.classList.toggle("active", pane.dataset.panel === name);
  });

  renderPanelBarActions();
  updatePanelLabel();

  if (name === "terminal") {
    renderActiveTerminal();
  } else if (name === "problems") {
    renderProblems();
  } else if (name === "output") {
    void refreshOutputChannels();
  } else if (name === "debug") {
    updateDebugTargetLabel();
    renderDebugLog();
    els.debugInput?.focus();
  } else if (name === "ports") {
    void refreshPorts();
  } else if (name === "brain") {
    void refreshBrain();
  } else if (name === "memory") {
    void refreshMemory();
  } else if (name === "usage") {
    void refreshUsage();
  }
}

const PANEL_LABELS = {
  problems: "Problems",
  output: "Output",
  debug: "Debug Console",
  terminal: "Terminal",
  ports: "Ports",
  brain: "Project brain (.spinui)",
  memory: "Agent memory",
  usage: "Token usage",
};

/** The breadcrumb above the panel names whatever the panel is currently showing. */
function updatePanelLabel() {
  if (editorView !== "terminal") return;
  const term = activePanelTab === "terminal" ? getActiveTerminal() : null;
  setOpenFileLabel(term ? term.title : PANEL_LABELS[activePanelTab] || "Panel");
}

function renderPanelBarActions() {
  const host = els.panelBarActions;
  if (!host) return;
  host.innerHTML = "";
  for (const action of PANEL_ACTIONS[activePanelTab] || []) {
    if (action.visible && !action.visible()) continue;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "panel-icon-btn";
    btn.title = action.title;
    btn.innerHTML = `<span class="codicon ${action.icon}" aria-hidden="true"></span>`;
    btn.addEventListener("click", action.run);
    host.appendChild(btn);
  }
}

// ?? Problems ????????????????????????????????????????????????????????????????
// Diagnostics collected from what the IDE actually observes: failed terminal
// commands, dev-server failures and preview runtime errors.

const problems = [];
let problemsFilterText = "";

let problemsGroupsCollapsed = false;

/** Severity/scope toggles behind the funnel button, mirroring VS Code's menu. */
const problemsFilters = {
  error: true,
  warning: true,
  info: true,
  activeFileOnly: false,
};

/**
 * Compile one filter term into a matcher.
 *
 * Terms containing glob syntax or a path separator are matched against the
 * problem's file path (so `**?/*.js` and `!**?/node_modules/**` behave as the
 * placeholder promises); anything else is a plain substring match over the
 * message, source and file.
 */
function globToRegExp(glob) {
  let out = "";
  for (let i = 0; i < glob.length; i++) {
    const char = glob[i];
    if (char === "*") {
      if (glob[i + 1] === "*") {
        i++;
        if (glob[i + 1] === "/") {
          i++;
          out += "(?:.*\\/)?"; // **/ may match zero directories
        } else {
          out += ".*";
        }
      } else {
        out += "[^/]*";
      }
    } else if (char === "?") {
      out += "[^/]";
    } else {
      out += char.replace(/[.+^${}()|[\]\\]/g, "\\$&");
    }
  }
  return new RegExp(`^${out}$`, "i");
}

function problemMatchesTerm(problem, term) {
  if (/[*?]/.test(term) || term.includes("/")) {
    return Boolean(problem.file) && globToRegExp(term).test(problem.file);
  }
  const needle = term.toLowerCase();
  return (
    problem.message.toLowerCase().includes(needle) ||
    problem.source.toLowerCase().includes(needle) ||
    (problem.file || "").toLowerCase().includes(needle)
  );
}

/** Comma-separated terms; a leading "!" excludes. */
function problemMatchesFilterText(problem) {
  const terms = problemsFilterText
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);
  if (terms.length === 0) return true;

  const includes = terms.filter((t) => !t.startsWith("!"));
  const excludes = terms.filter((t) => t.startsWith("!")).map((t) => t.slice(1)).filter(Boolean);

  if (excludes.some((term) => problemMatchesTerm(problem, term))) return false;
  if (includes.length === 0) return true;
  return includes.some((term) => problemMatchesTerm(problem, term));
}

/** True when the problem points at the file currently open in the editor. */
function problemIsInActiveFile(problem) {
  if (!problem.file || !currentFilePath) return false;
  const open = currentFilePath.replace(/\\/g, "/");
  const target = problem.file.replace(/\\/g, "/");
  return open === target || open.endsWith(`/${target}`) || target.endsWith(`/${open}`);
}

function problemPassesFilters(problem) {
  if (!problemsFilters[problem.severity]) return false;
  if (problemsFilters.activeFileOnly && !problemIsInActiveFile(problem)) return false;
  return problemMatchesFilterText(problem);
}

/** Any setting that hides rows lights up the funnel button. */
function problemsFiltersAreNarrowing() {
  return (
    !problemsFilters.error ||
    !problemsFilters.warning ||
    !problemsFilters.info ||
    problemsFilters.activeFileOnly ||
    problemsFilterText.trim() !== ""
  );
}

const PROBLEMS_FILTER_MENU = [
  { key: "error", label: "Show Errors" },
  { key: "warning", label: "Show Warnings" },
  { key: "info", label: "Show Infos" },
  { separator: true },
  { key: "activeFileOnly", label: "Show Active File Only" },
];

function renderProblemsFilterMenu() {
  const menu = els.problemsFilterMenu;
  if (!menu) return;
  menu.innerHTML = "";
  for (const entry of PROBLEMS_FILTER_MENU) {
    if (entry.separator) {
      const sep = document.createElement("div");
      sep.className = "filter-menu-separator";
      menu.appendChild(sep);
      continue;
    }
    const item = document.createElement("button");
    item.type = "button";
    item.className = "filter-menu-item";
    item.setAttribute("role", "menuitemcheckbox");
    item.setAttribute("aria-checked", String(Boolean(problemsFilters[entry.key])));
    item.innerHTML = `
      <span class="filter-menu-check codicon codicon-check" aria-hidden="true"></span>
      <span>${escapeHTML(entry.label)}</span>
    `;
    item.addEventListener("click", () => {
      problemsFilters[entry.key] = !problemsFilters[entry.key];
      renderProblemsFilterMenu();
      renderProblems();
    });
    menu.appendChild(item);
  }
  els.problemsFilterMenuButton?.classList.toggle("is-active", problemsFiltersAreNarrowing());
}

function toggleProblemsFilterMenu(force) {
  const menu = els.problemsFilterMenu;
  const button = els.problemsFilterMenuButton;
  if (!menu || !button) return;
  const open = force !== undefined ? force : menu.classList.contains("hidden");
  menu.classList.toggle("hidden", !open);
  button.setAttribute("aria-expanded", String(open));
  if (open) renderProblemsFilterMenu();
}

/** file.ext:line[:col] anywhere in a compiler/runtime message. */
const PROBLEM_LOCATION_RE = /([\w./\\@-]+\.[A-Za-z]\w*):(\d+)(?::(\d+))?/;

function parseProblemLocation(message) {
  // Runtime-internal frames (node:internal/..., webpack://) aren't openable
  // files in the project, so they must not become clickable locations.
  const cleaned = String(message || "").replace(/\b\w+:(?:\/\/)?internal\/\S+/g, "");
  const match = PROBLEM_LOCATION_RE.exec(cleaned);
  if (!match) return null;
  return {
    file: match[1].replace(/\\/g, "/").replace(/^\.\//, ""),
    line: Number(match[2]),
    col: match[3] ? Number(match[3]) : null,
  };
}

/**
 * Record a diagnostic. Repeats of the same message from the same source only
 * bump a counter, so a dev server looping on one error can't flood the list.
 */
function addProblem({ severity = "error", message, source = "spinui", file = null, line = null, col = null }) {
  const text = String(message || "").trim();
  if (!text) return;

  const location = file ? { file, line, col } : parseProblemLocation(text);
  const key = `${source}::${severity}::${text}`;
  const existing = problems.find((p) => p.key === key);
  if (existing) {
    existing.count += 1;
    existing.time = Date.now();
  } else {
    problems.push({
      key,
      severity,
      message: text,
      source,
      count: 1,
      time: Date.now(),
      file: location?.file || null,
      line: location?.line || null,
      col: location?.col ?? null,
    });
    // Keep the list bounded; oldest entries fall off first.
    if (problems.length > 200) problems.splice(0, problems.length - 200);
  }
  updateProblemsBadge();
  if (activePanelTab === "problems") renderProblems();
}

function clearProblems(source = null) {
  if (source) {
    for (let i = problems.length - 1; i >= 0; i--) {
      if (problems[i].source === source) problems.splice(i, 1);
    }
  } else {
    problems.length = 0;
  }
  updateProblemsBadge();
  renderProblems();
}

function updateProblemsBadge() {
  const badge = els.problemsBadge;
  if (!badge) return;
  const total = problems.reduce((sum, p) => sum + p.count, 0);
  const hasErrors = problems.some((p) => p.severity === "error");
  badge.textContent = String(total);
  badge.classList.toggle("hidden", total === 0);
  badge.closest(".panel-tab")?.classList.toggle("has-errors", hasErrors);
}

/** A failed terminal command becomes a problem, tagged with its terminal. */
function reportTerminalProblem(term, commandStr, message, exitCode) {
  const text = stripANSI(String(message || "")).trim();
  if (!text) return;
  // Prefer the line that names the failure; runtimes like Node print several
  // lines of stack framing first. Full output stays in the terminal either way.
  const lines = text.split("\n").map((l) => l.trim()).filter(Boolean);
  const summary =
    lines.find((l) => /(^|\s)(error|fatal|exception|failed|cannot|not found)\b/i.test(l)) ||
    lines[0];
  const status = typeof exitCode === "number" && exitCode > 0 ? ` (exit ${exitCode})` : "";
  addProblem({
    severity: "error",
    message: summary,
    source: `${term?.title || "Terminal"}: ${commandStr}${status}`,
  });
}

/** Problems render as plain text, so escape codes have to come off first. */
function stripANSI(text) {
  return String(text).replace(/\[[0-9;]*[A-Za-z]/g, "");
}

function renderProblems() {
  const host = els.problemsList;
  if (!host) return;

  const visible = problems.filter(problemPassesFilters);

  els.problemsFilterMenuButton?.classList.toggle("is-active", problemsFiltersAreNarrowing());

  host.innerHTML = "";
  if (visible.length === 0) {
    host.innerHTML = `<div class="panel-empty">${
      problems.length === 0
        ? "No problems have been detected in the workspace."
        : "No results found with the provided filter criteria."
    }</div>`;
    return;
  }

  // Group by source (the command or subsystem that produced the diagnostic).
  const groups = new Map();
  for (const problem of visible) {
    if (!groups.has(problem.source)) groups.set(problem.source, []);
    groups.get(problem.source).push(problem);
  }

  for (const [source, items] of groups) {
    const group = document.createElement("div");
    group.className = "problem-group";

    const head = document.createElement("button");
    head.type = "button";
    head.className = "problem-group-head";
    head.innerHTML = `
      <span class="codicon codicon-chevron-${problemsGroupsCollapsed ? "right" : "down"}" aria-hidden="true"></span>
      <span class="problem-group-source">${escapeHTML(source)}</span>
      <span class="problem-group-count">${items.reduce((n, p) => n + p.count, 0)}</span>
    `;
    const body = document.createElement("div");
    body.toggleAttribute("hidden", problemsGroupsCollapsed);
    head.addEventListener("click", () => {
      const collapsed = body.hasAttribute("hidden");
      body.toggleAttribute("hidden", !collapsed);
      head.querySelector(".codicon").className =
        `codicon codicon-chevron-${collapsed ? "down" : "right"}`;
    });
    group.appendChild(head);

    for (const problem of items) {
      const row = document.createElement("button");
      row.type = "button";
      row.className = `problem-row severity-${problem.severity}`;
      const iconName =
        problem.severity === "error" ? "error" : problem.severity === "warning" ? "warning" : "info";
      const location = problem.file
        ? `${problem.file}${problem.line ? `:${problem.line}` : ""}`
        : "";
      row.innerHTML = `
        <span class="codicon codicon-${iconName}" aria-hidden="true"></span>
        <span class="problem-message">${escapeHTML(problem.message)}${
          problem.count > 1 ? ` <span class="problem-location">(×${problem.count})</span>` : ""
        }</span>
        ${location ? `<span class="problem-location">${escapeHTML(location)}</span>` : ""}
      `;
      if (problem.file) {
        row.title = `Open ${location}`;
        row.addEventListener("click", () => void openProblemLocation(problem));
      }
      body.appendChild(row);
    }

    group.appendChild(body);
    host.appendChild(group);
  }
}

/** Jump to the file a problem points at, scrolling the editor to its line. */
async function openProblemLocation(problem) {
  if (!problem.file || !currentProject) return;
  const path = problem.file.startsWith(`${currentProject}/`)
    ? problem.file.slice(currentProject.length + 1)
    : problem.file;
  try {
    await openFile(path, false, { source: "problems" });
    setEditorView("editor");
    if (problem.line && els.codeEditor) {
      const lines = els.codeEditor.value.split("\n");
      const offset = lines.slice(0, problem.line - 1).join("\n").length + (problem.line > 1 ? 1 : 0);
      els.codeEditor.focus();
      els.codeEditor.setSelectionRange(offset, offset);
      // Approximate scroll: line height ... line index, centred in the viewport.
      const lineHeight = parseFloat(getComputedStyle(els.codeEditor).lineHeight) || 20;
      els.codeEditor.scrollTop = Math.max(
        0,
        (problem.line - 1) * lineHeight - els.codeEditor.clientHeight / 2
      );
    }
  } catch {
    showToast(`Could not open ${problem.file}`, "error");
  }
}

// ?? Output ??????????????????????????????????????????????????????????????????
// Channels: "Dev Server" (streamed from the Go backend's log buffer) and
// "Terminal" (everything the panel's terminals produced this session).

const outputChannels = {
  dev: { label: "Dev Server", lines: [], nextSeq: 0 },
  terminal: { label: "Terminal", lines: [], nextSeq: 0 },
};
let activeOutputChannel = "dev";
const OUTPUT_MAX_LINES = 2000;

function appendOutputChannelLines(channelId, text, stream = "stdout") {
  const channel = outputChannels[channelId];
  if (!channel || text === undefined || text === null || text === "") return;
  for (const line of String(text).split("\n")) {
    channel.lines.push({ stream, text: line.replace(/\r$/, "") });
  }
  if (channel.lines.length > OUTPUT_MAX_LINES) {
    channel.lines.splice(0, channel.lines.length - OUTPUT_MAX_LINES);
  }
  if (activePanelTab === "output" && activeOutputChannel === channelId) renderOutputLog();
}

function clearActiveOutputChannel() {
  const channel = outputChannels[activeOutputChannel];
  if (!channel) return;
  channel.lines = [];
  renderOutputLog();
}

function renderOutputChannelSelect() {
  const select = els.outputChannelSelect;
  if (!select) return;
  const current = activeOutputChannel;
  select.innerHTML = "";
  for (const [id, channel] of Object.entries(outputChannels)) {
    const option = document.createElement("option");
    option.value = id;
    option.textContent = channel.label;
    select.appendChild(option);
  }
  select.value = current;
}

function renderOutputLog() {
  const host = els.outputLog;
  if (!host) return;
  const channel = outputChannels[activeOutputChannel];
  const atBottom = host.scrollHeight - host.scrollTop - host.clientHeight < 40;

  host.innerHTML = "";
  if (!channel || channel.lines.length === 0) {
    host.innerHTML = `<div class="panel-empty">${
      activeOutputChannel === "dev"
        ? "No dev server output yet. Start the preview to see the server log here."
        : "No terminal output yet."
    }</div>`;
    return;
  }

  const frag = document.createDocumentFragment();
  for (const line of channel.lines) {
    const el = document.createElement("div");
    el.className = `panel-log-line stream-${line.stream}`;
    if (typeof hasANSI === "function" && hasANSI(line.text)) {
      el.innerHTML = ansiToHTML(line.text);
    } else {
      el.textContent = line.text;
    }
    frag.appendChild(el);
  }
  host.appendChild(frag);
  if (atBottom) host.scrollTop = host.scrollHeight;
}

// Two overlapping polls would both fetch from the same `since` cursor and
// append the same lines twice, so only one request is ever in flight.
let outputFetchInFlight = false;

/** Pull new dev-server log lines for the open project. */
async function refreshOutputChannels() {
  renderOutputChannelSelect();
  const channel = outputChannels.dev;
  if (currentProject && !outputFetchInFlight) {
    outputFetchInFlight = true;
    try {
      const params = new URLSearchParams({
        session: currentSessionId,
        project: currentProject,
        since: String(channel.nextSeq),
      });
      const res = await fetch(`/api/project/dev/logs?${params}`);
      if (res.ok) {
        const data = await res.json();
        // A restarted server resets the sequence ... drop the stale tail.
        if (typeof data.nextSeq === "number" && data.nextSeq < channel.nextSeq) {
          channel.lines = [];
          channel.nextSeq = 0;
        }
        for (const line of data.lines || []) {
          channel.lines.push({ stream: line.stream, text: line.text });
          if (line.stream === "stderr" && /\berror\b|\bfailed\b|cannot find|not found/i.test(line.text)) {
            addProblem({ severity: "error", message: line.text, source: "Dev Server" });
          }
        }
        if (typeof data.nextSeq === "number") channel.nextSeq = data.nextSeq;
        if (channel.lines.length > OUTPUT_MAX_LINES) {
          channel.lines.splice(0, channel.lines.length - OUTPUT_MAX_LINES);
        }
        if (data.state === "failed" && data.error) {
          addProblem({ severity: "error", message: data.error, source: "Dev Server" });
        }
      }
    } catch {
      /* polling is best-effort */
    } finally {
      outputFetchInFlight = false;
    }
  }
  if (activePanelTab === "output") renderOutputLog();
}

// ?? Debug Console ???????????????????????????????????????????????????????????
// Evaluates expressions inside the running preview iframe (same-origin) and
// mirrors its console output.

const debugLogLines = [];
const debugHistory = [];
let debugHistoryIndex = -1;
let debugConsoleHookedFrame = null;

/**
 * The preview window, when the browser lets us reach into it.
 *
 * Static previews are served from this origin, so they can be inspected. A dev
 * server runs on its own port, which makes the iframe cross-origin ... the
 * browser blocks both console mirroring and eval there, and no amount of
 * client-side code can work around that.
 */
function debugPreviewWindow() {
  const frame = els.previewFrame;
  // The frame keeps its loaded page while the panel is on screen, so being
  // hidden doesn't detach it ... only a blank/unloaded frame does.
  if (!frame || !frame.src || frame.src === "about:blank") return null;
  try {
    return frame.contentWindow?.document ? frame.contentWindow : null;
  } catch {
    return null;
  }
}

function debugAttachState() {
  const frame = els.previewFrame;
  if (!frame || !frame.src || frame.src === "about:blank") return "none";
  return debugPreviewWindow() ? "attached" : "cross-origin";
}

function updateDebugTargetLabel() {
  const label = els.debugTarget;
  if (!label) return;
  switch (debugAttachState()) {
    case "attached":
      label.textContent = `Attached to preview · ${devPreviewUrl || "loaded page"}`;
      break;
    case "cross-origin":
      label.textContent = `Dev server preview (${devPreviewUrl || "another origin"}) runs on its own origin ... the browser blocks console access`;
      break;
    default:
      label.textContent = "Preview not running ... open the Preview tab to attach";
  }
  hookDebugConsole();
}

/** Mirror the preview's console into the Debug Console pane. */
function hookDebugConsole() {
  const win = debugPreviewWindow();
  if (!win || debugConsoleHookedFrame === win) return;
  debugConsoleHookedFrame = win;

  for (const level of ["log", "info", "warn", "error"]) {
    const original = win.console[level].bind(win.console);
    win.console[level] = (...args) => {
      const text = args.map(formatDebugValue).join(" ");
      appendDebugLine(text, level === "log" || level === "info" ? "output" : level);
      if (level === "error" || level === "warn") {
        addProblem({
          severity: level === "warn" ? "warning" : "error",
          message: text,
          source: "Preview",
        });
      }
      original(...args);
    };
  }
  win.addEventListener("error", (event) => {
    const where = event.filename ? ` (${event.filename}:${event.lineno})` : "";
    appendDebugLine(`${event.message}${where}`, "error");
    addProblem({
      severity: "error",
      message: `${event.message}${where}`,
      source: "Preview",
      file: event.filename ? String(event.filename).split("/").pop() : null,
      line: event.lineno || null,
    });
  });
  win.addEventListener("unhandledrejection", (event) => {
    appendDebugLine(`Unhandled rejection: ${formatDebugValue(event.reason)}`, "error");
  });
}

function formatDebugValue(value) {
  if (typeof value === "string") return value;
  if (value instanceof Error) return `${value.name}: ${value.message}`;
  try {
    return JSON.stringify(value) ?? String(value);
  } catch {
    return String(value);
  }
}

function appendDebugLine(text, level = "output") {
  debugLogLines.push({ text: String(text), level });
  if (debugLogLines.length > 1000) debugLogLines.splice(0, debugLogLines.length - 1000);
  if (activePanelTab === "debug") renderDebugLog();
}

function clearDebugConsole() {
  debugLogLines.length = 0;
  renderDebugLog();
}

function renderDebugLog() {
  const host = els.debugLog;
  if (!host) return;
  host.innerHTML = "";
  if (debugLogLines.length === 0) {
    host.innerHTML = `<div class="panel-empty">Console output from the preview appears here. Type an expression below to evaluate it in the page.</div>`;
    return;
  }
  const frag = document.createDocumentFragment();
  for (const line of debugLogLines) {
    const el = document.createElement("div");
    el.className = `panel-log-line level-${line.level}`;
    el.textContent = line.text;
    frag.appendChild(el);
  }
  host.appendChild(frag);
  host.scrollTop = host.scrollHeight;
}

function evaluateDebugExpression(expression) {
  const code = String(expression || "").trim();
  if (!code) return;
  debugHistory.push(code);
  debugHistoryIndex = debugHistory.length;
  appendDebugLine(`> ${code}`, "input");

  const win = debugPreviewWindow();
  if (!win) {
    appendDebugLine(
      debugAttachState() === "cross-origin"
        ? "The dev server preview runs on its own origin, so the browser blocks evaluation here. Use the browser devtools on that tab instead."
        : "No preview attached. Open the Preview tab and start the app first.",
      "error"
    );
    return;
  }
  try {
    // Evaluate in the preview's realm so the expression sees the page's globals.
    const result = win.eval(code);
    if (result && typeof result.then === "function") {
      result.then(
        (value) => appendDebugLine(formatDebugValue(value), "result"),
        (err) => appendDebugLine(formatDebugValue(err), "error")
      );
    } else {
      appendDebugLine(formatDebugValue(result), "result");
    }
  } catch (err) {
    appendDebugLine(formatDebugValue(err), "error");
  }
}

// ?? Ports ???????????????????????????????????????????????????????????????????

let knownPorts = [];

async function refreshPorts() {
  try {
    const res = await fetch(`/api/ports?session=${encodeURIComponent(currentSessionId)}`);
    if (res.ok) {
      const data = await res.json();
      knownPorts = Array.isArray(data.ports) ? data.ports : [];
    }
  } catch {
    /* leave the last known list in place when the poll fails */
  }
  updatePortsBadge();
  if (activePanelTab === "ports") renderPorts();
}

function updatePortsBadge() {
  const badge = els.portsBadge;
  if (!badge) return;
  const running = knownPorts.filter((p) => p.state === "ready" || p.state === "starting").length;
  badge.textContent = String(running);
  badge.classList.toggle("hidden", running === 0);
}

function renderPorts() {
  const host = els.portsList;
  if (!host) return;

  if (knownPorts.length === 0) {
    host.innerHTML = `<div class="panel-empty">No ports in use. Start the preview, or run a server from the terminal, and its port shows up here.</div>`;
    return;
  }

  const table = document.createElement("table");
  table.className = "ports-table";
  table.innerHTML = `
    <thead>
      <tr>
        <th>Port</th><th>Project</th><th>Status</th><th>Local address</th><th></th>
      </tr>
    </thead>
    <tbody></tbody>
  `;
  const body = table.querySelector("tbody");

  for (const port of knownPorts) {
    const url = port.url || (port.port ? `http://127.0.0.1:${port.port}/` : "");
    // Detected ports have no dev-server entry behind them, so they are stopped
    // by pid rather than by project ... the row names the process instead.
    const isDetected = port.source === "detected";
    const owner = port.project || (port.process ? `${port.process}${port.pid ? ` (${port.pid})` : ""}` : "...");
    const row = document.createElement("tr");
    row.innerHTML = `
      <td>${escapeHTML(String(port.port || "..."))}</td>
      <td>${escapeHTML(owner)}</td>
      <td>
        <span class="port-state ${escapeHTML(port.state || "")}">
          <span class="port-state-dot" aria-hidden="true"></span>${escapeHTML(port.state || "unknown")}
        </span>
      </td>
      <td>${
        url
          ? `<a class="port-address" href="${escapeHTML(url)}" target="_blank" rel="noopener">${escapeHTML(url)}</a>`
          : "..."
      }</td>
      <td>
        <div class="port-actions">
          <button type="button" class="panel-icon-btn" data-port-action="copy" title="Copy address">
            <span class="codicon codicon-copy"></span>
          </button>
          <button type="button" class="panel-icon-btn" data-port-action="open" title="Open in browser">
            <span class="codicon codicon-link-external"></span>
          </button>
          <button type="button" class="panel-icon-btn" data-port-action="stop" title="${
            isDetected ? "Stop this process" : "Stop dev server"
          }">
            <span class="codicon codicon-debug-stop"></span>
          </button>
        </div>
      </td>
    `;
    row.querySelector('[data-port-action="copy"]').addEventListener("click", async () => {
      if (!url) return;
      try {
        await navigator.clipboard.writeText(url);
        showToast("Address copied", "success");
      } catch {
        showToast("Could not copy address", "error");
      }
    });
    row.querySelector('[data-port-action="open"]').addEventListener("click", () => {
      if (url) window.open(url, "_blank", "noopener");
    });
    row.querySelector('[data-port-action="stop"]')?.addEventListener("click", async () => {
      if (isDetected) {
        try {
          const res = await fetch(`/api/ports?port=${encodeURIComponent(port.port)}`, { method: "DELETE" });
          const data = await res.json().catch(() => ({}));
          if (!res.ok) {
            showToast(data.error || "Could not stop that process", "error");
          } else {
            showToast(`Stopped ${owner} on port ${port.port}`, "success");
          }
        } catch (err) {
          showToast(err.message || "Could not stop that process", "error");
        }
      } else {
        await stopDevPreview(currentSessionId, port.project);
        showToast(`Stopped dev server for ${port.project}`, "success");
      }
      await refreshPorts();
    });
    body.appendChild(row);
  }

  host.innerHTML = "";
  host.appendChild(table);
}

// ?? Panel wiring ????????????????????????????????????????????????????????????

/** Poll sources that change on their own. Memory and usage always refresh so
 *  tab badges stay current even when another panel tab is selected. */
async function refreshPanelData({ force = false } = {}) {
  const panelVisible = !els.terminalContainerView?.classList.contains("hidden");
  if (panelVisible || force) {
    if (activePanelTab === "output" || force) await refreshOutputChannels();
    if (activePanelTab === "ports" || force) await refreshPorts();
    if (activePanelTab === "debug") updateDebugTargetLabel();
  }
  // Brain/memory/usage badges live on the tab bar — keep them current even if
  // another tab (or the editor) is showing.
  await refreshBrain();
  await refreshMemory();
  await refreshUsage();
}

// ── Project Brain (.spinui/) ─────────────────────────────────────────────────
// Structured markdown blueprints for context, research, design DNA, icons &
// assets, architecture, best practices, deliverables, and working notes.

const BRAIN_SKILLS_KEY = "__skills__";

let projectBrain = { docs: [], skills: [], projectSkillsCount: 0, filledCount: 0, totalCount: 8 };
let brainSelectedKey = "design";
let brainEditing = false;
let brainSkillEditor = null; // null | { mode: "create" | "edit", name, description, triggers, body }
let brainSkillPreview = null; // null | { name, scope, description, triggers, body, files }
let brainRefreshTimer = null;

function scheduleBrainPanelRefresh() {
  if (brainRefreshTimer) return;
  brainRefreshTimer = setTimeout(() => {
    brainRefreshTimer = null;
    void refreshBrain();
  }, 200);
}

async function refreshBrain() {
  if (!currentProject) {
    projectBrain = { docs: [], skills: [], projectSkillsCount: 0, filledCount: 0, totalCount: 8 };
    brainEditing = false;
    brainSkillEditor = null;
    brainSkillPreview = null;
    updateBrainBadge();
    if (activePanelTab === "brain") renderBrain();
    return;
  }
  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
    const res = await fetch(`/api/brain?${params}`, { cache: "no-store" });
    if (res.ok) {
      const data = await res.json();
      const skillsList = Array.isArray(data.skills) ? data.skills : [];
      const projCount = Number.isFinite(Number(data.projectSkillsCount))
        ? Number(data.projectSkillsCount)
        : skillsList.filter((s) => s.scope === "project").length;
      projectBrain = {
        docs: Array.isArray(data.docs) ? data.docs : [],
        skills: skillsList,
        projectSkillsCount: projCount,
        filledCount: Number(data.filledCount) || 0,
        totalCount: Number(data.totalCount) || 8,
      };
      if (brainSelectedKey !== BRAIN_SKILLS_KEY && !projectBrain.docs.some((d) => d.spec?.key === brainSelectedKey)) {
        const firstFilled = projectBrain.docs.find((d) => d.exists);
        brainSelectedKey = firstFilled?.spec?.key || projectBrain.docs[0]?.spec?.key || "design";
      }
    }
  } catch {
    /* keep last snapshot on transient error */
  }
  updateBrainBadge();
  if (activePanelTab === "brain" && !brainEditing && !brainSkillEditor) renderBrain();
}

function updateBrainBadge() {
  const badge = els.brainBadge;
  if (!badge) return;
  const count = (projectBrain.filledCount || 0) + (projectBrain.projectSkillsCount || 0);
  badge.textContent = String(count);
  badge.classList.toggle("hidden", !count);
}

async function brainRequest(method, body) {
  const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
  const res = await fetch(`/api/brain?${params}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "Project brain request failed");
  return data;
}

async function brainSkillsRequest(method, body, extraQuery = "") {
  const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
  const res = await fetch(`/api/brain/skills?${params}${extraQuery}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "Project skill request failed");
  return data;
}

function renderBrain() {
  const host = els.brainBody;
  if (!host) return;

  if (!currentProject) {
    host.innerHTML = `<div class="panel-empty">Open a project to inspect and edit its .spinui/ Project Brain (design, icons, architecture, research, best practices, deliverables, and project skills).</div>`;
    return;
  }

  const docs = projectBrain.docs || [];
  const skillsList = projectBrain.skills || [];
  const projectSkills = skillsList.filter((s) => s.scope === "project");
  const globalSkills = skillsList.filter((s) => s.scope !== "project");
  const showingSkills = brainSelectedKey === BRAIN_SKILLS_KEY;
  const selected = showingSkills ? null : (docs.find((d) => d.spec?.key === brainSelectedKey) || docs[0]);
  if (!showingSkills && selected) brainSelectedKey = selected.spec.key;

  host.innerHTML = "";
  const view = document.createElement("div");
  view.className = "brain-view";

  // Top summary + skills strip
  const header = document.createElement("div");
  header.className = "brain-header";
  const summary = document.createElement("span");
  summary.className = "brain-summary";
  const skillCount = skillsList.length;
  summary.textContent = `${projectBrain.filledCount}/${projectBrain.totalCount} docs · ${projectSkills.length} project / ${skillCount} total ${skillCount === 1 ? "skill" : "skills"} · auto-injected every run`;
  header.appendChild(summary);

  if (skillCount > 0) {
    const skillStrip = document.createElement("div");
    skillStrip.className = "brain-skills-strip";
    for (const sk of skillsList) {
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "brain-skill-chip" + (sk.scope === "project" ? " is-project" : "");
      chip.textContent = sk.name;
      chip.title = `${sk.scope === "project" ? "Project skill (.spinui/skills/)" : "Global skill"}: ${sk.description || ""}`;
      chip.addEventListener("click", () => {
        brainSelectedKey = BRAIN_SKILLS_KEY;
        brainEditing = false;
        brainSkillEditor = null;
        void openBrainSkillPreview(sk.name);
      });
      skillStrip.appendChild(chip);
    }
    header.appendChild(skillStrip);
  }
  view.appendChild(header);

  // Doc selector pills + Project Skills pill
  const pills = document.createElement("div");
  pills.className = "brain-pills";
  for (const d of docs) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className =
      "brain-pill" +
      (d.exists ? " is-filled" : "") +
      (!showingSkills && d.spec.key === brainSelectedKey ? " active" : "");
    btn.title = `.spinui/${d.spec.filename} — ${d.spec.summary}`;
    const dot = document.createElement("span");
    dot.className = "brain-pill-dot";
    btn.appendChild(dot);
    const label = document.createElement("span");
    label.textContent = d.spec.title;
    btn.appendChild(label);
    if (d.checklistTotal > 0) {
      const progress = document.createElement("span");
      progress.className = "brain-pill-meta";
      progress.textContent = `${d.checklistDone}/${d.checklistTotal}`;
      btn.appendChild(progress);
    }
    btn.addEventListener("click", () => {
      brainSelectedKey = d.spec.key;
      brainEditing = false;
      brainSkillEditor = null;
      brainSkillPreview = null;
      renderBrain();
    });
    pills.appendChild(btn);
  }

  // Project Skills pill
  const skillsPill = document.createElement("button");
  skillsPill.type = "button";
  skillsPill.className =
    "brain-pill" +
    (projectSkills.length > 0 ? " is-filled" : "") +
    (showingSkills ? " active" : "");
  skillsPill.title = ".spinui/skills/ — Project-local reusable playbooks & installed skills";
  const skDot = document.createElement("span");
  skDot.className = "brain-pill-dot";
  skillsPill.appendChild(skDot);
  const skLabel = document.createElement("span");
  skLabel.textContent = "Skills";
  skillsPill.appendChild(skLabel);
  if (projectSkills.length > 0) {
    const skCount = document.createElement("span");
    skCount.className = "brain-pill-meta";
    skCount.textContent = String(projectSkills.length);
    skillsPill.appendChild(skCount);
  }
  skillsPill.addEventListener("click", () => {
    brainSelectedKey = BRAIN_SKILLS_KEY;
    brainEditing = false;
    renderBrain();
  });
  pills.appendChild(skillsPill);
  view.appendChild(pills);

  if (showingSkills) {
    view.appendChild(renderBrainSkillsCard(projectSkills, globalSkills));
    host.appendChild(view);
    return;
  }

  // Active doc pane
  if (selected) {
    const card = document.createElement("div");
    card.className = "brain-doc";

    const bar = document.createElement("div");
    bar.className = "brain-doc-bar";
    const meta = document.createElement("div");
    meta.className = "brain-doc-meta";
    const fileCode = document.createElement("code");
    fileCode.textContent = `.spinui/${selected.spec.filename}`;
    meta.appendChild(fileCode);
    const desc = document.createElement("span");
    desc.className = "brain-doc-desc";
    desc.textContent = selected.spec.summary;
    meta.appendChild(desc);
    bar.appendChild(meta);

    const actions = document.createElement("div");
    actions.className = "brain-doc-actions";
    if (!brainEditing) {
      if (!selected.exists) {
        const tmplBtn = document.createElement("button");
        tmplBtn.type = "button";
        tmplBtn.className = "memory-add-btn";
        tmplBtn.innerHTML = `<span class="codicon codicon-sparkle" aria-hidden="true"></span>Use template`;
        tmplBtn.addEventListener("click", async () => {
          try {
            await brainRequest("POST", { doc: selected.spec.key, action: "template" });
            showToast(`Seeded .spinui/${selected.spec.filename}`, "success");
            await refreshBrain();
            renderBrain();
          } catch (err) {
            showToast(err.message || "Could not seed template", "error");
          }
        });
        actions.appendChild(tmplBtn);
      }
      const editBtn = document.createElement("button");
      editBtn.type = "button";
      editBtn.className = "memory-add-btn";
      editBtn.innerHTML = `<span class="codicon codicon-edit" aria-hidden="true"></span>${selected.exists ? "Edit" : "Write"}`;
      editBtn.addEventListener("click", () => {
        brainEditing = true;
        renderBrain();
      });
      actions.appendChild(editBtn);

      if (selected.exists) {
        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "panel-icon-btn";
        delBtn.title = `Clear .spinui/${selected.spec.filename}`;
        delBtn.innerHTML = `<span class="codicon codicon-trash" aria-hidden="true"></span>`;
        delBtn.addEventListener("click", async () => {
          try {
            await brainRequest("DELETE", { doc: selected.spec.key });
            showToast(`Cleared .spinui/${selected.spec.filename}`, "success");
            await refreshBrain();
            renderBrain();
          } catch (err) {
            showToast(err.message || "Could not clear doc", "error");
          }
        });
        actions.appendChild(delBtn);
      }
    }
    bar.appendChild(actions);
    card.appendChild(bar);

    if (brainEditing) {
      const editor = document.createElement("div");
      editor.className = "brain-editor";
      const ta = document.createElement("textarea");
      ta.rows = 10;
      ta.value = selected.content || "";
      ta.placeholder = `Draft .spinui/${selected.spec.filename} in Markdown...`;
      editor.appendChild(ta);

      const edActions = document.createElement("div");
      edActions.className = "memory-editor-actions";
      const cancelBtn = document.createElement("button");
      cancelBtn.type = "button";
      cancelBtn.className = "cmd-inline cancel";
      cancelBtn.textContent = "Cancel";
      cancelBtn.addEventListener("click", () => {
        brainEditing = false;
        renderBrain();
      });
      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "cmd-inline run";
      saveBtn.textContent = "Save";
      saveBtn.addEventListener("click", async () => {
        const val = ta.value.trim();
        if (!val) {
          showToast("Content cannot be empty", "error");
          return;
        }
        try {
          await brainRequest("PUT", { doc: selected.spec.key, content: val });
          brainEditing = false;
          showToast(`Saved .spinui/${selected.spec.filename}`, "success");
          await refreshBrain();
          renderBrain();
        } catch (err) {
          showToast(err.message || "Could not save doc", "error");
        }
      });
      edActions.appendChild(cancelBtn);
      edActions.appendChild(saveBtn);
      editor.appendChild(edActions);
      card.appendChild(editor);
      setTimeout(() => ta.focus(), 0);
    } else if (selected.exists) {
      const body = document.createElement("div");
      body.className = "brain-doc-body markdown-body";
      body.innerHTML = typeof renderMarkdown === "function"
        ? renderMarkdown(selected.content || "")
        : `<pre>${escapeHTML(selected.content || "")}</pre>`;
      card.appendChild(body);
    } else {
      const empty = document.createElement("div");
      empty.className = "memory-empty";
      empty.textContent = `Not drafted yet. Ask the agent to research and build this project (it writes .spinui/${selected.spec.filename} automatically), or click “Use template” to start it yourself.`;
      card.appendChild(empty);
    }
    view.appendChild(card);
  }

  host.appendChild(view);
}

async function openBrainSkillPreview(name) {
  try {
    const data = await brainSkillsRequest("GET", undefined, `&name=${encodeURIComponent(name)}`);
    brainSkillPreview = {
      ...(data.skill || { name }),
      body: data.body || "",
    };
    brainSkillEditor = null;
    renderBrain();
  } catch (err) {
    showToast(err.message || "Could not load skill", "error");
  }
}

async function openBrainSkillEditor(name) {
  try {
    const data = await brainSkillsRequest("GET", undefined, `&name=${encodeURIComponent(name)}`);
    const sk = data.skill || { name };
    brainSkillEditor = {
      mode: "edit",
      name: sk.name || name,
      description: sk.description || "",
      triggers: Array.isArray(sk.triggers) ? sk.triggers.join(", ") : "",
      body: data.body || "",
    };
    brainSkillPreview = null;
    renderBrain();
  } catch (err) {
    showToast(err.message || "Could not load skill for editing", "error");
  }
}

function renderBrainSkillsCard(projectSkills, globalSkills) {
  const card = document.createElement("div");
  card.className = "brain-doc";

  // Top bar
  const bar = document.createElement("div");
  bar.className = "brain-doc-bar";
  const meta = document.createElement("div");
  meta.className = "brain-doc-meta";
  const pathCode = document.createElement("code");
  pathCode.textContent = ".spinui/skills/";
  meta.appendChild(pathCode);
  const desc = document.createElement("span");
  desc.className = "brain-doc-desc";
  desc.textContent = "Project-local playbooks & skills auto-matched and loaded on demand with use_skill.";
  meta.appendChild(desc);
  bar.appendChild(meta);

  const actions = document.createElement("div");
  actions.className = "brain-doc-actions";
  if (!brainSkillEditor) {
    const newBtn = document.createElement("button");
    newBtn.type = "button";
    newBtn.className = "memory-add-btn";
    newBtn.innerHTML = `<span class="codicon codicon-add" aria-hidden="true"></span>New project skill`;
    newBtn.addEventListener("click", () => {
      brainSkillEditor = {
        mode: "create",
        name: "",
        description: "",
        triggers: "",
        body: "# Steps\n\n1. Read `.spinui/design.md` and `.spinui/arch.md` before starting.\n2. Follow this project's conventions...\n",
      };
      brainSkillPreview = null;
      renderBrain();
    });
    actions.appendChild(newBtn);
  }
  bar.appendChild(actions);
  card.appendChild(bar);

  // Create / Edit skill form
  if (brainSkillEditor) {
    const form = document.createElement("div");
    form.className = "brain-skill-form";

    const row = document.createElement("div");
    row.className = "brain-skill-form-row";

    const nameInput = document.createElement("input");
    nameInput.type = "text";
    nameInput.className = "brain-skill-input";
    nameInput.placeholder = "skill-name (e.g. brand-component-craft)";
    nameInput.value = brainSkillEditor.name || "";
    if (brainSkillEditor.mode === "edit") {
      nameInput.readOnly = true;
      nameInput.title = "Skill folder name";
    }

    const triggersInput = document.createElement("input");
    triggersInput.type = "text";
    triggersInput.className = "brain-skill-input";
    triggersInput.placeholder = "triggers (comma-separated, optional, e.g. modal, form, dashboard)";
    triggersInput.value = brainSkillEditor.triggers || "";

    row.append(nameInput, triggersInput);
    form.appendChild(row);

    const descInput = document.createElement("input");
    descInput.type = "text";
    descInput.className = "brain-skill-input";
    descInput.placeholder = "When should the agent use this skill? (1–2 sentences)";
    descInput.value = brainSkillEditor.description || "";
    form.appendChild(descInput);

    const bodyTa = document.createElement("textarea");
    bodyTa.className = "brain-skill-textarea";
    bodyTa.rows = 9;
    bodyTa.placeholder = "Markdown instructions loaded when the agent invokes use_skill...";
    bodyTa.value = brainSkillEditor.body || "";
    form.appendChild(bodyTa);

    const formActions = document.createElement("div");
    formActions.className = "memory-editor-actions";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "cmd-inline cancel";
    cancelBtn.textContent = "Cancel";
    cancelBtn.addEventListener("click", () => {
      brainSkillEditor = null;
      renderBrain();
    });
    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "cmd-inline run";
    saveBtn.textContent = brainSkillEditor.mode === "edit" ? "Save changes" : "Create skill";
    saveBtn.addEventListener("click", async () => {
      const name = nameInput.value.trim();
      const description = descInput.value.trim();
      const body = bodyTa.value.trim();
      const triggers = triggersInput.value
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean);
      if (!name || !description || !body) {
        showToast("Name, description, and instructions are all required", "error");
        return;
      }
      try {
        const res = await brainSkillsRequest("PUT", { name, description, triggers, body });
        const savedName = res.skill?.name || name;
        brainSkillEditor = null;
        showToast(`Saved .spinui/skills/${savedName}/SKILL.md`, "success");
        await refreshBrain();
        renderBrain();
      } catch (err) {
        showToast(err.message || "Could not save project skill", "error");
      }
    });
    formActions.append(cancelBtn, saveBtn);
    form.appendChild(formActions);
    card.appendChild(form);
    setTimeout(() => (brainSkillEditor?.mode === "edit" ? bodyTa : nameInput).focus(), 0);
    return card;
  }

  // Inline install bar for project-local skills
  const installRow = document.createElement("div");
  installRow.className = "brain-skill-install";
  const installInput = document.createElement("input");
  installInput.type = "text";
  installInput.className = "brain-skill-input";
  installInput.placeholder = "Install into .spinui/skills/ from a local folder or git URL…";
  const installBtn = document.createElement("button");
  installBtn.type = "button";
  installBtn.className = "memory-add-btn";
  installBtn.innerHTML = `<span class="codicon codicon-cloud-download" aria-hidden="true"></span>Install`;
  const runInstall = async () => {
    const source = installInput.value.trim();
    if (!source) {
      installInput.focus();
      return;
    }
    installBtn.disabled = true;
    try {
      const res = await brainSkillsRequest("POST", { source });
      const count = Array.isArray(res.installed) ? res.installed.length : 1;
      installInput.value = "";
      showToast(`Installed ${count} project ${count === 1 ? "skill" : "skills"} into .spinui/skills/`, "success");
      await refreshBrain();
      renderBrain();
    } catch (err) {
      showToast(err.message || "Could not install skill", "error");
    } finally {
      installBtn.disabled = false;
    }
  };
  installBtn.addEventListener("click", () => void runInstall());
  installInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      void runInstall();
    }
  });
  installRow.append(installInput, installBtn);
  card.appendChild(installRow);

  // Project skills list
  if (projectSkills.length === 0) {
    const empty = document.createElement("div");
    empty.className = "memory-empty";
    empty.textContent = "No project skills in .spinui/skills/ yet. Click “New project skill” to write a reusable playbook for this project, paste a git URL/folder above, or ask the agent to save one with project_brain.";
    card.appendChild(empty);
  } else {
    const list = document.createElement("div");
    list.className = "brain-skill-list";
    for (const sk of projectSkills) {
      list.appendChild(renderBrainSkillRow(sk, true));
    }
    card.appendChild(list);
  }

  // Optional skill preview box
  if (brainSkillPreview) {
    const preview = document.createElement("div");
    preview.className = "brain-skill-preview";
    const pBar = document.createElement("div");
    pBar.className = "brain-skill-preview-bar";
    const pTitle = document.createElement("span");
    pTitle.innerHTML = `<code>${escapeHTML(brainSkillPreview.name)}</code> <span class="brain-doc-desc">${brainSkillPreview.scope === "project" ? "Project skill" : "Global skill"}</span>`;
    const pClose = document.createElement("button");
    pClose.type = "button";
    pClose.className = "panel-icon-btn";
    pClose.title = "Close preview";
    pClose.innerHTML = `<span class="codicon codicon-close" aria-hidden="true"></span>`;
    pClose.addEventListener("click", () => {
      brainSkillPreview = null;
      renderBrain();
    });
    pBar.append(pTitle, pClose);
    preview.appendChild(pBar);

    const pBody = document.createElement("div");
    pBody.className = "brain-doc-body markdown-body";
    pBody.innerHTML = typeof renderMarkdown === "function"
      ? renderMarkdown(brainSkillPreview.body || "")
      : `<pre>${escapeHTML(brainSkillPreview.body || "")}</pre>`;
    preview.appendChild(pBody);
    card.appendChild(preview);
  }

  // Global skills reference section (read-only preview)
  if (globalSkills.length > 0) {
    const gSection = document.createElement("div");
    gSection.className = "brain-skill-global-section";
    const gTitle = document.createElement("div");
    gTitle.className = "brain-summary";
    gTitle.textContent = `Global skills also active in this project (${globalSkills.length} — manage in Settings → Skills):`;
    gSection.appendChild(gTitle);
    const gList = document.createElement("div");
    gList.className = "brain-skill-list";
    for (const sk of globalSkills) {
      gList.appendChild(renderBrainSkillRow(sk, false));
    }
    gSection.appendChild(gList);
    card.appendChild(gSection);
  }

  return card;
}

function renderBrainSkillRow(sk, isProject) {
  const row = document.createElement("div");
  row.className = "brain-skill-row" + (isProject ? " is-project" : "");

  const main = document.createElement("div");
  main.className = "brain-skill-row-main";
  const top = document.createElement("div");
  top.className = "brain-skill-row-top";
  const nameEl = document.createElement("code");
  nameEl.className = "brain-skill-row-name";
  nameEl.textContent = sk.name;
  top.appendChild(nameEl);

  const badge = document.createElement("span");
  badge.className = "brain-skill-scope-badge" + (isProject ? " is-project" : "");
  badge.textContent = isProject ? "project" : "global";
  top.appendChild(badge);

  if (Array.isArray(sk.files) && sk.files.length > 0) {
    const filesBadge = document.createElement("span");
    filesBadge.className = "brain-skill-scope-badge";
    filesBadge.textContent = `${sk.files.length} bundled ${sk.files.length === 1 ? "file" : "files"}`;
    filesBadge.title = sk.files.join(", ");
    top.appendChild(filesBadge);
  }
  main.appendChild(top);

  const desc = document.createElement("div");
  desc.className = "brain-skill-row-desc";
  desc.textContent = sk.description || "";
  main.appendChild(desc);

  if (Array.isArray(sk.triggers) && sk.triggers.length > 0) {
    const trig = document.createElement("div");
    trig.className = "brain-skill-row-triggers";
    trig.textContent = `Triggers: ${sk.triggers.join(", ")}`;
    main.appendChild(trig);
  }
  row.appendChild(main);

  const rowActions = document.createElement("div");
  rowActions.className = "brain-doc-actions";

  const viewBtn = document.createElement("button");
  viewBtn.type = "button";
  viewBtn.className = "panel-icon-btn";
  viewBtn.title = `Preview ${sk.name}`;
  viewBtn.innerHTML = `<span class="codicon codicon-eye" aria-hidden="true"></span>`;
  viewBtn.addEventListener("click", () => void openBrainSkillPreview(sk.name));
  rowActions.appendChild(viewBtn);

  if (isProject) {
    const editBtn = document.createElement("button");
    editBtn.type = "button";
    editBtn.className = "panel-icon-btn";
    editBtn.title = `Edit ${sk.name}`;
    editBtn.innerHTML = `<span class="codicon codicon-edit" aria-hidden="true"></span>`;
    editBtn.addEventListener("click", () => void openBrainSkillEditor(sk.name));
    rowActions.appendChild(editBtn);

    const delBtn = document.createElement("button");
    delBtn.type = "button";
    delBtn.className = "panel-icon-btn";
    delBtn.title = `Delete .spinui/skills/${sk.name}`;
    delBtn.innerHTML = `<span class="codicon codicon-trash" aria-hidden="true"></span>`;
    delBtn.addEventListener("click", async () => {
      const ok = await showConfirmDialog({
        title: `Delete project skill "${sk.name}"?`,
        lines: [`.spinui/skills/${sk.name}/ will be removed from this project.`],
        confirmLabel: "Delete",
      });
      if (!ok) return;
      try {
        await brainSkillsRequest("DELETE", { name: sk.name });
        if (brainSkillPreview?.name === sk.name) brainSkillPreview = null;
        showToast(`Deleted .spinui/skills/${sk.name}`, "success");
        await refreshBrain();
        renderBrain();
      } catch (err) {
        showToast(err.message || "Could not delete project skill", "error");
      }
    });
    rowActions.appendChild(delBtn);
  }
  row.appendChild(rowActions);
  return row;
}

// ── Memory ───────────────────────────────────────────────────────────────────
// What the agent wrote with the `remember` tool and reads back with `recall`.
// It lives in <project>/.spinui/memory.json and steers later turns, so it needs
// to be reviewable — a wrong "lesson" otherwise keeps misleading the agent with
// no way to see why.

let projectMemory = [];
let memoryRefreshTimer = null;

/** Coalesce remember/build-command writes so the badge updates without opening the tab. */
function scheduleMemoryPanelRefresh() {
  if (memoryRefreshTimer) return;
  memoryRefreshTimer = setTimeout(() => {
    memoryRefreshTimer = null;
    void refreshMemory();
  }, 200);
}

async function refreshMemory() {
  if (!currentProject) {
    projectMemory = [];
    updateMemoryBadge();
    if (activePanelTab === "memory") renderMemory();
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
  if (activePanelTab === "memory") renderMemory();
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
  await refreshMemory();
  return true;
}

async function updateMemoryLesson(id, patch) {
  try {
    await memoryRequest("PATCH", { id, ...patch });
  } catch (err) {
    showToast(err.message || "Could not update the memory", "error");
    return false;
  }
  await refreshMemory();
  return true;
}

/** Runs a remembered command in the Terminal tab, in the folder it ran in. */
async function runMemoryCommand(lesson) {
  await runCommandInTerminal(lesson.command || "", { cwd: lesson.cwd || "" });
}

/**
 * Bring the Terminal view to the front, then type a command into the active
 * terminal and press Enter, as the user would. Used by the Memory panel and
 * by the Run button on chat shell blocks. With no cwd the terminal stays
 * where it is.
 */
async function runCommandInTerminal(command, { cwd } = {}) {
  openTerminalView();
  const term = getActiveTerminal();
  if (!term) return;
  if (term.busy) {
    showToast("A command is already running in the terminal", "error");
    return;
  }
  if (cwd !== undefined) term.cwd = cwd;
  renderActiveTerminal();
  const inputEl = els.terminalContainerView?.querySelector(".terminal-input");
  if (!inputEl) return;
  inputEl.value = command;
  syncTerminalInputHighlight(inputEl);
  await onTerminalInputKeydown({ key: "Enter", ctrlKey: false, preventDefault() {} }, term, inputEl);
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

  if (memoryAdding) view.appendChild(memoryEditor("", "Save note", (text) => addMemoryNote(text), () => {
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
      noteSection.appendChild(memoryEditor(lesson.text || "", "Save", (text) => updateMemoryLesson(lesson.id, { text }).then((ok) => {
        if (ok) memoryEditingId = null;
        return ok;
      }), () => {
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
  host.querySelector(".memory-editor textarea")?.focus();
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

/** An inline editor for a note: Enter saves (Shift+Enter for a new line), Esc cancels. */
function memoryEditor(value, saveLabel, onSave, onCancel, placeholder = "") {
  const box = document.createElement("div");
  box.className = "memory-editor";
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

// ── Usage ────────────────────────────────────────────────────────────────────
// The cost meter has always recorded tokens, spend and latency per model; this
// is where it finally becomes visible, alongside the SPINUI_BUDGET_USD cap.

let usageSnapshot = null;
let usageRefreshTimer = null;

/** Coalesce the burst of usage events a single turn produces into one fetch. */
function scheduleUsagePanelRefresh() {
  if (usageRefreshTimer) return;
  usageRefreshTimer = setTimeout(() => {
    usageRefreshTimer = null;
    void refreshUsage();
  }, 400);
}

async function refreshUsage() {
  try {
    const res = await fetch("/api/usage", { cache: "no-store" });
    if (res.ok) usageSnapshot = await res.json();
  } catch {
    /* keep the last snapshot when the fetch fails */
  }
  if (activePanelTab === "usage") renderUsage();
}

function renderUsage() {
  const host = els.usageBody;
  if (!host) return;

  const snap = usageSnapshot;
  if (!snap || !Array.isArray(snap.models) || snap.models.length === 0) {
    host.innerHTML = `<div class="panel-empty">No model calls yet this session. Token counts, cost and latency show up here as the agent runs.</div>`;
    return;
  }

  const budgetRow = snap.budgetUSD
    ? `<div class="usage-budget${snap.exceeded ? " exceeded" : ""}">
         <span class="codicon codicon-${snap.exceeded ? "warning" : "credit-card"}" aria-hidden="true"></span>
         <span>${escapeHTML(formatCostUSD(snap.totalCostUSD))} of ${escapeHTML(
        formatCostUSD(snap.budgetUSD)
      )} budget${snap.exceeded ? " — exceeded, routing to cheaper models" : ""}</span>
       </div>`
    : `<div class="usage-budget subtle">
         <span class="codicon codicon-info" aria-hidden="true"></span>
         <span>No spend budget set. Add <code>SPINUI_BUDGET_USD</code> to .env to cap it.</span>
       </div>`;

  host.innerHTML = `
    <div class="usage-summary">
      <div class="usage-stat">
        <span class="usage-stat-value">${escapeHTML(formatTokenCount(snap.totalTokens))}</span>
        <span class="usage-stat-label">tokens</span>
      </div>
      <div class="usage-stat">
        <span class="usage-stat-value">${escapeHTML(formatCostUSD(snap.totalCostUSD))}</span>
        <span class="usage-stat-label">estimated cost</span>
      </div>
    </div>
    ${budgetRow}
    <table class="usage-table">
      <thead>
        <tr><th>Model</th><th>Requests</th><th>In</th><th>Out</th><th>Cost</th><th>Avg latency</th></tr>
      </thead>
      <tbody></tbody>
    </table>
    <p class="usage-note">Cost is estimated from the built-in price catalog, not billed amounts. Totals reset when SpinUI restarts.</p>
  `;

  const body = host.querySelector("tbody");
  for (const m of snap.models) {
    const row = document.createElement("tr");
    row.innerHTML = `
      <td><span class="usage-provider">${escapeHTML(m.provider || "")}</span> ${escapeHTML(m.model || "")}</td>
      <td>${escapeHTML(String(m.requests || 0))}</td>
      <td>${escapeHTML(formatTokenCount(m.promptTokens))}</td>
      <td>${escapeHTML(formatTokenCount(m.completionTokens))}</td>
      <td>${escapeHTML(formatCostUSD(m.costUSD))}</td>
      <td>${m.avgLatencyMs ? escapeHTML(`${(m.avgLatencyMs / 1000).toFixed(1)}s`) : "—"}</td>
    `;
    body.appendChild(row);
  }
}

/** Wipe the active terminal's scrollback, keeping its welcome line. */
function clearActiveTerminal() {
  const term = getActiveTerminal();
  if (!term) return;
  term.log = term.log.filter((line) => line.type === "welcome");
  renderActiveTerminal();
}

/** Close the active terminal (panel "kill" action). */
function killActiveTerminal() {
  const col = getTerminalCollection();
  if (!col || col.activeIndex < 0) return;
  void closeTerminal(col.activeIndex);
}

function initPanel() {
  if (!els.terminalContainerView) return;

  // Tag each pane so setPanelTab can toggle them by name.
  const paneIds = {
    problems: "panelProblems",
    output: "panelOutput",
    debug: "panelDebug",
    terminal: "panelTerminal",
    ports: "panelPorts",
    brain: "panelBrain",
    memory: "panelMemory",
    usage: "panelUsage",
  };
  for (const [name, id] of Object.entries(paneIds)) {
    document.getElementById(id)?.setAttribute("data-panel", name);
  }

  els.panelTabs?.querySelectorAll(".panel-tab").forEach((tab) => {
    tab.addEventListener("click", () => setPanelTab(tab.dataset.panel));
  });

  els.problemsFilter?.addEventListener("input", () => {
    problemsFilterText = els.problemsFilter.value;
    renderProblems();
  });
  els.problemsFilterMenuButton?.addEventListener("click", (event) => {
    event.stopPropagation();
    toggleProblemsFilterMenu();
  });
  // Clicking anywhere else, or Escape, dismisses the menu.
  document.addEventListener("click", (event) => {
    if (!els.problemsFilterMenu || els.problemsFilterMenu.classList.contains("hidden")) return;
    if (event.target.closest?.(".filter-field")) return;
    toggleProblemsFilterMenu(false);
  });
  els.problemsFilterMenu?.addEventListener("keydown", (event) => {
    if (event.key === "Escape") toggleProblemsFilterMenu(false);
  });
  renderProblemsFilterMenu();

  els.outputChannelSelect?.addEventListener("change", () => {
    activeOutputChannel = els.outputChannelSelect.value;
    renderOutputLog();
  });

  els.debugInput?.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      evaluateDebugExpression(els.debugInput.value);
      els.debugInput.value = "";
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      if (debugHistoryIndex > 0) {
        debugHistoryIndex--;
        els.debugInput.value = debugHistory[debugHistoryIndex] || "";
      }
    } else if (event.key === "ArrowDown") {
      event.preventDefault();
      if (debugHistoryIndex < debugHistory.length - 1) {
        debugHistoryIndex++;
        els.debugInput.value = debugHistory[debugHistoryIndex] || "";
      } else {
        debugHistoryIndex = debugHistory.length;
        els.debugInput.value = "";
      }
    }
  });

  els.previewFrame?.addEventListener("load", onPreviewFrameLoad);

  renderOutputChannelSelect();
  setPanelTab("terminal");
  updateProblemsBadge();
  void refreshBrain();
  void refreshMemory();
  void refreshUsage();

  if (panelPollTimer) clearInterval(panelPollTimer);
  panelPollTimer = setInterval(() => void refreshPanelData(), 2000);
}

// The panel module is declared at the bottom of this file, so it is initialised
// here rather than from init() ... init() runs before these bindings exist.
initPanel();
