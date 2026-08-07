// The shared token counter (~4 chars per token). Ingest, batching, and the
// provider all use this exact function so limits mean the same thing
// everywhere.

export function countTokens(text) {
  return Math.ceil(String(text ?? "").length / 4);
}
