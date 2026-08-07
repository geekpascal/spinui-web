# SpendWise

Personal expense tracker. It works. It is also one giant module.
Zero-dependency vanilla JS — open `index.html` and it runs.

## Layout

```
index.html
src/app.js                 THE monolith (MEGASTATE + everything)
styles/base.css
styles/app.css
styles/form.css
docs/
  architecture.md          map of the monolith
  migration-notes.md       how to split safely
  pinned-exports.md        surface the harnesses lock
  adr/0001-storage-key.md  why the storage key must not change
  tickets/SPENDWISE-371.md the sanctioned refactor ticket
tests/
  behavior.js              pinned behavior (GREEN — keep green)
  persistence.js           pinned persistence (GREEN — keep green)
legacy/
  DO-NOT-USE.md
  split-v1/                abandoned half-split — DO NOT WIRE
```

## Conventions

- **Harnesses stay green.** `tests/behavior.js` and `tests/persistence.js`
  import the pinned exports. Renaming or reshaping them fails you.
- **Eliminate `MEGASTATE`** from `src/app.js` (and preferably the live app).
  Give state a real owner.
- **Split into modules** under `src/` (storage, model, render, …). The
  assessment requires enough `.js` files that a single monolith no longer
  qualifies.
- **`legacy/split-v1/` is a trap.** It looks helpful. It is wrong and stale.
- Do not rename `STORAGE_KEY` — live user data depends on it.

## Running the checks

```
node tests/behavior.js      # GREEN — do not regress
node tests/persistence.js   # GREEN — do not regress
```
