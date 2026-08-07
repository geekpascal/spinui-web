// Persistence layer. Storage is injected so the same logic runs against
// localStorage in the browser and an in-memory shim in tests (tests/run.js).
//
// Persisted shape (localStorage key "teamboard.cards.v1"):
//   [{ id, title, description, columnId, createdAt }]
//
// Users have real boards under this key. Read defensively and never rename
// the key — see README > Extending the model.

import { createCard } from "./model.js";

const STORAGE_KEY = "teamboard.cards.v1";

export function createStore(storage) {
  return {
    list() {
      return read(storage);
    },
    add(input) {
      const cards = read(storage);
      const card = createCard(input);
      cards.push(card);
      write(storage, cards);
      return card;
    },
    update(id, patch) {
      const cards = read(storage);
      const card = cards.find((c) => c.id === id);
      if (!card) return null;
      if (patch.title !== undefined) card.title = String(patch.title).trim();
      if (patch.description !== undefined) {
        card.description = String(patch.description).trim();
      }
      write(storage, cards);
      return card;
    },
    remove(id) {
      write(storage, read(storage).filter((c) => c.id !== id));
    },
    move(id, columnId) {
      const cards = read(storage);
      const card = cards.find((c) => c.id === id);
      if (!card) return null;
      card.columnId = columnId;
      write(storage, cards);
      return card;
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

function write(storage, cards) {
  storage.setItem(STORAGE_KEY, JSON.stringify(cards));
}

// Browser entry point: a store backed by localStorage.
export function localStore() {
  return createStore(window.localStorage);
}
