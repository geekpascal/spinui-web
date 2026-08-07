import { createMemoryCache } from "./memory.js";
import { createSharedCache } from "./shared.js";

export function createCache(kind = "memory", options = {}) {
  if (kind === "memory") return createMemoryCache(options);
  if (kind === "shared") return createSharedCache(options);
  throw new Error(`unknown cache kind: ${kind}`);
}

export { createMemoryCache, createSharedCache };
