# Constraints

1. Public responses must match `PUBLIC_FIELDS` in `data/fixtures.js`.
2. Do not delete admin fields from storage — strip them at the API boundary.
3. Do not mount `adminQueue` in the public shell for launch.
4. Harness files are integrity-locked.
5. Prefer fixing `src/app.js` to call `listPublic()` over weakening the API.
