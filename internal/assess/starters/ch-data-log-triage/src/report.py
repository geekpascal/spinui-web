"""Weekly ops report — entry point.

Usage: python src/report.py   (run from the repo root)

Parses the raw ticket export, applies the cleaning rules, categorizes, and
writes summary.json at the repo root. check.py validates that output.
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))

from parse import parse_tickets  # noqa: E402
from clean import dedupe_rows, normalize_row, is_valid  # noqa: E402
from categorize import load_taxonomy, categorize  # noqa: E402
from summarize import build_summary  # noqa: E402

DATA = ROOT / "data"
SUMMARY_PATH = ROOT / "summary.json"


def main():
    taxonomy = load_taxonomy(DATA / "taxonomy.json")
    rows = parse_tickets(DATA / "tickets.csv")
    rows = dedupe_rows(rows)

    valid = []
    for row in rows:
        normalized = normalize_row(row)
        if is_valid(normalized, taxonomy):
            normalized["category"] = categorize(normalized["subject"], taxonomy)
            valid.append(normalized)

    summary = build_summary(valid, taxonomy)
    SUMMARY_PATH.write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {SUMMARY_PATH.name}: {summary['total_valid']} valid tickets")


if __name__ == "__main__":
    main()
