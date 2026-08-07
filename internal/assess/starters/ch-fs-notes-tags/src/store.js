// Persistence layer. Storage is injected so the same logic runs against
// localStorage in the browser and an in-memory shim in tests (tests/run.js).
//
// Persisted shape (localStorage key "notely.notes.v1"):
//   [{ id, title, body, createdAt }]
//
// Users have real data under this key. Read defensively and never rename the
// key — see README > Extending the model.

import { createNote, sortByNewest } from "./model.js";

const STORAGE_KEY = "notely.notes.v1";

export function createStore(storage) {
  return {
    list() {
      return sortByNewest(read(storage));
    },
    add(input) {
      const notes = read(storage);
      const note = createNote(input);
      notes.push(note);
      write(storage, notes);
      return note;
    },
    remove(id) {
      write(storage, read(storage).filter((n) => n.id !== id));
    },
  };
}

function read(storage) {
  try {
    const parsed = JSON.parse(storage.getItem(STORAGE_KEY) || "[]");
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function write(storage, notes) {
  storage.setItem(STORAGE_KEY, JSON.stringify(notes));
}

// Browser entry point: a store backed by localStorage.
export function localStore() {
  return createStore(window.localStorage);
}
