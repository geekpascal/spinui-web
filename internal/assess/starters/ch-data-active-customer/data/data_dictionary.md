# Data dictionary

## accounts.json
| field | meaning |
| --- | --- |
| `account_id` | stable identifier |
| `name` | customer name |
| `primary_email` | billing contact |
| `plan` | `trial`, `team`, `enterprise`, `comped` |
| `is_internal` | true for internal/QA tenants |
| `created_at` | signup date |

## events.json
One row per product event. `ts` is UTC ISO-8601. Covers March 2024 only.

## payments.json
| field | meaning |
| --- | --- |
| `paid_at` | date the charge succeeded (`YYYY-MM-DD`) |
| `amount_usd` | charge amount |
| `status` | `succeeded` only in this extract |
| `refunded_at` | date of refund, or `null` |
| `covers_through` | for prepaid terms, the last date covered |

## subscriptions.json
| field | meaning |
| --- | --- |
| `status` | `active` or `canceled` |
| `started_at` / `ended_at` | subscription lifetime; `ended_at` null while live |
