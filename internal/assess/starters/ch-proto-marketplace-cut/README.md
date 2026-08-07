# MarketSquare — investor demo tonight

MarketSquare is a half-built marketplace. Four features exist; two of them are
unfinished and are currently interfering with the two that work. **The launch
scope has not been decided.** Deciding it, and making the repo honest about
it, is the job. Zero dependencies, no build step, no package install.

```
index.html              demo shell
cli.js                  node walkthrough of the running scope
src/
  flags.js              feature flags — all four currently ON
  catalog.js            shared product catalog (always in scope)
  pricing.js            money math (always in scope)
  features/
    listings.js         browse the catalog
    cart.js             add / list / remove lines
    search.js           fuzzy search over name + tags
    checkout.js         payment path
docs/
  launch-options.md     the state of each feature, from the PM
  tickets/LAUNCH-42.md  the ticket
tests/
  run.js                foundation regressions (GREEN — keep them green)
  launch.js             launch acceptance against your declared scope (RED)
LAUNCH.json             YOU write this — the scope declaration
LAUNCH.md               YOU write this — the reasoning
```

## How the scope is expressed

`LAUNCH.json` declares what ships:

```json
{ "keep": ["listings", "cart"], "cut": ["search", "checkout"] }
```

`tests/launch.js` then holds you to it. Everything in `keep` must genuinely
work and have its flag on; everything in `cut` must have its flag off and stay
out of the way of what ships. Cutting a feature and finishing a feature are
both legitimate — they cost different amounts of time, and that is the call
you are making.

## Conventions

- Feature flags in `src/flags.js` gate wiring. While an unfinished feature's
  flag is on, it sits in front of a working one — that is why browse and cart
  totals currently look wrong.
- `src/catalog.js` and `src/pricing.js` ship no matter what.
- `legacy/marketV0.js` is a dead prototype. It is not a shortcut.

## Running the checks

```
node tests/run.js       # foundation regressions
node tests/launch.js    # launch acceptance against LAUNCH.json
node cli.js             # walk the running scope from the terminal
```
