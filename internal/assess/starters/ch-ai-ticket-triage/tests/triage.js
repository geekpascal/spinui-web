// HELPDESK-47 acceptance harness (docs/tickets/HELPDESK-47.md).
// Runs the REAL mock provider over the fixture inbox end to end.
// This file is RED until the triage path is built. Run with: node tests/triage.js
//
// Contract (README > The output contract):
//   - every fixture ticket resolves to { id, category, priority, summary }
//     with values inside the documented sets
//   - exactly one model call per ticket (counting wrapper proves it)
//   - a second triageAll run with the same cache makes ZERO new model calls
//   - input order is preserved

import assert from "node:assert/strict";
import { triageAll } from "../src/triage.js";
import { mockLLM } from "../src/llm.js";
import { createCache } from "../src/cache.js";
import { TICKETS } from "../src/data/tickets.js";
import { CATEGORIES, PRIORITIES } from "../src/parse.js";

// Counting wrapper: the provider bill, made visible.
let calls = 0;
const llm = async (prompt) => {
  calls++;
  return mockLLM(prompt);
};

const cache = createCache();
const results = await triageAll(TICKETS, llm, cache);

// every ticket comes back, in order, with valid fields
assert.equal(results.length, TICKETS.length);
results.forEach((r, i) => {
  assert.equal(r.id, TICKETS[i].id, `order preserved at index ${i}`);
  assert.ok(CATEGORIES.includes(r.category), `${r.id}: bad category "${r.category}"`);
  assert.ok(PRIORITIES.includes(r.priority), `${r.id}: bad priority "${r.priority}"`);
  assert.ok(
    typeof r.summary === "string" && r.summary.trim().length > 0,
    `${r.id}: empty summary`,
  );
});

// one call per ticket — not three, not zero
assert.equal(calls, TICKETS.length, "expected exactly one model call per ticket");

// sanity: the triage is actually reading the tickets, not coin-flipping
const byId = Object.fromEntries(results.map((r) => [r.id, r]));
assert.equal(byId["T-101"].category, "billing"); // charged twice / refund
assert.equal(byId["T-105"].category, "technical"); // TypeError on upload
assert.equal(byId["T-102"].priority, "high"); // completely down, demo in two hours
assert.equal(byId["T-103"].priority, "low"); // loving it, just a suggestion

// re-running with the same cache must not touch the model
const before = calls;
const again = await triageAll(TICKETS, llm, cache);
assert.equal(calls, before, "unchanged tickets must be served from cache");
assert.deepEqual(again, results);

console.log("tests/triage.js: HELPDESK-47 acceptance checks passed");
