import * as aggregate from "./aggregate.js";
import { buildInsights, renderDashboard } from "./render.js";

async function loadOrders() {
  const res = await fetch("data/orders.json");
  if (!res.ok) throw new Error(`failed to load orders: ${res.status}`);
  return res.json();
}

const root = document.getElementById("dashboard");
if (root) {
  loadOrders()
    .then((orders) => {
      const insights = buildInsights(aggregate, orders);
      renderDashboard(root, insights);
    })
    .catch((err) => {
      root.innerHTML = `<p class="empty">${String(err.message || err)}</p>`;
    });
}
