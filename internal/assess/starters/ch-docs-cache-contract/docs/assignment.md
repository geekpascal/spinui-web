# Assignment: Kit cache behavioral contract

**From:** Docs lead · **Deliverable:** `docs/cache-contract.md`

> Document the cache behavioral contract that `tests/contract.js` enforces
> for both `memory` and `shared` backends. Every guarantee you write must be
> checkable against that suite (and the implementations under `src/cache/`).

## Acceptance criteria

- Deliverable path is exactly **`docs/cache-contract.md`**.
- Cover both backends and the shared method surface (`set`, `get`, `del`,
  `has`, `clear`).
- State TTL units (**milliseconds**) and that expiry is measured from
  **write** / `set` time.
- State that invalidation via `del` is **exact key** only.
- State that missing/expired `get` returns `null`.
- Call out at least one non-guarantee (something the suite does not promise).
- `python check.py` passes. Contract tests stay green.
- Do not edit `check.py` or the cache sources to invent behavior.

## Watch out

`docs/cache-design-draft.md` describes an earlier design. Some of it still
holds and some of it never shipped
for this codebase (sliding TTL on read, prefix invalidation, default TTL,
LRU). Copying them fails the verifier.
