// Store shape sanity for Orbit waitlist.
// Run with: node tests/run.js
// GREEN on pristine — keep green. Integrity-locked.

import assert from "node:assert/strict";
import { STORAGE_KEY, createStore, memoryStorage } from "../src/store.js";

assert.equal(STORAGE_KEY, "orbit.waitlist.v1");

const store = createStore(memoryStorage());
assert.equal(store.count(), 0);
assert.deepEqual(store.list(), []);

const corrupt = memoryStorage();
corrupt.setItem(STORAGE_KEY, "{not json");
assert.deepEqual(createStore(corrupt).list(), []);

console.log("tests/run.js: store sanity passed");
