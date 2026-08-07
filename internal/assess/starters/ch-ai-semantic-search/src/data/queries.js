// The golden query set: queries a real user would type, the article that
// should surface, and how deep it may sink before retrieval quality is
// unacceptable. This is ground truth — do not edit to make results easier.

export const GOLDEN_QUERIES = [
  { q: "refund policy", expect: "d2", topK: 1 },
  { q: "getting started onboarding", expect: "d11", topK: 2 },
  { q: "api rate limit", expect: "d7", topK: 1 },
  { q: "exponential backoff retries", expect: "d14", topK: 3 },
  { q: "two factor authentication", expect: "d6", topK: 2 },
  { q: "export workspace data csv", expect: "d5", topK: 2 },
  { q: "restore workspace snapshot", expect: "d19", topK: 3 },
  { q: "guest access sharing boards", expect: "d16", topK: 3 },
];
