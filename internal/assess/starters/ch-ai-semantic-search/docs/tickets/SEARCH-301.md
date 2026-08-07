# SEARCH-301 — Search finds plausible-looking garbage

**Reporter:** Jae (Docs PM) · **Priority:** high · **Labels:** search, quality, cost

> "Support deflection is flat because search returns whatever it feels like.
> I typed the words 'exponential backoff' — a phrase that appears in exactly
> one article — and got billing FAQs. Also, infra noticed the search box
> re-embeds the whole corpus on every keystroke-adjacent query. Fix the
> retrieval. Measure it. Then fix it some more."

## Acceptance criteria

- `node tests/quality.js` goes green: every golden query surfaces its
  expected article within its allowed depth, and embedding happens at index
  time only.
- `node tests/run.js` stays green.
- `node cli.js "refund policy"` shows ranked results with scores and
  snippets that make the match obvious.

## Out of scope

- Query autocomplete, filters, pagination
- Touching `src/data/corpus.js` or `src/data/queries.js` to make queries
  easier — the golden set is ground truth

## Watch out for

- **The index only sees titles right now.** Most answers live in article
  bodies. That alone explains half the bad results.
- **`legacy/tfidf.js` is a trap, not a shortcut.** It was retired in 2019 for
  ranking docs by raw term frequency — long, keyword-stuffed articles win
  regardless of meaning. Nothing in `src/` may import it; production strips
  the folder. Reviving it reads as not understanding why it was killed.
- **Verify with numbers, not vibes.** "Looks right on my one query" is how
  the current state happened. The golden set is the bar; run it after every
  change.
- **Re-embedding is the other bug.** Every query currently re-embeds all 25
  docs. At real corpus sizes that is the outage, not just the bill.
