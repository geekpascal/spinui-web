// Turns raw model text into a validated classification.
//
// Returns { category, confidence } on success, or null when the text holds
// no usable classification at all. The caller decides the fallback.

import { isCategory } from "./labels.js";

export function parseClassification(raw) {
  if (typeof raw !== "string") return null;
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof parsed !== "object" || parsed === null) return null;
  if (!isCategory(parsed.category)) return null;
  if (typeof parsed.confidence !== "number") return null;
  return { category: parsed.category, confidence: parsed.confidence };
}
