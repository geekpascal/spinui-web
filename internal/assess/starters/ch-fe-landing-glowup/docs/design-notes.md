# Brewline — design notes (polish pass)

**From:** Marisol (design) · **For:** whoever picks up the landing glow-up

The brand is warm, small-batch, honest. The current site is structurally fine
but reads like a classified ad. These notes are the intended look — treat them
as the spec, not as suggestions.

## Palette

Everything comes from `styles/tokens.css`. Paper background (`--paper`),
roasted-ink text (`--ink`), terracotta accent (`--accent`) reserved for
actions and one or two highlights per page. The raw grays and link-blue
currently in `sections.css` are placeholders, not brand.

## Type

- Headlines are serif (the Georgia/Charter stack in the tokens), body copy is
  the system sans stack.
- The fixed pixel ramp in `tokens.css` was a stopgap. Display sizes should be
  **fluid** — use `clamp()` with a real minimum and maximum so the hero
  headline scales from a 320px phone up to a wide monitor without jumps.
- Body text never below 15px; line length capped around 65ch for paragraphs.

## Rhythm

Sections breathe: vertical padding from the spacing scale (`--space-4` up,
not 16px). Content column centered at `--maxw`. Cards get `--radius` and a
soft border or shadow — not a 1px gray hairline.

## Hero

The hero is the moment. Big fluid headline, one supporting sentence, one
obvious call to action (the terracotta button). It should feel like a coffee
brand — a warm background band, generous space — not a paragraph and a lonely
button.

## Navigation

Below **720px** the inline links don't fit. The intended behavior:

- A toggle button appears (`.nav-toggle`, with `aria-expanded` reflecting
  state and `aria-controls` pointing at the menu).
- The menu collapses to a vertical stack, hidden until the toggle opens it.
- `scripts/nav.js` already implements the toggle logic — wire it in, don't
  rewrite it. Above 720px nothing changes.

## Motion

Sections reveal on scroll instead of popping: elements marked `data-reveal`
start slightly translated and transparent, and settle into place over
~200ms when they enter the viewport. `scripts/reveal.js` handles the
observation — the pages need to load it and mark the sections. Respect
`prefers-reduced-motion`: the reveal should be instant for users who ask for
that.

## Mobile

Design for a 375px phone first. Nothing may overflow horizontally at 320px —
not the plans row, not the origin cards, not the nav.
