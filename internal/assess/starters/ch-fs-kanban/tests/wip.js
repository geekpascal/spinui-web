// Acceptance harness for KANBAN-117 (docs/tickets/KANBAN-117.md):
// cap In Progress at 3 cards.
// This file is RED until the feature lands. Run with: node tests/wip.js
//
// Contract (README > Conventions; design model/store changes around this):
//   - COLUMNS carries wipLimit: 3 on the "progress" column; the other two
//     columns stay uncapped
//   - store.move(cardId, columnId) returns { ok: true } on a successful move
//   - moving into a full column returns { ok: false } and changes NOTHING:
//     the card stays in its column, the target column keeps its cards
//   - moving a card out of a full column frees the slot
//   - columns without a wipLimit accept any number of cards
//   - card positions keep persisting across store instances

import assert from "node:assert/strict";
import { COLUMNS } from "../src/model.js";
import { createStore } from "../src/store.js";

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

const tests = [];
function test(name, fn) {
  tests.push([name, fn]);
}

test("the In Progress column carries wipLimit 3", () => {
  const progress = COLUMNS.find((c) => c.id === "progress");
  assert.equal(progress.wipLimit, 3, "progress column must declare wipLimit: 3");
  assert.equal(COLUMNS.find((c) => c.id === "todo").wipLimit, undefined);
  assert.equal(COLUMNS.find((c) => c.id === "done").wipLimit, undefined);
});

test("moves under the cap succeed and return { ok: true }", () => {
  const store = createStore(memoryStorage());
  const a = store.add({ title: "a", description: "" });
  const res = store.move(a.id, "progress");
  assert.equal(res && res.ok, true, "move must return { ok: true }");
  assert.equal(store.list().find((c) => c.id === a.id).columnId, "progress");
});

test("a move into a full column is refused and changes nothing", () => {
  const store = createStore(memoryStorage());
  for (const title of ["w1", "w2", "w3"]) {
    const card = store.add({ title, description: "" });
    assert.equal(store.move(card.id, "progress").ok, true);
  }
  const extra = store.add({ title: "one too many", description: "" });
  const res = store.move(extra.id, "progress");
  assert.equal(res && res.ok, false, "the 4th move must be refused");
  assert.equal(
    store.list().find((c) => c.id === extra.id).columnId,
    "todo",
    "refused card must stay where it was",
  );
  assert.equal(
    store.list().filter((c) => c.columnId === "progress").length,
    3,
    "the full column keeps exactly its 3 cards",
  );
});

test("moving a card out of a full column frees the slot", () => {
  const store = createStore(memoryStorage());
  const ids = ["x1", "x2", "x3"].map(
    (title) => store.add({ title, description: "" }).id,
  );
  for (const id of ids) store.move(id, "progress");
  const waiting = store.add({ title: "waiting", description: "" });
  assert.equal(store.move(waiting.id, "progress").ok, false);

  assert.equal(store.move(ids[0], "done").ok, true, "moving out must work");
  assert.equal(
    store.move(waiting.id, "progress").ok,
    true,
    "the freed slot must accept a new card",
  );
});

test("uncapped columns accept any number of cards", () => {
  const store = createStore(memoryStorage());
  for (let i = 0; i < 5; i++) {
    const card = store.add({ title: `done-${i}`, description: "" });
    const res = store.move(card.id, "done");
    assert.equal(res && res.ok, true, `move ${i + 1} into done must succeed`);
  }
  assert.equal(store.list().filter((c) => c.columnId === "done").length, 5);
});

test("card positions persist across store instances", () => {
  const storage = memoryStorage();
  const first = createStore(storage);
  const card = first.add({ title: "persist me", description: "" });
  first.move(card.id, "progress");
  const reopened = createStore(storage);
  assert.equal(
    reopened.list().find((c) => c.id === card.id).columnId,
    "progress",
  );
});

let failed = 0;
for (const [name, fn] of tests) {
  try {
    fn();
    console.log(`PASS  ${name}`);
  } catch (err) {
    failed++;
    console.log(`FAIL  ${name}`);
    console.log(`      ${err.message}`);
  }
}
console.log(
  failed === 0
    ? `\nAll ${tests.length} tests passed.`
    : `\n${failed} of ${tests.length} tests failed.`,
);
process.exit(failed === 0 ? 0 : 1);
