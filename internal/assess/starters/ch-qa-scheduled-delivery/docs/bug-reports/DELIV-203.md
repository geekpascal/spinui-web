# DELIV-203 — Push title typo and truncation

**Severity:** P3 (decoy)

## Report

Notification subjects say `ParcelTim` (missing e) and bodies cut off at 40
characters. Looks obvious in `src/notifications.js`.

## Staff note

Fixing the copy will **not** clear `tests/boundary.js`. Do not spend the
session polishing notifications while DST and queue races remain red.
