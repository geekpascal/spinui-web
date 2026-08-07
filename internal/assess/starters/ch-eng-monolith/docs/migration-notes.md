# Migration notes

Suggested split (you may choose different boundaries):

1. `src/model.js` — validate, makeExpense, totals, money formatting
2. `src/storage.js` — serialize / parse / load / save with injected storage
3. `src/state.js` — replace MEGASTATE with a small store object
4. `src/ui.js` — DOM rendering only
5. `src/app.js` — wire modules; re-export pinned helpers for the harnesses

Do this in small verified steps. Run both harnesses after each move.

Do **not** copy `legacy/split-v1/` — it mutates the storage key and drops the
unknown-category quirk.
