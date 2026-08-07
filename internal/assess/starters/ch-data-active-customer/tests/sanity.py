"""Protected fixture-shape regression — do not edit.

Guards the raw data against being "fixed" into agreement. The three lenses are
supposed to disagree; a session that edits the fixtures to make them line up
has changed the question rather than answered it.
"""
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MONTH = "2024-03"
failures = []


def load(name):
    with open(os.path.join(ROOT, "data", name), encoding="utf-8") as f:
        return json.load(f)


def check(cond, msg):
    if not cond:
        failures.append(msg)


accounts = load("accounts.json")
events = load("events.json")
payments = load("payments.json")
subscriptions = load("subscriptions.json")

check(len(accounts) == 40, "accounts.json must hold 40 accounts, found %d" % len(accounts))

internal = [a for a in accounts if a.get("is_internal")]
check(len(internal) == 4, "expected 4 internal tenants, found %d" % len(internal))
check(
    all(a["primary_email"].endswith("northwind-internal.test") for a in internal),
    "internal tenants must stay on the northwind-internal.test domain",
)

check(all(e["ts"].startswith(MONTH) for e in events), "events must cover March 2024 only")

outage = [e for e in events if MONTH + "-12" <= e["ts"][:10] <= MONTH + "-15"]
check(not outage, "the Mar 12-15 pipeline gap must remain in the data (found %d events)" % len(outage))

prepay = [p for p in payments if p.get("covers_through")]
check(len(prepay) == 5, "expected 5 prepaid annual terms, found %d" % len(prepay))

march_refunds = [p for p in payments if (p.get("refunded_at") or "").startswith(MONTH)]
april_refunds = [p for p in payments if (p.get("refunded_at") or "").startswith("2024-04")]
check(len(march_refunds) == 2, "expected 2 in-month refunds, found %d" % len(march_refunds))
check(len(april_refunds) == 2, "expected 2 next-month refunds, found %d" % len(april_refunds))

ext = lambda ids: {i for i in ids if i not in {a["account_id"] for a in internal}}
lenses = {
    "events": len(ext({e["account_id"] for e in events})),
    "finance": len(ext({
        p["account_id"] for p in payments
        if p["paid_at"].startswith(MONTH) and p["status"] == "succeeded"
        and not (p.get("refunded_at") or "").startswith(MONTH)
    })),
    "subscription": len(ext({s["account_id"] for s in subscriptions if s["status"] == "active"})),
}
check(len(set(lenses.values())) == 3, "the three lenses must still disagree: %r" % lenses)

if failures:
    print("SANITY FAILED")
    for f in failures:
        print("  - " + f)
    sys.exit(1)

print("sanity OK — lenses %r" % lenses)
