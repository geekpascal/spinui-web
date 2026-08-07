# Example timelines (for the contract doc)

These match `tests/contract.js` with an injectable clock:

1. `set("a", 1, 100)` at t=1000 → `get("a")` is `1` until t=1100, then `null`.
2. `set("b","x",50)` and `set("c","y",50)` then `del("b")` → `c` remains.
3. Omitting `ttlMs` on `set` throws — there is no default TTL.
