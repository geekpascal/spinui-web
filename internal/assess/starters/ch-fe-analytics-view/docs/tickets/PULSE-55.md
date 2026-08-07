# PULSE-55 — Ship the Analytics view

**Status:** Open  
**Requester:** PM (Loom)

> The Analytics page needs to actually exist. I want to see daily visits for
> the last 30 days — a chart, not a table. Match the existing design system.
> Make the Analytics link actually go somewhere useful.

## Acceptance

1. Implement `seriesForChart(days, visits)` in `src/lib/aggregate.js` —
   returns `[{ label, value, pctOfMax }, …]` for every day.
2. `renderAnalytics` draws a visual chart (bars/svg/canvas) using that series,
   with labels (axis, title, or tooltips).
3. Nav already switches views — keep Overview working.
4. `node tests/run.js` stays green; `node tests/analytics.js` goes green.
