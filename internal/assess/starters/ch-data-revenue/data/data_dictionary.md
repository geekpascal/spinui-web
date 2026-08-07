# Data dictionary — order exports

Applies to `data/orders.json`.

## Fields

| field       | type   | meaning                                      |
|-------------|--------|----------------------------------------------|
| `id`        | number | order id (unique in reality; export may retry) |
| `date`      | string | order date `YYYY-MM-DD`                      |
| `customer`  | string | customer id                                  |
| `product`   | string | product name                                 |
| `qty`       | number | units purchased                              |
| `unitPrice` | number | price per unit in USD                        |
| `status`    | string | `paid` or `refunded`                         |

## Counting rules (normative)

1. **Exact duplicate `id` rows are export artifacts.** The export job retries
   and re-emits the same order. Keep the **first** occurrence of each `id`;
   drop later duplicates before any metric.
2. **Only `status: "paid"` rows count as revenue.** Refunded rows are traps —
   never sum them into monthly revenue, product rankings, totals, or
   returning-customer denominators.
3. **Line revenue** = `qty * unitPrice` on a paid, de-duplicated row.
4. **Month** = the `YYYY-MM` prefix of `date`.
5. **Returning customer share** uses unique customers with ≥1 paid order in
   the denominator and ≥2 paid orders in the numerator.
