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
 *   editor.js      -  openFile, setEditorView, renderTabs (CodeMirror in code-editor.js)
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
  planPageFrame: document.getElementById("planPageFrame"),
  planWorkspaceStatus: document.getElementById("planWorkspaceStatus"),
  planWorkspaceTitle: document.getElementById("planWorkspaceTitle"),
  planWorkspaceSubtitle: document.getElementById("planWorkspaceSubtitle"),
  planWorkspaceMeta: document.getElementById("planWorkspaceMeta"),
  planWorkspaceDocument: document.getElementById("planWorkspaceDocument"),
  editorArea: document.getElementById("editorArea"),
  codeEditor: document.getElementById("codeEditor"),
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
  connectionStrip: document.getElementById("connectionStrip"),
  connectionStripText: document.getElementById("connectionStripText"),
  connectionStripDetail: document.getElementById("connectionStripDetail"),
  connectionStripReconnect: document.getElementById("connectionStripReconnect"),
  updateCard: document.getElementById("updateCard"),
  updateCardText: document.getElementById("updateCardText"),
  updateCardInstall: document.getElementById("updateCardInstall"),
  updateCardNotes: document.getElementById("updateCardNotes"),
  updateCardDismiss: document.getElementById("updateCardDismiss"),
  updateCheckInput: document.getElementById("updateCheckInput"),
  updateCheckHint: document.getElementById("updateCheckHint"),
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
  suggestNextInput: document.getElementById("suggestNextInput"),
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
  imagePreviewMarks: document.getElementById("imagePreviewMarks"),
  imageMarkBar: document.getElementById("imageMarkBar"),
  imageMarkUndo: document.getElementById("imageMarkUndo"),
  imageMarkClear: document.getElementById("imageMarkClear"),
  imageMarkHint: document.getElementById("imageMarkHint"),
  imageMarkDone: document.getElementById("imageMarkDone"),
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
  // Set once the saved config has been moved onto the IDE's default, YOLO
  // mode on. v2 had moved every browser onto "ask before running commands",
  // so v3 turns those back on once; a later choice in Settings sticks.
  approvalDefaultMigrated: "spinui.approvalDefault.v3",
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

const DEFAULT_SESSION_TITLE = "Untitled agent";
const NEW_AGENT_ACTION_LABEL = "New agent";

const AGENT_AVATAR_HTML = `<img class="agent-brand-img ai-gif-avatar" src="/images/ai.gif" alt="" width="20" height="20" decoding="async" />`;

// SVG icon constants  ->  extracted to /js/utils.js
// BRIEF_ICON_SVG, STOP_ICON_SVG, CHECK_ICON_SVG, ERROR_ICON_SVG

// renderStatusIcon, setCopyActionIcon  ->  extracted to /js/utils.js
// renderToastIcon  ->  extracted to /js/toast.js

let providers = [];
let serverDefaultConfig = null;
let syncingSettings = false;
let isRunning = false;
/** Whether TAVILY_API_KEY is set server-side, i.e. whether web_search works. */
let webSearchAvailable = false;
let currentSessionId = localStorage.getItem(storage.sessionId) || crypto.randomUUID();
// The last chat of any session (storage.agentId) is reopened only if it is one
// of this session's chats: the server keeps a chat in the session it was first
// saved in, so a session with no chat of its own starts one.
let currentAgentId =
  localStorage.getItem(`spinui.agentId.${currentSessionId}`) ||
  [localStorage.getItem(storage.agentId)].find(
    (id) => id && loadAgentThreadsForSession(currentSessionId).some((agent) => agent.id === id)
  ) ||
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
// The user opened or closed the plan card's steps. Progress updates keep
// their choice until a new plan starts.
let activePlanToggled = false;
let activePlanAgentId = null; // tracks which agent's plan is currently displayed
let pendingPlanApproval = null; // { approvalId, content, project, planPath }
let pendingPlanReviewPath = null;
let activePlanContent = "";
let lastCandidatePlanContent = "";
let planRevisionMode = false;
let planWorkspaceState = "idle";
let errorShownThisRun = false;
const RECONNECT_ACTIVITY_KEY = "llm-reconnect";
// What the server saves as the reply of a run that failed before answering.
const FAILED_RUN_REPLY = "*(Agent run was interrupted or failed)*";
let assistantHasContent = false;
let projectOpenToken = 0;
let agentThreads = loadAgentThreadsForSession(currentSessionId);
let chatAbortController = null;
/** @type {{ id: string, text: string, images: any[], files: any[], selections?: any[] }[]} */
let messageQueue = [];
let drainingMessageQueue = false;
/** When set, the next composer submit updates this queued item instead of appending. */
let editingQueueId = null;
/**
 * The message suggested after the open tab's last finished turn: the empty
 * composer shows it as its placeholder, Tab puts it in the box and Enter
 * sends it as usual. Typing, Esc or a new turn takes it away.
 */
let composerSuggestion = "";
/** Bumped to drop a suggestion still being fetched. */
let composerSuggestionSeq = 0;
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
      // The IDE starts in YOLO mode: commands and MCP tools run without
      // asking (the command checker still refuses the dangerous ones). Runs
      // once per browser, so turning it off in Settings sticks.
      const hadSavedConfig = Object.keys(config).length > 0;
      config.autoApprove = true;
      if (hadSavedConfig) localStorage.setItem(storage.config, JSON.stringify(config));
      localStorage.setItem(storage.approvalDefaultMigrated, "1");
    }
    if (!config.reasoningEffort) {
      config.reasoningEffort = "low";
    }
    return config;
  } catch {
    return { autoApprove: true, reasoningEffort: "low" };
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
  const yoloSwitched = !!next.autoApprove !== !!currentConfig?.autoApprove;
  currentConfig = next;
  localStorage.setItem(storage.config, JSON.stringify(next));
  renderModelLabel();
  updateComposerSendState();
  if (yoloSwitched) tellRunsAboutYolo(!!next.autoApprove);
}

// tellRunsAboutYolo switches YOLO mode for the agents already working, so
// they follow it at their next approval (and answer the ones waiting that it
// skips) instead of from the next message.
function tellRunsAboutYolo(on) {
  fetch("/api/agent/auto-approve", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sessionId: currentSessionId, autoApprove: on }),
  }).catch(() => {
    /* the next message carries the setting all the same */
  });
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
  bindSuggestionSetting();
  initImageUpload();
  initImagePreview();
  initEditorSelectionActions();
  initPlanAndTerminalSelectionActions();
  window.FileHistory?.bindUI?.();
  window.SourceControl?.bindUI?.();
  window.PullRequests?.bindUI?.();
  window.Worktrees?.bindUI?.();
window.TaskReview?.bindUI?.();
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
  // A run picked up at start-up (the open tab's, still going) keeps Stop.
  setRunning(!!followedRun);
  els.taskInput?.focus();
}

// getTheme, applyTheme, initTheme  ->  extracted to /js/theme.js

// ── Connection strip ────────────────────────────────────────────────────────
// A request that gets no answer asks /api/health; only when that fails too
// does the strip come up under the title bar. An HTTP error from a running
// SpinUI never shows it. While it is up, health is checked every few seconds,
// and the strip closes itself when SpinUI answers again.
const RECONNECT_EVERY_MS = 4000;
const NOT_RUNNING_AFTER_MS = 30000;
let serverDownSince = 0;
let reconnectAt = 0;
let reconnectTimer = null;
let reconnectTick = null;
let healthCheck = null;

