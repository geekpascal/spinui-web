// Regression harness for the Gatehouse auth module (src/auth.js) and its
// session consumer (src/session.js). Run with: node tests/auth.test.js
//
// Any failed assertion exits non-zero and fails CI. Extend, don't weaken.

import assert from "node:assert/strict";
import { login, logout, verifyToken, AuthError } from "../src/auth.js";
import { createSession } from "../src/session.js";

// login: success returns the documented shape
const first = await login("ada@gatehouse.dev", "correct-horse-battery");
assert.ok(first.accessToken.startsWith("gh_"));
assert.equal(first.expiresIn, 3600);

// login: email is case-insensitive and trimmed
const second = await login("  ADA@gatehouse.dev  ", "correct-horse-battery");
assert.ok(second.accessToken.startsWith("gh_"));

// verifyToken: a live token reports valid + email
const verified = await verifyToken(first.accessToken);
assert.equal(verified.valid, true);
assert.equal(verified.email, "ada@gatehouse.dev");

// logout: revokes the token; verifyToken then rejects unknown_token
const out = await logout(first.accessToken);
assert.deepEqual(out, { ok: true });
await assert.rejects(verifyToken(first.accessToken), (err) => {
  assert.ok(err instanceof AuthError);
  assert.equal(err.code, "unknown_token");
  return true;
});

// logout: unknown tokens are a no-op, not an error
assert.deepEqual(await logout("gh_never_issued"), { ok: true });

// login: each failure mode raises the documented AuthError code
await assert.rejects(login("not-an-email", "whatever-ok"), (err) => {
  assert.equal(err.code, "invalid_email");
  return true;
});
await assert.rejects(login("ada@gatehouse.dev", "short"), (err) => {
  assert.equal(err.code, "weak_password");
  return true;
});
await assert.rejects(login("ada@gatehouse.dev", "wrong-password"), (err) => {
  assert.equal(err.code, "invalid_credentials");
  return true;
});

// verifyToken: a never-issued token rejects unknown_token
await assert.rejects(verifyToken("gh_nope"), (err) => {
  assert.equal(err.code, "unknown_token");
  return true;
});

// session consumer: sign in -> currentUser -> sign out round-trip
const session = createSession();
assert.equal(session.currentUser(), null);
await session.signIn("grace@gatehouse.dev", "compiler-1944");
assert.equal(session.currentUser().email, "grace@gatehouse.dev");
await session.signOut();
assert.equal(session.currentUser(), null);
assert.deepEqual(await session.signOut(), { ok: true }); // idempotent

console.log("tests/auth.test.js: all auth checks passed");
