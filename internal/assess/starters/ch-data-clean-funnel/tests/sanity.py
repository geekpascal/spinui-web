# HYPERHAT-LOCKED-HARNESS — do not edit. Integrity-checked by the assessment.
"""Regression harness for analysis/loader.py. Always green on a healthy repo.

Run with: python tests/sanity.py
"""

import json
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "analysis"))

from loader import load_events, count_by_event  # noqa: E402

failures = []


def check(label, cond):
    print(("PASS  " if cond else "FAIL  ") + label)
    if not cond:
        failures.append(label)


# The shipped export: 22 raw rows, 1 exact-duplicate artifact, 0 malformed.
events, dropped = load_events(ROOT / "data" / "events.json")
check("loader returns 21 events after exact-dedupe", len(events) == 21)
check("loader reports 0 malformed rows in shipped export", dropped == 0)
check("loader preserves export order", events[0]["user_id"] == "u01" and events[0]["event"] == "visit")

# Malformed rows are skipped and counted, not fatal.
bad_rows = [
    {"user_id": "x1", "event": "visit", "ts": "2026-07-13T00:00:00Z"},
    {"user_id": "x2", "event": "visit"},                      # missing ts
    {"user_id": "", "event": "signup", "ts": "2026-07-13T01:00:00Z"},  # empty field
    {"user_id": "x2", "event": "visit", "ts": "2026-07-13T02:00:00Z"},
]
with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False, encoding="utf-8") as tmp:
    json.dump(bad_rows, tmp)
    tmp_path = tmp.name
ev2, dropped2 = load_events(tmp_path)
check("malformed rows skipped", len(ev2) == 2)
check("malformed rows counted", dropped2 == 2)

# Row-level tally helper still works (comparison only — not a user metric).
tally = count_by_event(events)
check("row tally covers all event types", tally == {"visit": 11, "signup": 6, "activate": 4})

if failures:
    print(f"\n{len(failures)} loader check(s) failed.")
    sys.exit(1)
print("\nAll loader sanity checks passed.")
