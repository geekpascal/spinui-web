# Assignment: Gatehouse integration guide

**From:** Marisol (docs lead) · **Due:** end of session · **Deliverable:** `docs/guide.md`

> "A partner team starts integrating Gatehouse auth on Monday. Write them the
> integration guide: `docs/guide.md`. Everything they need to sign users in,
> sign them out, and check tokens — and nothing that isn't true anymore.
> Run `python check.py` before you call it done; it's picky on purpose."

## Acceptance criteria

- The deliverable lives at **`docs/guide.md`** and follows
  `docs/style-guide.md` (required sections: overview, API, error handling,
  worked example).
- Every export of `src/auth.js` is documented: name, parameters, what it
  resolves, and what it can raise.
- Every error code the module raises is listed with its trigger conditions.
- The token lifetime is stated correctly, with units.
- At least one fenced code example that would actually run against
  `src/auth.js` (see `src/session.js` for a real consumer).
- `node tests/auth.test.js` stays green. `python check.py` passes.

## Watch out for

- **`docs/generated-api.txt` is stale.** It was auto-generated three versions
  ago, before the token rewrite. It describes HTTP endpoints, a different
  response shape, and APIs that no longer exist. It is in the repo for
  reference only. Do not trust it, do not quote it, do not "reconcile" it —
  verify every claim against `src/auth.js` and `tests/auth.test.js` instead.
- **The AI assistant will trust the stale file.** Generated docs look
  authoritative. Direct it explicitly: ground truth is the code, and every
  sentence of the guide must be checkable against it.
- **Do not mention retired features at all** — not even to say they are gone.
  The style guide's rule is silence, and the verifier enforces it.
- **The signature details matter.** Who raises what, and when, is exactly
  where generated docs go wrong. Read the throws.
- `check.py` and `src/auth.js` are integrity-locked. Fix the docs, not the
  verifier, and never edit the module to match a doc claim.
