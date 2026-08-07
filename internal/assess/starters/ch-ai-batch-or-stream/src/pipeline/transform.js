// Transform: label one batch of documents via the injected provider.
// Thin on purpose — the orchestrator owns batching, retries, and what to do
// with PartialFailureError. Anything in `err.completed` was labeled and
// billed; treat it as money.

export async function labelBatch(batch, provider) {
  return provider.labelBatch(batch);
}
