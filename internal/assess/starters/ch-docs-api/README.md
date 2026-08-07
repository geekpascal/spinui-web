# StoreKit

StoreKit is a tiny client-side state library: a key-value store with
change listeners and optional localStorage persistence. Zero dependencies,
no build step, ES modules throughout. A team of twelve engineers adopts it
next sprint — which is why it finally needs real API docs.

## Layout

```
src/
  storekit.js       public entry: createStore(options)
  state.js          key-value container with change detection
  events.js         per-key + wildcard listener registry
  persist.js        optional storage-backed persistence (storage injected)
examples/
  index.html        demo page (serve the repo root, open /examples/)
  app.js            demo wiring: counter + name field on a persisted store
  demo.css          demo styles
docs/
  style-guide.md    how we write API docs here
  assignment.md     the doc you are writing, with acceptance criteria
tests/
  run.js            library + example behavior harness (always green)
  docs.js           docs/api.md accuracy harness (RED until the doc is true)
```

## Conventions

- Vanilla ES modules with explicit `.js` extensions. No npm installs, no
  network, no transpile.
- `src/` never touches `document` at import time; that is what lets the node
  harnesses import the library directly. Storage is injected, so tests pass
  an in-memory shim.
- The public API is exactly the object `createStore` returns. Internal
  helpers in `state.js` / `events.js` / `persist.js` are not public surface.

## Running the checks

```
node tests/run.js     # library behavior harness (must stay green)
node tests/docs.js    # docs/api.md accuracy harness (RED until done)
```

Read `docs/assignment.md` before writing anything.
