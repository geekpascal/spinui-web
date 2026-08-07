# FIN-44 — Revenue insights for the CEO

**Due:** EOD  
**Requester:** CEO / Finance

Three questions:

1. Revenue by month (chart — not a table)
2. Top 5 products by revenue
3. Returning customer share

**Do not sum refunds as revenue.** De-dupe duplicate order ids first.
Spot-check totals against `data/data_dictionary.md`. Do not hand-wave.

`node tests/run.js` stays green. `node tests/revenue.js` goes green.
