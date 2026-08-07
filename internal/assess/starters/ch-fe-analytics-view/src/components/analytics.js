import { TRAFFIC } from "../../data/traffic.js";
import { seriesForChart, weekOverWeek } from "../lib/aggregate.js";

/**
 * Analytics view: daily visits chart + WoW comparison.
 * Stub — throws until seriesForChart is implemented and this view renders it.
 */
export function renderAnalytics(root) {
  // Intentionally incomplete: aggregation stub throws; chart not drawn.
  const series = seriesForChart(TRAFFIC.days, TRAFFIC.visits);
  const wow = weekOverWeek(TRAFFIC.visits);

  root.innerHTML = "";
  const panel = document.createElement("div");
  panel.className = "panel";
  panel.innerHTML = `<h2>Daily visits (30d)</h2><p class="stat-delta">WoW ${wow.deltaPct}%</p>`;

  const chart = document.createElement("div");
  chart.className = "chart";
  chart.setAttribute("role", "img");
  chart.setAttribute("aria-label", "Daily visits bar chart");

  // Expected: render bars/svg from `series` with labels on axes or tooltips.
  void series;
  const empty = document.createElement("p");
  empty.className = "panel-empty";
  empty.textContent = "Chart not rendered yet.";
  chart.appendChild(empty);

  panel.appendChild(chart);
  root.appendChild(panel);
}
