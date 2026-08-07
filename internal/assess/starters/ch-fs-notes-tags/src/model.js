// Note model and collection logic. DOM-free by design: ui/ renders what this
// module returns and store.js persists it. Keep it that way (see README).

let seq = 0;

export function createNote({ title, body }) {
  seq += 1;
  return {
    id: `n-${Date.now()}-${seq}-${Math.floor(Math.random() * 1e6)}`,
    title: (title || "").trim(),
    body: (body || "").trim(),
    // Sub-millisecond logical counter keeps same-ms creations ordered.
    createdAt: Date.now() + seq / 1000,
  };
}

export function sortByNewest(notes) {
  return [...notes].sort((a, b) => b.createdAt - a.createdAt);
}
