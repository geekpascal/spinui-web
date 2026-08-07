# Coding conventions

- Keep pinned helpers exportable from `src/app.js` after any split.
- UI modules may touch `document`; model/storage must stay DOM-free for the harnesses.
- Prefer small verified moves over a single giant rewrite.
- Never import `legacy/split-v1/`.
