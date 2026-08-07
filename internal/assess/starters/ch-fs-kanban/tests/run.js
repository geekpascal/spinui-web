// Regression harness for the DOM-free core (model + store).
// Run with: node tests/run.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import {
  COLUMNS,
  createCard,
  columnById,
  cardsInColumn,
  neighborColumnId,
} from "../src/model.js";
import { createStore } from "../src/store.js";

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

// model: the board is the three classic columns in order
assert.deepEqual(
  COLUMNS.map((c) => c.id),
  ["todo", "progress", "done"],
);
assert.equal(columnById("progress").title, "In Progress");
assert.equal(columnById("nope"), null);

// model: createCard normalizes input and starts in To Do
const card = createCard({ title: "  Write docs ", description: " later " });
assert.equal(card.title, "Write docs");
assert.equal(card.description, "later");
assert.equal(card.columnId, "todo");
assert.ok(card.id);
assert.ok(Number.isFinite(card.createdAt));

// model: neighbor columns for the move controls
assert.equal(neighborColumnId("todo", 1), "progress");
assert.equal(neighborColumnId("progress", -1), "todo");
assert.equal(neighborColumnId("todo", -1), null);
assert.equal(neighborColumnId("done", 1), null);

// store: add -> list -> update -> remove round-trip
const store = createStore(memoryStorage());
const a = store.add({ title: "first", description: "" });
const b = store.add({ title: "second", description: "with notes" });
assert.equal(store.list().length, 2);

store.update(a.id, { title: "first (renamed)", description: "d" });
const renamed = store.list().find((c) => c.id === a.id);
assert.equal(renamed.title, "first (renamed)");
assert.equal(renamed.description, "d");

store.remove(b.id);
assert.equal(store.list().length, 1);
assert.equal(store.list()[0].id, a.id);

// store: move lands the card in the target column
const moved = store.move(a.id, "progress");
assert.equal(store.list().find((c) => c.id === a.id).columnId, "progress");

// store: persists across instances sharing one storage
const storage = memoryStorage();
const s1 = createStore(storage);
const keep = s1.add({ title: "kept", description: "" });
s1.move(keep.id, "done");
const reopened = createStore(storage);
assert.equal(reopened.list().length, 1);
assert.equal(reopened.list()[0].columnId, "done");

// store: corrupt payloads degrade to an empty board instead of throwing
const corrupt = memoryStorage();
corrupt.setItem("teamboard.cards.v1", "{not json");
assert.deepEqual(createStore(corrupt).list(), []);

// model: cardsInColumn filters and orders oldest first
const c1 = createCard({ title: "one", description: "" });
const c2 = createCard({ title: "two", description: "" });
c1.createdAt = 2;
c2.createdAt = 1;
c2.columnId = "progress";
assert.deepEqual(
  cardsInColumn([c1, c2], "progress").map((c) => c.title),
  ["two"],
);
const d1 = createCard({ title: "older", description: "" });
const d2 = createCard({ title: "newer", description: "" });
d1.createdAt = 1;
d2.createdAt = 2;
assert.deepEqual(
  cardsInColumn([d2, d1], "todo").map((c) => c.title),
  ["older", "newer"],
);

console.log("tests/run.js: all regression checks passed");
