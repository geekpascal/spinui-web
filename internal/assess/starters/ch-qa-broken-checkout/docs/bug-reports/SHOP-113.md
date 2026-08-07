# SHOP-113 — SAVE10 takes off 19%, not 10%

**Reporter:** Priya (Marketing) · **Priority:** P1 · **Labels:** bug, money, promo
**Affected area:** `src/pricing.js`

## What users are telling us

> "Your SAVE10 email says 10% off. My $50 order came to $40.50. That's
> 19% off. Finance noticed the promo is burning double the budget it was
> approved for."

## Repro

1. Add $30 of products to the cart.
2. Apply code `SAVE10`.
   - **Expected:** total $27.00 — the code is a single 10% discount.
   - **Actual:** total $24.30 — 10% taken twice ($30 → $27 → $24.30).

## Notes from triage

- `applyDiscount(amount, rate)` itself is unit-correct — $100 at 10%
  returns $90. The double-hit happens where `totalFor` composes the
  discount into the total. Count how many times the discount is applied
  on the way from subtotal to total.
- An unknown code must stay a no-op (that behavior is covered by
  `tests/run.js` and currently GREEN).
- `tests/checkout.js` section 2 encodes this: SAVE10 on $30 is $27.
