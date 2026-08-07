import { assertContractShape } from "./contract.js";

// Shared-map backend. Same contract as memory; the Map can be injected so
// two "processes" share entries. Still exact-key invalidation only.

export function createSharedCache({ clock, bag } = {}) {
  const store = bag ?? new Map();
  const now = () => (clock ? clock.now() : Date.now());

  const cache = {
    set(key, value, ttlMs) {
      if (ttlMs == null || !(ttlMs >= 0)) {
        throw new Error("ttlMs required (milliseconds)");
      }
      store.set(String(key), {
        value,
        expiresAt: now() + ttlMs,
      });
    },
    get(key) {
      const row = store.get(String(key));
      if (!row) return null;
      if (row.expiresAt <= now()) {
        store.delete(String(key));
        return null;
      }
      return row.value;
    },
    del(key) {
      return store.delete(String(key));
    },
    has(key) {
      return cache.get(key) !== null;
    },
    clear() {
      store.clear();
    },
    size() {
      return store.size;
    },
  };

  assertContractShape(cache);
  return cache;
}
