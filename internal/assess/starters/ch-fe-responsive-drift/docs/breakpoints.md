# AtlasBoard breakpoints

Design-approved viewport bands. Implement these in `styles/` — do not invent
a different grid of breakpoints without updating this doc.

| Name   | Width        | Intent                                      |
|--------|--------------|---------------------------------------------|
| phone  | ≤ 480px      | single-column metrics; filters wrap         |
| tablet | ≤ 768px      | filters flex-wrap; cards may go 2-col       |
| desktop| ≥ 769px      | three-column metrics; filter row inline     |

## Rules

1. The filter bar must never force horizontal scroll between 320px and 1400px.
2. Interactive elements need a visible `:focus-visible` ring (do not leave
   `outline: none` without a replacement).
3. Metric card labels of any length must not blow out neighboring cards —
   use `overflow-wrap` / `word-break` / ellipsis with a defined max width.
4. Do **not** paper over overflow with `overflow: hidden` on `.dashboard`.
