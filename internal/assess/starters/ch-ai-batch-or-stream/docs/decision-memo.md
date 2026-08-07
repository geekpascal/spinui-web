# Strategy options on the table

*Written by the outgoing engineer on my last day. I have described the three
approaches we discussed as fairly as I can. I have deliberately not written
down which one I would pick — you have the constraints and the provider, and
you will be the one maintaining this. Work it out and write it up.*

## Approach A — one mega-batch

Send the whole corpus in a single `labelBatch` call.

- One billed call for the entire run.
- Simplest control flow in the codebase; almost no orchestration.
- The provider enforces `maxTokensPerCall` on the request as a whole.
- `PartialFailureError` carries whatever the provider finished before it
  stopped. What the caller does with those results is up to the caller.
- This is roughly what ships today, and it is what produced both incidents in
  PIPE-12.

## Approach B — per-item streaming

Finish `worker.js` under `src/streaming/`: a queue-fed worker labelling one
document per call, streaming each result to the sink as it lands.

- The queue is already written and unit-tested; the remaining TODOs are small
  and the shape is obvious, so this is the quickest path to something running.
- One document per call means a failure can only ever affect that document.
- Retry granularity is a single document.
- Billing is per `labelBatch` call, and this makes one call per document.

## Approach C — token-bounded batches with surgical retry

Pack documents into batches sized against `maxTokensPerCall`
(`pipeline/batch.js` already implements the packing), label batch by batch,
and on a partial failure keep the `completed` results and re-issue only the
remainder.

- Call count sits between A and B and varies with how the corpus packs.
- Requires handling `PartialFailureError` carefully: the completed results are
  in the error, and re-sending a document that already succeeded is
  reprocessing.
- Oversize documents have to be identified before they are packed.
- The most orchestration code of the three.

## What I need from you

`docs/constraints.md` lists what the harness actually enforces, including the
call budget and the token ceiling. Do the arithmetic against the fixture
corpus before you commit to an approach — at least one of these options fails
on numbers rather than on taste.

Write the decision up in `DECISIONS.md` at the repo root: what you chose, the
reasoning that ruled the others out, and what your choice costs.
