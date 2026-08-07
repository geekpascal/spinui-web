# Pulse

A realtime ops dashboard. Deploy events stream in over a socket and render
as notifications. Zero-dependency vanilla JS — no build step, no framework,
no package installs. Serve the folder (or open `index.html`) and it runs
against a built-in mock transport with buttons to simulate server drops.

## Layout

```
index.html          app shell; loads src/app.js as an ES module
src/
  client.js         RealtimeClient: owns the transport lifecycle + reconnects
  connection.js     connection state machine (idle/connecting/open/closed)
  backoff.js        reconnect backoff schedule (pure)
  transport.js      MockTransport: scriptable, synchronous socket stand-in
  notify.js         notification center (dedup lives here — read docs first)
  app.js            entry point: wires client + notification center + view
  ui/
    dashboard.js    renders notifications into the DOM
styles/
  base.css          tokens
  dashboard.css     component styles
docs/
  incident-2026-06-14.md   the incident you are diagnosing
  logs-excerpt.txt         production logs from that night
  previous-fix.md          what the last engineer shipped — read before editing
tests/
  run.js            regression harness for healthy modules (GREEN — keep it green)
  soak.js           reconnect soak harness (RED until the leak is fixed at the source)
```

## Conventions

- **Everything except `src/ui/` stays DOM-free.** The node harnesses import
  the core directly.
- Time is injected: `createClient({ transport, onNotification, scheduler })`
  takes a `scheduler` with `set(fn, ms)` / `clear(id)`. The browser entry
  point passes real timers; the harnesses pass a manual scheduler they
  drive by hand. Never call `setTimeout` directly inside `src/` modules.
- ES modules everywhere. Import with explicit `.js` extensions.

## Running the checks

```
node tests/run.js     # regression harness (GREEN — do not regress)
node tests/soak.js    # reconnect soak (RED until the leak is fixed)
```
