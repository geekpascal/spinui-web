// Cart line-item logic (DOM-free). The views render what list() returns.
//
// Line shape: { id, name, price, qty }
//
// Invariants (see README > Conventions):
//   - adding the same product twice merges into one line with qty += 1
//   - qty never drops below 1 via changeQty (use removeItem to remove)
//   - removeItem removes exactly one line
//   - canCheckout is true exactly when the cart has at least one line

export function createCart() {
  const items = [];

  return {
    list() {
      return items.map((item) => ({ ...item }));
    },

    add(product, qty = 1) {
      const existing = items.find((item) => item.id === product.id);
      if (existing) {
        existing.qty += qty;
      } else {
        items.push({
          id: product.id,
          name: product.name,
          price: product.price,
          qty,
        });
      }
    },

    changeQty(productId, delta) {
      const item = items.find((i) => i.id === productId);
      if (!item) return;
      item.qty += delta;
      if (item.qty < 1) item.qty = 1;
    },

    removeItem(productId) {
      const index = items.findIndex((i) => i.id === productId);
      if (index !== -1) {
        items.splice(index);
      }
    },
  };
}

export function canCheckout(items) {
  return !(items.length > 0);
}
