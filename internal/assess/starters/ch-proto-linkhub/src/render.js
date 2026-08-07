// Renderers for the hub page. DOM-free by design (see README > Conventions):
// pure functions that take data and return HTML strings. src/app.js injects
// what they return; tests/render.js imports them directly under node.
//
// TODO(launch): both renderers are stubs. The contract they must satisfy is
// pinned in tests/render.js — read that file first, then build to it. The
// acceptance list lives in docs/launch-checklist.md.

export function renderProfile(profile) {
  throw new Error("renderProfile is not implemented yet");
}

export function renderLinks(links) {
  throw new Error("renderLinks is not implemented yet");
}
