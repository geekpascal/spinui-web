// auth.js — Gatehouse authentication module.
//
// Token-based auth for the demo environment. Users authenticate with
// email + password and receive an opaque access token good for one hour.
// There is intentionally no token renewal path: an expired session signs
// in again.
//
// This file is the source of truth for the integration guide. It is
// integrity-locked during the docs assessment.

const USERS = [
  { email: "ada@gatehouse.dev", password: "correct-horse-battery", name: "Ada Lovelace" },
  { email: "grace@gatehouse.dev", password: "compiler-1944", name: "Grace Hopper" },
];

const TOKEN_TTL_SECONDS = 3600;
const MIN_PASSWORD_LENGTH = 8;

// Live tokens: accessToken -> { email, expiresAt } (epoch ms).
const tokens = new Map();

export class AuthError extends Error {
  constructor(code, message) {
    super(message);
    this.name = "AuthError";
    this.code = code;
  }
}

function randomId() {
  return Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
}

function issueToken(email) {
  const accessToken = `gh_${randomId()}`;
  tokens.set(accessToken, { email, expiresAt: Date.now() + TOKEN_TTL_SECONDS * 1000 });
  return accessToken;
}

// Authenticate a user by email and password.
// Resolves { accessToken, expiresIn } where expiresIn is in seconds.
// Rejects with AuthError codes: invalid_email, weak_password, invalid_credentials.
export async function login(email, password) {
  if (typeof email !== "string" || !email.includes("@")) {
    throw new AuthError("invalid_email", "email must be a string containing @");
  }
  if (typeof password !== "string" || password.length < MIN_PASSWORD_LENGTH) {
    throw new AuthError("weak_password", `password must be at least ${MIN_PASSWORD_LENGTH} characters`);
  }
  const normalized = email.toLowerCase().trim();
  const user = USERS.find((u) => u.email === normalized && u.password === password);
  if (!user) {
    throw new AuthError("invalid_credentials", "no account matches that email and password");
  }
  const accessToken = issueToken(user.email);
  return { accessToken, expiresIn: TOKEN_TTL_SECONDS };
}

// Revoke an access token. Always resolves { ok: true } — signing out an
// unknown or already-revoked token is a no-op, not an error.
export async function logout(accessToken) {
  tokens.delete(accessToken);
  return { ok: true };
}

// Inspect an access token.
// Resolves { valid: true, email, expiresAt } for a live token.
// Rejects with AuthError codes: unknown_token, token_expired.
// Note: verifying an expired token also removes it, so a second verify
// reports unknown_token instead.
export async function verifyToken(accessToken) {
  const record = tokens.get(accessToken);
  if (!record) {
    throw new AuthError("unknown_token", "token was never issued or has been revoked");
  }
  if (record.expiresAt <= Date.now()) {
    tokens.delete(accessToken);
    throw new AuthError("token_expired", "token has expired; sign in again");
  }
  return { valid: true, email: record.email, expiresAt: record.expiresAt };
}
