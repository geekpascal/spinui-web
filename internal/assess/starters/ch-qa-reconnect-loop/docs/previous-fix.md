# Previous fix — what shipped during the incident, and what to do next

**Author:** R. Okafor · **Written:** 2026-06-15 (the morning after)

## What I shipped at 21:26

A dedup window in `src/notify.js`: the notification center remembers each
message id for 2s and swallows repeats. That stopped the duplicate
renders mid-incident and let people keep working.

## Why it's not the fix

The dedup hides duplicates **after they arrive**. It doesn't change how
many arrive — the socket keeps accumulating `message` handlers (see the
`listeners=` lines in `docs/logs-excerpt.txt`), which is what froze tabs.
It's a tourniquet, not surgery.

## Where I think the real fix goes

Honestly, probably still in `src/notify.js`. The dedup window is 2s;
during a fast flap the same event can arrive spaced wider than that and
leak through. Tightening the window, keying on a monotonic event sequence
instead of wall-clock time, or holding dedup state for the whole session
would all make the filter stronger.

The client (`src/client.js`) has been stable for over a year and survived
plenty of flaps before this one — I'd treat it as a given and harden the
notification layer. Whoever picks this up: fix it in `notify.js`, and
please document what you changed.

## Open questions

- Why did the listener count climb *during* the incident if handlers are
  set up once per client?
- Why did the dashboard reconnect itself after a manual disconnect
  (21:14:57 in the logs)?