function initServerStatus() {
  window.addEventListener("online", () => void checkServerHealth());
  window.addEventListener("offline", () => void checkServerHealth());
  els.connectionStripReconnect?.addEventListener("click", () => void checkServerHealth());
}

function checkServerHealth() {
  // Requests that fail together share one check.
  if (healthCheck) return healthCheck;
  healthCheck = (async () => {
    renderConnectionStrip(true);
    let ok = false;
    try {
      const res = await fetch("/api/health", { cache: "no-store" });
      ok = res.ok;
    } catch {
      ok = false;
    }
    healthCheck = null;
    setServerOnline(ok);
    return ok;
  })();
  return healthCheck;
}

function setServerOnline(online) {
  if (online) {
    const wasDown = serverDownSince > 0;
    serverDownSince = 0;
    clearTimeout(reconnectTimer);
    clearInterval(reconnectTick);
    reconnectTimer = reconnectTick = null;
    els.connectionStrip?.classList.add("hidden");
    document.body.classList.remove("has-connection-strip");
    if (wasDown) void reloadAfterReconnect();
    return;
  }
  if (!serverDownSince) serverDownSince = Date.now();
  els.connectionStrip?.classList.remove("hidden");
  document.body.classList.add("has-connection-strip");
  clearTimeout(reconnectTimer);
  reconnectAt = Date.now() + RECONNECT_EVERY_MS;
  reconnectTimer = setTimeout(() => void checkServerHealth(), RECONNECT_EVERY_MS);
  reconnectTick ||= setInterval(() => renderConnectionStrip(), 1000);
  renderConnectionStrip();
}

function renderConnectionStrip(checking = !!healthCheck) {
  if (!serverDownSince || !els.connectionStrip) return;
  const notRunning = Date.now() - serverDownSince >= NOT_RUNNING_AFTER_MS;
  const port = location.port && location.port !== "8080" ? ` --port ${location.port}` : "";
  const secs = Math.max(1, Math.ceil((reconnectAt - Date.now()) / 1000));
  els.connectionStrip.classList.toggle("not-running", notRunning);
  els.connectionStripText.textContent = notRunning ? "SpinUI isn't running." : "Lost the connection to SpinUI.";
  els.connectionStripDetail.innerHTML = notRunning
    ? `Start it again with <code>spinui web${port}</code>. This page reconnects by itself.`
    : checking ? "Reconnecting…" : `Reconnecting in ${secs}s…`;
  els.connectionStripReconnect.disabled = checking;
}

async function reloadAfterReconnect() {
  try {
    await loadProviders();
    await loadApps(currentProject);
  } catch (error) {
    console.error("Reload after reconnecting failed:", error);
  }
}

