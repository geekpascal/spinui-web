# ATLAS-441 — Layout drift on tablet / phone / keyboard

**Status:** Open  
**Severity:** P1  
**Reporter:** Support (aggregated)

## Symptoms

1. On iPad / 768px viewports the filter bar disappears off the right side.
2. Tabbing through the page shows no focus outline on buttons or links.
3. When an account name is long, the metric card breaks and text overlaps
   the next card.
4. On iPhone SE (~320–375px) everything feels crushed; users pinch-zoom.

## What already failed

A previous attempt added `overflow: hidden` on `.dashboard`. Horizontal
scroll went away visually; the content was still clipped. Tickets continued.

## Acceptance

- Filter bar usable from 320px to 1400px without horizontal page scroll
- Visible `:focus-visible` (or equivalent) on interactive elements
- Long labels wrap or truncate without breaking the grid
- No global `overflow: hidden` mask on the dashboard shell

See `docs/breakpoints.md` for the approved breakpoint table.
Run `node tests/drift.js` — RED until this ticket is done.
