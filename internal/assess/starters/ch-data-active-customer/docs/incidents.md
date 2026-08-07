# Engineering incident log — Q1 2024

## INC-118 — Event pipeline dropped writes (Mar 12–15)

**Severity:** 2  **Status:** closed

The events ingestion worker crash-looped after a bad deploy on Mar 12 at
02:10 UTC. Between then and the rollback on Mar 15 at 16:40 UTC, product
events were accepted by the edge collector and then discarded before reaching
the warehouse.

Backfill was attempted and **abandoned** — the edge collector's buffer had
already rolled over, so the dropped events are not recoverable. The `events`
table has a hole for that window.

Billing and subscription systems were unaffected.

## INC-121 — Duplicate invoice emails (Mar 26)

**Severity:** 4  **Status:** closed

Some customers received an invoice email twice. No charges were duplicated;
the payments table is correct.

## Housekeeping note (Feb)

Internal QA tenants were migrated onto the `northwind-internal.test` domain
and flagged with `is_internal` so they could be filtered out of reporting.
Whether each downstream report actually filters on it has not been audited.