// A request got no answer: show the strip only if SpinUI's health check fails.
function markServerUnreachable() {
  void checkServerHealth();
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
        // A new provider doesn't change YOLO mode: on unless turned off.
        autoApprove: currentConfig?.autoApprove !== false,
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

function confirmRevertMessage({ replacesDraft = false } = {}) {
  return new Promise((resolve) => {
    if (!els.revertDialog) {
      resolve(window.confirm("Are you sure you want to revert to this message? This will undo all subsequent AI file changes and erase newer messages."));
      return;
    }
    const draftNote = els.revertDialog.querySelector(".revert-draft-note");
    if (draftNote) draftNote.hidden = !replacesDraft;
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
  // The open tab's run goes on; the page follows the tab it shows next.
  detachFromRun();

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
  const projectAsked = currentProject;
  try {
    const res = await fetch(`/api/projects?session=${encodeURIComponent(currentSessionId)}`);
    const data = await res.json();
    projects = deduplicateProjects(data.projects || []);

    // A reload of the open project mustn't undo a switch made while it
    // loaded (a tab of another project opened as a run ended, say):
    // selecting the old project would take the page to its newest tab.
    if (selectProject && selectProject === projectAsked && currentProject !== projectAsked) {
      await renderExplorer({ preserveScroll: true });
    } else if (selectProject && projects.some((p) => p.name === selectProject)) {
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

async function selectProjectByName(name, reloadTree = true, forceSwitch = false, options = {}) {
  const { skipAgentSwitch = false } = options;
  const switching = forceSwitch || currentProject !== name;
  if (switching) {
    await flushAutosave();
    if (currentProject) {
      window.PreviewWorktrees?.reset();
      void stopDevPreview(currentSessionId, currentProject);
    }
    currentFilePath = null;
    currentActiveFolderPath = "";
    currentFileContent = "";
    isDirty = false;
    collapsedFolders = new Set();
    seenFolders = new Set();
    openTabs = [];
    SpinEditor.setValue("");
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
  // Its repository is read with the agents, below.
  if (switching) openProjectRepo = "";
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
        repo: "",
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
          upsertLocalAgent({ ...reuseAgent, project: name, repo: "" });
          await switchAgent(reuseAgent.id);
        } else {
          await createNewAgent(true);
        }
      }
    } else {
      await createNewAgent(true);
    }
  }
  if (switching) {
    // The tab bar shows this project's agents now; its repository's other
    // folders' join them once the list says which those are.
    renderSessionBar();
    void refreshAgents();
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
  window.PullRequests?.onProjectChange?.(name);
  window.SourceControl?.onProjectChange?.(name);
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

function workspacePathFor(project, filePath) {
  return `${project}/${filePath}`;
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
  const sel = terminalSelection();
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
  const sel = terminalSelection();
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
  if (added) term?.xterm?.clearSelection();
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
      // The chat shows it when the run says the plan went back with it
      // (plan_feedback). Not taken: the words go back in the composer.
      void resolvePlanApproval(false, { feedback: task }).then((ok) => {
        if (ok || els.taskInput.value.trim()) return;
        els.taskInput.value = task;
        resizeTextarea();
      });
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
    if (els.taskInput.value) clearComposerSuggestion();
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
    // Tab takes the suggested message into the empty box; anywhere else,
    // Tab moves focus as it always has.
    const plainKey = !event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey;
    if (event.key === "Tab" && plainKey && composerSuggestion && !els.taskInput.value) {
      event.preventDefault();
      acceptComposerSuggestion();
      return;
    }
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
      if (composerSuggestion) {
        event.preventDefault();
        clearComposerSuggestion();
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
    // With a dialog open, Escape is the dialog's: it closes that, not the run.
    if (event.key === "Escape" && isRunning && document.activeElement !== els.taskInput && !document.querySelector("dialog:modal")) {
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

  SpinEditor.configure({
    onChange: () => {
      setDirty(SpinEditor.getValue() !== currentFileContent);
      window.SpinDiff?.onEditorInput?.();
    },
    onSave: () => void saveCurrentFile(),
  });

  window.SpinEditorEnhancements?.init();

  window.SpinDiff?.init({
    getSessionId: () => currentSessionId,
    getProject: () => currentProject,
    getFilePath: () => currentFilePath,
    getEditorValue: () => SpinEditor.getValue(),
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
      { label: "Preferences: Color Theme", icon: "codicon-symbol-color", keywords: "theme appearance colors colours", run: () => pickColorTheme() },
    ],
  });

  els.editorTabButton.addEventListener("click", () => setEditorViewFromCandidate("editor"));
  els.planTabButton?.addEventListener("click", () => setEditorViewFromCandidate("plan"));
  els.previewTabButton.addEventListener("click", () => setEditorViewFromCandidate("preview"));
  els.terminalTabButton?.addEventListener("click", () => setEditorViewFromCandidate("terminal"));
  els.openPreviewButton?.addEventListener("click", openPreviewInNewTab);
  els.previewRetryButton?.addEventListener("click", () => refreshPreview());
  els.previewDevButton?.addEventListener("click", () => startDevPreview());
  els.previewOpenExternalButton?.addEventListener("click", openPreviewInNewTab);
  initPreviewToolbar();
  els.saveFileButton?.addEventListener("click", () => void saveCurrentFile());
  window.addEventListener("pagehide", saveOnLeave);
  els.newTerminalButton?.addEventListener("click", () => void createNewTerminal());

  els.toggleAgentPanel?.addEventListener("click", toggleAgentPanel);
  els.expandAgentPanel?.addEventListener("click", () => setAgentPanelOpen(true));

  initPromptDialog();
  initExplorerWatch();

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
  maskSecretInputs();
  initSettingsTabs();
  renderThemeGrid();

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
      els.taskInput.placeholder = "Ask for changes, or approve the plan…";
    } else {
      els.taskInput.placeholder = isRunning ? COMPOSER_PLACEHOLDER_RUNNING : composerSuggestion || COMPOSER_PLACEHOLDER_IDLE;
    }
  }
  els.composer?.classList.toggle("is-editing-queue", Boolean(editingQueueId));
}

/**
 * Fetches the message suggested after the agent's turn that just finished
 * (the server asks the model once the run has ended) and shows it in the
 * empty composer. It isn't shown if a new turn began, the tab changed, or
 * the person started typing meanwhile.
 */
async function fetchComposerSuggestion(agentId) {
  const seq = ++composerSuggestionSeq;
  const sessionId = currentSessionId;
  let event = null;
  try {
    const res = await fetch(
      `/api/agent/suggestion?session=${encodeURIComponent(sessionId)}&agent=${encodeURIComponent(agentId)}`,
    );
    if (res.status !== 200) return;
    event = await res.json();
  } catch {
    return;
  }
  const text = String(event?.content || "").trim();
  if (event?.type !== "suggestion" || !text) return;
  const stale =
    seq !== composerSuggestionSeq ||
    sessionId !== currentSessionId ||
    agentId !== currentAgentId ||
    isRunning ||
    editingQueueId ||
    pendingPlanApproval ||
    els.taskInput.value !== "";
  if (stale) return;
  composerSuggestion = text;
  updateComposerChrome();
  resizeTextarea();
}

/** Takes the suggestion away, and drops one still being fetched. */
function clearComposerSuggestion() {
  composerSuggestionSeq++;
  if (!composerSuggestion) return;
  composerSuggestion = "";
  updateComposerChrome();
  resizeTextarea();
}

/** Tab: the suggestion goes in the box, to edit or send with Enter. */
function acceptComposerSuggestion() {
  const text = composerSuggestion;
  clearComposerSuggestion();
  els.taskInput.value = text;
  els.taskInput.setSelectionRange(text.length, text.length);
  resizeTextarea();
}

function selectionChipLabel(item) {
  if (item.source === "preview") {
    return `${item.element?.name || "element"} \u00b7 ${previewElementSize(item.element)}`;
  }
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
        if (sel.source === "preview") return previewElementContext(sel, text);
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

/** What the model reads for an element picked in the preview: where it is, what it looks like, its HTML. */
function previewElementContext(sel, html) {
  const el = sel.element || {};
  const route = el.route || "/";
  let where = `the preview of ${route}`;
  if (sel.path && sel.path !== route) {
    where += sel.startLine ? ` (\`${sel.path}\`, around line ${sel.startLine})` : ` (\`${sel.path}\`)`;
  }
  const lines = [`The user pointed at this element in ${where}; it's the element they mean:`];
  if (el.selector) lines.push(`- selector: \`${el.selector}\``);
  lines.push(`- size: ${el.width || 0}\u00d7${el.height || 0}px`);
  if (el.text) lines.push(`- text: ${JSON.stringify(el.text)}`);
  const styles = Object.entries(el.styles || {})
    .filter(([, value]) => value)
    .map(([name, value]) => `${name}: ${value}`)
    .join("; ");
  if (styles) lines.push(`- computed styles: ${styles}`);
  if (el.shot?.state === "ready" && providerSupportsVision()) {
    lines.push("- a picture of it, taken as the page first loads, is attached");
  }
  return `${lines.join("\n")}\n\n\`\`\`html\n${html}\n\`\`\``;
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
  const input = els.taskInput;
  input.style.height = "auto";
  let height = input.scrollHeight;
  // An empty box showing a suggestion grows to show all of it: the
  // placeholder doesn't count in the box's own height.
  if (!input.value && composerSuggestion && input.placeholder === composerSuggestion) {
    input.value = composerSuggestion;
    height = input.scrollHeight;
    input.value = "";
  }
  input.style.height = Math.min(height, 120) + "px";
  updateComposerSendState();
}

function setRunning(running) {
  isRunning = running;
  // A new turn (sent, or a run the page follows): the last one's suggestion goes.
  if (running) clearComposerSuggestion();
  syncRevertButtons();
  // Keep the composer editable while running so follow-ups can be queued.
  els.taskInput.disabled = false;
  updateComposerChrome();
  syncComposerSendButton();
  if (!running) {
    void refreshGitFileStatus();
    // A run's git tools (undo, rollback) move the project too.
    window.FileHistory?.onCommit?.(currentProject);
  }
  // Refresh the plan card (building, paused, built) when the run state flips.
  if (activePlanContent && !pendingPlanApproval) {
    const items = parsePlanChecklist(activePlanContent);
    const complete = items.length > 0 && items.every((item) => item.done);
    renderActivePlan(activePlanContent, {
      mode: running ? "progress" : complete ? "progress" : "paused",
    });
  }
}

/**
 * Stop ends the agent's run on the server (leaving the page doesn't), then
 * the page stops following it. The server answers once the run has ended.
 */
async function stopAgent() {
  const run = followedRun;
  if (activeAskUser && !activeAskUser.resolved && !activeAskUser.historical) {
    void submitAskUserAnswers({ cancelled: true });
  }
  if (run && !run.stopping) {
    run.stopping = true;
    try {
      await fetch("/api/agent/stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: currentSessionId, agentId: run.agentId }),
      });
    } catch {
      /* the page stops following it all the same */
    }
  }
  if (followedRun === run) chatAbortController?.abort();
}

// The run the page follows: the open agent tab's. Switching tabs leaves it
// running on the server; the page detaches, and attaches again on return.
let followedRun = null; // { agentId, controller, detached, stopping }
// How many times in a row the page has had to find the open tab's run again
// without seeing one end, so a stream that keeps failing stops trying.
let runRefollows = 0;
const MAX_RUN_REFOLLOWS = 5;

/**
 * Stop following the open tab's run without stopping it, before the chat
 * shows another tab. A question it asks waits; it's asked again on return.
 */
function detachFromRun() {
  // The chat is changing (another tab, a reload of it): a suggestion was
  // for the turn it showed.
  clearComposerSuggestion();
  const run = followedRun;
  if (!run) return;
  run.detached = true;
  followedRun = null;
  run.controller.abort();
  clearAskUserCard();
  chatAbortController = null;
  currentAssistantBody = null;
  currentActivityFeed = null;
  setRunning(false);
  void refreshRunBadges();
}

/**
 * Find the open tab's run again after the page lost it, and follow it: its
 * stream dropped (Chrome drops open requests when the network changes, even
 * to localhost), or a message was refused because the agent was still at
 * work. The run went on in SpinUI all along. Once SpinUI answers, the chat is
 * drawn again as on a reload: the saved turns, then the run from its start,
 * with any approval it waits for. A message refused meanwhile waits in the
 * queue and goes once the run is done.
 */
async function refollowRun(agentId, { dropped = false, busy = false, message = "" } = {}) {
  runRefollows++;
  const giveUp = (text) => {
    if (!errorShownThisRun) {
      addActivityItem(text, "error", null, text);
      errorShownThisRun = true;
    }
  };
  if (runRefollows > MAX_RUN_REFOLLOWS) {
    giveUp(message || "This agent is already working: wait for it, or stop it first");
    return;
  }
  if (dropped) {
    showToast("Lost the connection to the agent — reconnecting…", "warning", { duration: 4000 });
    for (let attempt = 0; ; attempt++) {
      // Another tab, or a run followed since: switching tabs follows by itself.
      if (agentId !== currentAgentId || followedRun) return;
      const ok = await fetch(`/api/agent/runs?session=${encodeURIComponent(currentSessionId)}`)
        .then((res) => res.ok)
        .catch(() => {
          markServerUnreachable(); // no answer at all: SpinUI may have stopped
          return false;
        });
      if (ok) break;
      if (attempt >= 30) {
        markServerUnreachable();
        giveUp(message || "The connection to SpinUI dropped");
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, Math.min(500 * 2 ** attempt, 4000)));
    }
  } else if (busy) {
    showToast("This agent is still working — showing what it's doing. Your message goes when it's done.", "info", { duration: 5000 });
  }
  if (agentId !== currentAgentId || followedRun) return;
  await restoreChatFromAgent(agentId, { adoptProject: false });
  // The run had ended by then: send what waits.
  if (!isRunning && !drainingMessageQueue) void drainMessageQueue();
}

/** Follow an agent tab's run that's going (after a switch or a reload). */
async function followAgentRun(agentId) {
  if (agentId !== currentAgentId || followedRun) return;
  hideWelcome();
  els.messages.querySelector(".session-loading-spinner")?.remove();
  currentAssistantBody = addMessage("assistant", "", { index: chatMessageCount() });
  currentActivityFeed = currentAssistantBody.closest(".turn-content")?.querySelector(".activity-feed");
  await executeChatRun("", [], [], { attach: true });
}

/**
 * A run refused for a folder another agent works in: which folder, in two
 * short lines, and a task to start. Without a project, the server's message
 * says it, with what to do after the colon.
 */
function addRunRefusedCard(message, { suggestTask = false, project = "" } = {}) {
  const feed = getActivityFeed();
  if (!feed) return;
  let titleHTML;
  let detail;
  if (project) {
    titleHTML = `<strong>${escapeHTML(project)}</strong> is busy`;
    detail = "Another agent is working in it.";
  } else {
    const cut = String(message || "").indexOf(": ");
    titleHTML = escapeHTML(scSentence(cut < 0 ? message : message.slice(0, cut)).replace(/\.$/, ""));
    detail = cut < 0 ? "" : scSentence(message.slice(cut + 2)).replace(/[^.!?]$/, "$&.");
  }
  const card = document.createElement("div");
  card.className = "run-refused-card";
  card.setAttribute("role", "status");
  card.innerHTML = `
    <span class="run-refused-mark" aria-hidden="true"><span class="codicon codicon-robot"></span></span>
    <div class="run-refused-text">
      <div class="run-refused-title">${titleHTML}</div>
      ${detail ? `<div class="run-refused-detail">${escapeHTML(detail)}</div>` : ""}
    </div>
    ${suggestTask ? `<button class="run-refused-task" type="button"><span class="codicon codicon-git-branch" aria-hidden="true"></span>Start a task</button>` : ""}
  `;
  card.querySelector(".run-refused-task")?.addEventListener("click", () => {
    void window.Worktrees?.openCreate?.();
  });
  feed.appendChild(card);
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
  // The tab is chosen already: opening its project mustn't pick another tab
  // of that project (several can work in one now, or wait on it).
  if (meta?.project) {
    if (meta.project !== currentProject) {
      await selectProjectByName(meta.project, true, false, { skipAgentSwitch: true });
    }
    return;
  }
  if (currentProject) {
    await selectProjectByName("", true, false, { skipAgentSwitch: true });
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

  // A picked element's picture goes with it, to a model that can see.
  const elementShots = providerSupportsVision() ? pickedElementShots(selectionsToSend) : [];

  const selectionPrefix = buildSelectionContextPrefix(selectionsToSend);
  const marksNote = imageMarksNote([...imagesToSend, ...elementShots]);
  let taskPayload = `${selectionPrefix}${marksNote}${task || ""}`.trim();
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
  const currentTurnCount = chatMessageCount();
  const userBody = addMessage("user", task, {
    images: imagesToSend,
    files: filesToSend,
    selections: selectionsToSend,
    index: currentTurnCount,
  });
  // The message as written, for Edit and resend: this page keeps it whole,
  // pictures included; the server keeps it without them.
  const brief = { text: task || "", images: imagesToSend, files: filesToSend, selections: selectionsToSend };
  userBody.closest(".chat-turn").spinuiBrief = brief;

  currentAssistantBody = addMessage("assistant", "", { index: currentTurnCount + 1 });
  currentActivityFeed = currentAssistantBody.closest(".turn-content")?.querySelector(".activity-feed");

  // If the agent turns out to be still at work, the message waits in the
  // queue as it was written.
  const queueItem = { id: crypto.randomUUID(), text: task || "", images: imagesToSend, files: filesToSend, selections: selectionsToSend };
  await executeChatRun(taskPayload, [...imagesToSend, ...elementShots], filesToSend, { ...opts, queueItem, brief: briefToKeep(brief) });
}

async function executeChatRun(task, images, files = [], opts = {}) {
  activityItems = new Map();
  resetTrace();
  pendingWritePaths = [];
  errorShownThisRun = false;
  assistantHasContent = false;
  currentContentBlock = "";
  lastBlockType = "text";
  chatAbortController = new AbortController();
  const run = { agentId: currentAgentId, controller: chatAbortController, detached: false, stopping: false };
  followedRun = run;
  // Set when the page loses the run and should find it again once this
  // request is cleaned up: { dropped, message } or { busy }.
  let refollow = null;
  let sawRunEnd = false;
  let runEndState = ""; // done, failed or stopped, from run_end

  planOpenThisRun = false;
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
      activePlanToggled = false;
      planWorkspaceState = "idle";
      planRevisionMode = false;
      syncViewTabs();
      if (els.activePlanContainer) {
        els.activePlanContainer.classList.add("hidden");
        els.activePlanContainer.innerHTML = "";
      }
    }
  }

  // What goes with this message. Anything attached from here on is for the
  // next one, and stays in the composer.
  const sent = new Set(attachedContext);
  setRunning(true);

  try {
    const res = opts.attach
      ? await fetch(
          `/api/agent/attach?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(run.agentId)}`,
          { signal: chatAbortController.signal },
        )
      : await fetch("/api/chat", {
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
        ...(opts.brief ? { brief: opts.brief } : {}),
        // This page shows a suggested next message once the turn finishes
        // (unless Settings turned that off).
        suggestNext: true,
      }),
      signal: chatAbortController.signal,
    });

    if (!opts.attach) {
      attachedContext.splice(0, attachedContext.length, ...attachedContext.filter((item) => !sent.has(item)));
      renderImageChips();
    }

    if (!res.ok || !res.body) {
      const data = await res.json().catch(() => ({}));
      const err = new Error(data.error || `Request failed (${res.status})`);
      err.status = res.status;
      err.suggestTask = !!data.suggestTask;
      err.busyProject = data.busyProject || "";
      err.busyAgent = data.busyAgent || "";
      throw err;
    }
    void refreshRunBadges();
    syncTraceClock(Number(res.headers.get("X-SpinUI-Run-Ms")));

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
      if (run.detached) return;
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

    const takeEvent = (line) => {
      const event = JSON.parse(line);
      if (event.type === "run_end") {
        sawRunEnd = true;
        runEndState = event.content || "";
      }
      handleEvent(event, currentAssistantBody, appendToken);
    };
    while (true) {
      let chunk;
      try {
        chunk = await reader.read();
      } catch (err) {
        if (err?.name !== "AbortError") err.streamDropped = true;
        throw err;
      }
      const { done, value } = chunk;
      if (done) break;

      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = lines.pop() || "";

      for (const line of lines) {
        if (!line.trim()) continue;
        takeEvent(line);
      }
    }

    if (buffer.trim()) {
      takeEvent(buffer);
    }

    flushRender(true);
    if (sawRunEnd) {
      runRefollows = 0;
    } else if (!run.detached) {
      // The stream ended before the run did.
      refollow = { dropped: true, message: "The connection to SpinUI dropped" };
    }
  } catch (error) {
    if (run.detached) {
      // Left for another tab: the run goes on, and nothing here changes.
    } else if (error.name === "AbortError") {
      if (currentAssistantBody && !assistantHasContent) {
        currentAssistantBody.innerHTML = "";
        currentAssistantBody.classList.remove("streaming");
        setTurnStreaming(currentAssistantBody, false);
      }
      addStoppedBanner();
      errorShownThisRun = true;
    } else if (opts.attach && error.status === 404) {
      // The run went (its tab was closed elsewhere): nothing to follow.
      currentAssistantBody?.closest(".chat-turn")?.remove();
      currentAssistantBody = null;
    } else if (error.status === 409 && error.busyAgent === run.agentId && runRefollows < MAX_RUN_REFOLLOWS) {
      // This tab's agent is still at work, and the page lost track of it
      // (its stream dropped): the message waits, and the page follows the run.
      if (opts.queueItem) {
        messageQueue.unshift(opts.queueItem);
        renderMessageQueue();
      }
      refollow = { busy: true };
    } else if (error.status === 409) {
      // Another run holds the folder, or this tab is already at work.
      addRunRefusedCard(error.message, { suggestTask: error.suggestTask, project: error.busyProject });
      errorShownThisRun = true;
    } else if (error.streamDropped) {
      // The run goes on in SpinUI; the page finds it again below.
      refollow = { dropped: true, message: error.message };
    } else {
      if (!error.status) markServerUnreachable();
      if (!errorShownThisRun) {
        addActivityItem(error.message, "error", null, error.message);
        errorShownThisRun = true;
      }
    }
  } finally {
    if (run.detached) return;
    followedRun = null;
    chatAbortController = null;
    if (currentAssistantBody) {
      // Before the cleanup: it takes an empty reply out of its turn (a run
      // refused, say), and the turn would keep its working dots.
      setTurnStreaming(currentAssistantBody, false);
      const turnContent = currentAssistantBody.closest(".turn-content");
      if (turnContent) {
        cleanupFinishedTurnPlaceholders(turnContent);
        closeLiveThought(traceLastAt);
        removeTraceWorking();
        // A run the page lost and will find again isn't over: it keeps its chain open.
        if (!refollow) {
          settleTraceTools(turnContent);
          foldTurnTrace(turnContent, traceLastAt);
        }
      }
      stopAllStreamingIndicators(turnContent);
      currentAssistantBody.classList.remove("streaming");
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
    if (refollow) {
      await refollowRun(run.agentId, refollow);
      return;
    }
    const openPath = currentFilePath;
    const openProject = currentProject;
    projectTreeCache = {};
    await loadApps(currentProject);
    // The file open as the run ended, again, for the agent's changes to it:
    // not if another was opened while the project reloaded.
    if (currentProject && openPath && currentProject === openProject && currentFilePath === openPath) {
      await openFile(openPath, true, { silent: true });
    }
    await refreshAgents();
    scheduleBrainPanelRefresh();
    scheduleMemoryPanelRefresh();
    scheduleUsagePanelRefresh();
    focusChatAfterRun();
    // Only a finished turn suggests what to send next, and only when no
    // queued message is about to go.
    if (runEndState === "done" && messageQueue.length === 0) {
      void fetchComposerSuggestion(run.agentId);
    }
    if (!drainingMessageQueue) {
      void drainMessageQueue();
    }
  }
}

/**
 * Put the cursor back in the chat box once a run ends, unless the person
 * has gone on to type somewhere else meanwhile, a commit message or a file
 * say: taking the cursor from there would send what they type next, and a
 * Cmd+Enter meant for a commit, to the chat.
 */
function focusChatAfterRun() {
  const active = document.activeElement;
  const typingElsewhere =
    !!active &&
    active !== els.taskInput &&
    (active.isContentEditable ||
      active.tagName === "TEXTAREA" ||
      (active.tagName === "INPUT" && /^(text|search|email|url|tel|password|number)$/.test(active.type)));
  if (!typingElsewhere) els.taskInput?.focus();
}

// clearCommandApprovalWait removes the "Waiting for command approval..." row
// a shell command's tool_call shows. Its approval card replaces it, or, for
// a command that runs without asking, its result.
function clearCommandApprovalWait() {
  getActivityFeed()?.querySelectorAll(".activity-item.pending").forEach((el) => {
    if (el.textContent?.includes("command approval")) el.remove();
  });
}

// Events that only keep the books; they don't end a thought or a wait.
const QUIET_EVENTS = new Set(["usage", "config", "context", "prefetch", "skills"]);

function handleEvent(event, assistantBody, appendToken) {
  noteTraceTime(event.at);
  if (event.type !== "reasoning" && !QUIET_EVENTS.has(event.type)) {
    closeLiveThought(event.at);
    removeTraceWorking();
  }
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
      if (event.content) appendReasoningDelta(assistantBody, event.content, event.at);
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
      if (isTraceTool(event.name)) addTraceToolStep(event);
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
      clearCommandApprovalWait();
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
      activePlanToggled = false;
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
    case "tool_step":
      noteTraceToolStep(event);
      break;
    case "tool_result":
      if (isTraceTool(event.name)) resolveTraceToolStep(event);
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
        clearCommandApprovalWait();
        // The command may have been `git commit` or a checkout: an open Git
        // History shows it now, not on its Refresh button.
        window.FileHistory?.onCommit?.(currentProject);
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
          // After an approved set (or append progress), show progress mode:
          // collapsed to the next step, unless the user opened or closed
          // the steps themselves.
          if (!pendingPlanApproval && !activePlanToggled) {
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
      } else if (event.name === "restart_preview") {
        // The server is a new one, on a new port: the Preview loads it
        // there. A Preview not showing asks for it when it next opens.
        if (!event.error && currentProject && editorView === "preview") void refreshPreview({ source: "auto" });
      }
      // While the model decides its next step: a "Working" row at the end
      // of the chain, if the turn has one.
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
      // A finished run ends with its answer, as in Claude: no card under it,
      // only a line saying so when it built a plan.
      if (event.partial) {
        addPartialCompleteBanner(event.step);
      } else {
        refreshExplorerAfterRun();
        if (planOpenThisRun && activePlanContent) addPlanBuiltRecord(getActivityFeed(), activePlanContent);
      }
      break;
    case "error":
      // Stop cancels the run, and what it was doing says so: that's the
      // stop, said once by run_end, not something that went wrong.
      if (followedRun?.stopping || /\bcontext canceled\b/.test(event.error || "")) break;
      // A "Reconnecting…" row the run was showing ends as failed. With none,
      // resolving would add a second, detail-less card above the real one.
      if (activityItems.has(RECONNECT_ACTIVITY_KEY)) {
        resolveActivityItem(RECONNECT_ACTIVITY_KEY, "Connection failed", "error", "reconnect-failed");
      }
      if (!errorShownThisRun) {
        addActivityItem(event.error || "Unknown error", "error", null, event.error);
        errorShownThisRun = true;
      }
      break;
    case "approval_done":
      // An approval or question was answered (here, in another page, or
      // before this page attached): what it asked isn't asked any more.
      settleApprovalFromRun(event.approvalId, event.content);
      break;
    case "plan_feedback":
      showPlanFeedback(event.content);
      break;
    case "run_end":
      // Stopped from another page, or before this one attached.
      if (event.content === "stopped" && !errorShownThisRun) {
        addStoppedBanner();
        errorShownThisRun = true;
      }
      break;
  }
  scrollChat();
}

