// session.js — app-shell session store. The in-repo consumer of auth.js;
// shows how the module is meant to be called in practice.
import { login, logout, verifyToken } from "./auth.js";

export function createSession() {
  let current = null;

  return {
    // Signs in and holds { accessToken, email, expiresIn } for the shell.
    async signIn(email, password) {
      const { accessToken, expiresIn } = await login(email, password);
      const verified = await verifyToken(accessToken);
      current = { accessToken, email: verified.email, expiresIn };
      return current;
    },

    // Signs out if signed in; safe to call twice.
    async signOut() {
      if (!current) {
        return { ok: true };
      }
      const result = await logout(current.accessToken);
      current = null;
      return result;
    },

    // Returns { email } for the active session, or null when signed out.
    currentUser() {
      return current ? { email: current.email } : null;
    },
  };
}
