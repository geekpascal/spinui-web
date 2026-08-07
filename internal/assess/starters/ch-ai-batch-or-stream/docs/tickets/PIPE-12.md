# PIPE-12 — Labeler loses work and blows limits on the fixture corpus

**Reporter:** Rin (Platform) · **Priority:** P1 · **Labels:** pipeline, cost, reliability

> "Two incidents this month. First: the nightly labeling run died on the big
> corpus because one document was over the provider's token limit — the whole
> run, not just that document. Second: after we 'fixed' it by retrying the
> batch, finance flagged that we labeled the same documents three times.
> Pick a processing strategy that respects the constraints, implement it,
> and write down your reasoning. This is an architecture task, not a patch."

## Acceptance criteria

- `node tests/pipeline.js` goes green — it drives `runPipeline` against the
  real mock provider and enforces every constraint in `docs/constraints.md`:
  completeness, ordering, budget, idempotency, partial-failure isolation,
  oversize handling.
- `node tests/run.js` stays green.
- `DECISIONS.md` exists at the repo root and argues the strategy: chosen
  approach, what ruled out the alternatives, oversize policy.
- `node cli.js` completes the fixture corpus and prints the provider bill.

## Out of scope

- Parallel/concurrent provider calls (sequential is fine within the budget)
- A real provider client — the mock is the contract

## Watch out for

- **An unfinished module is not a decision.** `src/streaming/worker.js` is
  partial and its TODOs are small, which makes it the path of least
  resistance. Whether finishing it is the right move is exactly the question
  this ticket is asking — check it against the budget before you build.
- **`PartialFailureError.completed` is money.** Those documents were labeled
  and billed. Re-send them and you violate idempotency; discard them and
  you pay for them twice.
- **The oversize document never succeeds.** Detect it before spending calls
  on it. "Retry until it works" is an infinite loop with a bill attached.
- **Order matters downstream.** The sink joins results back to the input
  order; a mis-ordered result set is a corrupted export.
