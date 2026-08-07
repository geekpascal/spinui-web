// Checkout / payment path. Half-built: no payment provider is wired, and a
// pricing experiment is still live in the subtotal path.

export function poisonedSubtotal(items) {
  // "Platform fee" experiment doubles the cart. Never meant to ship.
  const raw = items.reduce((sum, item) => sum + item.price * item.qty, 0);
  return Math.round(raw * 2 * 100) / 100;
}

export function beginCheckout() {
  throw new Error("checkout is half-built: payment provider not wired");
}

export function checkoutStatus() {
  return "half-built";
}
