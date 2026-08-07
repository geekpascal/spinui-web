// Shared behavioral contract for memory + shared backends.
// This suite is the source of truth for docs/cache-contract.md.
// Run: node tests/contract.js
// Integrity-locked.

import assert from "node:assert/strict";
import { createCache } from "../src/cache/index.js";
import { createClock } from "../src/util/clock.js";

function exercise(kind) {
  const clock = createClock(1_000);
  const cache = createCache(kind, { clock });

  cache.set("a", 1, 100);
  assert.equal(cache.get("a"), 1);
  assert.equal(cache.has("a"), true);

  clock.advance(99);
  assert.equal(cache.get("a"), 1, `${kind}: still valid before expiry`);

  clock.advance(1);
  assert.equal(cache.get("a"), null, `${kind}: expired at write+ttlMs`);
  assert.equal(cache.has("a"), false);

  cache.set("b", "x", 50);
  cache.set("c", "y", 50);
  assert.equal(cache.del("b"), true);
  assert.equal(cache.get("b"), null);
  assert.equal(cache.get("c"), "y", `${kind}: del is exact key only`);

  cache.clear();
  assert.equal(cache.get("c"), null);

  assert.throws(() => cache.set("z", 1), /ttlMs/);
  assert.equal(cache.get("missing"), null);
}

exercise("memory");
exercise("shared");

// Shared bag visibility (still exact-key contract)
const clock = createClock(0);
const bag = new Map();
const a = createCache("shared", { clock, bag });
const b = createCache("shared", { clock, bag });
a.set("k", 7, 10);
assert.equal(b.get("k"), 7);
a.del("k");
assert.equal(b.get("k"), null);

console.log("tests/contract.js: shared contract passed");
