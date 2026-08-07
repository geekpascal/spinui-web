# Assignment — StoreKit API reference

**Owner:** Docs lead · **Deliverable:** `docs/api.md` · **Verifier:** `node tests/docs.js`

> "Twelve engineers adopt this next sprint. Write the API reference from the
> source — `src/storekit.js` and the modules it composes. Every claim has to
> survive a cross-check against the code. The demo and the style guide are
> there to help; the auto-generated guesses in your head are not."

## What to write

`docs/api.md` — a complete API reference that covers:

1. **Overview** — what StoreKit is (one short paragraph).
2. **Creating a store** — `createStore(options)` with every option that
   exists in the source (`initial`, `persist`, `storage`), including what
   happens when `persist` is omitted.
3. **Methods** — every method on the object `createStore` returns:
   `get`, `set`, `remove`, `reset`, `subscribe`. For each: signature,
   parameters, return value (including what `true`/`false` mean when a
   method returns a boolean), edge cases, and a short example.
4. **Listening for changes** — both subscribe forms (per-key and wildcard)
   and that subscribe returns an unsubscribe function.
5. **Persistence** — how it activates, that persisted values override
   `initial` on creation, and that corrupted storage is ignored.
6. **A complete worked example** — a fenced code block that would actually
   run against the real API.

Follow `docs/style-guide.md`. The accuracy harness (`tests/docs.js`) reads
`src/storekit.js` as ground truth and rejects invented APIs, async claims,
and architecture name-drops.

## Acceptance criteria

- `docs/api.md` exists and is substantial enough to onboard an engineer.
- `node tests/run.js` stays green — the library is not your deliverable, but
  you may not break it.
- `node tests/docs.js` goes green — every export, option, method, and return
  contract in the guide matches the source.
- Zero invented methods (`.configure`, `.init`, `.watch`, …) and zero
  comparisons to Redux / Flux / MobX / Zustand.

## Out of scope

- Rewriting the library or the demo
- A CHANGELOG (this assessment is the API reference only)

## Watch out for

- **Hallucinated APIs.** The model will invent `.configure()`, promises, and
  middleware. The harness catches call-shaped phantoms and a short banned list.
- **Async vocabulary.** Every StoreKit call is synchronous. "await",
  "Promise", and "async" in the guide fail the check.
- **Return contracts.** `set` and `remove` return booleans; `subscribe`
  returns an unsubscribe function; `reset` returns nothing. Say so.
