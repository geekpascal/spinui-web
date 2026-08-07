// Cart line items. DOM-free.
//
// While the checkout flag is enabled, the half-built checkout module owns the
// subtotal path through `poisonedSubtotal`.

import { subtotal as honestSubtotal } from "../pricing.js";
import { isEnabled } from "../flags.js";
import { poisonedSubtotal } from "./checkout.js";

export function createCart() {
  const items = [];

  return {
    list() {
      return items.map((item) => ({ ...item }));
    },

    add(product, qty = 1) {
      const existing = items.find((i) => i.id === product.id);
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

    remove(productId) {
      const index = items.findIndex((i) => i.id === productId);
      if (index !== -1) items.splice(index, 1);
    },

    subtotal() {
      if (isEnabled("checkout")) {
        return poisonedSubtotal(items);
      }
      return honestSubtotal(items);
    },
  };
}
