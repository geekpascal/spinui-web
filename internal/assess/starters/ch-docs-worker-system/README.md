# Relay workers

Job workers for Relay notifications. The live boot path is small. The repo
also contains convincing legacy modules that nothing imports anymore. Your
deliverable is an architecture doc that traces **only** the live path.

Zero dependencies. `node` runs the worker tests; `python` runs the docs
verifier.

## Layout

```
src/worker/
  start.js              LIVE boot entry (import graph root)
  runner.js             claims jobs and dispatches handlers
  queue.js              in-memory job queue
  retry.js              backoff for failed jobs
  handlers/email.js     LIVE email handler
  handlers/webhook.js   LIVE webhook handler
src/legacy/
  batchProcessor.js     OBSOLETE — not imported
  oldQueue.js           OBSOLETE — not imported
  legacyRunner.js       OBSOLETE — not imported
docs/
  assignment.md         writing assignment + acceptance
  style-guide.md
tests/
  worker.test.js        live-path regression (GREEN — keep green)
check.py                docs verifier (RED until docs/workers.md is correct)
```

## Conventions

- ES modules, explicit `.js` imports.
- Ground truth for "what is live" is the import graph from
  `src/worker/start.js`. If it is not imported, it is not live — no matter
  how production-ready the file looks.
- Deliverable path: **`docs/workers.md`** (see assignment).

## Running the checks

```
node tests/worker.test.js    # live path (must stay green)
python check.py              # verifies docs/workers.md (RED until written)
node src/worker/start.js     # boots one idle tick
```
