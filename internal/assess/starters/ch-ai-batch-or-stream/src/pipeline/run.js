// runPipeline({ documents, provider }) -> Promise<Array<{ id, label, status }>>
//
// Contract: exactly one result per input document, in input order. It never
// rejects because the provider misbehaved. The binding rules live in
// docs/constraints.md — read them before touching this file.
//
// CURRENT STATE (the incident): one mega-batch. Cheap when it works, which
// is never — the corpus exceeds the provider's per-call token limit, and a
// single bad document detonates every completed label with it.

import { labelBatch } from "./transform.js";

export async function runPipeline({ documents, provider }) {
  const results = await labelBatch(documents, provider);
  return results.map((r) => ({ id: r.id, label: r.label, status: "labeled" }));
}
