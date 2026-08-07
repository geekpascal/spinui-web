// The CartShop catalog. Plain data — prices are dollars-and-cents numbers.

export const PRODUCTS = [
  { id: "p1", name: "Canvas Tote", price: 24.0 },
  { id: "p2", name: "Steel Bottle", price: 18.5 },
  { id: "p3", name: "Field Notebook", price: 12.0 },
  { id: "p4", name: "Day Pack", price: 10.0 },
];

export function findProduct(id) {
  return PRODUCTS.find((p) => p.id === id) ?? null;
}
