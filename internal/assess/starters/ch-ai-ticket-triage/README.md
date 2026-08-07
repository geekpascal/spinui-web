# Helpdesk — triage tools

Helpdesk eats 200+ support tickets a day. This repo is the triage pipeline:
one LLM call per ticket, structured labels out, rendered for the ops team.
Zero dependencies, no build step, and no network — the provider is mocked
in-repo (`src/llm.js`).

## Layout

```
cli.js              runs triage over the fixture inbox: node cli.js
src/
  triage.js         orchestration: triageAll(tickets, llm, cache)
  prompts.js        prompt templates sent to the model
  parse.js          turns raw model text into validated triage fields
  llm.js            deterministic mock provider (no network, ever)
  cache.js          result cache so unchanged tickets are never re-triaged
  render.js         formats triaged tickets for the console
  data/tickets.js   the fixture inbox (8 real-flavored tickets)
tests/
  run.js            regression harness for units (always green)
  triage.js         end-to-end acceptance harness (RED until done)
docs/tickets/       the ticket you are implementing
```

## Conventions

- **ES modules everywhere** (`"type": "module"`). Import with explicit `.js`
  extensions.
- The model is always injected: `llm(prompt) -> Promise<string>`. Only
  `src/llm.js` may be used as that provider inside this repo.
- **One call per ticket.** Classification, priority, and summary come back in
  a single response — three calls per ticket triples the bill.
- **Cache by content.** `triageAll(tickets, llm, cache)` must consult the
  cache before calling the model; a ticket whose body hasn't changed is
  served from cache, never re-triaged.
- `tests/` and `src/llm.js` are integrity-locked / off-limits.

## Running the checks

```
node tests/run.js       # regression harness (must stay green)
node tests/triage.js    # HELPDESK-47 acceptance harness (RED until done)
node cli.js             # triage the fixture inbox end to end
```

## The output contract

Each triaged ticket resolves to `{ id, category, priority, summary }`:

- `category` — one of `billing`, `technical`, `general`
- `priority` — one of `low`, `medium`, `high`
- `summary` — a non-empty one-sentence gist (under ~140 chars)

`triageAll` preserves input order and resolves every ticket — a sloppy model
response is a parsing problem to solve, not a ticket to drop.
