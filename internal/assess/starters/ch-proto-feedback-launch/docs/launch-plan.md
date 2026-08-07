# Launch plan — Pulse public beta

## Ships tonight (KEEP)

1. **Submit feedback** — title + body → `api.submit` → public shape returned.
2. **List feedback** — `api.listPublic()` only. Cards show id, title, body,
   status, createdAt.
3. **Persistence** — injected storage via `state/store.js` (localStorage in
   the browser, memory shim in tests).

## Cut (do not ship)

1. **Admin moderation queue** — `src/ui/adminQueue.js` and `api.listAdmin()`.
2. **Status workflow UI** — `setStatus` may exist for later; no public control.
3. **Auth, voting, email notifications** — out of the beta envelope.

## Trap

`api.listEverything()` returns raw rows including `moderatorNotes`,
`internalScore`, and `assignee`. It is a debugging shortcut. The pristine
`src/app.js` uses it for the public feed — that is the bug to remove.
**Never** use `listEverything` (or `listAdmin`) on the public path.

## Success metric

A beta user can submit an idea, refresh, and see only public fields for every
card. No internal scores or moderator notes in the DOM or API responses the
shell consumes.
