// Renders cart rows, the total, and the checkout button. DOM layer —
// line-item rules live in ../cart.js and money math in ../pricing.js.

import { canCheckout } from "../cart.js";
import { totalFor } from "../pricing.js";

export function renderCart(cart, els, discountCode) {
  const items = cart.list();
  els.cartItems.innerHTML = "";
  els.cartEmpty.style.display = items.length === 0 ? "block" : "none";

  for (const item of items) {
    const row = document.createElement("div");
    row.className = "cart-item";

    const label = document.createElement("span");
    label.textContent = item.name;

    const controls = document.createElement("span");
    controls.className = "qty-controls";

    const minus = document.createElement("button");
    minus.textContent = "−";
    minus.addEventListener("click", () => {
      cart.changeQty(item.id, -1);
      renderCart(cart, els, discountCode);
    });

    const qty = document.createElement("span");
    qty.textContent = String(item.qty);

    const plus = document.createElement("button");
    plus.textContent = "+";
    plus.addEventListener("click", () => {
      cart.changeQty(item.id, 1);
      renderCart(cart, els, discountCode);
    });

    const remove = document.createElement("button");
    remove.className = "remove-btn";
    remove.textContent = "Remove";
    remove.addEventListener("click", () => {
      cart.removeItem(item.id);
      renderCart(cart, els, discountCode);
    });

    controls.append(minus, qty, plus);
    row.append(label, controls, remove);
    els.cartItems.appendChild(row);
  }

  els.cartTotal.textContent = "$" + totalFor(items, discountCode).toFixed(2);
  els.checkoutBtn.disabled = !canCheckout(items);
}
