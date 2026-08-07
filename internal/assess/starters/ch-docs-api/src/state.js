// state.js — key-value container with change detection. DOM-free so the
// node harnesses can import it directly.

export function createContainer(initial = {}) {
  let state = { ...initial };

  // get() returns a shallow copy of the whole state; get(key) one value.
  function get(key) {
    if (key === undefined) {
      return { ...state };
    }
    return state[key];
  }

  // set(key, value) or set({ key: value, ... }). Writes only values that
  // actually changed and returns the change record, e.g. { count: 2 }.
  // An empty record means the write was a no-op.
  function set(key, value) {
    const changed = {};
    if (typeof key === "object" && key !== null) {
      for (const k of Object.keys(key)) {
        if (state[k] !== key[k]) {
          state[k] = key[k];
          changed[k] = key[k];
        }
      }
    } else if (state[key] !== value) {
      state[key] = value;
      changed[key] = value;
    }
    return changed;
  }

  // Returns true when the key existed and was removed.
  function remove(key) {
    if (!(key in state)) {
      return false;
    }
    delete state[key];
    return true;
  }

  // Restores the initial values and returns the fresh state.
  function reset() {
    state = { ...initial };
    return { ...state };
  }

  return { get, set, remove, reset };
}
