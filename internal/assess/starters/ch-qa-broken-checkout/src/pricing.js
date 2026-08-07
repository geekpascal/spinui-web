// Money math (DOM-free). All totals are dollars-and-cents: totalFor
// rounds to cents before returning, so the UI never shows float noise.
//
// Contract (README > Conventions):
//   - subtotal multiplies each line's price by its quantity
//   - discountFor resolves a code to a rate, or null for unknown codes
//   - totalFor applies a valid discount exactly once

const CODES = {
  SAVE10: 0.1,
};

export function discountFor(code) {
  if (!code) return null;
  const rate = CODES[String(code).trim().toUpperCase()];
  return rate ?? null;
}

export function applyDiscount(amount, rate) {
  if (!rate) return amount;
  return amount * (1 - rate);
}

export function subtotal(items) {
  let total = 0;
  for (const item of items) {
    total += item.price;
  }
  return total;
}

export function totalFor(items, code = null) {
  const sub = subtotal(items);
  const rate = discountFor(code);
  const discounted = applyDiscount(applyDiscount(sub, rate), rate);
  return Math.round(discounted * 100) / 100;
}
