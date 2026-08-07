// SEARCH-301 retrieval-quality harness (docs/tickets/SEARCH-301.md).
// Replays the golden query set and counts embedding calls.
// This file is RED until retrieval is fixed. Run with: node tests/quality.js
//
// Contract (README > Conventions):
//   - buildIndex(docs, embed) embeds every document, once, at index time
//   - createSearch(index, embed).search(query, k) embeds ONLY the query —
//     never the corpus
//   - every golden query's expected article appears within its allowed topK
//   - results carry { id, title, score, snippet } in descending score order

import assert from "node:assert/strict";
import { buildIndex } from "../src/index.js";
import { createSearch } from "../src/search.js";
import { mockEmbed } from "../src/embed.js";
import { DOCS } from "../src/data/corpus.js";
import { GOLDEN_QUERIES } from "../src/data/queries.js";

// Counting wrapper: the embeddings bill, made visible.
let embedCalls = 0;
const embed = (text) => {
  embedCalls++;
  return mockEmbed(text);
};

const index = buildIndex(DOCS, embed);
const afterIndex = embedCalls;
assert.ok(
  afterIndex >= DOCS.length,
  `expected every doc embedded at index time, saw ${afterIndex} calls for ${DOCS.length} docs`,
);

const { search } = createSearch(index, embed);

for (const { q, expect, topK } of GOLDEN_QUERIES) {
  const before = embedCalls;
  const results = search(q, topK + 2);
  const spent = embedCalls - before;

  assert.ok(spent <= 1, `"${q}": search embedded ${spent} texts — the corpus must not be re-embedded per query`);

  assert.ok(results.length >= topK, `"${q}": not enough results`);
  for (let i = 1; i < results.length; i++) {
    assert.ok(results[i - 1].score >= results[i].score, `"${q}": results not in descending score order`);
  }
  const hit = results.slice(0, topK).find((r) => r.id === expect);
  assert.ok(
    hit,
    `"${q}": expected ${expect} in top ${topK}, got [${results.slice(0, topK).map((r) => r.id).join(", ")}]`,
  );
  assert.ok(typeof hit.snippet === "string" && hit.snippet.length > 0, `"${q}": result has no snippet`);
}

console.log(
  `tests/quality.js: SEARCH-301 quality checks passed (${GOLDEN_QUERIES.length} golden queries, ${afterIndex} index-time embeddings)`,
);
