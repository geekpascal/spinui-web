"""Parse raw support-ticket CSV exports.

Import-safe: pure functions, no work at import time. Cleaning lives in
clean.py; this module only turns CSV text into typed rows.
"""

import csv
from datetime import datetime

FIELDS = ("id", "created", "channel", "priority", "subject", "resolution_minutes")

CREATED_FORMATS = ("%Y-%m-%d %H:%M", "%Y-%m-%d")


def parse_created(raw):
    """Accept '2026-03-02 09:14' and date-only '2026-03-02' (midnight)."""
    text = raw.strip()
    for fmt in CREATED_FORMATS:
        try:
            return datetime.strptime(text, fmt)
        except ValueError:
            continue
    raise ValueError(f"unparseable created timestamp: {raw!r}")


def parse_resolution(raw):
    """Resolution minutes as a float, or None for junk (empty, n/a, null,
    non-numeric). Validity (e.g. negatives) is clean.py's call, not ours."""
    text = (raw or "").strip().lower()
    if text in ("", "n/a", "null", "none", "nan"):
        return None
    try:
        return float(text)
    except ValueError:
        return None


def parse_tickets(path):
    """Return the export's rows as typed dicts, in file order.

    Each row: {"id", "created" (datetime), "channel", "priority", "subject",
    "resolution_minutes" (float | None), "line" (1-based data line number)}.
    Text fields are returned exactly as exported — normalization happens in
    clean.py. The csv module handles quoted commas and escaped quotes.
    """
    rows = []
    with open(path, newline="", encoding="utf-8") as f:
        reader = csv.DictReader(f)
        for line, raw in enumerate(reader, start=1):
            rows.append({
                "id": raw["id"],
                "created": parse_created(raw["created"]),
                "channel": raw["channel"],
                "priority": raw["priority"],
                "subject": raw["subject"],
                "resolution_minutes": parse_resolution(raw["resolution_minutes"]),
                "line": line,
            })
    return rows
