# Meridian Pricing

Comparison page for three SaaS plans × eight feature dimensions.
Zero-dependency vanilla JS — open `index.html` and it runs.

## Layout

```
index.html
src/
  app.js                 entry: mounts the comparison
  data/plans.js          plan + feature fixture (source of truth)
  components/
    comparison.js        orchestrates desktop table / mobile cards
    tableView.js         desktop comparison table (incomplete)
    cardView.js          mobile card stack (stub)
  utils/dom.js           tiny DOM helpers
legacy/
  README.md              DO NOT USE — abandoned experiment
  oldComparison.js       decoy module from a cancelled redesign
styles/
  tokens.css             custom properties (use these)
  base.css
  comparison.css
  responsive.css         breakpoint hooks (incomplete)
  cards.css
docs/
  conventions.md         CSS + a11y conventions
  a11y-notes.md
  tickets/PRICE-214.md   the ticket you are implementing
tests/
  run.js                 fixture / wiring sanity (GREEN)
  adaptive.js            acceptance harness (RED until done)
```

## Conventions

- **Read `docs/conventions.md` and `docs/tickets/PRICE-214.md` first.**
- Desktop (≥768px): semantic comparison **table**. Mobile (<768px): **cards**
  that still expose every plan × feature — no horizontal scroll.
- Styles use custom properties from `styles/tokens.css`. Do not invent a
  parallel palette.
- **`legacy/` is archaeology.** Do not import it. The acceptance harness
  fails if `legacy/` is wired into `src/`.
- Checks only inspect `src/`, `styles/`, and `index.html`. `DECISIONS.md` is
  required separately for tradeoff reasoning.

## Running the checks

```
node tests/run.js        # GREEN — keep green
node tests/adaptive.js   # RED until PRICE-214 is done
```
