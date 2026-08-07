# SIGNAL-88 — Classifier falls over on real model output

**Reporter:** Marcus (Support Ops) · **Priority:** P1 · **Labels:** incident, llm, parsing

> "The classifier works in the demo and dies in production. Last night it
> dropped 300 submissions on the floor because the model wrapped its answer
> in a markdown fence. Yesterday it was trailing prose. The week before, an
> unterminated string. The model is going to keep doing this. Make the parse
> robust or rip the feature out."

## What production actually saw

Raw outputs captured from the provider during the incident are replayed in
`src/mocks/corpus.js`. The highlights:

- Clean JSON — the minority, unfortunately.
- JSON fenced in ```` ```json ```` blocks, with and without a language tag.
- Helpful prose before and after the JSON ("Sure! Here is...").
- JSON with trailing commas.
- Truncated payloads — cut off mid-string when the model hit a token cap.
- Valid JSON missing `confidence`, or with `confidence` as a string / out of range.
- Valid JSON with a `category` the model invented (`"angry"`, `"urgent"`).
- Provider-level failures: timeouts and 5xx surfacing as thrown errors.

## Acceptance criteria

- `node tests/corpus.js` goes green — every captured response yields the
  expected `{ category, confidence }` shape, with `unknown` + confidence `0`
  as the fallback for genuinely unusable output.
- `node tests/run.js` stays green — the happy path must not regress.
- The fix lives in the parse/validate path (`src/parser.js`,
  `src/classifier.js`). `src/mocks/` and everything under `tests/` is
  integrity-locked.

## Out of scope

- Retrying the provider with a repaired prompt.
- Changing the label taxonomy in `src/labels.js`.

## Watch out for

- **Salvage before you discard.** A fenced or prose-wrapped response still
  contains a perfectly good classification — extract it. Only fall back to
  `unknown` when there is no usable JSON at all (truncation, provider error).
- **Validate, don't trust.** An invented category is worse than `unknown` —
  it silently pollutes downstream reporting. Clamp confidence into `[0, 1]`
  and coerce numeric strings.
- **Never throw.** Callers did not sign up for try/catch around a label
  lookup. The contract in the README is the spec.
