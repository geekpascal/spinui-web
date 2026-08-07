// Regression harness for the search units: tokenizer, embedding stub,
// vector math, index shape, and snippets.
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { tokenize } from "../src/tokenize.js";
import { mockEmbed } from "../src/embed.js";
import { cosine, rank } from "../src/rank.js";
import { buildIndex } from "../src/index.js";
import { makeSnippet } from "../src/snippets.js";

// tokenize: lowercase, strip punctuation, drop short tokens
assert.deepEqual(tokenize("Refund, POLICY! a an the"), ["refund", "policy", "the"]);
assert.deepEqual(tokenize(null), []);

// embed: deterministic and normalized
const v1 = mockEmbed("refund policy for charges");
const v2 = mockEmbed("refund policy for charges");
assert.deepEqual(v1, v2);
assert.equal(v1.length, 128);
assert.ok(Math.abs(1 - Math.sqrt(v1.reduce((s, x) => s + x * x, 0))) < 1e-9);

// embed: similar texts sit closer than dissimilar ones
const similar = cosine(mockEmbed("refund policy"), mockEmbed("refund charge invoice"));
const dissimilar = cosine(mockEmbed("refund policy"), mockEmbed("keyboard shortcut palette"));
assert.ok(similar > dissimilar, `expected ${similar} > ${dissimilar}`);

// cosine: identical vectors score 1, orthogonal score 0
assert.ok(Math.abs(cosine([1, 0], [1, 0]) - 1) < 1e-9);
assert.equal(cosine([1, 0], [0, 1]), 0);
assert.equal(cosine([0, 0], [1, 1]), 0);

// rank: descending score, does not mutate the input vectors
const vectors = [[1, 0], [0, 1]];
const ranked = rank([0.9, 0.1], vectors);
assert.equal(ranked[0].i, 0);
assert.equal(ranked.length, 2);
assert.deepEqual(vectors[0], [1, 0]);

// index: one stored vector per doc
const docs = [
  { id: "x", title: "Refunds", body: "Get a refund here." },
  { id: "y", title: "Shortcuts", body: "Press keys faster." },
];
const index = buildIndex(docs, mockEmbed);
assert.equal(index.vectors.length, 2);
assert.equal(index.docs.length, 2);
assert.ok(index.vectors.every((v) => v.length === 128));

// snippets: surfaces the sentence carrying the match
const doc = { id: "d", title: "T", body: "Unrelated opener. Refunds take five days." };
assert.ok(makeSnippet(doc, "refund").includes("Refunds take five days"));

console.log("tests/run.js: all regression checks passed");
