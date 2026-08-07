# ORDERDESK-58 — Finish the order endpoints

**Reporter:** Marisol (warehouse ops) · **Priority:** high · **Labels:** api, bug

> "Getting an order and creating an order both return 500 right now. Listing
> works fine, so the plumbing is okay — the two handlers were just never
> finished. The test suite tells you exactly what 'right' looks like. Make it
> green and please don't break what's already working."

## Acceptance criteria

- `getOrder(id)` returns `{ status: 200, body: order }` for a stored order,
  and `{ status: 404, body: { error: "not found" } }` for anything else.
- `createOrder({ item, qty })` validates input:
  - `item` must be a key in the catalog (`src/catalog.js`, data in
    `data/catalog.json`)
  - `qty` must be a **positive integer** — see "Watch out for" below
- Invalid input returns `{ status: 400, body: { error: "<why>" } }` and is
  **never stored**.
- Valid input is stored via the existing store and returns
  `{ status: 201, body: order }` where the order is `{ id, item, qty, total }`
  and `total = qty * unit price`, rounded to 2 decimal places.
- `node tests/run.js` stays green. `node tests/orders.js` goes green — it is
  the acceptance harness; read it before writing the handlers.

## Out of scope

- Persistence across restarts (the store is in-memory on purpose)
- Update/delete endpoints

## Watch out for

- **Coercion traps.** `"3"` is not a valid qty — it is a string. `1.5` is not
  a valid qty either. Check `Number.isInteger`, don't parse-and-hope.
- **Float dust.** `3 * 9.99` is not exactly `29.97`. Round to 2 decimals —
  `Math.round(total * 100) / 100` is the house style.
- **Don't store rejects.** The harness counts orders after firing invalid
  payloads; anything stored on a 400 fails it.
- The harness files are the contract and they are integrity-locked. Read
  them, implement against them, never edit them.
