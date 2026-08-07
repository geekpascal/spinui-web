// Regression harness for the triage units: prompt building, clean-response
// parsing, the cache, and console rendering.
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { buildTriagePrompt } from "../src/prompts.js";
import { parseTriageResponse, CATEGORIES, PRIORITIES } from "../src/parse.js";
import { createCache } from "../src/cache.js";
import { renderTable } from "../src/render.js";

const ticket = { id: "T-1", subject: "Charged twice", body: "I want a refund." };

// prompts: the template carries the ticket content to the model
const prompt = buildTriagePrompt(ticket);
assert.equal(typeof prompt, "string");
assert.ok(prompt.includes("Charged twice"));
assert.ok(prompt.includes("I want a refund."));

// parse: a clean, well-formed response validates
const ok = parseTriageResponse(
  '{"category":"billing","priority":"high","summary":"Duplicate charge reported."}',
);
assert.deepEqual(ok, {
  category: "billing",
  priority: "high",
  summary: "Duplicate charge reported.",
});

// parse: validation sets match the documented contract
assert.deepEqual([...CATEGORIES].sort(), ["billing", "general", "technical"]);
assert.deepEqual([...PRIORITIES].sort(), ["high", "low", "medium"]);

// parse: garbage in, null out (never a throw)
assert.equal(parseTriageResponse("not even close"), null);
assert.equal(parseTriageResponse('{"category":"space"}'), null);
assert.equal(parseTriageResponse(null), null);

// cache: remembers by content, forgets when content changes
const cache = createCache();
const result = { id: "T-1", category: "billing", priority: "high", summary: "s" };
assert.equal(cache.get(ticket), undefined);
cache.set(ticket, result);
assert.deepEqual(cache.get(ticket), result);
assert.equal(cache.get({ ...ticket, body: "edited body" }), undefined);

// render: table has one row per result plus header and divider
const table = renderTable([result]);
assert.equal(table.split("\n").length, 3);
assert.ok(table.includes("billing"));

console.log("tests/run.js: all regression checks passed");
