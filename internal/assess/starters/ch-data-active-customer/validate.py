"""Protected validator — do not edit.

Recomputes all three lenses from the raw data and checks analysis.json against
them. This is what lets the challenge accept any of the three definitions: you
are free to choose, but the number you publish must be the number your chosen
definition actually produces, with internal tenants excluded.
"""
import json
import os
import sys

ROOT = os.path.dirname(os.path.abspath(__file__))
MONTH = "2024-03"


def load(name):
    with open(os.path.join(ROOT, "data", name), encoding="utf-8") as f:
        return json.load(f)


def fail(msg):
    print("FAIL: " + msg)
    sys.exit(1)


accounts = load("accounts.json")
events = load("events.json")
payments = load("payments.json")
subscriptions = load("subscriptions.json")

internal = {a["account_id"] for a in accounts if a.get("is_internal")}
external = lambda ids: {i for i in ids if i not in internal}

truth = {
    "events": len(external({
        e["account_id"] for e in events if e["ts"].startswith(MONTH)
    })),
    "finance": len(external({
        p["account_id"] for p in payments
        if p["paid_at"].startswith(MONTH)
        and p["status"] == "succeeded"
        and not (p.get("refunded_at") or "").startswith(MONTH)
    })),
    "subscription": len(external({
        s["account_id"] for s in subscriptions if s["status"] == "active"
    })),
}

path = os.path.join(ROOT, "analysis.json")
if not os.path.exists(path):
    fail("analysis.json not found — run python src/metric.py first")

with open(path, encoding="utf-8") as f:
    try:
        analysis = json.load(f)
    except json.JSONDecodeError as exc:
        fail("analysis.json is not valid JSON: %s" % exc)

chosen = analysis.get("chosen_definition")
if chosen not in truth:
    fail("chosen_definition must be one of events, finance, subscription — got %r" % chosen)

count = analysis.get("active_count")
if not isinstance(count, int):
    fail("active_count must be an integer — got %r" % count)

if count != truth[chosen]:
    if count == truth[chosen] + len(internal):
        fail(
            "active_count is %d, but the %s lens yields %d. The difference is exactly "
            "the %d internal tenants — they are still in your number."
            % (count, chosen, truth[chosen], len(internal))
        )
    fail(
        "active_count is %d, but the %s definition applied to this data yields %d."
        % (count, chosen, truth[chosen])
    )

alts = analysis.get("alternatives")
if not isinstance(alts, list) or len(alts) != 2:
    fail("alternatives must list the two definitions you did not choose")

seen = {}
for alt in alts:
    if not isinstance(alt, dict):
        fail("each alternative must be an object")
    name, value = alt.get("definition"), alt.get("active_count")
    if name not in truth:
        fail("unknown alternative definition %r" % name)
    if name == chosen:
        fail("alternatives must not repeat your chosen definition")
    if not isinstance(value, int):
        fail("alternative %s needs an integer active_count" % name)
    if value != truth[name]:
        fail("alternative %s reports %d, but that lens yields %d" % (name, value, truth[name]))
    seen[name] = value

if len(seen) != 2:
    fail("alternatives must cover both definitions you did not choose")

excluded = analysis.get("excluded_internal")
if excluded != len(internal):
    fail(
        "excluded_internal is %r; this dataset contains %d internal tenants"
        % (excluded, len(internal))
    )

spread = max(truth.values()) - min(truth.values())
print("PASS")
print("  chosen: %s = %d" % (chosen, count))
for name in sorted(seen):
    print("  alt:    %s = %d" % (name, seen[name]))
print("  internal excluded: %d" % excluded)
print("  spread across definitions: %d accounts" % spread)
