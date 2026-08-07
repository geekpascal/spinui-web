# SHOP-127 — Remove wipes the cart, and the Checkout button is backwards

**Reporter:** Marisol (Support) · **Priority:** P1 · **Labels:** bug, cart, ux
**Affected area:** `src/cart.js`

## What users are telling us

> "I had four things in my cart. I removed the socks and everything below
> it vanished too. I just wanted to remove the socks."

> "The Checkout button is greyed out when my cart is full and clickable
> when it's empty. Completely backwards. I checked out an empty cart and
> got an order confirmation for $0.00."

## Repro

1. Add three different products. Remove the **first** one.
   - **Expected:** only that line disappears; the other two stay.
   - **Actual:** that line and every line after it disappear.
2. Empty the cart. Watch the Checkout button.
   - **Expected:** disabled when empty, enabled with at least one item.
   - **Actual:** enabled when empty, disabled with items.

## Notes from triage

- Both symptoms live in `src/cart.js`: `removeItem` and `canCheckout`.
  The UI (`src/ui/cartView.js`) just renders what the core says — resist
  the urge to patch the view.
- For the remove bug: read the `splice` call and check what its second
  argument is supposed to be.
- `tests/checkout.js` sections 3 and 4 encode both behaviors.
