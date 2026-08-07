import { FEATURES, PLANS } from "../data/plans.js";
import { el } from "../utils/dom.js";

/**
 * Desktop comparison table. Returns a <table> element.
 * Currently incomplete: missing scope/headers wiring the harness expects.
 */
export function renderTable() {
  const table = el("table", { className: "plan-table" });
  const thead = el("thead");
  const headRow = el("tr");
  headRow.appendChild(el("th", { text: "Feature" }));
  for (const plan of PLANS) {
    headRow.appendChild(el("th", { text: `${plan.name} — $${plan.price}/mo` }));
  }
  thead.appendChild(headRow);
  table.appendChild(thead);

  const tbody = el("tbody");
  for (const feature of FEATURES) {
    const row = el("tr");
    row.appendChild(el("th", { text: feature }));
    for (const plan of PLANS) {
      row.appendChild(el("td", { text: plan.values[feature] }));
    }
    tbody.appendChild(row);
  }
  table.appendChild(tbody);
  return table;
}
