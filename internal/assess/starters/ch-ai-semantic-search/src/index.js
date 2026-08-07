// buildIndex(docs, embed) -> { docs, vectors }
//
// The index is built once and reused. What you embed here decides what the
// search can find — currently titles only, which is half of SEARCH-301.

export function buildIndex(docs, embed) {
  const vectors = docs.map((doc) => embed(doc.title));
  return { docs: [...docs], vectors };
}
