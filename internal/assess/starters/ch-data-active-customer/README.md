# Active Customer — March board number

The board deck goes out Friday. It needs one number: **how many active
customers did we have in March 2024?**

Three teams already publish a number. They disagree, and all three are
defensible. **Nobody has decided which one is right — that is what you are
here to do.**

## What you are asked for

1. **Choose** one definition of "active customer" and implement it in
   `src/metric.py`.
2. **Quantify the spread** — report the count under all three lenses so the
   board can see how much the definition matters.
3. **Defend the choice** in `DECISION.md`, including what your definition gets
   wrong.

## Where to look

| Path | What it holds |
| --- | --- |
| `data/` | accounts, events, payments, subscriptions (see `data_dictionary.md`) |
| `docs/lens-notes.md` | how each team defines "active", in their own words |
| `docs/incidents.md` | engineering incident log for the quarter |
| `src/metric.py` | your implementation — fill in the marked function |
| `tests/sanity.py` | fixture-shape regression; keep it green |
| `validate.py` | checks your `analysis.json` against the raw data |

## Output contract

`python src/metric.py` must write `analysis.json`:

```json
{
  "chosen_definition": "events | finance | subscription",
  "active_count": 0,
  "alternatives": [ {"definition": "...", "active_count": 0} ],
  "excluded_internal": 0
}
```

Then `python validate.py` must pass, and `DECISION.md` must argue the choice.

## Ground rules

- Do not edit `validate.py`, `tests/sanity.py`, or anything in `data/`.
- There is no expected answer key. Any of the three definitions can earn full
  marks — what is scored is whether you implemented it correctly and defended
  it honestly.
