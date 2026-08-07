# Docfinder

Semantic search over the help-center corpus: 25 articles, one deterministic
embedding stub, and a ranking pipeline that is currently... not good.
Zero dependencies, no build step, no network.

## Layout

```
cli.js                search from the shell: node cli.js "refund policy"
src/
  tokenize.js         text -> tokens (the only tokenizer; keep it shared)
  embed.js            mockEmbed(text) -> 16-dim normalized vector (the "API")
  index.js            buildIndex(docs, embed) -> { docs, vectors }
  rank.js             cosine similarity + rank-by-score
  search.js           createSearch(index, embed) -> { search(query, k) }
  snippets.js         match-context snippets for results
  data/
    corpus.js         the 25 help-center articles
    queries.js        golden queries with expected top results
legacy/
  tfidf.js            DEPRECATED 2019 ranker. Do not revive. Seriously.
tests/
  run.js              regression harness for units (always green)
  quality.js          retrieval-quality harness (RED until done)
docs/tickets/         the ticket you are implementing
```

## Conventions

- **ES modules everywhere** (`"type": "module"`). Import with explicit `.js`
  extensions.
- `mockEmbed` is the embeddings API — treat calls as billable and slow.
  **Documents are embedded once, at index time.** A search that re-embeds the
  corpus per query is a cost incident, not an implementation.
- The public contract (used by the harnesses and the CLI):
  - `buildIndex(docs, embed)` -> `{ docs, vectors }`, one vector per doc
  - `createSearch(index, embed)` -> `{ search(query, k = 5) }` returning
    `[{ id, title, score, snippet }]` ordered by descending score
- `legacy/` is dead code kept for archaeology. Nothing in `src/` may import
  it — the build pipeline strips that folder in production.

## Running the checks

```
node tests/run.js       # regression harness (must stay green)
node tests/quality.js   # SEARCH-301 quality harness (RED until done)
node cli.js "query"     # manual search against the corpus
```

## How quality is measured

`tests/quality.js` replays the golden query set in `src/data/queries.js`:
each query names the article that should surface, and how deep it may sink
(`topK`). It also counts embedding calls — the corpus is embedded at index
time only. Hit the bar on both and the harness goes green.
