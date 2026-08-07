// Regression harness for PulseBoard aggregation helpers that already work.
// Run with: node tests/run.js
// GREEN on pristine — keep green. Integrity-locked.

import assert from "node:assert/strict";
import { TRAFFIC } from "../data/traffic.js";
import { totalVisits, maxVisits, weekOverWeek } from "../src/lib/aggregate.js";

assert.equal(TRAFFIC.days.length, 30);
assert.equal(TRAFFIC.visits.length, 30);
assert.equal(totalVisits(TRAFFIC.visits), TRAFFIC.visits.reduce((s, n) => s + n, 0));
assert.equal(maxVisits(TRAFFIC.visits), Math.max(...TRAFFIC.visits));

const wow = weekOverWeek(TRAFFIC.visits);
assert.ok(Number.isFinite(wow.recent));
assert.ok(Number.isFinite(wow.prior));
assert.ok(Number.isFinite(wow.deltaPct));

console.log("tests/run.js: aggregation regressions passed");
