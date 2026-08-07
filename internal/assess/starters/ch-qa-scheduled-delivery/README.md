# ParcelTime

Scheduled delivery engine for ParcelTime logistics. Works fine in UTC on a
happy path. Production tickets say otherwise near DST boundaries, on
double-clicks, and when a cancel races the send. Zero dependencies.

## Layout

```
cli.js
src/
  scheduler.js        schedule(id, localIso, zone) -> job
  timezone.js         zone offset + DST helpers (buggy)
  queue.js            enqueue / deliverOnce / cancel (races + dupes)
  notifications.js    user-facing notify helper (decoy "bug")
  deliver.js          orchestrates schedule -> queue -> notify
data/
  fixtures.js         timezone / DST / cancel cases
docs/
  incident-timeline.md
  bug-reports/DELIV-201.md   timezone
  bug-reports/DELIV-202.md   duplicate + cancel race
  bug-reports/DELIV-203.md   decoy — NOT root cause
tests/
  run.js              happy-path UTC regressions (GREEN — keep green)
  boundary.js         boundary + interaction harness (RED)
```

## Conventions

- ES modules, explicit `.js` imports. No `Date#toLocaleString` for math —
  use `timezone.js` offsets.
- Jobs store `at` as a UTC ISO string ending in `Z`.
- `deliverOnce` must be idempotent per job id. Cancelled jobs must not send
  even if a delivery promise is already in flight.
- Read the incident timeline before chasing DELIV-203 — it is a decoy.

## Running the checks

```
node tests/run.js         # happy UTC path (must stay green)
node tests/boundary.js    # DST / dupes / cancel race (RED until fixed)
node cli.js
```
