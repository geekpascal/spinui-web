// Money math for the cart. Dollars-and-cents; round at the end.

export function lineTotal(item) {
  return item.price * item.qty;
}

export function subtotal(items) {
  const raw = items.reduce((sum, item) => sum + lineTotal(item), 0);
  return Math.round(raw * 100) / 100;
}
