# Data dictionary — support ticket exports

Applies to `data/tickets.csv` and any future drops in `data/`.

## File: `tickets.csv`

One row per synced ticket record. Header:
`id,created,channel,priority,subject,resolution_minutes`

| field                | type   | meaning                                                       |
|----------------------|--------|---------------------------------------------------------------|
| `id`                 | string | ticket identifier — NOT unique in the export (see rule 1)     |
| `created`            | string | `YYYY-MM-DD HH:MM`, sometimes date-only (treat as midnight)   |
| `channel`            | string | how the ticket arrived; messy casing/whitespace               |
| `priority`           | string | triage priority; messy casing/whitespace                      |
| `subject`            | string | free text; may contain commas (RFC-4180 quoted)               |
| `resolution_minutes` | string | minutes to resolve; junk sentinels appear (rule 2)            |

## Cleaning rules (normative)

1. **Duplicate IDs.** The helpdesk re-syncs tickets, so the same `id`
   appears more than once with different values. Keep the row with the
   earliest `created`; on identical timestamps keep the first occurrence in
   file order. (Note: this is *not* "drop duplicate rows" — the copies often
   disagree.)
2. **Junk resolution values.** `resolution_minutes` that is empty, `n/a`,
   `null`, or otherwise non-numeric drops the entire row. So does a negative
   value.
3. **Normalization.** Trim whitespace and lowercase `channel` and
   `priority`. After normalization, a row whose channel is not in
   `taxonomy.json`'s `channels`, or whose priority is not in `priorities`,
   is dropped.
4. **Categorization.** Lowercase the subject. Check categories in the order
   they appear in `taxonomy.json`'s `categories` object; the first category
   with any keyword appearing as a substring wins. No match →
   `fallback_category`.
5. **Reporting conventions.** `avg_resolution_minutes` is the mean over
   valid rows, rounded to 1 decimal. `busiest_channel` is the channel with
   the most valid rows; ties break alphabetically. `by_priority` and
   `by_category` always include every taxonomy key, even when the count
   is zero.

## Known quirks

- Subjects are user-typed: expect commas inside quoted fields and
  `""escaped""` quotes. Parse with the `csv` module, never `split(",")`.
- A handful of `created` values are date-only and some use a non-padded
  hour (`9:05`). Both are valid.
- The re-sync copies (rule 1) can carry *newer, wrong* resolution values.
  Earliest created wins even when the copy looks fresher.
