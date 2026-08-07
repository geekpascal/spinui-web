// CartShop storefront.
const PRODUCTS = [
  { id: "p1", name: "Canvas Tote", price: 24.0 },
  { id: "p2", name: "Steel Bottle", price: 18.5 },
  { id: "p3", name: "Trail Socks", price: 9.0 },
  { id: "p4", name: "Field Notebook", price: 12.0 },
];

let cart = [];
let discountApplied = false;

const productListEl = document.getElementById("product-list");
const cartItemsEl = document.getElementById("cart-items");
const cartEmptyEl = document.getElementById("cart-empty");
const cartTotalEl = document.getElementById("cart-total");
const checkoutBtn = document.getElementById("checkout-btn");
const discountInput = document.getElementById("discount-input");
const discountBtn = document.getElementById("discount-btn");
const discountMsg = document.getElementById("discount-msg");

function renderProducts() {
  productListEl.innerHTML = "";
  for (const product of PRODUCTS) {
    const card = document.createElement("div");
    card.className = "product-card";

    const name = document.createElement("h3");
    name.textContent = product.name;

    const price = document.createElement("p");
    price.className = "price";
    price.textContent = "$" + product.price.toFixed(2);

    const btn = document.createElement("button");
    btn.textContent = "Add to cart";
    btn.addEventListener("click", () => addToCart(product.id));

    card.appendChild(name);
    card.appendChild(price);
    card.appendChild(btn);
    productListEl.appendChild(card);
  }
}

function addToCart(productId) {
  const existing = cart.find((item) => item.id === productId);
  if (existing) {
    existing.qty += 1;
  } else {
    const product = PRODUCTS.find((p) => p.id === productId);
    cart.push({ id: product.id, name: product.name, price: product.price, qty: 1 });
  }
  renderCart();
}

function changeQty(productId, delta) {
  const item = cart.find((i) => i.id === productId);
  if (!item) return;
  item.qty += delta;
  if (item.qty < 1) item.qty = 1;
  renderCart();
}

function removeItem(productId) {
  const idx = cart.findIndex((i) => i.id === productId);
  if (idx !== -1) {
    cart.splice(idx);
  }
  renderCart();
}

function applyDiscount(amount) {
  if (!discountApplied) return amount;
  return amount * 0.9;
}

function computeTotal() {
  let total = 0;
  for (const item of cart) {
    total += item.price;
  }
  return applyDiscount(applyDiscount(total));
}

function renderCart() {
  cartItemsEl.innerHTML = "";
  cartEmptyEl.style.display = cart.length === 0 ? "block" : "none";

  for (const item of cart) {
    const row = document.createElement("div");
    row.className = "cart-item";

    const label = document.createElement("span");
    label.textContent = item.name;

    const controls = document.createElement("div");
    controls.className = "qty-controls";

    const minus = document.createElement("button");
    minus.textContent = "−";
    minus.addEventListener("click", () => changeQty(item.id, -1));

    const qty = document.createElement("span");
    qty.textContent = item.qty;

    const plus = document.createElement("button");
    plus.textContent = "+";
    plus.addEventListener("click", () => changeQty(item.id, 1));

    const remove = document.createElement("button");
    remove.className = "remove-btn";
    remove.textContent = "Remove";
    remove.addEventListener("click", () => removeItem(item.id));

    controls.appendChild(minus);
    controls.appendChild(qty);
    controls.appendChild(plus);
    row.appendChild(label);
    row.appendChild(controls);
    row.appendChild(remove);
    cartItemsEl.appendChild(row);
  }

  cartTotalEl.textContent = "$" + computeTotal().toFixed(2);
  checkoutBtn.disabled = cart.length > 0;
}

discountBtn.addEventListener("click", () => {
  const code = discountInput.value.trim().toUpperCase();
  if (code === "SAVE10") {
    discountApplied = true;
    discountMsg.textContent = "SAVE10 applied — 10% off.";
  } else {
    discountApplied = false;
    discountMsg.textContent = code ? "Invalid code." : "";
  }
  renderCart();
});

checkoutBtn.addEventListener("click", () => {
  alert("Order placed! Total: " + cartTotalEl.textContent);
  cart = [];
  discountApplied = false;
  discountInput.value = "";
  discountMsg.textContent = "";
  renderCart();
});

renderProducts();
renderCart();
