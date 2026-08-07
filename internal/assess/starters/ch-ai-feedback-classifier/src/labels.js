// The label taxonomy. Downstream reporting groups by these exact strings —
// anything outside this set must never leave the classifier.

export const CATEGORIES = Object.freeze([
  "bug",
  "feature",
  "question",
  "praise",
  "other",
]);

export const UNKNOWN = "unknown";

export function isCategory(value) {
  return typeof value === "string" && CATEGORIES.includes(value);
}

// The label of last resort, for output we cannot salvage.
export function fallback() {
  return { category: UNKNOWN, confidence: 0 };
}
