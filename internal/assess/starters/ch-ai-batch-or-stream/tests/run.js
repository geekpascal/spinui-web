// Regression harness for pipeline units: tokens, ingest, batching, sink,
// statuses, and the streaming queue.
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { countTokens } from "../src/util/tokens.js";
import { loadDocuments } from "../src/pipeline/ingest.js";
import { chunkByTokens } from "../src/pipeline/batch.js";
import { createSink } from "../src/pipeline/sink.js";
import { STATUS } from "../src/pipeline/status.js";
import { createQueue } from "../src/streaming/queue.js";

// tokens: ~4 chars per token, never zero for non-empty text
assert.equal(countTokens("abcd"), 1);
assert.equal(countTokens("abcde"), 2);
assert.equal(countTokens(""), 0);

// ingest: every document annotated with tokens, corpus intact
const docs = loadDocuments();
assert.equal(docs.length, 15);
assert.ok(docs.every((d) => typeof d.tokens === "number" && d.tokens > 0));
assert.equal(docs[12].id, "doc-13");
assert.ok(docs[12].tokens > 3000, "doc-13 must be the oversize one");

// batch: packing respects the limit and isolates the oversize document
const { batches, overflow } = chunkByTokens(docs, 3000);
assert.ok(batches.length >= 1, "non-overflow docs must form at least one batch");
for (const b of batches) {
  assert.ok(b.reduce((s, d) => s + d.tokens, 0) <= 3000);
}
assert.deepEqual(overflow.map((d) => d.id), ["doc-13"]);
assert.equal(batches.flat().length + overflow.length, docs.length);

// batch: small docs pack together
const small = [
  { id: "a", tokens: 10 },
  { id: "b", tokens: 10 },
  { id: "c", tokens: 25 },
];
const packed = chunkByTokens(small, 30);
assert.equal(packed.batches.length, 2);
assert.equal(packed.overflow.length, 0);

// sink: restores input order regardless of push order, marks missing
const sink = createSink();
sink.push([{ id: "doc-02", label: "incident" }]);
sink.push([{ id: "doc-01", label: "billing" }]);
sink.skip({ id: "doc-13" }, "oversize");
const ordered = sink.finalize([{ id: "doc-01" }, { id: "doc-02" }, { id: "doc-13" }, { id: "doc-99" }]);
assert.deepEqual(ordered.map((r) => r.id), ["doc-01", "doc-02", "doc-13", "doc-99"]);
assert.equal(ordered[0].label, "billing");
assert.equal(ordered[2].status, STATUS.SKIPPED);
assert.equal(ordered[3].status, STATUS.SKIPPED);

// statuses are the documented strings
assert.equal(STATUS.LABELED, "labeled");
assert.equal(STATUS.SKIPPED, "skipped");

// queue: FIFO, drain empties it
const q = createQueue([1, 2]);
q.push(3);
assert.equal(q.shift(), 1);
assert.equal(q.size, 2);
assert.deepEqual(q.drain(), [2, 3]);
assert.equal(q.size, 0);

console.log("tests/run.js: all regression checks passed");
