// Regression harness for the DOM-free core (model + store).
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { createStore } from "../src/store.js";
import { createNote, sortByNewest } from "../src/model.js";

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

// model: creation normalizes input
const n = createNote({ title: "  Shopping ", body: " milk " });
assert.equal(n.title, "Shopping");
assert.equal(n.body, "milk");
assert.ok(n.id);
assert.ok(Number.isFinite(n.createdAt));

// store: add -> list -> remove round-trip
const store = createStore(memoryStorage());
store.add({ title: "a", body: "first" });
store.add({ title: "b", body: "second" });
let notes = store.list();
assert.equal(notes.length, 2);
assert.equal(notes[0].title, "b"); // newest first

store.remove(notes[0].id); // delete the newest ("b"), "a" remains
notes = store.list();
assert.equal(notes.length, 1);
assert.equal(notes[0].title, "a");

// store: persists across instances sharing one storage
const storage = memoryStorage();
createStore(storage).add({ title: "kept", body: "still here" });
const reopened = createStore(storage);
assert.equal(reopened.list().length, 1);
assert.equal(reopened.list()[0].title, "kept");

// store: corrupt payloads degrade to an empty list instead of throwing
const corrupt = memoryStorage();
corrupt.setItem("notely.notes.v1", "{not json");
assert.deepEqual(createStore(corrupt).list(), []);

// model: sortByNewest does not mutate its input
const first = createNote({ title: "old", body: "" });
const second = createNote({ title: "new", body: "" });
first.createdAt = 1;
second.createdAt = 2;
const input = [first, second];
const sorted = sortByNewest(input);
assert.equal(sorted[0].title, "new");
assert.equal(input[0].title, "old");

console.log("tests/run.js: all regression checks passed");
