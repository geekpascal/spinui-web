# HYPERHAT-LOCKED-HARNESS — do not edit. Integrity-checked by the assessment.
"""Regression harness for src/parse.py. Always green on a healthy repo.

Run with: python tests/sanity.py
"""

import sys
from datetime import datetime
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "src"))

from parse import parse_tickets  # noqa: E402
from categorize import load_taxonomy  # noqa: E402

failures = []


def check(label, cond, extra=""):
    line = label + (f" — {extra}" if extra and not cond else "")
    print(("PASS  " if cond else "FAIL  ") + line)
    if not cond:
        failures.append(label)


rows = parse_tickets(ROOT / "data" / "tickets.csv")
check("parses all 50 export rows", len(rows) == 50, f"got {len(rows)}")

by_id = {}
for r in rows:
    by_id.setdefault(r["id"], []).append(r)

check("quoted comma in subject survives", by_id["119"][0]["subject"] == "Forgot password, locked out",
      repr(by_id.get("119", [{}])[0].get("subject")))
check("date-only created becomes midnight", by_id["112"][0]["created"] == datetime(2026, 3, 6, 0, 0),
      repr(by_id.get("112", [{}])[0].get("created")))
check("junk resolution sentinels parse to None",
      by_id["141"][0]["resolution_minutes"] is None
      and by_id["142"][0]["resolution_minutes"] is None
      and by_id["143"][0]["resolution_minutes"] is None)
check("negative resolution parses as a number (validity is clean.py's job)",
      by_id["146"][0]["resolution_minutes"] == -5.0)
check("messy channel text is preserved for clean.py", by_id["109"][0]["channel"] == " Email")
check("re-synced duplicate ids are all present (dedupe is clean.py's job)",
      len(by_id["103"]) == 2 and len(by_id["108"]) == 2 and len(by_id["115"]) == 2)

edge = parse_tickets(ROOT / "tests" / "fixtures" / "edge_cases.csv")
check("edge-case fixture parses 3 rows", len(edge) == 3, f"got {len(edge)}")
check("escaped quotes survive", edge[0]["subject"] == 'He said "it\'s broken, fix it" twice',
      repr(edge[0]["subject"]) if edge else "no rows")
check("non-padded hour parses", edge[2]["created"] == datetime(2026, 3, 2, 9, 5),
      repr(edge[2]["created"]) if len(edge) > 2 else "no rows")

taxonomy = load_taxonomy(ROOT / "data" / "taxonomy.json")
check("taxonomy loads with channels and ordered categories",
      taxonomy["channels"] == ["email", "chat", "phone"]
      and list(taxonomy["categories"]) == ["billing", "login", "performance", "bug"])

if failures:
    print(f"\n{len(failures)} parser check(s) failed.")
    sys.exit(1)
print("\nAll parser sanity checks passed.")
