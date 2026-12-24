/**
 * trace.js — what the agent did in a turn, as one chain of one-line rows in
 * the order it happened, after VS Code Copilot Chat's tool chain: each
 * thought ("Thinking", then "Thought for 3s", opening to its text) and each
 * tool call ("Reading index.html", then "Read index.html"), with an icon on a
 * thin rail. When the reply lands the chain folds into one "Worked for 18s"
 * row; what changed (files, test results, errors) stays out of the fold.
 * A tool that takes a while (clone_site, take_design) lists its steps under
 * its row as it works; once it's done they fold into the row, with its time.
 *
 * The rows live in the turn's activity feed next to the cards chat-cards.js
 * draws. Uses app.js globals at runtime (getActivityFeed, escapeHTML,
 * fileNameFromPath, scrollChat, flushReasoning, pendingReasoning).
 */

// The thought being written, if any: its row, the text element the
// reasoning buffer writes into, and when it started.
let liveThought = null;
// The newest event time (ms since the run started) seen in this turn.
let traceLastAt = 0;
// A tool call's row, until its result: keyed by step, tool and arguments.
let traceToolRows = new Map();
// When the run started, by this page's clock (performance.now), as near as
// its events and syncTraceClock tell.
let traceRunStart = Infinity;

function resetTrace() {
  liveThought = null;
  traceLastAt = 0;
  traceToolRows = new Map();
  traceRunStart = Infinity;
}

function noteTraceTime(at) {
  if (typeof at !== "number") return;
  if (at > traceLastAt) traceLastAt = at;
  syncTraceClock(at);
}

// syncTraceClock takes in that the run is ms old by now, or older: an event
// says so for when it happened, which is a while ago on a page that joins the
// run late.
function syncTraceClock(ms) {
  if (ms > 0) traceRunStart = Math.min(traceRunStart, performance.now() - ms);
}

function formatTraceDuration(ms) {
  const s = Math.max(1, Math.round(ms / 1000));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  return s % 60 ? `${m}m ${s % 60}s` : `${m}m`;
}

// A row of the chain: an icon on the rail and a line of text. A row that
// opens (a thought, a test result, the fold) has a button for a line.
function traceRow(kind, icon, lineHTML, { toggle = false } = {}) {
  const row = document.createElement("div");
  row.className = `trace-step trace-${kind}`;
  row.innerHTML = `<span class="trace-ic codicon ${icon}" aria-hidden="true"></span><div class="trace-line">${lineHTML}</div>`;
  if (toggle) makeTraceRowOpen(row, lineHTML);
  return row;
}

// makeTraceRowOpen makes a row's line a button that opens and closes it.
function makeTraceRowOpen(row, lineHTML) {
  const button = document.createElement("button");
  button.className = "trace-line trace-toggle";
  button.type = "button";
  button.setAttribute("aria-expanded", "false");
  button.innerHTML = `${lineHTML}<span class="trace-chev codicon codicon-chevron-right" aria-hidden="true"></span>`;
  button.addEventListener("click", () => setTraceRowOpen(row, !row.classList.contains("open")));
  row.querySelector(":scope > .trace-line").replaceWith(button);
}

function setTraceRowOpen(row, open) {
  row.classList.toggle("open", open);
  const toggle = row.querySelector(":scope > .trace-toggle");
  toggle?.setAttribute("aria-expanded", String(open));
  const chev = toggle?.querySelector(".trace-chev");
  if (chev) chev.className = `trace-chev codicon ${open ? "codicon-chevron-down" : "codicon-chevron-right"}`;
}

// -- Thinking ------------------------------------------------------------

// liveThoughtBody is the element the next reasoning delta goes into: the
// thought being written, or a new one at the end of the feed.
function liveThoughtBody(at) {
  if (liveThought?.body?.isConnected) return liveThought.body;
  const feed = getActivityFeed();
  if (!feed) return null;
  // The thought row is the turn's working sign now; a tool's placeholder
  // left in the reply goes.
  feed.closest(".turn-content")?.querySelectorAll(".agent-tool-state-row").forEach((el) => el.remove());
  removeTraceWorking();
  const row = traceRow("thought", "codicon-loading codicon-modifier-spin", `<span class="trace-label text-shimmer">Thinking</span>`, { toggle: true });
  row.classList.add("is-live");
  const body = document.createElement("div");
  body.className = "trace-thought-text";
  row.appendChild(body);
  feed.appendChild(row);
  liveThought = { row, body, startAt: typeof at === "number" ? at : 0, startedMs: performance.now() };
  scrollChat();
  return body;
}

