# OrderDesk

A tiny order-management API for a small warehouse. Pure Node.js — no Express,
no dependencies, nothing to install. Handlers return plain `{ status, body }`
objects so the whole service is testable without a running HTTP server.

## Layout

```
src/
  server.js       HTTP entry point (node:http) — npm start
  routes.js       method+path -> handler name matching
  handlers.js     the API handlers. listOrders works; getOrder and
                  createOrder are unfinished stubs (ORDERDESK-58)
  store.js        in-memory order store (works — don't rewrite it)
  catalog.js      loads item prices from data/catalog.json
data/
  catalog.json    item catalog: name -> unit price
tests/
  run.js          regression harness for what already works (always green)
  orders.js       acceptance harness for ORDERDESK-58 (RED until done)
docs/tickets/     the ticket you are implementing
```

## Conventions

- **Handlers never touch HTTP.** They take plain input and return
  `{ status, body }`. `server.js` is the only file that knows about
  `node:http`; `routes.js` is the only file that knows about URL shapes.
- The store is in-memory and shared module-wide. Tests reset it between
  cases via `resetOrders()`.
- ES modules everywhere (`"type": "module"` in package.json). Import with
  explicit `.js` extensions.
- Prices come from `data/catalog.json` via `src/catalog.js` — never
  hardcode a price into a handler.

## Running the checks

```
node tests/run.js       # regression harness (must stay green)
node tests/orders.js    # acceptance harness for ORDERDESK-58 (RED until done)
npm start               # serve on http://localhost:3000
```

## API contract

| Method | Path          | Success                          | Failure                     |
| ------ | ------------- | -------------------------------- | --------------------------- |
| GET    | `/orders`     | `200` `[order, ...]`             | —                           |
| GET    | `/orders/:id` | `200` `order`                    | `404` `{error:"not found"}` |
| POST   | `/orders`     | `201` `order`                    | `400` `{error:"<why>"}`     |

An order is `{ id, item, qty, total }` where `total = qty * unit price`,
rounded to 2 decimal places. `POST /orders` accepts a JSON body
`{ item, qty }`: `item` must exist in the catalog, `qty` must be a positive
integer. Rejected orders are never stored.