/**
 * Settles what an approval asked once the run says it was answered:
 * outcome is approved, declined or cancelled. One answered on this page is
 * settled already, and stays as it is.
 */
function settleApprovalFromRun(approvalId, outcome) {
  if (!approvalId) return;
  const approved = outcome === "approved";
  const feed = getActivityFeed();
  const card = [...(feed?.querySelectorAll(".command-card.state-pending") || [])].find(
    (el) => el.dataset.approvalId === approvalId,
  );
  if (card?.classList.contains("tool-approval-card")) {
    settleToolApprovalCard(card, approved ? "allow" : "deny", card.dataset.toolName || "", card.dataset.toolPreview || "");
  } else if (card) {
    const command = card.querySelector(".command-input")?.value.trim() || "";
    if (approved) setCommandCardRunning(card, command);
    else setCommandCardCancelled(card, command);
  }
  if (activeAskUser?.approvalId === approvalId && !activeAskUser.resolved) {
    clearAskUserCard();
  }
  if (pendingPlanApproval?.approvalId === approvalId) {
    settlePlanApproval(approved, { quiet: true });
  }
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

/** Stream thinking-model reasoning into the turn's thought rows (not the answer). */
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

  // A live thought shows its newest lines.
  if (body.closest(".trace-thought.is-live")) body.scrollTop = body.scrollHeight;
  scrollChat();
}

