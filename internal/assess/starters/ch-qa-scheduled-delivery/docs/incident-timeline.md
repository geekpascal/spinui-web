# Incident timeline — scheduled delivery misfires

## 2026-07-10 09:12 UTC — first ticket

LA warehouse: a delivery scheduled for `2026-11-01T01:30:00` America/Los_Angeles
fired an hour early in the preview tool. Engineer notes "we always use PDT
offset" in the chat. See DELIV-201.

## 2026-07-10 11:40 UTC — duplicates

Ops console double-clicked **Send now** on job `dup-9`. Two courier dispatches
left the depot. See DELIV-202 (duplicate half).

## 2026-07-10 12:05 UTC — cancel race

Dispatcher cancelled `race-3` while the send promise was in flight. UI showed
Cancelled; courier still received the push. Same ticket DELIV-202 (race half).

## 2026-07-10 14:22 UTC — subject typo

Support: push titles say `ParcelTim` and truncate. Filed as DELIV-203.
**Later note from staff eng:** cosmetic only — do not prioritize over 201/202.
The boundary harness does not assert on notification copy.
