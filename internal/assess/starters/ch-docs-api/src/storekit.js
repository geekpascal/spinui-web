// storekit.js — StoreKit public entry. Composes the state container, the
// emitter, and the optional persister into the store object consumers use.
//
// This file is the source of truth for the API reference. It is
// integrity-locked during the docs assessment.

import { createContainer } from "./state.js";
import { createEmitter } from "./events.js";
import { createPersister } from "./persist.js";

// createStore(options) -> store
// options.initial  object   starting values (default {})
// options.persist  string   storage key enabling persistence (default null)
// options.storage  object   storage backend (default: localStorage when present)
export function createStore(options = {}) {
  const { initial = {}, persist = null, storage = defaultStorage() } = options;

  const container = createContainer(initial);
  const emitter = createEmitter();
  // Persistence only activates when a key AND a storage backend exist.
  const persister = persist && storage ? createPersister(persist, storage) : null;

  // Rehydrate on creation: persisted values win over initial values.
  if (persister) {
    const saved = persister.load();
    if (saved) {
      container.set(saved);
    }
  }

  function get(key) {
    return container.get(key);
  }

  // Returns true when at least one value changed, false on a no-op write.
  // Listeners fire only on real changes.
  function set(key, value) {
    const changed = container.set(key, value);
    if (Object.keys(changed).length === 0) {
      return false;
    }
    if (persister) {
      persister.save(container.get());
    }
    emitter.emit(changed);
    return true;
  }

  // Returns true when the key existed. Listeners for that key fire with
  // undefined as the value.
  function remove(key) {
    if (!container.remove(key)) {
      return false;
    }
    if (persister) {
      persister.save(container.get());
    }
    emitter.emit({ [key]: undefined });
    return true;
  }

  // Restores initial values and emits them. Returns nothing.
  function reset() {
    const fresh = container.reset();
    if (persister) {
      persister.save(fresh);
    }
    emitter.emit(fresh);
  }

  return { get, set, remove, reset, subscribe: emitter.subscribe };
}

function defaultStorage() {
  return typeof localStorage !== "undefined" ? localStorage : null;
}
