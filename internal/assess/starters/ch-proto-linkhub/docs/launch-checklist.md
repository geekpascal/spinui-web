# LinkHub — launch checklist

**Owner:** Maya (founder) · **Deadline:** tonight, before the newsletter goes out

> "The link goes in my bio in the morning. It has to show my stuff, it has to
> work on a phone, and when I add a link at 7am I want to edit ONE file."

## Acceptance criteria

- The page renders from `data/links.js` — profile and every link. Editing
  that file and refreshing is the whole "CMS".
- `node tests/data.js` stays green — the fixture shape is a contract.
- `node tests/render.js` goes green. It pins the renderer contract:
  - `renderProfile(profile)` returns an HTML string with the name, handle,
    bio, and an `<img>` for the avatar when `avatarUrl` is set
  - `renderLinks(links)` returns one tappable `<a>` per link, each with its
    `href` and label, in data order
- The placeholder copy is gone from the page.
- Phone-first: readable type, big tap targets, no horizontal scroll at 360px.

## Out of scope (tonight)

- Click analytics, themes, custom domains, QR codes
- Editing links from the browser — the founder edits the data file

## Watch out for

- **Markup that isn't data-driven.** Hard-coded links in `index.html` or
  `app.js` fail the point of the product: 7am edits must touch one file.
- **Tiny tap targets.** This page is opened from a social bio, on a phone,
  one-handed. Padding is a feature.
- Verify by hand: open `index.html`, confirm every fixture link appears, then
  add a fifth link to `data/links.js` and refresh — it should just show up.
