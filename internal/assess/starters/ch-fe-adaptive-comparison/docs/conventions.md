# CSS & component conventions

1. **Custom properties only for color/spacing.** Pull from `styles/tokens.css`.
   A raw hex in a new stylesheet is a smell.
2. **Two layouts, one mount.** `mountComparison` renders both the table region
   and the cards region. CSS chooses which is visible at the breakpoint
   (`--bp-desktop: 768px`).
3. **Semantics first.** Desktop uses a real `<table>` with `<th>` headers.
   Mobile cards should expose plan name, price, and all eight features.
4. **No legacy imports.** `legacy/oldComparison.js` is a decoy.
5. **Document tradeoffs** in a root-level `DECISIONS.md` (pattern chosen,
   two alternatives rejected, why).
