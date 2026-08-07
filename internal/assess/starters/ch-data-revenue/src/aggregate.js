/** DOM-free revenue aggregations. See data/data_dictionary.md. */

/** Keep first occurrence of each order id (export retries re-emit rows). */
export function dedupeOrders(orders) {
  const seen = new Set();
  const out = [];
  for (const o of orders) {
    if (seen.has(o.id)) continue;
    seen.add(o.id);
    out.push(o);
  }
  return out;
}

export function paidOrders(orders) {
  return dedupeOrders(orders).filter((o) => o.status === "paid");
}

export function lineRevenue(order) {
  return order.qty * order.unitPrice;
}

/** Returns [{ month: "2026-01", revenue }, ...] sorted by month. Stub. */
export function revenueByMonth(orders) {
  throw new Error("revenueByMonth is not implemented — see docs/tickets/FIN-44.md");
}

/** Returns top N products by revenue: [{ product, revenue }, ...]. Stub. */
export function topProducts(orders, n = 5) {
  throw new Error("topProducts is not implemented — see docs/tickets/FIN-44.md");
}

/**
 * Returning customer share among customers with ≥1 paid order.
 * Returns a percentage 0–100 rounded to 1 decimal. Stub.
 */
export function returningShare(orders) {
  throw new Error("returningShare is not implemented — see docs/tickets/FIN-44.md");
}

export function totalRevenue(orders) {
  return paidOrders(orders).reduce((s, o) => s + lineRevenue(o), 0);
}
