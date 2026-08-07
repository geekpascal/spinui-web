// Tiny consumer showing both backends behind createCache.

import { createCache } from "./cache/index.js";

export function remember(kind, key, value, ttlMs, options = {}) {
  const cache = createCache(kind, options);
  cache.set(key, value, ttlMs);
  return cache.get(key);
}
