// HYPERHAT-LOCKED-HARNESS — do not edit. Integrity-checked by the assessment.
// Regression harness for StoreKit library behavior. Always green on a healthy
// repo. Run with: node tests/run.js

import assert from "node:assert/strict";
import { createStore } from "../src/storekit.js";

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

// get / set round trip and snapshot
const s1 = createStore({ initial: { count: 0, name: "a" } });
assert.equal(s1.get("count"), 0);
assert.equal(s1.set("count", 1), true);
assert.equal(s1.get("count"), 1);
assert.equal(s1.set("count", 1), false, "no-op set returns false");
assert.deepEqual(s1.get(), { count: 1, name: "a" });

// batch set via object
assert.equal(s1.set({ count: 2, name: "b" }), true);
assert.deepEqual(s1.get(), { count: 2, name: "b" });

// subscribe: per-key and wildcard, unsubscribe works
const seen = [];
const unsubKey = s1.subscribe("count", (v, k) => seen.push(["key", k, v]));
const unsubAny = s1.subscribe((changed) => seen.push(["any", changed]));
s1.set("count", 3);
s1.set("name", "c");
unsubKey();
unsubAny();
s1.set("count", 4);
assert.deepEqual(seen, [
  ["key", "count", 3],
  ["any", { count: 3 }],
  ["any", { name: "c" }],
]);

// remove + reset
assert.equal(s1.remove("name"), true);
assert.equal(s1.get("name"), undefined);
assert.equal(s1.remove("name"), false);
s1.reset();
assert.deepEqual(s1.get(), { count: 0, name: "a" });

// persistence: rehydrate, overrides initial, ignores corruption
const storage = memoryStorage();
const first = createStore({
  initial: { count: 0 },
  persist: "demo",
  storage,
});
first.set("count", 9);
first.set("extra", true);
const second = createStore({
  initial: { count: 0, ignored: true },
  persist: "demo",
  storage,
});
// Persisted keys override initial; keys only in initial remain.
assert.equal(second.get("count"), 9);
assert.equal(second.get("extra"), true);
assert.equal(second.get("ignored"), true);

storage.setItem("broken", "{not-json");
const third = createStore({
  initial: { ok: 1 },
  persist: "broken",
  storage,
});
assert.deepEqual(third.get(), { ok: 1 });

// persist without storage stays in-memory only
const lonely = createStore({ initial: { x: 1 }, persist: "nope" });
assert.equal(lonely.set("x", 2), true);
assert.equal(lonely.get("x"), 2);

console.log("tests/run.js: all StoreKit regression checks passed");