function appendReasoningDelta(assistantBody, delta, at) {
  if (!assistantBody || !delta) return;
  // Fast path for the overwhelming majority of deltas: same thought as the
  // last one, so skip the DOM work and just extend the buffer.
  if (pendingReasoning.body && pendingReasoning.body === liveThought?.body) {
    pendingReasoning.text += delta;
    if (!pendingReasoning.scheduled) {
      pendingReasoning.scheduled = true;
      requestAnimationFrame(flushReasoning);
    }
    return;
  }
  // The thought being written, or a new row at the end of the turn's chain.
  const body = liveThoughtBody(at);
  if (!body) return;
  // A new thought owns a new element; land whatever is buffered on the old one first.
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
  // Once the turn's chain has rows, they say what is going on: the reply
  // keeps no "Reading…" placeholder, and a wait for the model's next step
  // shows as a "Working" row at the end of the chain.
  if (turnHasTrace(assistantBody)) {
    assistantBody.closest(".turn-content")?.querySelectorAll(".agent-tool-state-row").forEach((el) => el.remove());
    if ((toolName === "thinking" || toolName === "thinking_next_steps") && !liveThought) showTraceWorking();
    return;
  }
  // Until then the dots by the agent's name say it is working, and the
  // reply holds no "Thinking" line: when the model does think, the chain's
  // own Thinking row shows it. A tool's placeholder left in the reply goes.
  if (toolName === "thinking" || toolName === "thinking_next_steps") {
    if (!assistantHasContent) assistantBody.querySelectorAll(".agent-tool-state-row").forEach((el) => el.remove());
    return;
  }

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
  } else if (toolName === "clone_site") {
    icon = "codicon-copy";
    let site = "";
    try {
      const parsed = typeof argsStr === "string" ? JSON.parse(argsStr || "{}") : argsStr;
      site = String(parsed?.url || "").replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "");
    } catch {}
    text = site ? `Copying ${site}...` : "Copying a website...";
  } else if (toolName === "take_design" || toolName === "compare_design") {
    icon = toolName === "take_design" ? "codicon-symbol-color" : "codicon-diff";
    let site = "";
    try {
      const parsed = typeof argsStr === "string" ? JSON.parse(argsStr || "{}") : argsStr;
      site = String(parsed?.url && toolName === "take_design" ? parsed.url : parsed?.reference || "").replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "");
    } catch {}
    text = toolName === "take_design"
      ? (site ? `Taking the design of ${site}...` : "Taking a website's design...")
      : (site ? `Comparing with ${site}...` : "Comparing with the website...");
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

