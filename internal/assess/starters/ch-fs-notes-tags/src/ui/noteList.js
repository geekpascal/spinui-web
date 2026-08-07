// Renders the notes list and wires delete buttons.

import { el, on } from "../utils/dom.js";

export function renderNoteList(container, notes, { onDelete }) {
  container.replaceChildren();
  if (notes.length === 0) {
    container.appendChild(el("p", "empty", "No notes yet."));
    return;
  }
  for (const note of notes) {
    const card = el("article", "note");
    card.appendChild(el("h3", "note-title", note.title || "Untitled"));
    card.appendChild(el("p", "note-body", note.body));
    const del = el("button", "note-delete", "Delete");
    on(del, "click", () => onDelete(note.id));
    card.appendChild(del);
    container.appendChild(card);
  }
}
