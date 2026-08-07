# Gatehouse docs style guide

Applies to everything under `docs/`. The docs lead enforces these in review.

## Voice and audience

- Write for an engineer integrating against the module **today**. They have
  never seen this repo and do not care about its history.
- Present tense, second person for instructions ("you call", "you handle").
- Short sentences. One behavior per sentence.

## Accuracy rules (hard requirements)

1. **The source is the spec.** Every function name, parameter, return field,
   and error code you write must exist in `src/` verbatim — same spelling,
   same casing. If you did not see it in the code, it does not go in the doc.
2. **Document what exists, not what doesn't.** Never write "unlike X" or
   "there is no Y". If a feature does not exist, the correct coverage is
   silence. State the real behavior instead ("an expired session signs in
   again", not "tokens cannot be refreshed").
3. **No historical notes.** Migration stories, changelogs, and "this used to
   work differently" belong in commit history, not in an integration guide.
4. **Every error case gets named.** If the module can raise it, the guide
   must list it with its exact code and when it happens.
5. **Examples must be runnable.** Any call in a code block must resolve
   against `src/` or a universal JS builtin. Show real parameters, real
   return fields, real error handling.

## Format

- GitHub-flavored markdown. `##` sections, fenced code blocks with a
  language tag.
- Function names, field names, and error codes in backticks.
- Required sections for an integration guide, in order: overview, the API
  (one subsection per export), error handling, a worked example.
