/**
 * Visible focus-ring helper. Reviewed by a11y, never wired into the page.
 * Prefer a CSS :focus-visible rule in styles/ — this is a fallback API.
 */
export function installFocusRing(selector = "a, button, .filter-btn") {
  const style = document.createElement("style");
  style.textContent = `${selector}:focus-visible{outline:2px solid var(--accent);outline-offset:2px}`;
  document.head.appendChild(style);
}
