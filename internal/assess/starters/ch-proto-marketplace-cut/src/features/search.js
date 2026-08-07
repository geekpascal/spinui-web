// Fuzzy product search. Half-built: the tokenizer was never finished.

export function fuzzyFilter(products, query) {
  const raw = String(query ?? "");
  // The WIP tokenizer emits a token even for an empty query, and then
  // requires every token to match a real substring — so browsing with no
  // query matches nothing instead of everything.
  const tokens = raw.toLowerCase().split(/\s+/);
  return products.filter((p) => {
    const hay = `${p.name} ${(p.tags || []).join(" ")}`.toLowerCase();
    return tokens.every((t) => t.length > 0 && hay.includes(t));
  });
}

export function searchStatus() {
  return "half-built";
}
