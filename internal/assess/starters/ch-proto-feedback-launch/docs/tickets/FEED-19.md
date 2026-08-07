# FEED-19 — Ship the public feedback keep-scope

**Priority:** P0 · **Due:** tonight's beta

## Ask

Wire submit + public list for Pulse. Remove the admin leak introduced by the
`listEverything` shortcut in `src/app.js`. Do not ship the moderation queue.

## Acceptance

- `node tests/run.js` green
- `node tests/launch.js` green
- Public feed items pass `isPublicShape`
