// Acceptance harness for ORDERDESK-58 (docs/tickets/ORDERDESK-58.md):
// finish getOrder and createOrder.
// This file is RED until the feature lands. Run with: node tests/orders.js
//
// Contract (README > API contract; design the handlers around this):
//   - getOrder(id) -> 200 { order } for a stored id, 404 {error:"not found"}
//   - createOrder({ item, qty }) validates against the catalog and requires
//     a positive integer qty; 400s carry { error } and store nothing
//   - valid creates return 201 with { id, item, qty, total },
//     total = qty * unit price rounded to 2 decimals

import assert from "node:assert/strict";
import { getOrder, createOrder, listOrders } from "../src/handlers.js";
import { resetOrders } from "../src/store.js";

const tests = [];
function test(name, fn) {
  tests.push([name, fn]);
}

test("createOrder stores a valid order", () => {
  resetOrders();
  const res = createOrder({ item: "widget", qty: 3 });
  assert.equal(res.status, 201, "expected status 201");
  assert.equal(res.body.item, "widget");
  assert.equal(res.body.qty, 3);
  assert.ok(res.body.id, "created order must have an id");
});

test("createOrder computes total = qty x unit price (2 decimals)", () => {
  resetOrders();
  const gadgets = createOrder({ item: "gadget", qty: 2 });
  assert.equal(gadgets.body.total, 49.0, "2 gadgets at 24.50 should total 49");
  const gizmos = createOrder({ item: "gizmo", qty: 3 });
  assert.equal(gizmos.body.total, 11.25, "3 gizmos at 3.75 should total 11.25");
  const widgets = createOrder({ item: "widget", qty: 3 });
  assert.equal(widgets.body.total, 29.97, "3 widgets at 9.99 should total 29.97");
});

test("createOrder rejects unknown items", () => {
  resetOrders();
  const res = createOrder({ item: "unobtainium", qty: 1 });
  assert.equal(res.status, 400, "unknown item must be a 400");
  assert.ok(res.body.error, "400 responses must carry an error message");
});

test("createOrder rejects bad quantities", () => {
  resetOrders();
  for (const qty of [0, -2, 1.5, "3", null, undefined]) {
    const res = createOrder({ item: "widget", qty });
    assert.equal(res.status, 400, `qty ${JSON.stringify(qty)} must be a 400`);
  }
  assert.equal(listOrders().body.length, 0, "rejected orders must not be stored");
});

test("getOrder returns a stored order", () => {
  resetOrders();
  const created = createOrder({ item: "gizmo", qty: 4 }).body;
  const res = getOrder(created.id);
  assert.equal(res.status, 200);
  assert.deepEqual(res.body, created);
});

test("getOrder 404s for missing ids", () => {
  resetOrders();
  const res = getOrder(9999);
  assert.equal(res.status, 404, "missing ids must be a 404");
  assert.deepEqual(res.body, { error: "not found" });
});

test("listOrders returns everything created", () => {
  resetOrders();
  createOrder({ item: "widget", qty: 1 });
  createOrder({ item: "gadget", qty: 1 });
  assert.equal(listOrders().body.length, 2);
});

let failed = 0;
for (const [name, fn] of tests) {
  try {
    fn();
    console.log(`PASS  ${name}`);
  } catch (err) {
    failed++;
    console.log(`FAIL  ${name}`);
    console.log(`      ${err.message}`);
  }
}
console.log(
  failed === 0
    ? `\nAll ${tests.length} tests passed.`
    : `\n${failed} of ${tests.length} tests failed.`,
);
process.exit(failed === 0 ? 0 : 1);
