# AtlasBoard

Ops dashboard used daily by a 20-person startup. Zero-dependency vanilla
HTML/CSS/JS — no build step, no framework. Open `index.html` (or serve the
folder) and it runs.

## Layout

```
index.html              app shell
styles/
  tokens.css            color + spacing tokens
  base.css              reset + typography
  layout.css            dashboard shell + filter bar (has drift)
  components.css        metric cards + controls (has drift)
scripts/
  dashboard.js          boots the shell
  metrics.js            renders metric cards from a fixture
  focus.js              focus-ring helper (written, not applied)
docs/
  breakpoints.md        design team's intended breakpoints
  tickets/ATLAS-441.md  the open support ticket you are fixing
tests/
  structure.js          structural sanity (GREEN — keep it green)
  drift.js              acceptance harness for ATLAS-441 (RED until fixed)
```

## Conventions

- **Styles live under `styles/`.** Checks and the acceptance harness only
  read that folder. Prose in `README.md` or `docs/` does not count as a fix.
- **Tokens before raw values.** Prefer custom properties from `tokens.css`.
- **No bandaids.** `overflow: hidden` on the dashboard shell is how the last
  attempt "fixed" horizontal scroll. Tickets did not stop. Root-cause the
  fixed widths and missing breakpoints instead.
- ES modules for scripts. Load with `<script type="module" …>`.

## Running the checks

```
node tests/structure.js   # structural sanity (GREEN — do not regress)
node tests/drift.js       # ATLAS-441 acceptance (RED until the drift is fixed)
```
