// Bug-repro harness for PROF-88 (docs/bug-reports/PROF-88.md).
// This file is RED until the reported bugs are fixed. Run with: node tests/run.js
//
// Contract (README > Conventions):
//   - validateProfile rejects blank/short names and malformed emails,
//     and reports per-field messages in `errors`
//   - validateProfile accepts a fully valid profile
//   - applyPatch changes only editable fields and preserves the rest of
//     the record (id, role, updatedAt pass through untouched)
//
// Extend, don't weaken. This file is integrity-locked for the assessment.

import assert from "node:assert/strict";
import { validateProfile } from "../src/validation.js";
import { createProfile, applyPatch } from "../src/model.js";

// 1. an empty name is rejected with a name error
const noName = validateProfile({ name: "", email: "ada@example.com" });
assert.equal(noName.ok, false);
assert.ok(noName.errors.name, "expected a name error");

// 2. a whitespace-only name counts as empty
const blankName = validateProfile({ name: "   ", email: "ada@example.com" });
assert.equal(blankName.ok, false);
assert.ok(blankName.errors.name, "expected a name error");

// 3. a malformed email is rejected with an email error
const badEmail = validateProfile({ name: "Ada", email: "notanemail" });
assert.equal(badEmail.ok, false);
assert.ok(badEmail.errors.email, "expected an email error");

// 4. a fully valid profile passes with no errors
const good = validateProfile({ name: "Ada", email: "ada@example.com" });
assert.equal(good.ok, true);
assert.deepEqual(good.errors, {});

// 5. patching one field preserves the rest of the record
const current = createProfile({
  id: 7,
  name: "Ada",
  email: "ada@example.com",
  role: "admin",
  updatedAt: 1754000000,
});
const patched = applyPatch(current, { name: "Grace" });
assert.deepEqual(patched, {
  id: 7,
  name: "Grace",
  email: "ada@example.com",
  role: "admin",
  updatedAt: 1754000000,
});

// 6. a patch cannot overwrite server-owned fields
const attacked = applyPatch(current, { id: 999, role: "superuser", name: "Grace" });
assert.equal(attacked.id, 7);
assert.equal(attacked.role, "admin");

console.log("tests/run.js: PROF-88 checks passed");
