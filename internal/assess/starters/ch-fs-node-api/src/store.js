// In-memory order store. Shared module-wide on purpose: the service is a
// single process and tests reset between cases with resetOrders().
//
// Orders look like { id, item, qty, total }. Ids are sequential integers.

const orders = new Map();
let nextId = 1;

export function saveOrder(order) {
  order.id = nextId;
  nextId += 1;
  orders.set(order.id, order);
  return order;
}

export function findOrder(id) {
  return orders.get(id);
}

export function allOrders() {
  return [...orders.values()];
}

export function resetOrders() {
  orders.clear();
  nextId = 1;
}
