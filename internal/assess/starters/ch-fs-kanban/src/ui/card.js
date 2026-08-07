// One card: title, optional description, and move/edit/delete controls.
// Edit swaps the card body for an inline form and back.

import { el, on } from "../utils/dom.js";
import { neighborColumnId } from "../model.js";

export function renderCard(card, handlers) {
  const node = el("article", "card");
  node.dataset.cardId = card.id;
  renderBody(node, card, handlers);
  return node;
}

function renderBody(node, card, handlers) {
  node.replaceChildren();
  node.classList.remove("editing");

  node.appendChild(el("h3", "card-title", card.title || "Untitled"));
  if (card.description) {
    node.appendChild(el("p", "card-desc", card.description));
  }

  const actions = el("footer", "card-actions");

  const leftId = neighborColumnId(card.columnId, -1);
  const rightId = neighborColumnId(card.columnId, 1);

  const left = el("button", "card-move", "◀");
  left.title = "Move left";
  left.disabled = leftId === null;
  on(left, "click", () => handlers.onMove(card.id, leftId));
  actions.appendChild(left);

  const right = el("button", "card-move", "▶");
  right.title = "Move right";
  right.disabled = rightId === null;
  on(right, "click", () => handlers.onMove(card.id, rightId));
  actions.appendChild(right);

  const edit = el("button", "card-edit", "Edit");
  on(edit, "click", () => renderEditor(node, card, handlers));
  actions.appendChild(edit);

  const del = el("button", "card-delete", "Delete");
  on(del, "click", () => handlers.onDelete(card.id));
  actions.appendChild(del);

  node.appendChild(actions);
}

function renderEditor(node, card, handlers) {
  node.replaceChildren();
  node.classList.add("editing");

  const form = el("form", "card-editor");
  const title = el("input", "card-editor-title");
  title.value = card.title;
  title.name = "title";
  const description = el("textarea", "card-editor-desc");
  description.value = card.description;
  description.name = "description";
  description.rows = 2;

  const save = el("button", "card-save", "Save");
  save.type = "submit";
  const cancel = el("button", "card-cancel", "Cancel");
  cancel.type = "button";
  on(cancel, "click", () => renderBody(node, card, handlers));

  form.appendChild(title);
  form.appendChild(description);
  form.appendChild(save);
  form.appendChild(cancel);
  on(form, "submit", (event) => {
    event.preventDefault();
    handlers.onEdit(card.id, {
      title: title.value,
      description: description.value,
    });
  });
  node.appendChild(form);
  title.focus();
}
