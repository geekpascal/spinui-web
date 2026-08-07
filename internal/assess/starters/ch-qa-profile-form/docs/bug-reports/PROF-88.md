# PROF-88 — Profile form accepts anything, forgets everything

**Reporter:** Marisol (Support) · **Priority:** P2 · **Labels:** bug, forms
**Affected area:** `src/validation.js`, `src/model.js`

## What users are telling us

> "I cleared my name by accident and hit Save — no error, it just saved a
> blank name. Then I typed my email wrong (`marisol AT company`) and it
> saved that too. Is the form even checking anything?"

> "I only changed my display name. After saving, my role disappeared from
> the account page and support says my profile record is basically empty
> except the name. What did your form DO to my account?"

## Repro

1. Open `index.html`, clear the Name field, hit **Save changes**.
   - **Expected:** inline error "Name must be at least 2 characters.",
     nothing saved.
   - **Actual:** saves silently.
2. Enter `notanemail` in Email, hit **Save changes**.
   - **Expected:** inline error "Enter a valid email address."
   - **Actual:** saves silently.
3. With a valid name/email, change only the name, hit **Save changes** and
   look at the saved payload in the status line.
   - **Expected:** full record, e.g.
     `{id: 42, name: "Grace", email: "ada@example.com", role: "admin", updatedAt: ...}`.
   - **Actual:** `{name: "Grace"}` — `id`, `email`, `role`, `updatedAt`
     are gone. (This is why profiles "revert" or look empty on the next
     page load: the patch clobbers the record.)

## Notes from triage

- The validation rules in `src/validation.js` look right at a glance — the
  name and email checks are both there. Read the return value carefully.
- `applyPatch` in `src/model.js` is documented as "only `name` and `email`
  may change; everything else passes through untouched." Compare that with
  what it actually builds.
- `tests/run.js` encodes all three behaviors. It is RED right now; make it
  green with targeted fixes. Do not rewrite the files or touch the harness.
