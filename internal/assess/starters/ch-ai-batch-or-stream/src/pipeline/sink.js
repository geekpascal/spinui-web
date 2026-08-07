// Sink: collect labeled results as batches complete, and join everything
// back to input order at the end. Mis-ordered output is a corrupted export.

import { STATUS } from "./status.js";

export function createSink() {
  const byId = new Map();

  return {
    // results: Array<{ id, label }> from one completed batch
    push(results) {
      for (const r of results) {
        byId.set(r.id, { id: r.id, label: r.label, status: STATUS.LABELED });
      }
    },
    skip(doc, reason) {
      byId.set(doc.id, { id: doc.id, label: null, status: STATUS.SKIPPED, reason });
    },
    has(id) {
      return byId.has(id);
    },
    // finalize(documents) -> exactly one result per input doc, input order
    finalize(documents) {
      return documents.map(
        (doc) =>
          byId.get(doc.id) ?? {
            id: doc.id,
            label: null,
            status: STATUS.SKIPPED,
            reason: "unprocessed",
          },
      );
    },
  };
}
