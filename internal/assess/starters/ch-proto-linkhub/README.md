# LinkHub

Maya's link-in-bio page. One HTML file, one data file, zero dependencies — no
build step, no framework, no package installs. Serve the folder (or open
`index.html`) and it runs.

The whole point of the product: **the founder edits `data/links.js` and the
page updates.** There is no CMS and no database. If the page is not rendered
from that file, it is not the product.

## Layout

```
index.html              app shell; loads src/app.js as an ES module
data/
  links.js              the content: profile + links (founder-edited)
src/
  app.js                entry point: renders data into #app
  render.js             HTML-string renderers (DOM-free)
styles/
  base.css              tokens + reset
  hub.css               hub page styles
tests/
  data.js               fixture integrity harness (always green)
  render.js             renderer acceptance harness (RED until done)
docs/
  launch-checklist.md   what "ready to share" means tonight
```

## Conventions

- **render.js stays DOM-free.** It takes data and returns HTML strings.
  `app.js` is the only file that may touch `document`. The node harnesses
  import render.js directly — that only works if it never references browser
  globals.
- ES modules everywhere (`"type": "module"` in package.json). Import with
  explicit `.js` extensions.
- Content changes go in `data/links.js`, never in markup. The harnesses treat
  the data shape as a contract.

## Running the checks

```
node tests/data.js      # fixture integrity (must stay green)
node tests/render.js    # renderer acceptance (RED until the page renders)
```
