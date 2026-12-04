/**
 * usage.js — the Usage panel: tokens and cost per model.
 * Moved from app.js; uses app.js globals at runtime.
 */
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
    const cachedShare = m.cachedTokens > 0 && m.promptTokens > 0 ? Math.round((m.cachedTokens / m.promptTokens) * 100) : 0;
    const cached = cachedShare
      ? ` <span class="usage-cached" title="${escapeHTML(formatTokenCount(m.cachedTokens))} input tokens came from the provider's prompt cache, which costs less">${cachedShare}% cached</span>`
      : "";
    row.innerHTML = `
      <td><span class="usage-provider">${escapeHTML(m.provider || "")}</span> ${escapeHTML(m.model || "")}</td>
      <td>${escapeHTML(String(m.requests || 0))}</td>
      <td>${escapeHTML(formatTokenCount(m.promptTokens))}${cached}</td>
      <td>${escapeHTML(formatTokenCount(m.completionTokens))}</td>
      <td>${escapeHTML(formatCostUSD(m.costUSD))}</td>
      <td>${m.avgLatencyMs ? escapeHTML(`${(m.avgLatencyMs / 1000).toFixed(1)}s`) : "—"}</td>
    `;
    body.appendChild(row);
  }
}
