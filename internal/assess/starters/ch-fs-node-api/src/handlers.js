// API handlers. Each takes plain input and returns { status, body } — no
// HTTP objects, so the node harnesses can call them directly (tests/).
//
// listOrders works. getOrder and createOrder are unfinished stubs; the
// contract lives in docs/tickets/ORDERDESK-58.md and tests/orders.js.

import { allOrders } from "./store.js";

export function listOrders() {
  return { status: 200, body: allOrders() };
}

export function getOrder(id) {
  // TODO(ORDERDESK-58): return { status: 200, body: order } for a stored id,
  // or { status: 404, body: { error: "not found" } } otherwise.
  return { status: 500, body: { error: "not implemented" } };
}

export function createOrder(payload) {
  // TODO(ORDERDESK-58): validate and store per docs/tickets/ORDERDESK-58.md.
  //   - item must exist in the catalog (src/catalog.js)
  //   - qty must be a positive integer
  // Invalid -> { status: 400, body: { error: "<why>" } }, nothing stored.
  // Valid   -> { status: 201, body: { id, item, qty, total } }
  //            with total = qty * unit price, rounded to 2 decimals.
  return { status: 500, body: { error: "not implemented" } };
}
