// createSearch(index, embed) -> { search(query, k) }
//
// Contract (README): search(query, k = 5) returns
// [{ id, title, score, snippet }] ordered by descending score.

import { rank } from "./rank.js";
import { makeSnippet } from "./snippets.js";

export function createSearch(index, embed) {
  function search(query, k = 5) {
    // BUG (SEARCH-301): re-embeds the entire corpus on every query. The
    // vectors already live in the index — that is what it is for.
    const liveVectors = index.docs.map((doc) => embed(doc.title));
    const queryVector = embed(query);
    return rank(queryVector, liveVectors)
      .slice(0, k)
      .map(({ i, score }) => ({
        id: index.docs[i].id,
        title: index.docs[i].title,
        score,
        snippet: makeSnippet(index.docs[i], query),
      }));
  }

  return { search };
}
