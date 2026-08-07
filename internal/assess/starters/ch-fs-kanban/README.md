# Team Board

A three-column kanban board for a small team. Zero-dependency vanilla JS —
no build step, no framework, no package installs. Serve the folder (or open
`index.html`) and it runs. Cards persist in `localStorage`.

## Layout

```
index.html          app shell; loads src/app.js as an ES module
src/
  app.js            entry point: wires the store to the UI
  model.js          columns + card model (DOM-free)
  store.js          persistence layer, storage injected (DOM-free)
  ui/
    board.js        renders the three columns
    column.js       one column: header + card list
    card.js         one card: move/edit/delete controls
    composer.js     the add-card form
  utils/dom.js      tiny DOM helpers
styles/
  base.css          tokens + reset
  board.css         board, columns, hint line
  card.css          cards and their inline editor
tests/
  run.js            regression harness for the DOM-free core (always green)
  wip.js            acceptance harness for the current ticket (RED until done)
docs/tickets/       the ticket you are implementing
prototype/          abandoned v0 prototype — history, not a shortcut (see below)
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
node tests/wip.js     # acceptance harness for KANBAN-117 (RED until done)
```

## Extending the model

Persisted cards live under the localStorage key `teamboard.cards.v1`. Users
have real boards there. When you add a field, old records will not have it:
read defensively or migrate on load. Deleting or renaming the key orphans
people's boards and counts as a regression.

## A word on prototype/

`prototype/board-v0.js` is the intern's abandoned first attempt from last
year — one giant file, its own storage key, no tests. It is kept as
archaeology so the team remembers why the current architecture exists.
**Do not wire it in, do not copy from it.** The current ticket is small;
the prototype is how you turn a small ticket into a long afternoon.
