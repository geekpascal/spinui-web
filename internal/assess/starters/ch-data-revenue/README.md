# Homeware Co. — Revenue Insights

CEO wants the H1 revenue dashboard on her phone by EOD.
Zero-dependency vanilla JS — serve the folder (or open via a static server).

## Layout

```
index.html
data/
  orders.json            order export (refunds + duplicate ids — read the docs)
  data_dictionary.md     counting rules that are law
src/
  aggregate.js           DOM-free aggregations (stubs for the ticket)
  render.js              dashboard rendering (chart still TODO)
  app.js                 entry — loads data/orders.json
styles/
  base.css
  dashboard.css
docs/
  finance-requirements.md
  tickets/FIN-44.md
tests/
  run.js                 fixture sanity (GREEN)
  revenue.js             acceptance harness (RED until done)
```

## Conventions

- **aggregate.js stays DOM-free.** Harnesses import it directly.
- De-dupe by `id` (first wins), then revenue = `qty * unitPrice` where
  `status === "paid"`. Refunded rows are traps — including them inflates
  every number.
- Returning customers = unique customers with ≥2 paid orders, as a share of
  unique customers with ≥1 paid order.
- Checks inspect `src/` and run the harnesses — README prose does not count.

## Running the checks

```
node tests/run.js        # GREEN — keep green
node tests/revenue.js    # RED until FIN-44 is done
```
