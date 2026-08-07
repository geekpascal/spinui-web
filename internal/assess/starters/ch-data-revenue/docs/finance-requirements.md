# Finance requirements — Homeware Co. H1 dashboard

## Definitions (law — mirrors data/data_dictionary.md)

1. **De-dupe by `id` first** (keep first occurrence). Export retries create
   duplicate rows.
2. **Line revenue** = `qty * unitPrice`.
3. **Only `status: "paid"` rows count.** `refunded` rows are excluded from
   every metric (monthly revenue, product ranking, returning share, totals).
   Summing refunds as revenue is an automatic fail.
4. **Revenue by month** groups paid orders by `YYYY-MM` of `date`.
5. **Top 5 products** ranks by summed paid line revenue, descending.
6. **Returning customer share** =
   (unique customers with ≥2 paid orders) /
   (unique customers with ≥1 paid order) × 100,
   rounded to 1 decimal place.

## Deliverables

Implement the stubs in `src/aggregate.js`, then render monthly revenue as a
chart (not a table), top 5 ranked with dollar amounts, and the returning
share on the dashboard.
