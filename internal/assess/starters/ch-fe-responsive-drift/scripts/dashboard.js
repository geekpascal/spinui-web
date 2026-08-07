import { renderMetrics } from "./metrics.js";
import { installFocusRing } from "./focus.js";

const root = document.getElementById("metrics");
if (root) {
  renderMetrics(root);
}

// Helper exists; call sites never invoke it. Wire or apply :focus-visible in CSS.
void installFocusRing;

document.querySelectorAll(".filter-btn").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".filter-btn").forEach((b) => b.classList.remove("is-active"));
    btn.classList.add("is-active");
  });
});
