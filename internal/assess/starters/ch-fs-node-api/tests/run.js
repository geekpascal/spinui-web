// Regression harness for the parts of OrderDesk that already work: the
// store, the catalog, listOrders, and route matching.
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { UNIT_PRICES, priceFor } from "../src/catalog.js";
import { saveOrder, findOrder, allOrders, resetOrders } from "../src/store.js";
import { listOrders } from "../src/handlers.js";
import { matchRoute } from "../src/routes.js";

// catalog: prices load from data/catalog.json
assert.equal(UNIT_PRICES.widget, 9.99);
assert.equal(UNIT_PRICES.gadget, 24.5);
assert.equal(UNIT_PRICES.gizmo, 3.75);
assert.equal(priceFor("gizmo"), 3.75);
assert.equal(priceFor("unobtainium"), undefined);

// store: save assigns sequential ids and round-trips
resetOrders();
const first = saveOrder({ item: "widget", qty: 1, total: 9.99 });
const second = saveOrder({ item: "gizmo", qty: 2, total: 7.5 });
assert.equal(first.id, 1);
assert.equal(second.id, 2);
assert.equal(findOrder(2), second);
assert.equal(findOrder(9999), undefined);
assert.equal(allOrders().length, 2);

// store: reset clears orders and restarts ids
resetOrders();
assert.equal(allOrders().length, 0);
assert.equal(saveOrder({ item: "gadget", qty: 1, total: 24.5 }).id, 1);

// listOrders: 200 with every stored order
resetOrders();
saveOrder({ item: "widget", qty: 1, total: 9.99 });
saveOrder({ item: "gizmo", qty: 1, total: 3.75 });
const res = listOrders();
assert.equal(res.status, 200);
assert.equal(res.body.length, 2);
assert.equal(res.body[0].item, "widget");

// routes: method + path -> handler name and params
assert.deepEqual(matchRoute("GET", "/orders"), { name: "listOrders", params: {} });
assert.deepEqual(matchRoute("GET", "/orders/7"), {
  name: "getOrder",
  params: { id: 7 },
});
assert.deepEqual(matchRoute("POST", "/orders"), { name: "createOrder", params: {} });
assert.equal(matchRoute("DELETE", "/orders/7"), null);
assert.equal(matchRoute("GET", "/nope"), null);

console.log("tests/run.js: all regression checks passed");
