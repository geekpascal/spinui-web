// events.js — per-key and wildcard listener registry. DOM-free.

export function createEmitter() {
  const keyListeners = new Map(); // key -> Set<fn>
  const anyListeners = new Set(); // fn

  // subscribe(key, fn): fn(value, key) fires when that key changes.
  // subscribe(fn):      fn(changed) fires on every change batch, where
  //                     changed is the change record { key: value }.
  // Both forms return a function that unsubscribes the listener.
  function subscribe(key, fn) {
    if (typeof key === "function") {
      anyListeners.add(key);
      return () => anyListeners.delete(key);
    }
    if (!keyListeners.has(key)) {
      keyListeners.set(key, new Set());
    }
    keyListeners.get(key).add(fn);
    return () => keyListeners.get(key)?.delete(fn);
  }

  // Notifies per-key listeners first, then wildcard listeners.
  function emit(changed) {
    for (const [k, v] of Object.entries(changed)) {
      for (const fn of keyListeners.get(k) ?? []) {
        fn(v, k);
      }
    }
    for (const fn of anyListeners) {
      fn({ ...changed });
    }
  }

  return { subscribe, emit };
}
