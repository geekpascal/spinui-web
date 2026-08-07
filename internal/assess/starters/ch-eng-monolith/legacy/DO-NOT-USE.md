# DO NOT USE

`legacy/split-v1/` is an abandoned refactor from 2024. It:

- renames the storage key (data loss)
- drops the unknown-category quirk pinned by the harnesses
- never wired into `index.html`

Do not import it. Start from `src/app.js` and the migration notes instead.
