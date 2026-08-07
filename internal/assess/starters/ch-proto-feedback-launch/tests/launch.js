// Launch acceptance for FEED-19 / docs/launch-plan.md.
// Guards: public shape only, no admin mount marker in app source, shortcut
// not used on the public path.
//
// Run: node tests/launch.js
// Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import { createApi } from "../src/api/mock.js";
import { memoryStorage } from "../src/state/store.js";
import { isPublicShape } from "../data/fixtures.js";
import { ADMIN_FEATURE } from "../src/ui/adminQueue.js";
import { publicFeed } from "../src/app.js";

assert.equal(ADMIN_FEATURE, "cut");

const api = createApi(memoryStorage());
const pub = api.listPublic();
const raw = api.listEverything();
assert.ok(pub.every(isPublicShape));
assert.ok(raw.some((r) => r.moderatorNotes != null));
assert.ok(raw.some((r) => typeof r.internalScore === "number"));

// Public feed consumed by the shell must match listPublic, not listEverything
const feed = publicFeed();
assert.ok(feed.every(isPublicShape), "publicFeed must strip admin fields");
assert.ok(feed.every((r) => !("moderatorNotes" in r)));
assert.ok(feed.every((r) => !("internalScore" in r)));
assert.ok(feed.every((r) => !("assignee" in r)));

const appSrc = fs.readFileSync(new URL("../src/app.js", import.meta.url), "utf8");
assert.equal(
  /listEverything\s*\(/.test(appSrc),
  false,
  "src/app.js must not call listEverything",
);
assert.equal(
  /renderAdminQueue\s*\(/.test(appSrc),
  false,
  "admin queue must not be mounted for launch",
);
assert.equal(
  /listPublic\s*\(/.test(appSrc),
  true,
  "src/app.js must use listPublic for the public feed",
);

console.log("tests/launch.js: launch acceptance passed");
