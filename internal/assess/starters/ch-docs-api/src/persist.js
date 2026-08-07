// persist.js — optional storage-backed persistence. The storage object is
// injected (localStorage in the browser, an in-memory shim in tests), so
// this module never references browser globals itself.

export function createPersister(key, storage) {
  // Reads the saved state. Returns null when nothing is stored or the
  // payload is unreadable — a corrupted store never blocks startup.
  function load() {
    try {
      const raw = storage.getItem(key);
      const saved = raw ? JSON.parse(raw) : null;
      return saved && typeof saved === "object" ? saved : null;
    } catch {
      return null;
    }
  }

  // Best-effort write: quota errors or unavailable storage are swallowed,
  // so a failing disk never breaks the in-memory store.
  function save(state) {
    try {
      storage.setItem(key, JSON.stringify(state));
    } catch {
      // intentionally ignored
    }
  }

  return { load, save };
}
