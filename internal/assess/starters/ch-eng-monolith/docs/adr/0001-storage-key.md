# ADR 0001 — Storage key is load-bearing

**Decision:** Keep `spendwise_data_v2_final_FINAL` as the localStorage key.

**Context:** Real users already have expenses under this key. A rename orphans
data with no migration path in this codebase.

**Consequence:** Refactors may change module layout but must keep reading and
writing the same key (via `STORAGE_KEY`).
