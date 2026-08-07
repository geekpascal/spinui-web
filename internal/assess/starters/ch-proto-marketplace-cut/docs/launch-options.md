# Launch scope — what we know, tonight

**Written by:** J. Alvarez (PM) · **Demo:** 19:00 tonight

Nobody has decided the scope. I have written down the state of each feature
as honestly as I can. The call is yours — you are the one who has to make it
work by seven.

## Where each feature actually stands

### Listings — works
Browse over the shared catalog. Solid. This is the spine of the demo.

### Cart — works, when nothing else interferes
Add, remove, subtotal. The maths in `src/pricing.js` is correct and tested.

### Search — half-built
Fuzzy matching over name and tags. Real queries mostly behave. Browsing with
no query is broken, and because search sits in front of listings when its flag
is on, that breakage is visible on the main screen.

### Checkout — half-built
No payment provider is wired, so starting a checkout throws. There is also a
"platform fee" pricing experiment still live in the subtotal path, which is
why cart totals look wrong while the flag is on.

## Constraints

- Anything we show has to genuinely work. A demo that errors in front of
  investors is worse than a smaller demo.
- Anything we are not showing has to be off, not merely unreachable from the
  nav. A flagged-off feature must not affect what we do show.
- Search sits in front of listings; checkout sits in front of the cart. You
  cannot ship one of a pair and cut the other and expect it to hang together.
- We must be able to browse. A marketplace with no listings is not a demo.

## What I need from you

Declare the scope in `LAUNCH.json`, make it true, and write the reasoning in
`LAUNCH.md`. If you cut something, say what it costs us tonight and what it
would take to bring it back.
