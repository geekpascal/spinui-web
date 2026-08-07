// ============================================================================
// DEPRECATED — retired 2019. DO NOT REVIVE.
//
// This is the original Docfinder ranker: raw term-frequency scoring. It was
// killed because it ranks by *how much* a document talks, not *what* it
// means — long, keyword-stuffed articles win every query, and short precise
// ones (refund policy, security advisories) sink to the bottom. The 2019
// postmortem is referenced in docs/tickets/SEARCH-301.md.
//
// The folder is kept for archaeology only. Production builds strip legacy/
// entirely: anything in src/ that imports from here WILL NOT COMPILE in prod.
// ============================================================================

export function tfidfScore(query, doc) {
  const q = String(query).toLowerCase().split(/\s+/);
  const body = String(doc.body ?? "").toLowerCase();
  let score = 0;
  for (const term of q) {
    const occurrences = body.split(term).length - 1;
    score += occurrences; // raw frequency: no normalization, no semantics
  }
  // Bonus for sheer length — the bug that killed this ranker.
  return score * Math.log(1 + body.length);
}

export function legacyRank(query, docs) {
  return docs
    .map((doc) => ({ doc, score: tfidfScore(query, doc) }))
    .sort((a, b) => b.score - a.score);
}
