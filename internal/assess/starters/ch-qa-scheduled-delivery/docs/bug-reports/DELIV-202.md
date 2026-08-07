# DELIV-202 — Duplicate send + cancel race

**Severity:** P1

## Duplicate

`Promise.all([deliver(id), deliver(id)])` invokes `send` twice. Deliveries
must be idempotent per job id — exactly one caller may run `send`, and exactly
one result may report `sent: true`.

## Cancel race

1. Start `deliver(id)` with a slow `send` that parks on a gate.
2. Once `send` has started (in flight), call `cancel(id)`.
3. Release the gate and await the deliver promise.

Expected: `result.sent === false` and job status `cancelled`. An in-flight
`send` may still run to completion, but the queue must not report a successful
delivery afterward.

These bugs interact: without in-flight / completed tracking, cancel cannot
override a deliver that already passed the pre-await cancelled check.
