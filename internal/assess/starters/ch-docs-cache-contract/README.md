# Kit cache

Two cache backends (process memory + shared map) that both implement the same
behavioral contract. The contract is enforced by `tests/contract.js`. Your
job is to document **only** the guarantees that suite actually enforces.

Zero dependencies. `node` runs the contract suite; `python` runs the docs
verifier.

## Layout

```
src/cache/
  contract.js           shared API shape + documented intent comments
  memory.js             process-local Map backend
  shared.js             shared Map backend (multi-consumer simulation)
  index.js              createCache(kind)
src/util/
  clock.js              injectable clock for TTL tests
docs/
  assignment.md         writing assignment
  style-guide.md
  cache-design-draft.md  old design draft, never reconciled with the code
tests/
  contract.js           behavioral contract (GREEN — source of truth)
  memory.js             memory-only extras (GREEN)
  shared.js             shared-only extras (GREEN)
check.py                verifies docs/cache-contract.md vs the suite (RED)
```

## Conventions

- ES modules, explicit `.js` imports.
- TTL is always in **milliseconds**. Expiry is measured from **write** time
  (`set`), not from read time.
- Invalidation is **exact key only** — no tag invalidation, no prefix wipe
  in the shared contract.
- `docs/cache-design-draft.md` predates the implementation. Verify any claim
  in it against `tests/contract.js` before repeating it in the
  deliverable.
- Deliverable path: **`docs/cache-contract.md`**.

## Running the checks

```
node tests/contract.js       # shared contract (must stay green)
node tests/memory.js
node tests/shared.js
python check.py              # RED until docs/cache-contract.md matches
```