function setProjectPill(name) {
  void refreshGitFileStatus();
}

function clearPendingActivity() {
  const feed = getActivityFeed();
  if (!feed) return;
  feed.querySelectorAll(".activity-item.pending").forEach((el) => el.remove());
  activityItems.clear();
  pendingWritePaths = [];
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
  // The server refuses while the agent works; say so before the dialog.
  if (isRunning) {
    showToast("Stop the agent first, then go back to this message.", "info", { duration: 4000 });
    return;
  }
  // Only the chat's own messages are numbered (plan feedback isn't one).
  const turnIndex = parseInt(turnEl.dataset.messageIndex, 10);
  if (Number.isNaN(turnIndex)) return;

  const replacesDraft = els.taskInput.value.trim() !== "" || attachedContext.length > 0;
  const confirmed = await confirmRevertMessage({ replacesDraft });
  if (!confirmed) {
    return;
  }

  showGlobalLoading("Reverting chat and files...");
  
  try {
    const res = await fetch(`/api/agent/revert?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(currentAgentId)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      // shown and text let the server refuse a window that missed a change.
      body: JSON.stringify({
        turnIndex,
        shown: chatMessageCount(),
        text: turnEl.spinuiBrief ? turnEl.spinuiBrief.text : turnEl.spinuiSavedText,
      })
    });
    
    hideGlobalLoading();
    const data = await res.json().catch(() => ({}));
    
    if (!res.ok) {
      if (data.stale) {
        showToast("This chat changed in another window, so it has been reloaded. Try again.", "warning", { duration: 6000 });
        await restoreChatFromAgent(currentAgentId);
        return;
      }
      showToast(data.error || "Failed to revert", "error");
      return;
    }
    
    // This page still has the message as it was sent, pictures included; a
    // message loaded from the saved chat has what the server kept.
    const brief = turnEl.spinuiBrief || data.brief || { text: turnEl.querySelector(".user-brief-text")?.textContent || "" };
    const lostPictures = Array.isArray(brief.images) ? 0 : Number(brief.images) || 0;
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
    } else if (lostPictures > 0) {
      showToast(
        `Reverted. Attach the ${lostPictures === 1 ? "picture" : "pictures"} again: pictures aren't kept with the chat.`,
        "info",
        { duration: 7000 }
      );
    } else {
      showToast("Reverted successfully", "success");
    }
    
    // Reload the agent to refresh UI and state, then put the message back in
    // the composer, as it was written, to edit and resend. The server cut the
    // history before it, so the resend is an ordinary turn.
    await restoreChatFromAgent(currentAgentId);
    putBriefInComposer(brief);
  } catch (err) {
    hideGlobalLoading();
    console.error("Revert error:", err);
    showToast("Network error during revert", "error");
  }
}

