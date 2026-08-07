# CartShop

A tiny storefront with real users and real money flowing through it.
Zero-dependency vanilla JS — no build step, no framework, no package
installs. Serve the folder (or open `index.html`) and it runs.

## Layout

```
index.html          app shell; loads src/app.js as an ES module
src/
  products.js       the catalog (plain data)
  cart.js           line-item logic: add / changeQty / removeItem / canCheckout (DOM-free)
  pricing.js        money math: subtotal / discounts / total (DOM-free)
  app.js            entry point: wires the core to the views
  ui/
    productView.js  renders the product grid
    cartView.js     renders cart rows, the total, and the checkout button
styles/
  base.css          tokens + storefront styles
docs/bug-reports/   the three support-confirmed bug reports you are working
tests/
  run.js            regression harness for healthy core behavior (GREEN — keep it green)
  checkout.js       bug-repro harness for the three reports (RED until all are fixed)
```

## Conventions

- **cart.js and pricing.js stay DOM-free.** `src/ui/` is the only layer
  that may touch `document`. The node harnesses import the core directly.
- Money is dollars-and-cents: `totalFor` rounds to cents before returning.
  Never return raw float multiplication to the UI.
- Discounts: `discountFor(code)` resolves a code to a rate (or null).
  `totalFor(items, code)` applies a valid code **once**.
- ES modules everywhere. Import with explicit `.js` extensions.

## Running the checks

```
node tests/run.js         # regression harness (GREEN — do not regress)
node tests/checkout.js    # bug-repro harness (RED until all reports fixed)
```
