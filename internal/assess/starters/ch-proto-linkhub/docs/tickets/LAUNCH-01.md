# LAUNCH-01 — LinkHub bio page

**Assignee:** Maya (founder) needs this live tonight  
**Deliverable:** renderers in `src/render.js` driven by `data/links.js`

## Acceptance

1. Profile block shows name, handle, bio, avatar.
2. One tappable link per entry in `data/links.js`, in data order.
3. Phone-first: viewport meta, readable tap targets.
4. Adding a fifth link to `data/links.js` and refreshing is enough.
5. `node tests/render.js` green.

## Non-goals

- No analytics, themes, custom domains, or CMS.
- Do not hard-code links in HTML.
- Do not edit the harnesses.
