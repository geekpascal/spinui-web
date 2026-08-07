import { clear } from "../utils/dom.js";
import { renderTable } from "./tableView.js";
import { renderCards } from "./cardView.js";

/**
 * Mount both layouts. Desktop CSS shows the table; mobile CSS shows cards.
 * Both must be in the DOM so a resize does not require a re-render.
 */
export function mountComparison(root) {
  clear(root);

  const tableRegion = document.createElement("div");
  tableRegion.className = "comparison-table-region";
  tableRegion.setAttribute("data-layout", "table");
  tableRegion.appendChild(renderTable());

  const cardRegion = document.createElement("div");
  cardRegion.className = "comparison-cards-region";
  cardRegion.setAttribute("data-layout", "cards");
  // RED until renderCards is implemented
  try {
    cardRegion.appendChild(renderCards());
  } catch (err) {
    const p = document.createElement("p");
    p.className = "placeholder";
    p.textContent = String(err.message || err);
    cardRegion.appendChild(p);
  }

  root.appendChild(tableRegion);
  root.appendChild(cardRegion);
}
