// Renders the product grid. DOM layer — all cart logic lives in ../cart.js.

export function renderProducts(products, container, onAdd) {
  container.innerHTML = "";
  for (const product of products) {
    const card = document.createElement("div");
    card.className = "product-card";

    const name = document.createElement("h3");
    name.textContent = product.name;

    const price = document.createElement("p");
    price.className = "price";
    price.textContent = "$" + product.price.toFixed(2);

    const btn = document.createElement("button");
    btn.textContent = "Add to cart";
    btn.addEventListener("click", () => onAdd(product.id));

    card.append(name, price, btn);
    container.appendChild(card);
  }
}
