// Shared product catalog. Always in scope — every feature reads from here.

export const PRODUCTS = [
  { id: "p1", name: "Cedar Lamp", price: 48, tags: ["home", "light"] },
  { id: "p2", name: "Canvas Tote", price: 22, tags: ["bag", "everyday"] },
  { id: "p3", name: "Steel Bottle", price: 28, tags: ["drink", "outdoor"] },
  { id: "p4", name: "Desk Mat", price: 36, tags: ["desk", "home"] },
];

export function findProduct(id) {
  return PRODUCTS.find((p) => p.id === id) ?? null;
}

export function listProducts() {
  return PRODUCTS.map((p) => ({ ...p }));
}