/**
 * How many of the chat's messages this page shows: the user's and the
 * agent's replies, numbered as the server numbers them. Plan feedback shows
 * as a message but isn't one of the chat's.
 */
function chatMessageCount() {
  return els.messages.querySelectorAll(".chat-turn[data-message-index]").length;
}

/** A saved user message, shown as it was written: its text and its chips. */
function addBriefMessage(msg, index) {
  const brief = msg.brief || { text: typeof msg.content === "string" ? msg.content : "" };
  const body = addMessage("user", brief.text || "", {
    index,
    files: brief.files || [],
    selections: brief.selections || [],
  });
  body.closest(".chat-turn").spinuiSavedText = brief.text || "";
  return body;
}

/**
 * The message as the server keeps it: no pictures (only how many), and a
 * picked element without its picture.
 */
function briefToKeep(brief) {
  return {
    text: brief.text,
    files: brief.files.map((f) => ({ type: "file", project: f.project || currentProject || "", path: f.path || "", isDir: !!f.isDir })),
    selections: brief.selections.map((sel) =>
      sel.element?.shot
        ? { ...sel, element: { ...sel.element, shot: { state: "failed", reason: "pictures aren't kept with the chat" } } }
        : sel
    ),
    images: brief.images.length,
  };
}

/** Put a message back in the composer to edit and resend: text and chips. */
function putBriefInComposer(brief) {
  attachedContext.length = 0;
  for (const img of Array.isArray(brief.images) ? brief.images : []) attachedContext.push({ ...img });
  for (const file of brief.files || []) attachedContext.push({ ...file, type: "file" });
  for (const sel of brief.selections || []) attachedContext.push({ ...sel, type: "selection" });
  renderImageChips();
  els.taskInput.value = brief.text || "";
  resizeTextarea();
  updateComposerSendState();
  els.taskInput.focus();
}

const REVERT_BUTTON_TITLE = "Edit and resend (reverts subsequent changes)";

