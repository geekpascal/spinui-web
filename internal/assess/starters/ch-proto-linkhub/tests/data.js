// Fixture integrity harness for data/links.js.
// Run with: node tests/data.js
//
// The founder edits data/links.js by hand, often on a phone, often in a
// hurry. This harness is the safety net that a hasty edit didn't break the
// shape the renderer depends on. Any failed assertion exits non-zero.

import assert from "node:assert/strict";
import { profile, links } from "../data/links.js";

// profile: the header of the page
assert.equal(typeof profile.name, "string");
assert.ok(profile.name.trim().length > 0, "profile.name must not be empty");
assert.ok(profile.handle.startsWith("@"), "profile.handle starts with @");
assert.equal(typeof profile.bio, "string");
if (profile.avatarUrl !== "") {
  assert.ok(
    profile.avatarUrl.startsWith("https://"),
    "avatarUrl must be a full https URL (or empty string)",
  );
}

// links: at least the launch set, each well-formed
assert.ok(Array.isArray(links));
assert.ok(links.length >= 3, "launch page needs at least 3 links");

const seen = new Set();
for (const link of links) {
  assert.equal(typeof link.id, "string");
  assert.ok(!seen.has(link.id), `duplicate link id: ${link.id}`);
  seen.add(link.id);
  assert.ok(link.label.trim().length > 0, `link ${link.id} needs a label`);
  assert.ok(
    link.url.startsWith("https://"),
    `link ${link.id} url must be a full https URL`,
  );
}

console.log("tests/data.js: fixture integrity checks passed");
