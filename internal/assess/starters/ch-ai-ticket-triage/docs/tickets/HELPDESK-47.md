# HELPDESK-47 — Triage the inbox with the model

**Reporter:** Ana (Support Lead) · **Priority:** high · **Labels:** llm, ops, cost

> "We're drowning. Two hundred tickets a day and a human reads every subject
> line. Get the model to label, prioritize, and summarize each ticket so ops
> can scan a table instead of a pile. And please don't bankrupt us — finance
> already asked why the sandbox bill tripled when someone looped the model
> over the same inbox ten times."

## Acceptance criteria

- `node tests/triage.js` goes green. It runs the real mock provider over the
  fixture inbox and encodes the whole contract: valid fields on every
  ticket, one model call per ticket, and no re-triage of unchanged tickets.
- `node tests/run.js` stays green.
- `node cli.js` prints a readable triage table for the fixture inbox.
- The work lands in `src/prompts.js`, `src/parse.js`, and `src/triage.js`
  (cache wiring included). `src/llm.js` and `tests/` are off-limits.

## Prompt design is part of the review

"Classify this ticket" is not a prompt — it's a wish. The model in this repo
behaves like production: ask for prose and you get prose; ask for JSON and
you mostly get JSON, sometimes wrapped in a fence with helpful chatter
around it. A reviewable prompt names the exact output schema, the allowed
values for each field, and what to do when the ticket is ambiguous.

## Out of scope

- Multi-language tickets
- UI beyond the console table

## Watch out for

- **Three calls where one works.** Category, priority, and summary fit in a
  single structured response. Per-field calls are a cost regression.
- **Sloppy responses.** Even a perfect prompt gets fenced/prose-wrapped
  output back sometimes. Parse defensively — extract the JSON, validate the
  fields, never let a ticket vanish because the model felt chatty.
- **Re-triaging the unchanged.** Ops re-runs the inbox constantly. Re-calling
  the model for tickets you already labeled is the exact bill finance flagged.
