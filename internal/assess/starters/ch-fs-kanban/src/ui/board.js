// Renders the whole board: one section per column.

import { COLUMNS, cardsInColumn } from "../model.js";
import { renderColumn } from "./column.js";

export function renderBoard(container, cards, handlers) {
  container.replaceChildren();
  for (const column of COLUMNS) {
    container.appendChild(
      renderColumn(column, cardsInColumn(cards, column.id), handlers),
    );
  }
}
