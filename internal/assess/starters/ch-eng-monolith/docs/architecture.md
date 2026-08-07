# SpendWise architecture (as of the monolith)

`src/app.js` is the entire application. Rough map:

| Region | Responsibility |
|--------|----------------|
| `MEGASTATE` | Global grab-bag: expenses, lastId, DOM node refs, temps |
| Pinned helpers | `fmtMoney`, `validateExpenseInput`, `makeExpense`, `totalsByCategory`, `serializeState`, `parseStored`, `grandTotal`, `STORAGE_KEY` |
| Storage | `save` / `load` — also inlined in `removeExpense` |
| Actions | `addExpense`, `removeExpense` |
| Render | `doEverything` — list, grand total, per-category totals |
| Dead code | `recalcAll`, `renderOldList` — do not revive |
| Bootstrap | DOM wiring behind `typeof document` guard |

## Constraints

- Harnesses import the pinned helpers from `src/app.js`. Keep that import path
  working (re-export after a split if needed).
- Storage key is sacred — see `docs/adr/0001-storage-key.md`.
- Unknown categories are ignored by `totalsByCategory` — pinned quirk.
