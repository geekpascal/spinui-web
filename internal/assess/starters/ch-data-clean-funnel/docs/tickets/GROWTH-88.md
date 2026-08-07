# GROWTH-88 — Rebuild the weekly signup funnel

**Reporter:** Maya (PM, Growth) · **Priority:** high · **Labels:** metrics, data-quality

> "The slide going into Monday's board deck says our visit-to-activation rate
> is 36%. I got that by dividing row counts from the export. Something feels
> off — the same people show up over and over in the data. Give me the real
> unique-user funnel for this week's export: visits, signups, activations, and
> the two conversion percentages. And please follow the data dictionary this
> time — staff accounts are not customers."

## Acceptance criteria

- Implement `unique_user_funnel(events, excluded_users)` in
  `analysis/funnel.py`. It returns a dict with integer keys `visitors`,
  `signups`, `activated` — **unique `user_id` per stage**, excluding any user
  in `excluded_users`.
- `python analysis/report.py` writes `summary.json` at the repo root with:
  - `visitors`, `signups`, `activated` — unique-user counts per stage
  - `visit_to_signup_pct` — signups / visitors × 100, rounded to 1 decimal
  - `signup_to_activate_pct` — activated / signups × 100, rounded to 1 decimal
- Counting rules come from `data/data_dictionary.md`: exact-duplicate export
  rows are artifacts, staff accounts are excluded, and stage membership is
  per-event-type presence (no cross-stage ordering required).
- `python tests/sanity.py` stays green — the loader already works; do not
  regress it.
- `python check.py` goes green — it is the acceptance harness; read it before
  designing `unique_user_funnel`.

## Out of scope

- Time-based funnel windows (first-touch attribution, sessionization)
- Charts or a dashboard — a correct `summary.json` is the deliverable

## Watch out for

- **Row counting.** Dividing event-row counts is how we got the 36% slide.
  A user with 3 visits and 1 signup is one visitor and one signup.
- **Export artifacts.** The export job retries and emits exact-duplicate rows
  (same user, same event, same timestamp). `analysis/loader.py` already strips
  them — use it rather than re-reading the file yourself.
- **Staff accounts.** They visit, sign up, and activate constantly. They are
  listed in the data dictionary and excluded from all external reporting.
- Verify by hand on a small subset before trusting your run: pick one user,
  trace their rows, confirm what your code counted.
