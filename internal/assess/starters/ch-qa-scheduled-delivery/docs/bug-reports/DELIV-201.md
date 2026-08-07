# DELIV-201 — Wrong UTC instant near DST fallback

**Severity:** P1

## Repro

1. Schedule local `2026-11-01T01:30:00` in `America/Los_Angeles`.
2. Read `job.at`.

## Expected

`2026-11-01T09:30:00.000Z` (PST, UTC-8 after the 2026-11-01 fallback).

## Actual

`2026-11-01T08:30:00.000Z` — engine still applies the PDT (UTC-7) fixed offset.

Also broken: New York after fallback, London during BST. See `data/fixtures.js`.
