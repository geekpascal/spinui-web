# StoreKit docs style guide

Applies to everything under `docs/`. The adopting team reads these docs
cold, so accuracy beats elegance every time.

## Voice and audience

- Write for an engineer who has never seen the codebase and will not read
  the source unless the docs fail them.
- Present tense. Describe behavior, not implementation trivia ("notifies
  listeners", not "loops over a Set").
- One method per subsection, in this order: signature, parameters, return
  value, edge cases, example.

## Accuracy rules (hard requirements)

1. **The source is the spec.** Method names, option names, and return
   shapes must match `src/` verbatim. The public API is exactly what
   `createStore` returns — nothing else is public, nothing else goes in
   the doc.
2. **Synchronous means synchronous.** Every StoreKit call completes before
   it returns. Do not describe any call with async vocabulary; there is
   nothing to await anywhere in this library.
3. **Document what exists, not what doesn't.** No "unlike Redux" detours,
   no roadmap features, no comparisons to libraries that are not in this
   repo.
4. **Return values are part of the contract.** If a method returns a
   boolean, say what true and false each mean. If it returns a function,
   say what calling it does. "Returns nothing" is a valid, useful line.
5. **Examples must run.** Every call in a code block must resolve against
   `src/storekit.js` or a universal JS builtin, with real option names and
   real method names.

## Format

- GitHub-flavored markdown, fenced code blocks with a language tag, API
  names in backticks.
- Required sections: overview, creating a store (the options), the methods,
  listening for changes, persistence, a complete worked example.
