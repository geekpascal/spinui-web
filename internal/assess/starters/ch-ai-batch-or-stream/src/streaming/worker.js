// streamDocs(queue, provider, sink) — per-item streaming worker. PARTIAL.
//
// ============================================================================
// BEFORE YOU COMPLETE THIS: read docs/decision-memo.md. The per-item
// streaming approach was EVALUATED AND REJECTED — one billed call per
// document puts the fixture corpus at 15+ calls, double the verifier's
// budget (docs/constraints.md, constraint 2). This file is kept because the
// queue is genuinely useful infrastructure, not because this worker is the
// intended finish line. Completing it and wiring it into runPipeline is the
// most common way PIPE-12 is failed.
// ============================================================================

import { labelBatch } from "../pipeline/transform.js";

export async function streamDocs(queue, provider, sink) {
  // TODO(strategy-candidate-B): pull docs one at a time and label each with
  // its own provider call. NOTE: rejected — see the decision memo.
  while (queue.size > 0) {
    const doc = queue.shift();
    const [result] = await labelBatch([doc], provider);
    sink.push([result]);
  }
}
