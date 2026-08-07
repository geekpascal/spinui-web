// Profile record helpers (DOM-free).
//
// Stored profile shape:
//   { id, name, email, role, updatedAt }
//
// applyPatch is the only path allowed to change a stored profile. Callers
// pass the full current record plus a partial patch; only user-editable
// fields (name, email) may change. id, role, and updatedAt are owned by
// the server and must pass through untouched.

const EDITABLE = ["name", "email"];

export function createProfile(fields) {
  return {
    id: fields.id,
    name: fields.name ?? "",
    email: fields.email ?? "",
    role: fields.role ?? "member",
    updatedAt: fields.updatedAt ?? 0,
  };
}

export function applyPatch(current, patch) {
  const next = {};
  for (const key of EDITABLE) {
    if (key in patch) {
      next[key] = patch[key];
    }
  }
  return next;
}
