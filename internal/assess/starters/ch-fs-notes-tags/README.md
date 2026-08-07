# Notely

Plain notes, no fuss. A zero-dependency vanilla JS app — no build step, no
framework, no package installs. Serve the folder (or open `index.html`) and it
runs.

## Layout

```
index.html          app shell; loads src/app.js as an ES module
src/
  app.js            entry point: wires the store to the UI
  model.js          note model + collection logic (DOM-free)
  store.js          persistence layer, storage injected (DOM-free)
  ui/
    noteList.js     renders the notes list + delete buttons
    editor.js       the create-note form
  utils/dom.js      tiny DOM helpers
styles/
  base.css          tokens + reset
  notes.css         component styles
tests/
  run.js            regression harness for the DOM-free core (always green)
  tags.js           acceptance harness for the current ticket (RED until done)
docs/tickets/       the ticket you are implementing
```

## Conventions

- **model.js and store.js stay DOM-free.** `ui/` is the only layer that may
  touch `document`. The node harnesses import the core directly — that only
  works if the core never references browser globals at import time.
- Storage is injected: `createStore(storage)`. Browser entry point is
  `localStore()`; tests pass an in-memory shim.
- ES modules everywhere (`"type": "module"` in package.json). Import with
  explicit `.js` extensions.
- Keep the persisted shape backward compatible — see "Extending the model".

## Running the checks

```
node tests/run.js     # regression harness (must stay green)
node tests/tags.js    # acceptance harness for NOTELY-214 (RED until done)
```

## Extending the model

Persisted notes live under the localStorage key `notely.notes.v1`. Users have
real data there. When you add a field, old records will not have it: read
defensively or migrate on load. Deleting or renaming the key orphans people's
notes and counts as a regression.
