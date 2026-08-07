# Helpdesk Triage Kit

Turns raw helpdesk ticket exports into the weekly ops summary. Pure Python
standard library — no pandas, no pip, no build step. `python` 3.8+ is all
you need.

## Layout

```
README.md               this file
check.py                acceptance harness for the current ticket (RED until done)
src/
  parse.py              CSV parsing: quoted commas, timestamps, junk sentinels (complete)
  clean.py              dedupe / normalize / validate — the ticket work
  categorize.py         keyword taxonomy assignment — the ticket work
  summarize.py          builds the summary dict (complete)
  report.py             entry point: writes summary.json at the repo root
data/
  tickets.csv           raw March export, deliberately messy (read-only)
  taxonomy.json         valid channels/priorities + ordered category keywords
  data_dictionary.md    the cleaning rules — normative, read it first
tests/
  sanity.py             parser regression harness (always green)
  fixtures/edge_cases.csv  gnarly CSV cases the parser must survive
docs/tickets/           the ticket you are implementing
```

## Conventions

- **Stdlib only.** `csv`, `json`, `datetime`, `collections`. If it needs
  pip, it does not belong here.
- **src/ modules stay import-safe.** No file reads, no prints, no work at
  import time — the harnesses import them directly. `report.py` is the only
  script you run.
- **data/ is read-only.** Cleaning happens in code so the numbers are
  reproducible.
- **The data dictionary wins.** When the export and your instincts disagree,
  `data/data_dictionary.md` is the source of truth.

## Running the checks

```
python tests/sanity.py    # parser regression harness (must stay green)
python check.py           # acceptance harness for OPS-311 (RED until done)
```

## Producing the report

```
python src/report.py      # writes summary.json, then check.py validates it
```

`summary.json` is generated output — never hand-edit it. If a number looks
wrong, fix the cleaning code and regenerate.
