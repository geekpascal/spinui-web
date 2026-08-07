"""Assign tickets to categories using the keyword taxonomy.

Import-safe: pure functions only.
"""

import json


def load_taxonomy(path):
    """Load taxonomy.json: channels, priorities, ordered categories, fallback."""
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def categorize(subject, taxonomy):
    """Return the category for a ticket subject.

    Contract (data_dictionary.md rule 4):
      - lowercase the subject
      - check categories in the order they appear in taxonomy.json
      - the first category with any keyword appearing as a substring wins
      - no match -> taxonomy["fallback_category"]

    Not implemented yet — this is part of the ticket.
    """
    raise NotImplementedError("categorize: implement per OPS-311")
