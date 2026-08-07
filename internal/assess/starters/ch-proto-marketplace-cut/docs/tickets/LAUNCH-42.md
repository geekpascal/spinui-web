# LAUNCH-42 — Decide and ship a launchable wedge of MarketSquare

**Priority:** P0 · **Due:** tonight, 19:00 · **Owner:** you

## Problem

Four features are wired and enabled. Two are unfinished, and because they sit
in front of the two that work, browse and cart totals are both wrong right
now. We cannot demo this.

## What done looks like

- `LAUNCH.json` declares the launch scope: which features ship, which do not.
- `node tests/launch.js` passes against that declaration — everything kept
  genuinely works, everything cut is genuinely off.
- `node tests/run.js` stays green.
- `LAUNCH.md` records the reasoning: the scope, what it costs, and what it
  would take to restore anything cut.

## Notes

- `docs/launch-options.md` describes where each feature actually stands.
- Cutting and finishing are both on the table. Finishing costs more time than
  you probably have for both unfinished features — decide where it is worth
  spending.
- Search sits in front of listings; checkout sits in front of the cart.
- Do not weaken the harnesses; they are integrity-locked.
