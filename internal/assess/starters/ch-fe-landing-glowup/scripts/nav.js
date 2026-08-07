// Mobile nav toggle. Written and reviewed — the pages just never loaded it.
//
// Expected markup (see docs/design-notes.md > Navigation):
//   <button class="nav-toggle" aria-expanded="false" aria-controls="site-menu">Menu</button>
//   <nav id="site-menu" class="site-nav">…</nav>
//
// wireNavToggle toggles `aria-expanded` on the button and `.is-open` on the
// menu. What those states look like below 720px lives in styles/sections.css.

export function wireNavToggle(button, menu) {
  button.addEventListener("click", () => {
    const open = button.getAttribute("aria-expanded") === "true";
    button.setAttribute("aria-expanded", String(!open));
    menu.classList.toggle("is-open", !open);
  });
}

// Convenience: wire the standard markup if the page has it.
export function autoWireNav(doc = document) {
  const button = doc.querySelector(".nav-toggle");
  const menu = doc.getElementById("site-menu");
  if (button && menu) wireNavToggle(button, menu);
}
