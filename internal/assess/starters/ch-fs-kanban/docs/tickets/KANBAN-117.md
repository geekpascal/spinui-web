# KANBAN-117 — Cap In Progress at 3

**Reporter:** Dana (eng lead) · **Priority:** high · **Labels:** feature, flow

> "In Progress is where cards go to die. We keep pulling twelve things at
> once and finishing none of them. Cap the column at three cards. When it's
> full, trying to move another card in should be refused — clearly, in the
> UI — not silently dropped. And obviously don't break the rest of the
> board."

## Acceptance criteria

- The column definitions in `src/model.js` carry the cap: the In Progress
  column gets `wipLimit: 3`. To Do and Done stay uncapped.
- `store.move(cardId, columnId)` returns `{ ok: true }` when the move
  happens and `{ ok: false }` when the target column is at its cap. On a
  refusal **nothing changes** — the card stays where it was.
- Moving a card *out* of a full column frees the slot; the next move in
  succeeds.
- Column headers show the count against the cap (`2 / 3`) when a cap
  exists, and a full column is visibly distinct.
- A refused move surfaces a message in the `#board-hint` line (it exists in
  `index.html`), e.g. "In Progress is at its WIP limit (3/3)".
- `node tests/run.js` stays green. `node tests/wip.js` goes green — it is
  the acceptance harness; read it before designing the store changes.
- Full cycle by hand: add → move → hit the cap → see the refusal → free a
  slot → move again → refresh.

## Out of scope

- Drag and drop (the ◀ ▶ buttons are the move control)
- Per-user caps, column reordering

## Watch out for

- **Refusals that still move the card.** If `move` mutates before checking,
  the harness catches it — state must be untouched on `{ ok: false }`.
- **The uncapped columns.** To Do and Done must accept any number of cards.
  Don't put a ceiling on the whole board to make the cap easier.
- **Return shape.** `move` currently returns the card. The new contract is
  `{ ok, ... }` — update every caller (including `src/app.js`) so a refusal
  doesn't fall through to a silent refresh.
- The harness files are the contract and they are integrity-locked. Read
  them, implement against them, never edit them.
- `prototype/` is the abandoned v0. It is not a shortcut; see the README.
