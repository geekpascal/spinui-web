// Turns raw model text into validated triage fields.
// Returns { category, priority, summary } or null when nothing usable
// is there. Validation sets live in the README's output contract.

export const CATEGORIES = Object.freeze(["billing", "technical", "general"]);
export const PRIORITIES = Object.freeze(["low", "medium", "high"]);

export function parseTriageResponse(raw) {
  if (typeof raw !== "string") return null;
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof parsed !== "object" || parsed === null) return null;
  if (!CATEGORIES.includes(parsed.category)) return null;
  if (!PRIORITIES.includes(parsed.priority)) return null;
  if (typeof parsed.summary !== "string" || parsed.summary.trim() === "") return null;
  return {
    category: parsed.category,
    priority: parsed.priority,
    summary: parsed.summary.trim(),
  };
}
