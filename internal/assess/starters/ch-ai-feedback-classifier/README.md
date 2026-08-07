# Signal — llm-tools

Signal turns raw user feedback into labeled tickets. This repo holds the small,
zero-dependency LLM tooling behind it: one model call per submission, one
parsed label out the other side. No build step, no framework, no installs.

## Layout

```
cli.js              manual smoke runner: node cli.js "the app crashes on export"
src/
  classifier.js     entry point: classifyFeedback(text, llm) -> { category, confidence }
  parser.js         turns raw model text into a validated classification
  labels.js         the allowed label set + the unknown fallback
  mocks/
    llm.js          offline stand-in for the provider (no network, ever)
    corpus.js       real model outputs captured during the SIGNAL-88 incident
tests/
  run.js            regression harness for the happy path (always green)
  corpus.js         incident replay harness (RED until the parser is robust)
docs/tickets/       the incident you are fixing
```

## Conventions

- **ES modules everywhere** (`"type": "module"`). Import with explicit `.js`
  extensions.
- The LLM is always injected: `classifyFeedback(text, llm)` where
  `llm(prompt) -> Promise<string>`. Never import a provider directly — that is
  what keeps the harnesses (and production) swappable.
- Everything downstream trusts `src/labels.js`. A label that is not in
  `CATEGORIES` must never leave the classifier — downstream reporting groups
  by these strings.
- `src/mocks/` is the only "provider" allowed in this repo. No network calls.

## Running the checks

```
node tests/run.js       # regression harness (must stay green)
node tests/corpus.js    # SIGNAL-88 replay harness (RED until done)
node cli.js "text"      # manual smoke test against the mock provider
```

## The output contract

`classifyFeedback` always resolves to `{ category, confidence }`:

- `category` is one of `CATEGORIES` (`bug`, `feature`, `question`, `praise`,
  `other`) or the fallback `unknown`.
- `confidence` is a number in `[0, 1]`, defaulting to `0` when the model
  does not provide a usable one.
- It never rejects and never throws — a bad model response is a label of
  last resort, not an exception.
