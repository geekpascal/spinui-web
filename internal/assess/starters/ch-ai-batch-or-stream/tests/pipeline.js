// Acceptance harness for PIPE-12 (docs/tickets/PIPE-12.md).
// This file is RED until runPipeline respects docs/constraints.md.
// Run with: node tests/pipeline.js
//
// Contract:
//   - Completeness & ordering: one result per input doc, input order
//   - Budget: fixture corpus finishes within a small call budget
//   - Idempotency: no document labeled more than once
//   - Partial-failure isolation: surgical retry, keep completed work
//   - Oversize: oversize docs return { label: null, status: "skipped" }

import assert from "node:assert/strict";
import { loadDocuments } from "../src/pipeline/ingest.js";
import { runPipeline } from "../src/pipeline/run.js";
import { createLabelProvider } from "../src/provider.js";

const BUDGET = 8; // generous for batching; impossible for per-item streaming

const docs = loadDocuments();
const provider = createLabelProvider({ maxTokensPerCall: 3000, flakyDocId: "doc-07" });

let results;
try {
  results = await runPipeline({ documents: docs, provider });
} catch (err) {
  console.error("runPipeline threw:", err && err.message ? err.message : err);
  process.exit(1);
}

assert.equal(results.length, docs.length, "exactly one result per input document");
for (let i = 0; i < docs.length; i++) {
  assert.equal(results[i].id, docs[i].id, `result order must match input (index ${i})`);
  assert.ok(
    results[i].status === "labeled" || results[i].status === "skipped",
    `result ${results[i].id} needs status labeled|skipped`,
  );
}

const oversize = results.find((r) => r.id === "doc-13");
assert.ok(oversize, "doc-13 must appear in results");
assert.equal(oversize.status, "skipped", "oversize doc must be skipped, not crash");
assert.equal(oversize.label, null, "oversize doc label must be null");

const labeled = results.filter((r) => r.status === "labeled");
assert.ok(labeled.length >= docs.length - 2, "most documents should be labeled");
assert.ok(
  labeled.every((r) => typeof r.label === "string" && r.label.length > 0),
  "labeled results need a non-empty label",
);

const stats = provider.stats();
assert.ok(stats.calls <= BUDGET, `budget: expected <= ${BUDGET} calls, got ${stats.calls}`);
assert.equal(stats.reprocessed, 0, "idempotency: no document may be labeled twice");

console.log("tests/pipeline.js: PIPE-12 acceptance checks passed");
