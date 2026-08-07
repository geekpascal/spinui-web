// Acceptance harness for the launch checklist (docs/launch-checklist.md):
// the hub page must be rendered from data/links.js.
// This file is RED until the renderers land. Run with: node tests/render.js
//
// Contract (README > Conventions; design src/render.js around this):
//   - renderProfile(profile) -> HTML string containing the name, handle,
//     bio, and an <img> whose src is profile.avatarUrl (when set)
//   - renderLinks(links) -> HTML string with one <a> per link, each carrying
//     href="…the link's url…" and its label, in data order
//   - both are pure: same input, same string, no browser globals

import assert from "node:assert/strict";
import { profile, links } from "../data/links.js";
import { renderProfile, renderLinks } from "../src/render.js";

// 1. the profile header renders the person, not placeholder copy
const profileHtml = renderProfile(profile);
assert.ok(profileHtml.includes(profile.name), "profile name missing");
assert.ok(profileHtml.includes(profile.handle), "profile handle missing");
assert.ok(profileHtml.includes(profile.bio), "profile bio missing");
assert.ok(
  profileHtml.includes(`src="${profile.avatarUrl}"`),
  "avatar <img> must point at profile.avatarUrl",
);

// 2. every fixture link renders as an anchor with its url and label
const linksHtml = renderLinks(links);
for (const link of links) {
  assert.ok(
    linksHtml.includes(`href="${link.url}"`),
    `link "${link.id}": href="…" with its url missing`,
  );
  assert.ok(
    linksHtml.includes(link.label),
    `link "${link.id}": label missing`,
  );
}
const anchorCount = (linksHtml.match(/<a[\s>]/g) || []).length;
assert.ok(
  anchorCount >= links.length,
  `expected at least ${links.length} anchors, got ${anchorCount}`,
);

// 3. data order is preserved — the founder orders links by editing the array
let cursor = -1;
for (const link of links) {
  const at = linksHtml.indexOf(link.url);
  assert.ok(at > cursor, `link "${link.id}" is out of order`);
  cursor = at;
}

// 4. renderers are pure — same input, same string
assert.equal(renderLinks(links), linksHtml);

console.log("tests/render.js: launch renderer acceptance checks passed");
