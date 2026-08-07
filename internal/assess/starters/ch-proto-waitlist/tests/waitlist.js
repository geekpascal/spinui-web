// Acceptance harness for CEO-ORBIT.
// Run with: node tests/waitlist.js
// RED until validation + store.add + success UI land. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { validateEmail } from "../src/validation.js";
import { createStore, memoryStorage } from "../src/store.js";

assert.doesNotThrow(() => validateEmail("a@b.co"));
assert.deepEqual(validateEmail("a@b.co"), { ok: true, email: "a@b.co" });
assert.equal(validateEmail("").ok, false);
assert.equal(validateEmail("foo@").ok, false);
assert.equal(validateEmail("a@@b.com").ok, false);
assert.equal(validateEmail("a b@c.com").ok, false);
assert.equal(validateEmail("missing-at.example").ok, false);

const store = createStore(memoryStorage());
const first = store.add("a@b.co");
assert.equal(first.ok, true);
assert.equal(first.created, true);
assert.equal(store.count(), 1);
const dup = store.add("a@b.co");
assert.equal(dup.ok, true);
assert.equal(dup.created, false);
assert.equal(store.count(), 1);
assert.equal(store.add("c@d.co").created, true);
assert.equal(store.count(), 2);

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = path.join(dir, e.name);
    return e.isDirectory() ? walk(p) : [p];
  });
}
const src = walk("src")
  .filter((f) => f.endsWith(".js"))
  .map((f) => fs.readFileSync(f, "utf8"))
  .join("\n");
assert.ok(/success|thank|confirm/i.test(src), "UI must include a success confirmation state");
assert.ok(/signup-count|count\(/i.test(src), "UI must surface the signup count");

console.log("tests/waitlist.js: CEO-ORBIT acceptance passed");
