/** DOM-free aggregation over traffic fixtures. */

export function totalVisits(visits) {
  return visits.reduce((sum, n) => sum + n, 0);
}

export function maxVisits(visits) {
  return Math.max(...visits);
}

/**
 * Build series points for chart rendering (see PULSE-55 for the contract).
 * Stub — throws until implemented.
 */
export function seriesForChart(days, visits) {
  throw new Error("seriesForChart is not implemented — see docs/tickets/PULSE-55.md");
}

/**
 * Week-over-week comparison: last 7 days vs prior 7 days.
 * Returns { recent, prior, deltaPct }.
 */
export function weekOverWeek(visits) {
  if (!Array.isArray(visits) || visits.length < 14) {
    throw new Error("weekOverWeek requires ≥14 daily points");
  }
  const recent = visits.slice(-7).reduce((s, n) => s + n, 0);
  const prior = visits.slice(-14, -7).reduce((s, n) => s + n, 0);
  const deltaPct = prior === 0 ? 0 : Math.round(((recent - prior) / prior) * 1000) / 10;
  return { recent, prior, deltaPct };
}
