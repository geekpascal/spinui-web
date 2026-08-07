# Local wall-clock → UTC cheat sheet

Use with `data/fixtures.js`. Do not trust the fixed table in
`src/timezone.js` — it is the bug.

| Zone | Before fallback | After fallback |
|------|-----------------|----------------|
| America/Los_Angeles | UTC-7 (PDT) | UTC-8 (PST) |
| America/New_York | UTC-4 (EDT) | UTC-5 (EST) |
| Europe/London | UTC+1 (BST) mid-year | UTC+0 (GMT) after Oct |
| UTC | 0 | 0 |
