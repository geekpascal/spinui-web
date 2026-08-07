import { renderOverview } from "./components/overview.js";
import { renderAnalytics } from "./components/analytics.js";

const viewRoot = document.getElementById("view-root");
const viewTitle = document.getElementById("view-title");
const navItems = document.querySelectorAll(".nav-item");

function showView(name) {
  navItems.forEach((n) => n.classList.toggle("active", n.dataset.view === name));
  if (viewTitle) viewTitle.textContent = name[0].toUpperCase() + name.slice(1);

  if (name === "overview") {
    renderOverview(viewRoot);
    return;
  }
  if (name === "analytics") {
    try {
      renderAnalytics(viewRoot);
    } catch (err) {
      viewRoot.innerHTML = `<div class="panel"><p class="panel-empty">${String(err.message || err)}</p></div>`;
    }
    return;
  }
  viewRoot.innerHTML = `<div class="panel"><p class="panel-empty">Settings coming soon.</p></div>`;
}

navItems.forEach((item) => {
  item.addEventListener("click", () => showView(item.dataset.view));
});

showView("overview");
