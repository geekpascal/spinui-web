// Entry point: wires the DOM-free core (cart.js, pricing.js) to the views.

import { PRODUCTS, findProduct } from "./products.js";
import { createCart } from "./cart.js";
import { renderProducts } from "./ui/productView.js";
import { renderCart } from "./ui/cartView.js";

const cart = createCart();
let discountCode = null;

const els = {
  productList: document.getElementById("product-list"),
  cartItems: document.getElementById("cart-items"),
  cartEmpty: document.getElementById("cart-empty"),
  cartTotal: document.getElementById("cart-total"),
  checkoutBtn: document.getElementById("checkout-btn"),
  discountForm: document.getElementById("discount-form"),
  discountInput: document.getElementById("discount-input"),
  discountMsg: document.getElementById("discount-msg"),
};

function refresh() {
  renderCart(cart, els, discountCode);
}

renderProducts(PRODUCTS, els.productList, (id) => {
  cart.add(findProduct(id));
  refresh();
});

els.discountForm.addEventListener("submit", (event) => {
  event.preventDefault();
  discountCode = els.discountInput.value.trim() || null;
  els.discountMsg.textContent = discountCode
    ? "Code applied: " + discountCode
    : "";
  refresh();
});

els.checkoutBtn.addEventListener("click", () => {
  alert("Order placed! Total: " + els.cartTotal.textContent);
});

refresh();
