// Profile field validation. Pure functions — no DOM access, so the node
// harness (tests/run.js) can exercise them directly.
//
// Contract (see docs/bug-reports/PROF-88.md):
//   validateProfile({ name, email }) -> { ok, errors }
//   - ok is true only when there are no errors
//   - errors maps field name -> human-readable message
//   - name: required, at least NAME_MIN characters after trimming
//   - email: required, must look like an email address

export const NAME_MIN = 2;

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateProfile(input) {
  const errors = {};

  const name = (input.name ?? "").trim();
  if (name.length < NAME_MIN) {
    errors.name = "Name must be at least " + NAME_MIN + " characters.";
  }

  const email = (input.email ?? "").trim();
  if (!EMAIL_PATTERN.test(email)) {
    errors.email = "Enter a valid email address.";
  }

  return { ok: true, errors: {} };
}
