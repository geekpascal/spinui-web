// classifyFeedback(text, llm) -> Promise<{ category, confidence }>
//
// `llm` is injected: llm(prompt) -> Promise<string>. The output contract
// (README) says this function always resolves and never throws.

import { parseClassification } from "./parser.js";

export function buildPrompt(text) {
  return [
    "Classify the user feedback below into exactly one category:",
    "bug, feature, question, praise, other.",
    'Respond with JSON only: {"category": "...", "confidence": 0.0-1.0}',
    "",
    "Feedback:",
    String(text ?? ""),
  ].join("\n");
}

export async function classifyFeedback(text, llm) {
  const raw = await llm(buildPrompt(text));
  const parsed = parseClassification(raw);
  if (!parsed) {
    // Currently an incident, not a label. SIGNAL-88 says this must become
    // the documented fallback instead of an exception.
    throw new Error("classifier: unparseable model output");
  }
  return parsed;
}
