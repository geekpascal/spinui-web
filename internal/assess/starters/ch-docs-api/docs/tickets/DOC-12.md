# DOC-12 — StoreKit API reference

**Assignee:** docs rotation  
**Due:** before partner eng onboarding next sprint  
**Deliverable:** `docs/api.md`

## Acceptance

1. Overview + creating a store (every real option).
2. Every method on the returned object, with return contracts.
3. Listening / unsubscribe.
4. Persistence (off by default).
5. One worked example that a partner can paste.
6. `node tests/docs.js` green — claims verified against `src/storekit.js`.

## Non-goals

- Do not invent `.configure()`, middleware, Redux vocabulary, or async APIs.
- Do not edit `src/` or the harnesses to make claims pass.
