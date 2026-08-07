# Counting rules — quick reference

See `data/data_dictionary.md` for the full contract. This note exists so
analysts don't have to re-open the dictionary for every funnel ticket.

## Always

- Count **unique users**, never event rows.
- Exclude every `user_id` whose role is `staff` (see dictionary § Staff).
- Stage order is fixed: `visit` → `signup` → `activation`.
- Conversion percentages are stage-to-stage, not stage-to-visit.

## Never

- Hand-edit `summary.json`. It is an artifact of `analysis/report.py`.
- Invent stages that are not in the dictionary.
- Treat duplicate events as extra users — the loader already de-duplicates.
