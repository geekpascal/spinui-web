# NOTELY-214 — Tags & filters

**Reporter:** Priya (PM) · **Priority:** high · **Labels:** feature, ux

> "Users need tags on notes. Clicking a tag should filter to just those notes.
> You should be able to get back to all notes easily. And obviously nothing
> should break — people have notes in there."

## Acceptance criteria

- A note can carry one or more tags (adding them at creation time is fine;
  editing tags later is a bonus, not required).
- Clicking a tag anywhere it is shown filters the list to notes with that tag.
- There is an obvious way back to "all notes" from a filtered view.
- The notes themselves survive a page refresh — that already works; do not
  regress it.
- `node tests/run.js` stays green. `node tests/tags.js` goes green — it is the
  acceptance harness; read it before designing the store changes.

## Out of scope

- Tag renaming / merging across notes
- Server sync

## Watch out for

- **Legacy data.** Existing stored notes have no `tags` field. If listing or
  filtering throws on old records, that is a P1 — migrate on load or read
  defensively.
- **Dead-end UI.** A filter with no visible way to clear it gets rejected in
  review.
- Verify the full cycle by hand: create → tag → filter → refresh → clear.
