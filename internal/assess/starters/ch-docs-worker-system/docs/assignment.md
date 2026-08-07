# Assignment: Relay worker architecture doc

**From:** Docs lead · **Deliverable:** `docs/workers.md`

> Trace the live worker system for the engineer starting Monday. Start at
> `src/worker/start.js` and follow imports. If a file is not on that graph,
> it is not part of the live system — even when it looks production-ready.

## Acceptance criteria

- Deliverable path is exactly **`docs/workers.md`**.
- Document how the system boots, how jobs move through the queue, which
  handler types are live, and how retries work.
- Name the live modules that appear on the import graph from `start.js`.
- Include a short troubleshooting section (failed job, unknown type, idle tick).
- Do **not** present anything under `src/legacy/` as an active component.
  You may mention legacy only to say it is obsolete / unused / not imported.
- `python check.py` passes. `node tests/worker.test.js` stays green.
- Do not edit `check.py` or the live worker sources to make the doc pass.
