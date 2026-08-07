# Orbit Waitlist

Product Hunt launch is tomorrow morning. This page has to convert tonight.
Zero-dependency vanilla JS — open `index.html` and it runs.

## Layout

```
index.html
src/
  app.js            entry: mounts the waitlist UI
  validation.js     email validation (incomplete)
  store.js          localStorage signup store (incomplete)
  ui/
    waitlist.js     form mount — success state still TODO
styles/
  base.css
  waitlist.css
docs/
  brand.md
  tickets/CEO-ORBIT.md
tests/
  run.js            store shape sanity (GREEN)
  waitlist.js       acceptance harness (RED until done)
```

## Conventions

- **validation.js and store.js stay DOM-free.** `ui/` may touch `document`.
- Storage key: `orbit.waitlist.v1` — array of `{ email, at }`.
- Reject invalid emails; reject duplicates; show a success state (not a silent clear).
- Checks inspect `src/` — CEO prose in docs does not implement the feature.

## Running the checks

```
node tests/run.js        # GREEN — keep green
node tests/waitlist.js   # RED until CEO-ORBIT is done
```
