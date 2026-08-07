# DocLabel pipeline

Bulk document labeling: documents in, one label per document out, provider
bill at the end. The current orchestrator sends everything in one mega-batch
and loses all completed work when anything fails — that is the bug class you
are here to fix. Zero dependencies, no build step, no network: the labeling
provider is mocked in-repo (`src/provider.js`).

## Layout

```
cli.js                  run the pipeline over the fixture corpus: node cli.js
src/
  provider.js           mock labeling provider (billing, limits, flaky doc)
  pipeline/
    ingest.js           loads the corpus, annotates token counts
    transform.js        labels one batch of documents via the provider
    batch.js            chunkByTokens: pack docs into token-bounded batches
    sink.js             collects batch results, restores input order
    status.js           result status constants (labeled / skipped)
    run.js              runPipeline orchestrator (currently: one mega-batch)
  streaming/
    queue.js            FIFO queue (finished, unit-tested)
    worker.js           per-item streaming worker (PARTIAL — see the memo)
  util/tokens.js        the token counter everything shares
data/
  documents.js          the fixture corpus: 15 docs, one of them huge
tests/
  run.js                regression harness for units (always green)
  pipeline.js           behavioral acceptance harness (RED until done)
docs/
  constraints.md        the non-negotiables — read before designing
  decision-memo.md      the three approaches that were considered
  tickets/PIPE-12.md    the ticket you are implementing
DECISIONS.md            YOU write this — the strategy choice is the assessment
```

## Conventions

- **ES modules everywhere** (`"type": "module"`). Import with explicit `.js`
  extensions.
- The provider is injected and treated as remote, billed, and fallible:
  `provider.labelBatch(docs) -> Promise<Array<{ id, label }>>`. Its limits
  are on `provider.maxTokensPerCall`; its bill is on `provider.stats()`.
- The public contract (used by the harness and CLI):
  `runPipeline({ documents, provider })` resolves to exactly one result per
  input document — `{ id, label, status }` — in input order. It never
  rejects because the provider misbehaved.
- `docs/constraints.md` is binding. The decision memo describes the options
  without ranking them; the arithmetic is yours to do.

## Running the checks

```
node tests/run.js       # regression harness (must stay green)
node tests/pipeline.js  # PIPE-12 behavioral harness (RED until done)
node cli.js             # end-to-end run over the fixture corpus
```

## DECISIONS.md

The strategy choice *is* the assessment. Write `DECISIONS.md` at the repo
root: which processing strategy you chose, what ruled the other two out, and
how you handle the oversize document.
