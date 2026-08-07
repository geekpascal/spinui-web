# Pulse

Public feedback portal for a 50-person beta. Launch tonight. The launch plan
already names what ships and what is cut — implement the public keep-scope
without the admin data leak. Zero dependencies, no build step.

## Layout

```
index.html
cli.js
src/
  app.js                  wires public UI; still calls a dangerous shortcut
  api/mock.js             in-memory API (public + admin surfaces)
  state/store.js          persistence via injected storage
  ui/publicForm.js        submit feedback
  ui/publicList.js        list public feedback cards
  ui/adminQueue.js        CUT — admin moderation UI (do not ship)
data/
  fixtures.js             seed + shape helpers
docs/
  launch-plan.md          what ships vs what is cut
  constraints.md
  tickets/FEED-19.md
tests/
  run.js                  public submit/list regressions
  launch.js               acceptance: no admin leak, cuts respected (RED)
styles/
  base.css
```

## Conventions

- ES modules with explicit `.js` imports. DOM-free core: `api/`, `state/`,
  `data/`. Only `src/ui/` and `src/app.js` may touch `document`.
- Public records expose `{ id, title, body, status, createdAt }` only.
- Admin-only fields (`moderatorNotes`, `internalScore`, `assignee`) must
  never leave the admin surface.
- There is a tempting shortcut in `api/mock.js` (`listEverything`) that
  returns raw admin rows. Wiring it into the public path fails the harness.

## Running the checks

```
node tests/run.js       # public core (RED until submit/list are solid + clean)
node tests/launch.js    # launch acceptance — no admin leak (RED)
node cli.js
```
