# ProFile

Account settings for teams. A zero-dependency vanilla JS app — no build
step, no framework, no package installs. Serve the folder (or open
`index.html`) and it runs.

## Layout

```
index.html          app shell; loads src/form.js as an ES module
src/
  validation.js     profile field validation (DOM-free)
  model.js          profile record helpers: createProfile / applyPatch (DOM-free)
  form.js           DOM wiring: binds the form, renders errors, saves
styles/
  base.css          tokens + form styles
docs/bug-reports/   the bug report you are working (PROF-88)
tests/
  run.js            bug-repro harness for PROF-88 (RED until fixed)
```

## Conventions

- **validation.js and model.js stay DOM-free.** `form.js` is the only file
  that may touch `document`. The node harness imports the core directly —
  that only works if the core never references browser globals.
- ES modules everywhere (`"type": "module"` in package.json). Import with
  explicit `.js` extensions.
- `applyPatch(current, patch)` is the only path that may change a stored
  profile. Only `name` and `email` are user-editable; everything else
  (`id`, `role`, `updatedAt`) must pass through untouched.

## Running the checks

```
node tests/run.js     # bug-repro harness for PROF-88 (RED until fixed)
```
