// Acceptance harness for FIN-44.
// Run with: node tests/revenue.js
// RED until aggregations (+ chart render) land. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import {
  revenueByMonth,
  topProducts,
  returningShare,
  totalRevenue,
} from "../src/aggregate.js";

const ORDERS = JSON.parse(fs.readFileSync("data/orders.json", "utf8"));

const byMonth = revenueByMonth(ORDERS);
assert.ok(Array.isArray(byMonth) && byMonth.length === 6);
assert.deepEqual(
  byMonth.map((r) => r.month),
  ["2026-01", "2026-02", "2026-03", "2026-04", "2026-05", "2026-06"],
);
assert.deepEqual(
  byMonth.map((r) => r.revenue),
  [165, 186, 193, 223, 182, 289],
);

assert.equal(totalRevenue(ORDERS), 1238);
assert.equal(
  byMonth.reduce((s, r) => s + r.revenue, 0),
  totalRevenue(ORDERS),
);

const top = topProducts(ORDERS, 5);
assert.equal(top.length, 5);
assert.deepEqual(
  top.map((t) => t.product),
  ["Ember Candle", "Terra Mug", "Nimbus Diffuser", "Aurora Lamp", "Drift Pillow"],
);
assert.deepEqual(
  top.map((t) => t.revenue),
  [308, 306, 270, 196, 128],
);

assert.equal(returningShare(ORDERS), 42.9);

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    return e.isDirectory() ? walk(p) : [p];
  });
}
const src = walk("src")
  .filter((f) => f.endsWith(".js"))
  .map((f) => fs.readFileSync(f, "utf8"))
  .join("\n");
assert.ok(/chart|svg|canvas|bar/i.test(src), "dashboard must render at least one chart");

console.log("tests/revenue.js: FIN-44 acceptance passed");
