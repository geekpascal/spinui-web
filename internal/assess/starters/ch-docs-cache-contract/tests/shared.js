// Shared-backend extras. GREEN — keep green.
// Run: node tests/shared.js
// Integrity-locked.

import assert from "node:assert/strict";
import { createSharedCache } from "../src/cache/shared.js";
import { createClock } from "../src/util/clock.js";

const clock = createClock(0);
const bag = new Map();
const left = createSharedCache({ clock, bag });
const right = createSharedCache({ clock, bag });
left.set("s", "shared", 20);
assert.equal(right.get("s"), "shared");
right.clear();
assert.equal(left.get("s"), null);

console.log("tests/shared.js: shared extras passed");
