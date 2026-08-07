// Board model: column definitions and card logic. DOM-free by design —
// ui/ renders what this module returns and store.js persists it.

export const COLUMNS = [
  { id: "todo", title: "To Do" },
  { id: "progress", title: "In Progress" },
  { id: "done", title: "Done" },
];

let seq = 0;

export function createCard({ title, description }) {
  seq += 1;
  return {
    id: `c-${Date.now()}-${seq}-${Math.floor(Math.random() * 1e6)}`,
    title: (title || "").trim(),
    description: (description || "").trim(),
    columnId: "todo",
    // Sub-millisecond logical counter keeps same-ms creations ordered.
    createdAt: Date.now() + seq / 1000,
  };
}

export function columnById(columnId) {
  return COLUMNS.find((c) => c.id === columnId) || null;
}

// Cards inside one column, oldest first (boards read top-down).
export function cardsInColumn(cards, columnId) {
  return cards
    .filter((card) => card.columnId === columnId)
    .sort((a, b) => a.createdAt - b.createdAt);
}

// Adjacent column for the ◀ ▶ move controls; null at the board edges.
export function neighborColumnId(columnId, direction) {
  const index = COLUMNS.findIndex((c) => c.id === columnId);
  if (index < 0) return null;
  const neighbor = COLUMNS[index + direction];
  return neighbor ? neighbor.id : null;
}
