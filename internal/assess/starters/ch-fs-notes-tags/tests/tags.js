// Acceptance harness for NOTELY-214 (docs/tickets/NOTELY-214.md): tags & filters.
// This file is RED until the feature lands. Run with: node tests/tags.js
//
// Contract (README > Conventions; design store changes around this):
//   - createNote accepts { tags: [] } and keeps them on the note
//   - store.add accepts { title, body, tags } and persists the tags
//   - store.list({ tag }) returns only notes carrying that tag, newest first
//   - store.list() with no filter keeps returning every note
//   - records saved before this upgrade (no tags field) must still load and
//     behave as untagged

import assert from "node:assert/strict";
import { createStore } from "../src/store.js";
import { createNote } from "../src/model.js";

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

// 1. notes carry tags
const note = createNote({ title: "ideas", body: "", tags: ["work", "ideas"] });
assert.deepEqual([...note.tags].sort(), ["ideas", "work"]);

// 2. the store persists tags and filters by them
const store = createStore(memoryStorage());
store.add({ title: "one", body: "", tags: ["work"] });
store.add({ title: "two", body: "", tags: ["home"] });
store.add({ title: "three", body: "", tags: ["work", "home"] });

const work = store.list({ tag: "work" });
assert.equal(work.length, 2);
assert.ok(work.every((n) => n.tags.includes("work")));

// 3. tags survive a reload (new store instance, same storage)
const shared = memoryStorage();
createStore(shared).add({ title: "persist", body: "", tags: ["work"] });
const afterReload = createStore(shared);
assert.deepEqual(afterReload.list()[0].tags, ["work"]);

// 4. unfiltered list still returns everything
assert.equal(store.list().length, 3);

// 5. legacy records (no tags field) load as untagged and never break filtering
const legacy = memoryStorage();
legacy.setItem(
  "notely.notes.v1",
  JSON.stringify([{ id: "x", title: "old", body: "b", createdAt: 1 }]),
);
const migrated = createStore(legacy);
assert.equal(migrated.list().length, 1);
assert.equal(migrated.list({ tag: "work" }).length, 0);

console.log("tests/tags.js: NOTELY-214 acceptance checks passed");