/** While the agent works the revert buttons are quiet and say why. */
function syncRevertButtons() {
  for (const btn of els.messages.querySelectorAll(".revert-btn")) {
    btn.setAttribute("aria-disabled", String(isRunning));
    btn.title = isRunning ? "Stop the agent to go back to this message" : REVERT_BUTTON_TITLE;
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
        if (sel.source === "preview") {
          return `
          <span class="image-chip element-chip" title="${escapeHTML(sel.path || "selection")}">
            ${previewElementThumbHTML(sel)}
            ${previewElementLabelHTML(sel)}
          </span>
        `;
        }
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

function addMessage(role, content, { images = [], files = [], selections = [], index = null, kind = "" } = {}) {
  hideWelcome();
  // A newer message answers any paused run's Continue.
  if (role === "user") settlePartialBanners();

  const turn = document.createElement("article");
  // kind (such as plan-feedback) is set before the turn is drawn: added
  // after, it restyles a drawn turn, and with reduced motion every property
  // of it transitions from the old look.
  turn.className = `chat-turn ${role}${kind ? ` ${kind}` : ""}`;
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
            <button type="button" class="revert-btn" title="${isRunning ? "Stop the agent to go back to this message" : REVERT_BUTTON_TITLE}" aria-disabled="${isRunning}" aria-label="Edit message">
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
  activePlanToggled = false;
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
  SpinEditor.setValue("");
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
        addBriefMessage(msg, msgIdx);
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
  if (agentId === currentAgentId) return;

  // The tab left keeps running; its badge says how it's doing.
  detachFromRun();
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

  detachFromRun();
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

// refreshGitFileStatus reads git status for the open project and redraws the
// explorer's M/U/D badges from it. While the agent writes, calls arrive in
// bursts: they share one read at a time, and a call made during a read gets
// one more read after it, so an older answer never lands after a newer one.
let gitStatusRead = null;
let gitStatusReadAgain = false;

function refreshGitFileStatus() {
  if (gitStatusRead) {
    gitStatusReadAgain = true;
    return gitStatusRead;
  }
  gitStatusRead = (async () => {
    try {
      do {
        gitStatusReadAgain = false;
        await readGitFileStatus();
      } while (gitStatusReadAgain);
    } finally {
      gitStatusRead = null;
    }
  })();
  return gitStatusRead;
}

async function readGitFileStatus() {
  const project = currentProject;
  if (!project) return;
  try {
    const statusRes = await fetch(`/api/git/status?session=${encodeURIComponent(currentSessionId)}&project=${encodeURIComponent(project)}`);
    if (!statusRes.ok) return;
    const data = await statusRes.json();
    if (!data.status) return;
    Object.keys(fileStates).forEach((k) => {
      if (k.startsWith(project + "/")) delete fileStates[k];
    });
    Object.keys(data.status).forEach((filePath) => {
      const stateCode = data.status[filePath];
      if (stateCode) fileStates[`${project}/${filePath}`] = stateCode;
    });
    await renderExplorer({ preserveScroll: true });
    window.SourceControl?.onFilesChanged?.();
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
    if (item.type === "selection" && item.source === "preview") {
      const label = escapeHTML(selectionChipLabel(item));
      return `
      <span class="image-chip element-chip">
        ${previewElementThumbHTML(item)}
        ${previewElementLabelHTML(item)}
        <button type="button" class="image-chip-remove" aria-label="Remove ${label}" data-index="${i}">
          <span class="codicon codicon-close"></span>
        </button>
        ${previewElementCardHTML(item)}
      </span>`;
    }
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
  wirePreviewElementChips(chipBar);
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
      target: attachmentOfTrigger(el),
    }))
    .filter((item) => item.src);
}

/** The attachment a composer chip's picture is of, to keep drawings on; null for an image already sent. */
function attachmentOfTrigger(trigger) {
  const remove = trigger.closest(".composer-image-chips .image-chip")?.querySelector(".image-chip-remove");
  const item = remove ? attachedContext[Number(remove.dataset.index)] : null;
  return item ? item.element?.shot || item : null;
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

  keepImageMarks();
  const next = ((index % items.length) + items.length) % items.length;
  imagePreviewState.index = next;
  const item = items[next];
  const caption = item.caption || "";
  const hasGallery = items.length > 1;

  img.src = openImageMarks(item);
  img.alt = caption || "Attached image";
  redrawMarks();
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
    keepImageMarks();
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

  initImageMarks();
  els.imagePreviewClose?.addEventListener("click", closePreview);
  els.imageMarkDone?.addEventListener("click", closePreview);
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
    if (event.target === dialog && !imageMarks.justDrew) closePreview();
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
  const oldToolRows = traceToolRows;
  const pendingCommands = [];
  // The newest event time, for "Worked for 18s".
  let lastAt = 0;
  
  currentActivityFeed = feed;
  activityItems = new Map();
  pendingWritePaths = [];
  traceToolRows = new Map();
  // The turn's plan, for the line that says it was built.
  let replayPlan = "";
  let replayPlanOpen = false;
  
  for (const event of events) {
    if (typeof event.at === "number" && event.at > lastAt) lastAt = event.at;
    if (event.type !== "reasoning" && !QUIET_EVENTS.has(event.type)) replayCloseThought(feed, event.at);
    switch (event.type) {
      case "reasoning":
        if (event.content) replayThoughtDelta(feed, event.content, event.at);
        break;
      // Internal tuning details — see the note in handleEvent. Not rendered.
      case "context":
      case "prefetch":
        break;
      case "skills":
        addActivityItem(`Loaded skills: ${event.content}`, "done");
        break;
      case "tool_call":
        if (isTraceTool(event.name)) addTraceToolStep(event, feed);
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
      case "tool_step":
        noteTraceToolStep(event, false);
        break;
      case "tool_result":
        if (isTraceTool(event.name)) resolveTraceToolStep(event, feed);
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
              replayPlan = event.newContent;
              if (!complete) replayPlanOpen = true;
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
            replayPlan = event.output;
            if (!complete) replayPlanOpen = true;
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
        addActivityItem(event.error, "error", null, event.error);
        break;
    }
  }
  
  if (replayPlanOpen && replayPlan) addPlanBuiltRecord(feed, replayPlan);
  replayCloseThought(feed, lastAt);
  settleTraceTools(feed.closest(".turn-content"));
  // A reopened turn folds its chain as it did when it finished.
  if (assistantBody) foldTurnTrace(assistantBody.closest(".turn-content"), lastAt);

  currentActivityFeed = oldFeed;
  activityItems = oldItems;
  pendingWritePaths = oldPending;
  traceToolRows = oldToolRows;
}

/** A reopened turn's work, from its saved events, above its reply. */
function restoreTurnTrace(body, events) {
  let feed = body.closest(".turn-content")?.querySelector(".activity-feed");
  if (!feed) {
    feed = document.createElement("div");
    feed.className = "activity-feed";
    body.insertAdjacentElement("beforebegin", feed);
  }
  renderPastEvents(feed, events, body);
}

/**
 * A turn's saved events, cut where the user sent the plan back: each part
 * but the last ends with the feedback that came after it.
 */
function splitAtPlanFeedback(events) {
  const parts = [{ events: [], feedback: "" }];
  for (const event of events || []) {
    const notes = event.type === "plan_feedback" ? String(event.content || "").trim() : "";
    if (notes) {
      parts[parts.length - 1].feedback = notes;
      parts.push({ events: [], feedback: "" });
    } else if (event.type !== "plan_feedback") {
      parts[parts.length - 1].events.push(event);
    }
  }
  return parts;
}

// Override restoreChatFromAgent to fetch events and render traces on reload!
restoreChatFromAgent = async function(agentId, { adoptProject = true } = {}) {
  // Whatever the chat showed is replaced: stop following its run (it goes on).
  detachFromRun();
  clearChatUI();
  let follow = false;
  try {
    const res = await fetch(
      `/api/agent?session=${encodeURIComponent(currentSessionId)}&agent=${encodeURIComponent(agentId)}`
    );
    const data = await res.json();
    
    // Remove the spinner once data is fetched
    els.messages.querySelector(".session-loading-spinner")?.remove();
    
    const messages = data.messages || [];
    const meta = data.agent;
    // The agent's run hasn't saved its turn yet: the page follows the run
    // for it, from its start, once the history is drawn.
    follow = !!data.run;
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
    if (!messages.length && !follow) {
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
        addBriefMessage(msg, msgIdx);
      } else if (msg.role === "assistant") {
        // A failed run is saved with a stand-in reply, so the model knows on
        // the next turn. Its error box already says so; don't say it twice.
        const turnEvents = data.events?.[assistantTurnIndex];
        const failed = msg.content === FAILED_RUN_REPLY && turnEvents?.some((event) => event.type === "error");
        // Plan feedback cuts the turn as it did live: the agent's work up to
        // it, the feedback, then the rest of the turn under it.
        const parts = splitAtPlanFeedback(turnEvents);
        for (const part of parts.slice(0, -1)) {
          const earlier = addMessage("assistant", "");
          setTurnStreaming(earlier, false);
          restoreTurnTrace(earlier, part.events);
          addPlanFeedbackMessage(part.feedback, planRepliedTo(part.events));
        }
        const body = addMessage("assistant", failed ? "" : msg.content || "", { index: msgIdx });
        setTurnStreaming(body, false);
        enhanceMessageCode(body);
        
        // Restore agent traces
        if (turnEvents) restoreTurnTrace(body, parts[parts.length - 1].events);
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
  if (follow && agentId === currentAgentId) void followAgentRun(agentId);
  // Opening a tab clears its done or failed badge (the server noted it).
  void refreshRunBadges();
}


window.StudioEditor = {
  setView: setEditorView,
  getView: () => editorView,
};

// Run main app initialization after everything is loaded
init();

document.addEventListener('click', (e) => {
  if (els.explorerContextMenu && !els.explorerContextMenu.contains(e.target)) {
    hideExplorerContextMenu();
  }
});

// The bottom panel (js/panel.js) is set up last, once every binding in this
// file exists: init() above starts before the end of the file is reached.
initPanel();
