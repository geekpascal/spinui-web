// One board column: header with title + card count, then the cards.

import { el } from "../utils/dom.js";
import { renderCard } from "./card.js";

export function renderColumn(column, cards, handlers) {
  const section = el("section", "column");
  section.dataset.columnId = column.id;

  const header = el("header", "column-header");
  header.appendChild(el("h2", "column-title", column.title));
  header.appendChild(el("span", "column-count", String(cards.length)));
  section.appendChild(header);

  const list = el("div", "column-cards");
  if (cards.length === 0) {
    list.appendChild(el("p", "column-empty", "No cards here yet."));
  }
  for (const card of cards) {
    list.appendChild(renderCard(card, handlers));
  }
  section.appendChild(list);

  return section;
}
