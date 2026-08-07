# Runbook — nightly labeling run

## What the pipeline does

`runPipeline` labels the day's document corpus with the provider and emits
exactly one result per document, in input order, to the export sink.

## Re-running after a failure

Safe to re-run **only** because of the idempotency constraint: a document
that was successfully labeled must never be labeled again. If you are
debugging a failed run, check the provider bill (`stats().calls`) before
blaming the code — reprocessing shows up as spend first.

## The oversize archive

`doc-13`-class documents (full workspace archives) exceed the provider's
per-call token limit. They are skipped with `status: "skipped"` by design —
do not "fix" this by retrying them; that is an infinite loop with a bill
attached. If archives ever need labels, that is a provider negotiation,
not a code change.

## The bill

Budget guidance for the fixture corpus: low single digits. Per-item calls
(15+) and mega-batch retries both show up in finance's weekly report.
