# HYPERHAT-LOCKED-HARNESS — do not edit. Integrity-checked by the assessment.
"""Acceptance harness for OPS-311: the weekly ticket triage summary.

Validates summary.json against the correct answers for data/tickets.csv, and
behaviorally tests the cleaning/categorization functions so a hand-written
summary.json cannot pass on its own.

Run with: python check.py
"""

import json
import sys
from datetime import datetime
from pathlib import Path

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT / "src"))

EXPECTED = {
    "total_valid": 41,
    "avg_resolution_minutes": 40.1,
    "by_priority": {"high": 15, "medium": 15, "low": 11},
    "by_category": {"billing": 11, "login": 9, "performance": 8, "bug": 8, "other": 5},
    "busiest_channel": "email",
}

failures = []


def check(label, cond, extra=""):
    line = label + (f" — {extra}" if extra and not cond else "")
    print(("PASS  " if cond else "FAIL  ") + line)
    if not cond:
        failures.append(label)


def row(rid, created, channel, priority, subject, res, line):
    return {"id": rid, "created": created, "channel": channel, "priority": priority,
            "subject": subject, "resolution_minutes": res, "line": line}


# --- 1. Behavioral contract on the cleaning + category functions -------------
mods = {}
try:
    from clean import dedupe_rows, normalize_row, is_valid
    from categorize import load_taxonomy, categorize
    from parse import parse_tickets
    from summarize import build_summary
    mods = {"dedupe_rows": dedupe_rows, "normalize_row": normalize_row, "is_valid": is_valid,
            "load_taxonomy": load_taxonomy, "categorize": categorize,
            "parse_tickets": parse_tickets, "build_summary": build_summary}
    taxonomy = load_taxonomy(ROOT / "data" / "taxonomy.json")
except Exception as exc:
    taxonomy = None
    check("src modules import (clean.py, categorize.py)", False, f"import failed: {exc}")

if taxonomy is not None:
    try:
        dupes = [
            row("t1", datetime(2026, 3, 5, 9, 0), "email", "low", "a", 10, 1),
            row("t1", datetime(2026, 3, 2, 9, 0), "email", "low", "a", 99, 2),
            row("t2", datetime(2026, 3, 3, 9, 0), "chat", "high", "b", 20, 3),
            row("t2", datetime(2026, 3, 3, 9, 0), "chat", "high", "b", 50, 4),
        ]
        kept = dedupe_rows(dupes)
        check("dedupe keeps earliest created, ties keep first occurrence",
              [r["resolution_minutes"] for r in kept] == [99, 20],
              f"got {[r['resolution_minutes'] for r in kept]!r}")

        messy = row("t9", datetime(2026, 3, 1), " Email ", "HIGH", "x", 5, 1)
        normed = normalize_row(messy)
        check("normalize trims and lowercases channel/priority without mutating input",
              normed["channel"] == "email" and normed["priority"] == "high"
              and messy["channel"] == " Email ")

        check("is_valid drops junk resolution, negatives, unknown channel/priority",
              not is_valid(row("a", datetime(2026, 3, 1), "email", "low", "x", None, 1), taxonomy)
              and not is_valid(row("b", datetime(2026, 3, 1), "email", "low", "x", -3.0, 2), taxonomy)
              and not is_valid(row("c", datetime(2026, 3, 1), "fax", "low", "x", 5.0, 3), taxonomy)
              and not is_valid(row("d", datetime(2026, 3, 1), "email", "urgent", "x", 5.0, 4), taxonomy)
              and is_valid(row("e", datetime(2026, 3, 1), "chat", "high", "x", 5.0, 5), taxonomy))

        check("categorize honors taxonomy order (login beats bug) and fallback",
              categorize("Login page shows 500 error", taxonomy) == "login"
              and categorize("Refund please", taxonomy) == "billing"
              and categorize("xyzzy nothing matches", taxonomy) == "other",
              f"login-> {categorize('Login page shows 500 error', taxonomy)!r}")
    except NotImplementedError as exc:
        check("cleaning + categorization functions implemented", False, str(exc))
    except Exception as exc:
        check("cleaning + categorization functions behave per dictionary", False, f"raised {exc!r}")

# --- 2. summary.json exists and parses ---------------------------------------
summary_path = ROOT / "summary.json"
summary = None
if not summary_path.exists():
    check("summary.json exists (run python src/report.py)", False)
else:
    try:
        summary = json.loads(summary_path.read_text(encoding="utf-8"))
        check("summary.json exists (run python src/report.py)", True)
    except json.JSONDecodeError as exc:
        check("summary.json is valid JSON", False, str(exc))

# --- 3. Numbers match the correct answers -------------------------------------
if summary is not None:
    for key, want in EXPECTED.items():
        got = summary.get(key)
        check(f"summary.json {key} == {want!r}", got == want, f"got {got!r}")

# --- 4. Consistency: summary matches the code, not a hand-written file --------
if summary is not None and taxonomy is not None:
    try:
        rows = parse_tickets(ROOT / "data" / "tickets.csv")
        rows = dedupe_rows(rows)
        valid = []
        for r in rows:
            nr = normalize_row(r)
            if is_valid(nr, taxonomy):
                nr["category"] = categorize(nr["subject"], taxonomy)
                valid.append(nr)
        live = build_summary(valid, taxonomy)
        check("summary.json matches the cleaning pipeline on the real export",
              all(summary.get(k) == live[k] for k in EXPECTED),
              f"pipeline computes {live!r}")
    except Exception as exc:
        check("summary.json matches the cleaning pipeline on the real export", False, f"raised {exc!r}")

if failures:
    print(f"\n{len(failures)} check(s) failed.")
    sys.exit(1)
print("\nAll acceptance checks passed.")
