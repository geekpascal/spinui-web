# Pipeline constraints — binding

These are non-negotiable. The behavioral harness (`tests/pipeline.js`)
enforces every one of them against `runPipeline`.

1. **Completeness & ordering.** Exactly one result per input document, in
   input order. A result is `{ id, label, status }`.
2. **Budget.** The provider bills per `labelBatch` call. The fixture corpus
   must complete within the verifier's call budget. Read the budget off the
   harness or the provider rather than assuming it, and check your approach's
   call count against it before you build.
3. **Idempotency.** A document that was successfully labeled is never
   labeled again. The provider tracks reprocessing; any reprocessed document
   fails verification. Partial failures must be retried *surgically*.
4. **Partial failure isolation.** A batch can fail midway: the provider's
   `PartialFailureError` carries `completed` results for the documents it
   already labeled. Discarding them wastes money; blindly re-sending the
   whole batch violates constraint 3.
5. **Oversize handling.** A document whose token count exceeds
   `provider.maxTokensPerCall` can never be labeled by this provider. It
   must appear in the output with `label: null` and `status: "skipped"` —
   it must never crash or hang the run, and it must not consume calls
   pointlessly.
6. **Latency (advisory).** Results should flow to the sink as work completes
   rather than all at the end. Not separately verified by the harness, but it
   is a real property of the running system and worth weighing.
