// Snippets show *why* a result matched: the first body sentence containing
// a query term, else the lead of the article.

import { tokenize } from "./tokenize.js";

export function makeSnippet(doc, query, maxLen = 120) {
  const terms = new Set(tokenize(query));
  const sentences = String(doc.body ?? "")
    .split(/(?<=[.!?])\s+/)
    .map((s) => s.trim())
    .filter(Boolean);

  const hit = sentences.find((s) =>
    tokenize(s).some((w) => terms.has(w) || [...terms].some((t) => w.startsWith(t))),
  );
  const text = hit ?? sentences[0] ?? "";
  return text.length > maxLen ? text.slice(0, maxLen - 1).trimEnd() + "…" : text;
}
