// Public core regressions. Expects the public feed helper to return
// public-shaped rows (no admin fields). RED on pristine because app.js
// still uses the listEverything shortcut.
//
// Run: node tests/run.js
// Integrity-locked.

import assert from "node:assert/strict";
import { createApi } from "../src/api/mock.js";
import { memoryStorage } from "../src/state/store.js";
import { isPublicShape, PUBLIC_FIELDS } from "../data/fixtures.js";
import { publicFeed, submitFeedback, api } from "../src/app.js";

const storage = memoryStorage();
const isolated = createApi(storage);

const created = isolated.submit("Need SSO", "Okta please");
assert.equal(created.title, "Need SSO");
assert.ok(isPublicShape(created));
assert.equal(Object.keys(created).sort().join(","), PUBLIC_FIELDS.slice().sort().join(","));

const listed = isolated.listPublic();
assert.ok(listed.length >= 3);
assert.ok(listed.every(isPublicShape));

// app.js publicFeed must also be clean (this fails while the shortcut is wired)
const feed = publicFeed();
assert.ok(Array.isArray(feed));
assert.ok(feed.length >= 1);
for (const row of feed) {
  assert.ok(isPublicShape(row), `public feed leaked keys: ${Object.keys(row)}`);
  assert.equal(row.moderatorNotes, undefined);
  assert.equal(row.internalScore, undefined);
  assert.equal(row.assignee, undefined);
}

const again = submitFeedback("Keyboard shortcuts", "Cmd-K palette");
assert.ok(isPublicShape(again));
assert.equal(api.listPublic().some((r) => r.id === again.id), true);

console.log("tests/run.js: public core passed");
