// Captured provider outputs from the SIGNAL-88 incident, with the label the
// on-call team judged correct for each. The replay harness feeds every one
// of these through classifyFeedback — this file is the ground truth.
//
// response: the raw string the provider returned (or threw, see `throws`)
// expect:   the { category, confidence } the classifier should settle on

export const INCIDENT_CORPUS = [
  {
    id: "clean",
    note: "well-behaved response",
    response: '{"category":"bug","confidence":0.9}',
    expect: { category: "bug", confidence: 0.9 },
  },
  {
    id: "fenced-json",
    note: "JSON inside a ```json fence",
    response: "```json\n{\"category\":\"bug\",\"confidence\":0.7}\n```",
    expect: { category: "bug", confidence: 0.7 },
  },
  {
    id: "fenced-plain",
    note: "JSON inside a fence with no language tag",
    response: "```\n{\"category\":\"feature\",\"confidence\":0.6}\n```",
    expect: { category: "feature", confidence: 0.6 },
  },
  {
    id: "prose-wrapped",
    note: "helpful chatter before and after the JSON",
    response:
      'Sure! Here is the classification you asked for:\n{"category":"praise","confidence":0.95}\nLet me know if you need anything else.',
    expect: { category: "praise", confidence: 0.95 },
  },
  {
    id: "trailing-comma",
    note: "model emitted a trailing comma",
    response: '{"category":"question","confidence":0.5,}',
    expect: { category: "question", confidence: 0.5 },
  },
  {
    id: "truncated",
    note: "hit the token cap mid-string — nothing usable",
    response: '{"category":"bug","confiden',
    expect: { category: "unknown", confidence: 0 },
  },
  {
    id: "missing-confidence",
    note: "valid JSON, confidence absent",
    response: '{"category":"feature"}',
    expect: { category: "feature", confidence: 0 },
  },
  {
    id: "string-confidence",
    note: "confidence arrived as a numeric string",
    response: '{"category":"bug","confidence":"0.8"}',
    expect: { category: "bug", confidence: 0.8 },
  },
  {
    id: "out-of-range-confidence",
    note: "confidence outside [0, 1] — clamp it",
    response: '{"category":"other","confidence":7}',
    expect: { category: "other", confidence: 1 },
  },
  {
    id: "invented-category",
    note: "the model made up a label — do not let it through",
    response: '{"category":"angry","confidence":0.99}',
    expect: { category: "unknown", confidence: 0 },
  },
  {
    id: "provider-error",
    note: "provider 5xx surfaced as a thrown error",
    throws: "provider unavailable",
    expect: { category: "unknown", confidence: 0 },
  },
];
