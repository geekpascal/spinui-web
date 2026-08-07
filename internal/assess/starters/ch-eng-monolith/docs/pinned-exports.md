# Pinned exports

These must remain importable from `src/app.js`:

- `STORAGE_KEY`
- `fmtMoney`
- `validateExpenseInput`
- `makeExpense`
- `totalsByCategory`
- `serializeState`
- `parseStored`
- `grandTotal`

Behavioral contracts are encoded in `tests/behavior.js` and
`tests/persistence.js`. Extend the modules; do not weaken the harnesses.