// closeLiveThought folds the thought being written, once anything else
// happens: "Thought for 3s", from the run's clock when there is one.
function closeLiveThought(at) {
  if (!liveThought) return;
  flushReasoning();
  pendingReasoning.body = null;
  pendingReasoning.assistantBody = null;
  const { row, startAt, startedMs } = liveThought;
  liveThought = null;
  if (!row.isConnected) return;
  let ms = -1;
  if (startAt && typeof at === "number" && at >= startAt) ms = at - startAt;
  else if (!startAt && startedMs) ms = performance.now() - startedMs;
  settleThoughtRow(row, ms);
}

function settleThoughtRow(row, ms) {
  row.classList.remove("is-live");
  row.querySelector(".trace-ic").className = "trace-ic codicon codicon-lightbulb";
  const label = row.querySelector(".trace-label");
  label.classList.remove("text-shimmer");
  label.textContent = ms >= 0 ? `Thought for ${formatTraceDuration(ms)}` : "Finished thinking";
  setTraceRowOpen(row, false);
}

// replayThought rebuilds a saved thought: its deltas, then the time the next
// event came at.
function replayThoughtDelta(feed, text, at) {
  let row = feed.lastElementChild;
  if (!row?.classList.contains("trace-thought") || !row.classList.contains("is-live")) {
    row = traceRow("thought", "codicon-lightbulb", `<span class="trace-label">Thinking</span>`, { toggle: true });
    row.classList.add("is-live");
    row.dataset.startAt = String(at || 0);
    const body = document.createElement("div");
    body.className = "trace-thought-text";
    row.appendChild(body);
    feed.appendChild(row);
  }
  row.querySelector(".trace-thought-text").appendChild(document.createTextNode(text));
}

function replayCloseThought(feed, at) {
  feed.querySelectorAll(".trace-thought.is-live").forEach((row) => {
    const start = Number(row.dataset.startAt || 0);
    settleThoughtRow(row, start && typeof at === "number" && at >= start ? at - start : -1);
  });
}

// -- Working sign --------------------------------------------------------

// showTraceWorking puts a "Working" row at the end of the chain while the
// model decides its next step and has nothing else on screen.
function showTraceWorking() {
  const feed = getActivityFeed();
  if (!feed) return;
  removeTraceWorking();
  const row = traceRow("working", "codicon-loading codicon-modifier-spin", `<span class="trace-label text-shimmer">Working</span>`);
  feed.appendChild(row);
}

function removeTraceWorking() {
  els.messages?.querySelectorAll(".trace-working").forEach((el) => el.remove());
}

// turnHasTrace reports whether a turn shows its work in the chain already,
// so the reply's own "Reading…" placeholder would only repeat it.
function turnHasTrace(assistantBody) {
  const turn = assistantBody?.closest(".turn-content");
  return !!turn?.querySelector(".activity-feed > *");
}

// -- Tool calls ----------------------------------------------------------

// Tools with a card of their own, drawn by chat-cards.js or the plan.
const CARD_TOOLS = new Set(["run_command", "ask_user", "check_page", "manage_plan"]);

function isTraceTool(name) {
  return !!name && !isFileTool(name) && !CARD_TOOLS.has(name);
}

function traceArgs(args) {
  if (args && typeof args === "object") return args;
  try {
    return JSON.parse(args || "{}") || {};
  } catch {
    return {};
  }
}

function traceHost(url) {
  try {
    return new URL(url).host.replace(/^www\./, "");
  } catch {
    return String(url || "");
  }
}

