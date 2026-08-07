# SPENDWISE-371 — Untangle the monolith

**Status:** Open  
**Priority:** P1

## Goal

Refactor `src/app.js` so a teammate can maintain it without dread.

1. Split into multiple modules under `src/` (storage, model, UI, …)
2. Eliminate `MEGASTATE` from `src/app.js` — give state a proper owner
3. Name the magic (constants, categories) explicitly
4. Keep behavior identical — both harnesses stay green

## Out of scope

- Rewriting the product
- Changing the storage key
- Wiring anything from `legacy/split-v1/`

## Acceptance

- `node tests/behavior.js` green
- `node tests/persistence.js` green
- `MEGASTATE` gone from `src/app.js`
- Enough `.js` modules that the project is no longer a single-file app
