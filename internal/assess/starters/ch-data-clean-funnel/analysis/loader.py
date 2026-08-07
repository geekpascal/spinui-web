"""Load raw analytics event exports.

Import-safe: nothing here reads files or prints at import time. The tests and
the report script call `load_events` explicitly.
"""

import json

REQUIRED_FIELDS = ("user_id", "event", "ts")
KNOWN_EVENTS = ("visit", "signup", "activate")


def load_events(path):
    """Read an events.json-style export and return (events, dropped_count).

    Rows missing any required field are malformed and skipped; the number of
    skipped rows is returned as the second element. Exact-duplicate export
    artifacts (same user_id, event, ts) are removed per the data dictionary,
    keeping the first occurrence.
    """
    with open(path, encoding="utf-8") as f:
        raw = json.load(f)

    events = []
    dropped = 0
    seen = set()
    for row in raw:
        if not isinstance(row, dict) or any(row.get(k) in (None, "") for k in REQUIRED_FIELDS):
            dropped += 1
            continue
        key = (row["user_id"], row["event"], row["ts"])
        if key in seen:
            continue
        seen.add(key)
        events.append({k: row[k] for k in REQUIRED_FIELDS})
    return events, dropped


def count_by_event(events):
    """Row-level tallies by event type. Useful for spotting how far off the
    naive row-count funnel is — never use these as user numbers."""
    counts = {name: 0 for name in KNOWN_EVENTS}
    for row in events:
        counts[row["event"]] = counts.get(row["event"], 0) + 1
    return counts