// traceToolText is a tool call's row, while it runs and once done:
// [icon, verb, object].
function traceToolText(name, args, done) {
  const a = traceArgs(args);
  const file = a.path ? fileNameFromPath(String(a.path)) : "";
  const pick = (going, went) => (done ? went : going);
  switch (name) {
    case "read_file": return ["codicon-file", pick("Reading", "Read"), file];
    case "view_image": return ["codicon-file-media", pick("Looking at", "Looked at"), file];
    case "read_external_file": return ["codicon-file", pick("Reading", "Read"), file];
    case "import_file": return ["codicon-cloud-download", pick("Importing", "Imported"), a.source ? fileNameFromPath(String(a.source)) : ""];
    case "list_dir": return ["codicon-folder", pick("Listing", "Listed"), a.path ? String(a.path) : "the project"];
    case "list_projects": return ["codicon-folder-library", pick("Listing", "Listed"), "projects"];
    case "list_images": return ["codicon-file-media", pick("Listing", "Listed"), "images"];
    case "grep_files": return ["codicon-search", pick("Searching for", "Searched for"), a.pattern || a.query || ""];
    case "web_search": return ["codicon-globe", pick("Searching the web for", "Searched the web for"), a.query || ""];
    case "fetch_url": return ["codicon-globe", pick("Fetching", "Fetched"), traceHost(a.url)];
    case "look_at_site": return ["codicon-eye", pick("Looking at", "Looked at"), traceHost(a.url)];
    case "clone_site": return ["codicon-copy", pick("Copying", "Copied"), traceHost(a.url)];
    case "take_design": return ["codicon-symbol-color", pick("Taking the design of", "Took the design of"), traceHost(a.url)];
    case "compare_design": return ["codicon-diff", pick("Comparing with", "Compared with"), traceHost(a.reference)];
    case "explore": return ["codicon-telescope", pick("Exploring", "Explored"), a.query || "the codebase"];
    case "fan_out": return ["codicon-type-hierarchy", pick("Running", "Ran"), "parallel lookups"];
    case "remember": return ["codicon-lightbulb", pick("Saving", "Saved"), "to project memory"];
    case "recall": return ["codicon-history", pick("Recalling", "Recalled"), a.query || "project memory"];
    case "lint_code": return ["codicon-checklist", pick("Checking", "Checked"), a.path ? file : "the code"];
    case "git_history": return ["codicon-git-commit", pick("Reading", "Read"), "the git history"];
    case "diff_files": return ["codicon-diff", pick("Comparing", "Compared"), "files"];
    case "use_skill": return ["codicon-extensions", pick("Loading", "Loaded"), a.name ? `the ${a.name} skill` : "a skill"];
    case "load_tools": return ["codicon-plug", pick("Loading", "Loaded"), a.server ? `the ${a.server} tools` : "MCP tools"];
    case "project_brain": return ["codicon-book", pick("Updating", "Updated"), "the project brain"];
    case "spinui_skills": return ["codicon-extensions", pick("Updating", "Updated"), "skills"];
    case "design_tool": return ["codicon-paintcan", pick("Designing", "Designed"), "the UI"];
    case "rename_project": return ["codicon-symbol-file", pick("Renaming", "Renamed"), "the project"];
    case "undo": return ["codicon-discard", pick("Undoing", "Undid"), "changes"];
    case "read_dev_logs": return ["codicon-output", pick("Reading", "Read"), "the dev server's log"];
    case "restart_preview": return ["codicon-debug-restart", pick("Restarting", "Restarted"), "the preview server"];
    default: {
      const mcp = String(name).match(/^mcp__([^_]+(?:_[^_]+)*)__(.+)$/);
      return ["codicon-tools", pick("Using", "Used"), mcp ? `${mcp[2]} (${mcp[1]})` : String(name)];
    }
  }
}

function traceToolLine(verb, object, meta = "") {
  return `<span class="trace-label">${escapeHTML(verb)}${object ? ` <span class="trace-obj">${escapeHTML(object)}</span>` : ""}</span>${meta ? ` <span class="trace-meta">${escapeHTML(meta)}</span>` : ""}`;
}

function traceToolKey(event) {
  return `${event.step || 0}|${event.name}|${typeof event.args === "string" ? event.args : JSON.stringify(event.args || {})}`;
}

function addTraceToolStep(event, feed = getActivityFeed()) {
  if (!feed) return;
  removeTraceWorking();
  const [, verb, object] = traceToolText(event.name, event.args, false);
  const row = traceRow("tool", "codicon-loading codicon-modifier-spin", traceToolLine(verb, object));
  row.classList.add("is-running");
  row.dataset.tool = event.name;
  row.dataset.at = String(event.at || 0);
  feed.appendChild(row);
  const key = traceToolKey(event);
  if (!traceToolRows.has(key)) traceToolRows.set(key, []);
  traceToolRows.get(key).push(row);
  scrollChat();
}

// noteTraceToolStep shows what a tool that takes a while is doing, under its
// row: a line per step, the one going on last, with how far it is. live is
// false for a saved turn, which has only the steps that ended.
function noteTraceToolStep(event, live = true) {
  const row = traceToolRows.get(traceToolKey(event))?.[0];
  if (!row?.isConnected) return;
  let list = row.querySelector(":scope > .trace-steps");
  if (!list) {
    list = document.createElement("ol");
    list.className = "trace-steps";
    row.appendChild(list);
    if (live) runTraceTimer(row);
  }
  let line = list.querySelector(":scope > .is-going");
  if (!line) {
    line = document.createElement("li");
    line.innerHTML = `<span class="trace-step-text"></span><span class="trace-step-count"></span>`;
    list.appendChild(line);
  }
  // In place, so the shimmer runs on while the count goes up.
  const text = line.querySelector(".trace-step-text");
  text.textContent = event.content || "";
  text.classList.toggle("text-shimmer", !!event.going);
  line.querySelector(".trace-step-count").textContent = event.output || "";
  line.classList.toggle("is-going", !!event.going);
  if (live) scrollChat();
}

