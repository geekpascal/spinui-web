// SIGNAL-88 replay harness: feeds every captured production response from
// src/mocks/corpus.js through classifyFeedback and checks it against the
// on-call team's ground truth. This file is RED until the parse/validate
// path is robust. Run with: node tests/corpus.js
//
// Contract (README > The output contract; docs/tickets/SIGNAL-88.md):
//   - classifyFeedback(text, llm) always resolves, never throws
//   - salvageable output (fences, prose, trailing commas, coercible
//     confidence) yields the classification inside it
//   - unusable output (truncation, invented categories, provider errors)
//     yields { category: "unknown", confidence: 0 }
//   - confidence is always a number in [0, 1]

import assert from "node:assert/strict";
import { classifyFeedback } from "../src/classifier.js";
import { INCIDENT_CORPUS } from "../src/mocks/corpus.js";
import { CATEGORIES, UNKNOWN } from "../src/labels.js";

for (const entry of INCIDENT_CORPUS) {
  const llm = entry.throws
    ? async () => {
        throw new Error(entry.throws);
      }
    : async () => entry.response;

  let result;
  try {
    result = await classifyFeedback("feedback text", llm);
  } catch (err) {
    assert.fail(`[${entry.id}] classifyFeedback threw: ${err.message}`);
  }

  assert.ok(result && typeof result === "object", `[${entry.id}] no result`);
  assert.equal(
    result.category,
    entry.expect.category,
    `[${entry.id}] category (${entry.note})`,
  );
  assert.ok(
    typeof result.confidence === "number" &&
      result.confidence >= 0 &&
      result.confidence <= 1,
    `[${entry.id}] confidence out of range: ${result.confidence}`,
  );
  if (entry.expect.category !== UNKNOWN) {
    assert.equal(
      result.confidence,
      entry.expect.confidence,
      `[${entry.id}] confidence (${entry.note})`,
    );
  } else {
    assert.equal(result.confidence, 0, `[${entry.id}] fallback confidence`);
  }

  assert.ok(
    result.category === UNKNOWN || CATEGORIES.includes(result.category),
    `[${entry.id}] leaked an off-taxonomy label`,
  );
}

console.log(
  `tests/corpus.js: SIGNAL-88 replay passed (${INCIDENT_CORPUS.length} captured responses)`,
);
