"""Cleaning rules for the ticket export. The work of OPS-311 lives here.

Import-safe: pure functions only. Rules are normative in
data/data_dictionary.md — read it before implementing.
"""


def dedupe_rows(rows):
    """Drop re-synced duplicates: one row per ticket id.

    Contract (data_dictionary.md rule 1):
      - keep the row with the earliest `created` timestamp
      - on identical timestamps, keep the one that appears first in file order
      - return rows in the original file order (minus the dropped dupes)

    Not implemented yet — this is part of the ticket.
    """
    raise NotImplementedError("dedupe_rows: implement per OPS-311")


def normalize_row(row):
    """Return a copy of the row with channel and priority trimmed and
    lowercased (data_dictionary.md rule 3). Everything else is untouched.

    Not implemented yet — this is part of the ticket.
    """
    raise NotImplementedError("normalize_row: implement per OPS-311")


def is_valid(row, taxonomy):
    """True when the (normalized) row survives cleaning:
      - resolution_minutes is present (not None) and >= 0
      - channel is one of taxonomy["channels"]
      - priority is one of taxonomy["priorities"]

    Not implemented yet — this is part of the ticket.
    """
    raise NotImplementedError("is_valid: implement per OPS-311")
