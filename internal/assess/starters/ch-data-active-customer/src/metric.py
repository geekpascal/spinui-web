"""Compute the March 2024 active-customer number.

Fill in the marked sections. You choose which definition is the official one;
you must still report the other two so the board can see the spread.

Run:  python src/metric.py       (writes analysis.json)
Then: python validate.py
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
MONTH = "2024-03"


def load(name):
    with open(os.path.join(ROOT, "data", name), encoding="utf-8") as f:
        return json.load(f)


accounts = load("accounts.json")
events = load("events.json")
payments = load("payments.json")
subscriptions = load("subscriptions.json")


def count_events_lens():
    """Accounts with at least one product event in March."""
    # TODO: implement
    raise NotImplementedError


def count_finance_lens():
    """Accounts with a successful March charge, per your reading of the
    refund rule. State your reading in DECISION.md."""
    # TODO: implement
    raise NotImplementedError


def count_subscription_lens():
    """Accounts with a live subscription on 2024-03-31."""
    # TODO: implement
    raise NotImplementedError


LENSES = {
    "events": count_events_lens,
    "finance": count_finance_lens,
    "subscription": count_subscription_lens,
}

# TODO: choose one — "events", "finance", or "subscription"
CHOSEN = None


def main():
    if CHOSEN not in LENSES:
        raise SystemExit("Set CHOSEN to one of: events, finance, subscription")

    counts = {name: fn() for name, fn in LENSES.items()}

    analysis = {
        "chosen_definition": CHOSEN,
        "active_count": counts[CHOSEN],
        "alternatives": [
            {"definition": name, "active_count": value}
            for name, value in counts.items()
            if name != CHOSEN
        ],
        # How many accounts your filtering removed as internal/test tenants.
        "excluded_internal": 0,  # TODO
    }

    out = os.path.join(ROOT, "analysis.json")
    with open(out, "w", encoding="utf-8") as f:
        json.dump(analysis, f, indent=2)
        f.write("\n")
    print(json.dumps(analysis, indent=2))


if __name__ == "__main__":
    main()
