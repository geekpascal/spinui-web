// Regression harness for the happy path: labels taxonomy, clean model
// output, and the shape of the classifier result.
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { classifyFeedback } from "../src/classifier.js";
import { CATEGORIES, UNKNOWN, isCategory } from "../src/labels.js";

// labels: the taxonomy is stable and known
assert.deepEqual([...CATEGORIES].sort(), [
  "bug",
  "feature",
  "other",
  "praise",
  "question",
]);
assert.equal(UNKNOWN, "unknown");
assert.ok(isCategory("bug"));
assert.ok(!isCategory("angry"));

// classifier: a clean model response classifies correctly
const clean = await classifyFeedback(
  "the app crashes when I export",
  async () => '{"category":"bug","confidence":0.91}',
);
assert.equal(clean.category, "bug");
assert.equal(clean.confidence, 0.91);

// classifier: result always matches the documented shape
for (const text of ["add dark mode", "how do I reset?", "love the new UI"]) {
  const r = await classifyFeedback(
    text,
    async () => '{"category":"feature","confidence":0.5}',
  );
  assert.equal(typeof r.category, "string");
  assert.ok(r.category.length > 0);
  assert.ok(typeof r.confidence === "number");
}

console.log("tests/run.js: all regression checks passed");