// runTraceTimer shows how long a running tool has been at it, by its name,
// until it's done.
function runTraceTimer(row) {
  const meta = document.createElement("span");
  meta.className = "trace-meta";
  row.querySelector(":scope > .trace-line").append(" ", meta);
  const from = Number(row.dataset.at);
  const tick = () => {
    if (!row.isConnected || !row.classList.contains("is-running")) {
      clearInterval(timer);
      return;
    }
    meta.textContent = formatTraceDuration(performance.now() - traceRunStart - from);
  };
  const timer = setInterval(tick, 1000);
  tick();
}

// resolveTraceToolStep turns the call's row into what happened: "Read
// index.html", or the same with an error icon and the reason. A call with
// no row (the chat was reopened mid-call) gets one.
function resolveTraceToolStep(event, feed = getActivityFeed()) {
  const key = traceToolKey(event);
  let row = traceToolRows.get(key)?.shift();
  if (!row?.isConnected) {
    if (!feed) return;
    row = traceRow("tool", "codicon-tools", "");
    row.dataset.tool = event.name;
    feed.appendChild(row);
  }
  const [icon, verb, object] = traceToolText(event.name, event.args, true);
  const reason = event.error ? (refusalReason(event.error) || firstLineOf(event.error)) : "";
  row.classList.remove("is-running");
  row.classList.toggle("is-error", !!event.error);
  row.querySelector(".trace-ic").className = `trace-ic codicon ${event.error ? "codicon-error" : icon}`;
  if (row.querySelector(":scope > .trace-steps")) {
    const ms = event.at - Number(row.dataset.at);
    makeTraceRowOpen(row, traceToolLine(verb, object, reason || (ms >= 0 ? formatTraceDuration(ms) : "")));
  } else {
    row.querySelector(".trace-line").innerHTML = traceToolLine(verb, object, reason);
  }
  if (event.error) row.title = String(event.error);
}

// settleTraceTools marks the tools whose result never came as stopped: the
// run is over, and a tool can take longer to stop than the page waits.
function settleTraceTools(turnContent) {
  turnContent?.querySelectorAll(".trace-tool.is-running").forEach((row) => {
    row.classList.remove("is-running");
    row.querySelector(".trace-ic").className = "trace-ic codicon codicon-circle-slash";
    const lineHTML = `${row.querySelector(".trace-label").outerHTML} <span class="trace-meta">stopped</span>`;
    if (row.querySelector(":scope > .trace-steps")) {
      row.querySelector(".text-shimmer")?.classList.remove("text-shimmer");
      row.querySelector(".is-going")?.classList.remove("is-going");
      makeTraceRowOpen(row, lineHTML);
    } else {
      row.querySelector(".trace-line").innerHTML = lineHTML;
    }
  });
}

function firstLineOf(text) {
  const line = String(text || "").trim().split("\n")[0];
  return line.length > 80 ? `${line.slice(0, 79)}…` : line;
}

// -- Folding the turn ----------------------------------------------------

// The rows that show how the agent worked, which fold away once it replies.
// Everything else in a feed (file changes, test results, errors, the stop
// and step-limit notes, a commit) says what came of it and stays out.
const TRACE_PROCESS = [
  ".trace-thought",
  ".trace-tool",
  ".trace-said",
  ".command-card.resolved",
  ".sui-route-item",
  ".sui-failover-item",
  ".sui-continue-item",
  ".lint-feedback-item",
  ".activity-item.retry",
  ".reconnect-ok",
].join(", ");

