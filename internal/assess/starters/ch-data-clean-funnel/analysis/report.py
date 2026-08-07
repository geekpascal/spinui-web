"""Weekly funnel report — entry point.

Usage: python analysis/report.py   (run from the repo root)

Loads the week's export, computes the unique-user funnel, and writes
summary.json at the repo root. check.py validates that output.
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))

from loader import load_events  # noqa: E402
from funnel import unique_user_funnel  # noqa: E402

# Internal test accounts — mirrors "Staff accounts" in data/data_dictionary.md.
INTERNAL_USERS = {"u_staff1", "u_staff2"}

EVENTS_PATH = ROOT / "data" / "events.json"
SUMMARY_PATH = ROOT / "summary.json"


def pct(part, whole):
    return round(part / whole * 100, 1) if whole else 0.0


def main():
    events, dropped = load_events(EVENTS_PATH)
    if dropped:
        print(f"loader: skipped {dropped} malformed row(s)")
    funnel = unique_user_funnel(events, INTERNAL_USERS)
    summary = {
        "visitors": funnel["visitors"],
        "signups": funnel["signups"],
        "activated": funnel["activated"],
        "visit_to_signup_pct": pct(funnel["signups"], funnel["visitors"]),
        "signup_to_activate_pct": pct(funnel["activated"], funnel["signups"]),
    }
    SUMMARY_PATH.write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {SUMMARY_PATH.name}: {summary}")


if __name__ == "__main__":
    main()
