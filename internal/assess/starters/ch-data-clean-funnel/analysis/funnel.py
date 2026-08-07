"""Funnel math for the weekly growth report.

Import-safe: pure functions only.
"""

from loader import KNOWN_EVENTS


def count_events_by_type(events):
    """DEPRECATED — the draft that produced the '36% activation' slide.

    Tallies event ROWS per type. Users fire multiple events, so row ratios
    are not user conversion. Kept for comparison in spot-checks; do not use
    for reporting.
    """
    counts = {name: 0 for name in KNOWN_EVENTS}
    for row in events:
        counts[row["event"]] = counts.get(row["event"], 0) + 1
    return counts


def unique_user_funnel(events, excluded_users):
    """Return the unique-user funnel for the report.

    Contract (GROWTH-88 + data/data_dictionary.md):
      - `events` is a list of dicts with user_id / event / ts, already
        de-duplicated by the loader.
      - `excluded_users` is a collection of user_ids to leave out entirely
        (staff accounts).
      - Returns {"visitors": int, "signups": int, "activated": int} where each
        value is the number of DISTINCT user_ids having at least one event of
        that stage's type ("visit" / "signup" / "activate").
      - Stage membership is independent: no requirement to appear in earlier
        stages.

    Not implemented yet — this is the ticket.
    """
    raise NotImplementedError("unique_user_funnel: implement per GROWTH-88")