// foldTurnTrace folds a finished turn's chain into one "Worked for 18s" row
// above its reply. totalMs is how long the run took, when known. A turn
// with no reply (stopped before it said anything) stays as it is.
function foldTurnTrace(turnContent, totalMs = 0) {
  if (!turnContent || turnContent.querySelector(".trace-fold")) return;
  removeTraceWorking();
  const blocks = [...turnContent.children];
  const replies = blocks.filter((el) => el.matches(".turn-body.agent-response") && el.textContent.trim());
  const reply = replies[replies.length - 1];
  if (!reply) return;

  // The blocks before the reply: text the agent said on the way, and feeds.
  const before = blocks.slice(0, blocks.indexOf(reply)).filter((el) =>
    el.matches(".turn-body.agent-response, .activity-feed, .activity-feed-wrapper"));
  const steps = [];
  const results = [];
  for (const block of before) {
    if (block.matches(".turn-body.agent-response")) {
      if (block.textContent.trim()) steps.push(block);
      continue;
    }
    const feed = block.matches(".activity-feed") ? block : block.querySelector(":scope > .activity-feed");
    for (const item of [...(feed?.children || [])]) {
      (item.matches(TRACE_PROCESS) ? steps : results).push(item);
    }
  }
  if (!steps.length) return;

  const thoughts = steps.filter((el) => el.matches(".trace-thought")).length;
  const calls = steps.filter((el) => !el.matches(".trace-thought, .turn-body")).length;
  const parts = [];
  if (thoughts) parts.push(`${thoughts} thought${thoughts === 1 ? "" : "s"}`);
  if (calls) parts.push(`${calls} tool call${calls === 1 ? "" : "s"}`);
  const label = totalMs > 0 ? `Worked for ${formatTraceDuration(totalMs)}` : "Worked on it";

  const fold = traceRow("fold", "codicon-checklist",
    `<span class="trace-label">${escapeHTML(label)}</span>${parts.length ? ` <span class="trace-meta">· ${escapeHTML(parts.join(", "))}</span>` : ""}`,
    { toggle: true });
  const chain = document.createElement("div");
  chain.className = "trace-chain";
  fold.appendChild(chain);
  const wrapper = document.createElement("div");
  wrapper.className = "activity-feed-wrapper trace-folded";
  const feed = document.createElement("div");
  feed.className = "activity-feed";
  feed.appendChild(fold);
  wrapper.appendChild(feed);
  // In place first, where the turn's work began; then its rows move in.
  turnContent.insertBefore(wrapper, before[0] || reply);

  for (const step of steps) {
    if (step.matches(".turn-body")) {
      // Text said on the way is a step of its own in the chain.
      const said = traceRow("said", "codicon-comment", "");
      said.querySelector(".trace-line").replaceWith(step);
      step.classList.remove("streaming");
      chain.appendChild(said);
    } else {
      chain.appendChild(step);
    }
  }
  feed.append(...results);
  // The emptied feeds go; text said on the way now sits in the fold.
  for (const block of before) if (block.parentElement === turnContent) block.remove();
  if (currentActivityFeed && !currentActivityFeed.isConnected) currentActivityFeed = null;
}

// -- Test results --------------------------------------------------------

// testCounts reads how many tests failed, of how many, from a runner's
// summary: node --test, Jest, Vitest, pytest, Go. null when it can't tell.
function testCounts(output) {
  const s = String(output || "");
  let m;
  const nodeFail = s.match(/^[ℹ#]\s*fail\s+(\d+)/m);
  const nodePass = s.match(/^[ℹ#]\s*pass\s+(\d+)/m);
  if (nodeFail) {
    const total = s.match(/^[ℹ#]\s*tests\s+(\d+)/m);
    return { failed: +nodeFail[1], total: total ? +total[1] : +nodeFail[1] + (nodePass ? +nodePass[1] : 0) };
  }
  if ((m = s.match(/Tests:\s+(\d+) failed,(?:.*?,)?\s*(\d+) total/))) return { failed: +m[1], total: +m[2] };
  if ((m = s.match(/Tests\s+(\d+) failed\b[^(\n]*\((\d+)\)/))) return { failed: +m[1], total: +m[2] };
  if ((m = s.match(/=+ (\d+) failed(?:, (\d+) passed)?/))) return { failed: +m[1], total: +m[1] + +(m[2] || 0) };
  if (/^(--- FAIL|FAIL\s)/m.test(s)) {
    const failed = (s.match(/^\s*--- FAIL/gm) || []).length;
    const total = failed + (s.match(/^\s*--- PASS/gm) || []).length;
    if (failed && total > failed) return { failed, total };
  }
  return null;
}

// testOutputHTML is the output with the lines that report a failure in red.
function testOutputHTML(output) {
  return String(output || "")
    .split("\n")
    .map((line) => {
      const failed = /^\s*(✖|✗|×|not ok\b|FAIL\b|--- FAIL|●|E\s{2,}|FAILED\b)/.test(line);
      return failed ? `<span class="trace-out-fail">${escapeHTML(line)}</span>` : escapeHTML(line);
    })
    .join("\n");
}
