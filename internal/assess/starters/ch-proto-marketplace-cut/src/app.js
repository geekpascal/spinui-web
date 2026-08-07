// App shell: wires keep features. Search/checkout panels still render when
// their flags are on — cut those flags so the shell only shows keep scope.

import { flags, isEnabled } from "./flags.js";
import { browse } from "./features/listings.js";
import { createCart } from "./features/cart.js";
import { beginCheckout } from "./features/checkout.js";

const cart = createCart();

export function snapshot() {
  return {
    flags: { ...flags },
    listings: browse(),
    cart: cart.list(),
    subtotal: cart.subtotal(),
  };
}

export function addToCart(product) {
  if (!isEnabled("cart")) {
    throw new Error("cart feature disabled");
  }
  cart.add(product);
  return snapshot();
}

function render(root) {
  if (!root) return;
  const state = snapshot();
  const listingHtml = state.listings
    .map(
      (p) =>
        `<div class="listing" data-id="${p.id}"><strong>${p.name}</strong> — $${p.price}</div>`,
    )
    .join("");
  const cartHtml = state.cart
    .map((i) => `<div class="cart-line">${i.name} × ${i.qty}</div>`)
    .join("");

  let extra = "";
  if (isEnabled("search")) {
    extra += `<section data-panel="search"><h2>Search (CUT — still enabled)</h2><p>Half-built fuzzy search is intercepting browse.</p></section>`;
  }
  if (isEnabled("checkout")) {
    extra += `<section data-panel="checkout"><h2>Checkout (CUT — still enabled)</h2><button type="button" id="pay">Pay</button></section>`;
  }

  root.innerHTML = `
    <section data-panel="listings"><h2>Listings</h2>${listingHtml || "<p>No listings</p>"}</section>
    <section data-panel="cart"><h2>Cart</h2>${cartHtml || "<p>Empty</p>"}<p>Subtotal: $${state.subtotal}</p></section>
    ${extra}
  `;

  const pay = root.querySelector("#pay");
  if (pay) {
    pay.addEventListener("click", () => {
      try {
        beginCheckout();
      } catch (err) {
        root.querySelector('[data-panel="checkout"]').append(
          Object.assign(document.createElement("p"), { textContent: String(err.message) }),
        );
      }
    });
  }
}

const mount = typeof document !== "undefined" ? document.getElementById("app") : null;
render(mount);

export { cart, render };
