# Module map

| Path | Role |
|------|------|
| `src/cache/contract.js` | Method surface + guarantee comments |
| `src/cache/memory.js` | Process-local backend |
| `src/cache/shared.js` | Shared-map backend |
| `src/cache/index.js` | `createCache(kind)` factory |
| `src/util/clock.js` | Injectable clock for tests |
| `tests/contract.js` | Enforced behavioral contract |
