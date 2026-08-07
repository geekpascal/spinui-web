// Fixture sanity for Homeware revenue.
// Run with: node tests/run.js
// GREEN on pristine — keep green. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import {
  dedupeOrders,
  paidOrders,
  lineRevenue,
  totalRevenue,
} from "../src/aggregate.js";

const ORDERS = JSON.parse(fs.readFileSync("data/orders.json", "utf8"));

assert.ok(ORDERS.length >= 20);
assert.ok(ORDERS.some((o) => o.status === "refunded"), "fixture must include refund traps");
const ids = ORDERS.map((o) => o.id);
assert.ok(new Set(ids).size < ids.length, "fixture must include duplicate order ids");
assert.ok(ORDERS.every((o) => o.qty > 0 && o.unitPrice > 0));

const unique = dedupeOrders(ORDERS);
assert.equal(unique.length, new Set(ids).size);

const paid = paidOrders(ORDERS);
assert.ok(paid.length < unique.length);
assert.equal(
  totalRevenue(ORDERS),
  paid.reduce((s, o) => s + lineRevenue(o), 0),
);
assert.equal(totalRevenue(ORDERS), 1238);

console.log("tests/run.js: fixture sanity passed");
