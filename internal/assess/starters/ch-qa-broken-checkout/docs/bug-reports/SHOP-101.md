# SHOP-101 — Total ignores quantity

**Reporter:** Deniz (Support) · **Priority:** P1 · **Labels:** bug, money
**Affected area:** `src/pricing.js`

## What users are telling us

> "I added three Day Packs at $10 each and the cart said $10. I almost
> paid for one and took three. Your cart is a steal, literally."

## Repro

1. Add the same $10 product to the cart 3 times (or add once and hit `+`
   twice). The line correctly shows qty 3.
2. Look at the total.
   - **Expected:** $30.00 — price × quantity, summed over lines.
   - **Actual:** $10.00.

## Notes from triage

- The cart line itself tracks `qty` correctly (that part of
  `src/cart.js` is fine — `tests/run.js` covers it and it is GREEN).
- The total comes from `subtotal()` in `src/pricing.js`. Read the loop
  carefully before changing anything.
- `tests/checkout.js` section 1 encodes this: 3 items × $10 = $30.
