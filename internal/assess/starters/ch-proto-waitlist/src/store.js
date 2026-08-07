/** Waitlist persistence. DOM-free. Storage is injected. */

export const STORAGE_KEY = "orbit.waitlist.v1";

export function createStore(storage) {
  function read() {
    try {
      const raw = storage.getItem(STORAGE_KEY);
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }

  function write(list) {
    storage.setItem(STORAGE_KEY, JSON.stringify(list));
  }

  return {
    list() {
      return read().slice();
    },
    count() {
      return read().length;
    },
    /**
     * Add an email if not already present.
     * Returns { ok: true, created: true|false } or { ok: false, error }.
     * Stub — throws until implemented.
     */
    add(email) {
      throw new Error("store.add is not implemented — see docs/tickets/CEO-ORBIT.md");
    },
  };
}

export function memoryStorage() {
  const map = new Map();
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}
