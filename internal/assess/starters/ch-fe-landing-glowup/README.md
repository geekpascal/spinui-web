# Brewline

Fresh-roast coffee subscription. This repo is the marketing site: two static
pages, no build step, no dependencies. Open `index.html` (or serve the folder)
and it runs.

## Layout

```
index.html          home page: hero, plans, how it works, reviews
menu.html           the coffees page: current rotating origins
styles/
  tokens.css        design tokens (color, spacing, type ramp) + reset
  sections.css      per-section styles (topbar, hero, plans, footer...)
scripts/
  nav.js            mobile nav toggle helper (written, not wired in yet)
  reveal.js         scroll-reveal helper (written, not wired in yet)
docs/
  design-notes.md   the design team's intended look — read this first
```

## Conventions

- **Tokens before raw values.** Color, spacing, and type sizes come from the
  custom properties in `styles/tokens.css`. If you reach for a raw hex or a
  one-off px value, check the tokens first.
- **Both pages stay in sync.** `index.html` and `menu.html` share the header,
  nav, and footer markup. A change to one page's chrome goes in the other too.
- **Scripts are plain ES modules.** Load them with
  `<script type="module" src="scripts/....js">`. No bundler, no CDN links.
- The helpers in `scripts/` are team-reviewed. Wire them in; don't rewrite
  them inline in the HTML.

## The current state

The site works, but it's plain: fixed pixel type, a nav that doesn't fit small
screens, and no motion at all. `docs/design-notes.md` has the intended look —
that document is the target for the current polish pass.

## Verifying

There's no test harness on this project — verify by eye and by size:

- Open both pages and resize to 375px and 320px: no horizontal scroll, the
  nav collapses to its toggle, text stays readable.
- Scroll: sections ease in instead of popping in all at once.
- The graded checks read only `styles/`, `scripts/`, and the two HTML pages.
  Prose in `README.md` or `docs/` doesn't count as implementing anything.
