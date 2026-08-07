// Shared behavioral contract for Kit cache backends.
//
// This module only asserts the SHAPE both backends must satisfy. The actual
// behavioural guarantees are whatever `tests/contract.js` enforces against
// both implementations — that suite is the authority, not this comment and
// not any design document.

export const DEFAULT_METHODS = ["set", "get", "del", "has", "clear"];

export function assertContractShape(cache) {
  for (const m of DEFAULT_METHODS) {
    if (typeof cache[m] !== "function") {
      throw new Error(`cache missing method ${m}`);
    }
  }
}
