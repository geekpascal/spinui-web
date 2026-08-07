"""Build the weekly ops summary from cleaned, categorized rows.

Import-safe: pure functions only.
"""


def build_summary(rows, taxonomy):
    """rows: valid, normalized tickets, each carrying a "category" key.

    Returns the summary dict documented in docs/tickets/OPS-311.md:
    total_valid, avg_resolution_minutes (1 decimal), by_priority (all
    priorities present), by_category (all taxonomy categories + fallback
    present), busiest_channel (ties broken alphabetically).
    """
    by_priority = {p: 0 for p in taxonomy["priorities"]}
    by_category = {c: 0 for c in list(taxonomy["categories"]) + [taxonomy["fallback_category"]]}
    by_channel = {c: 0 for c in taxonomy["channels"]}
    total_minutes = 0.0

    for row in rows:
        by_priority[row["priority"]] += 1
        by_category[row["category"]] += 1
        by_channel[row["channel"]] += 1
        total_minutes += row["resolution_minutes"]

    total = len(rows)
    busiest = None
    if total:
        busiest = sorted(by_channel, key=lambda c: (-by_channel[c], c))[0]
    return {
        "total_valid": total,
        "avg_resolution_minutes": round(total_minutes / total, 1) if total else 0.0,
        "by_priority": by_priority,
        "by_category": by_category,
        "busiest_channel": busiest,
    }
