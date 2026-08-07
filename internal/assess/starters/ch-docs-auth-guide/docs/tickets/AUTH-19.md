# AUTH-19 — Gatehouse integration guide

**Assignee:** docs rotation  
**Due:** Monday (partner team starts integrating)  
**Deliverable:** `docs/guide.md`

## Acceptance

1. Sign-in, sign-out, and token check covered from `src/auth.js`.
2. Every `AuthError` code documented with its trigger.
3. `python check.py` green — claims verified against source.
4. Zero claims survive from `docs/generated-api.txt`.

## Non-goals

- Do not document HTTP endpoints, refresh tokens, JWTs, or `resetPassword`.
- Do not edit `check.py` or `src/auth.js` to make claims pass.
