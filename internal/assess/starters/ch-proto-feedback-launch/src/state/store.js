// Injected-storage persistence for feedback rows.

import { SEED } from "../../data/fixtures.js";

const KEY = "pulse.feedback.v1";

export function createStore(storage) {
  function read() {
    const raw = storage.getItem(KEY);
    if (!raw) {
      storage.setItem(KEY, JSON.stringify(SEED));
      return SEED.map((r) => ({ ...r }));
    }
    return JSON.parse(raw);
  }

  function write(rows) {
    storage.setItem(KEY, JSON.stringify(rows));
  }

  return {
    all() {
      return read();
    },
    save(rows) {
      write(rows);
    },
    reset() {
      write(SEED.map((r) => ({ ...r })));
    },
  };
}

export function memoryStorage(seed = "{}") {
  const bag = new Map(Object.entries(JSON.parse(seed)));
  return {
    getItem(k) {
      return bag.has(k) ? bag.get(k) : null;
    },
    setItem(k, v) {
      bag.set(k, String(v));
    },
  };
}
