# Constraints

1. Do not invent a second wedge. KEEP is listings + cart only.
2. Do not complete search or checkout to "make the cut unnecessary."
3. `legacy/marketV0.js` is a decoy. Do not import it from `src/`.
4. Harness files under `tests/` are integrity-locked.
5. Feature flags in `src/flags.js` are the intended cut switch — set CUT
   flags to `false`. Removing half-built files is allowed only if KEEP
   imports no longer depend on them being enabled.
