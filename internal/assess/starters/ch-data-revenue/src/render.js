/** Render revenue panels into the dashboard root. */

export function renderDashboard(root, insights) {
  root.innerHTML = "";
  const note = document.createElement("p");
  note.className = "empty";
  note.textContent = "Dashboard not rendered — implement aggregations + chart first.";
  root.appendChild(note);
  void insights;
}

/**
 * insights shape expected by the page:
 * {
 *   byMonth: [{ month, revenue }],
 *   top: [{ product, revenue }],
 *   returningPct: number,
 *   total: number,
 * }
 */
export function buildInsights(aggregate, orders) {
  return {
    byMonth: aggregate.revenueByMonth(orders),
    top: aggregate.topProducts(orders, 5),
    returningPct: aggregate.returningShare(orders),
    total: aggregate.totalRevenue(orders),
  };
}
