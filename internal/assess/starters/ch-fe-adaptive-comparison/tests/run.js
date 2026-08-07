// Fixture + wiring sanity for Meridian pricing.
// Run with: node tests/run.js
// GREEN on pristine — keep green. Integrity-locked.

import assert from "node:assert/strict";
import fs from "node:fs";
import { FEATURES, PLANS } from "../src/data/plans.js";

assert.equal(PLANS.length, 3);
assert.deepEqual(
  PLANS.map((p) => p.name),
  ["Starter", "Pro", "Enterprise"],
);
assert.equal(FEATURES.length, 8);
for (const plan of PLANS) {
  for (const f of FEATURES) {
    assert.ok(plan.values[f] !== undefined, `${plan.name} missing ${f}`);
  }
}

const app = fs.readFileSync("src/app.js", "utf8");
assert.ok(app.includes("mountComparison"), "src/app.js must mount comparison");
assert.ok(!/legacy\//.test(app), "src/app.js must not import legacy/");

const html = fs.readFileSync("index.html", "utf8");
assert.ok(html.includes("src/app.js"));
assert.ok(html.includes("width=device-width"));

console.log("tests/run.js: fixture and wiring sanity passed");
