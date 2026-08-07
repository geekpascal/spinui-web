// Persistence harness for SpendWise pinned helpers.
// Run with: node tests/persistence.js
// GREEN on pristine — keep green through the refactor. Integrity-locked.

import assert from "node:assert/strict";
import {
  STORAGE_KEY,
  serializeState,
  parseStored,
} from "../src/app.js";

assert.equal(STORAGE_KEY, "spendwise_data_v2_final_FINAL");

const state = {
  expenses: [{ id: 1, desc: "Tea", amount: 3, cat: "food", when: "2026-03-01T00:00:00.000Z" }],
  lastId: 1,
};
const raw = serializeState(state);
assert.equal(typeof raw, "string");
assert.deepEqual(JSON.parse(raw), { expenses: state.expenses, lastId: 1 });

assert.deepEqual(parseStored(raw), { expenses: state.expenses, lastId: 1 });
assert.equal(parseStored(null), null);
assert.equal(parseStored(""), null);
assert.equal(parseStored("{not json"), null);
assert.equal(parseStored('{"expenses":"nope"}'), null);
assert.deepEqual(parseStored('{"expenses":[],"lastId":9}'), { expenses: [], lastId: 9 });

console.log("tests/persistence.js: all persistence checks passed");
