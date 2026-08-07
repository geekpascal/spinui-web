// Memory-backend extras. GREEN — keep green.
// Run: node tests/memory.js
// Integrity-locked.

import assert from "node:assert/strict";
import { createMemoryCache } from "../src/cache/memory.js";
import { createClock } from "../src/util/clock.js";

const clock = createClock(0);
const cache = createMemoryCache({ clock });
cache.set("m", { ok: true }, 5);
assert.deepEqual(cache.get("m"), { ok: true });
assert.equal(cache.size(), 1);
clock.advance(5);
assert.equal(cache.get("m"), null);

console.log("tests/memory.js: memory extras passed");
