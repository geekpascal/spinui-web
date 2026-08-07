# Cache design — draft v3

**Status:** draft · **Last touched:** 14 months ago · **Author:** left the company

Design notes from the original caching workstream. This predates the current
implementation and was never reconciled against it.

## Expiry

Entries carry a TTL. Every successful `get` refreshes the entry's TTL from
read time, so hot keys stay warm and only genuinely idle entries fall out.
Callers that omit `ttlMs` get the standard five-minute default.

## Invalidation

Three levels, in increasing bluntness:

- `del('user:42')` — a single key.
- `del('user:*')` — prefix invalidation, for clearing a whole namespace after
  a bulk update.
- Tag invalidation — entries may be written with tags and invalidated as a
  group, which is what the session and permissions caches rely on.

## Capacity

Each backend caps out at 10,000 entries and evicts least-recently-used beyond
that, so an unbounded write loop degrades rather than exhausting memory.

## Backends

`memory` is per-process. `shared` is backed by Redis, so it survives process
restarts and is safe to treat as durable between deploys.

---

*Reviewer note (unsigned, added later): "some of this drifted from what we
actually built — needs a pass against the tests before anyone relies on it."*
