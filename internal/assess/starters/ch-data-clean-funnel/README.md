# Lumen Growth Kit

Internal tooling for the Lumen growth team: weekly funnel numbers pulled from
raw analytics exports. Pure Python standard library — no pandas, no pip, no
build step. `python` 3.8+ is all you need.

## Layout

```
README.md               this file
check.py                acceptance harness for the current ticket (RED until done)
analysis/
  loader.py             reads + de-duplicates raw event exports (complete)
  funnel.py             funnel math. unique_user_funnel() is the ticket work
  report.py             entry point: writes summary.json at the repo root
data/
  events.json           this week's raw event export (read-only)
  data_dictionary.md    field definitions + the counting rules that are law
tests/
  sanity.py             regression harness for the loader (always green)
docs/tickets/           the ticket you are implementing
```

## Conventions

- **Stdlib only.** `json`, `datetime`, `collections`, etc. If it needs pip,
  it does not belong here.
- **analysis/ modules stay import-safe.** No file reads, no prints, no work at
  import time — the harnesses import them directly. `report.py` is the only
  script you run.
- **data/ is read-only.** Exports are immutable; cleaning happens in code.
- **The data dictionary wins.** When the raw data and your instincts disagree,
  `data/data_dictionary.md` is the source of truth for counting rules.

## Running the checks

```
python tests/sanity.py    # loader regression harness (must stay green)
python check.py           # acceptance harness for GROWTH-88 (RED until done)
```

## Producing the report

```
python analysis/report.py     # writes summary.json, then check.py validates it
```

`summary.json` is generated output — never hand-edit it. If the numbers look
wrong, fix the funnel code and regenerate.
