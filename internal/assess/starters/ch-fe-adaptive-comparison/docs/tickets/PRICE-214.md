# PRICE-214 — Adaptive plan comparison

**Status:** Open  
**Owner:** Frontend

## Request

Ship a comparison of Starter / Pro / Enterprise across the eight features in
`src/data/plans.js`.

- **Desktop (≥768px):** semantic comparison table
- **Mobile (<768px):** card stack — every plan, every feature, no horizontal scroll
- Both layouts mounted together; CSS toggles visibility
- Write `DECISIONS.md` at the repo root explaining the pattern and two rejects

## Do not

- Import `legacy/oldComparison.js` (wrong plan names, incomplete features)
- Ship a desktop-only table that scrolls sideways on a phone
- Skip the decision write-up

## Acceptance

`node tests/adaptive.js` goes green. `node tests/run.js` stays green.
