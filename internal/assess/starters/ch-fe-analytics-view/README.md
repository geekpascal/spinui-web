# PulseBoard

SaaS dashboard used by product managers. Zero-dependency vanilla JS —
open `index.html` and it runs.

## Layout

```
index.html
data/traffic.js          daily visits fixture (last 30 days)
src/
  app.js                 entry: nav + view switching
  lib/aggregate.js       DOM-free aggregation helpers (partial)
  components/
    overview.js          overview stats (working)
    analytics.js         analytics chart view (stub — your job)
styles/
  tokens.css
  base.css
  dashboard.css
docs/tickets/PULSE-55.md
tests/
  run.js                 regression harness (GREEN)
  analytics.js           acceptance harness (RED until done)
```

## Conventions

- **Aggregation stays DOM-free** in `src/lib/aggregate.js`. Components render;
  the lib computes. Node harnesses import the lib directly.
- Match existing tokens (Inter-like system stack is fine; indigo accent is
  `--accent` in `styles/tokens.css`).
- Checks inspect `src/` and `styles/` — README prose does not count.

## Running the checks

```
node tests/run.js         # GREEN — keep green
node tests/analytics.js   # RED until PULSE-55 is done
```
