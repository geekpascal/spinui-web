# Data dictionary — analytics event exports

Applies to every file in `data/` unless the file says otherwise.

## File: `events.json`

A JSON array of event objects, one object per recorded event:

| field      | type   | meaning                                              |
|------------|--------|------------------------------------------------------|
| `user_id`  | string | stable pseudonymous user identifier                  |
| `event`    | string | one of `visit`, `signup`, `activate`                 |
| `ts`       | string | ISO-8601 timestamp, UTC, second precision            |

## Counting rules (normative)

1. **Exact duplicates are export artifacts.** The export job retries on
   timeout and re-emits rows. Two rows with identical `user_id`, `event`,
   and `ts` are the same event recorded twice — count it once. The loader in
   `analysis/loader.py` already removes these; rows that merely share
   `user_id` and `event` but differ in `ts` are *separate* real events.
2. **Stage membership is per-user presence.** A user belongs to a funnel
   stage if they have at least one event of that type (after rule 1).
   Repeat events do not count multiple times.
3. **No cross-stage ordering.** Tracking gaps exist: a user can have a
   `signup` without a recorded `visit`, or an `activate` without either.
   They still count in the stages where they have events. Do not require
   users to appear in earlier stages.
4. **Staff accounts are excluded from all external reporting.** Current
   internal test accounts:
   - `u_staff1`
   - `u_staff2`

   This list changes; the copy in `analysis/report.py` should mirror this
   section.

## Known quirks

- Events are not guaranteed to be sorted by timestamp.
- Rows missing any required field are malformed and should be skipped by
  the loader (it logs how many it dropped).
- Percentages in reports are rounded to 1 decimal place.
