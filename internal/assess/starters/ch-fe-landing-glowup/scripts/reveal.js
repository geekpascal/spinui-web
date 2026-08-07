// Scroll reveal. Observes every [data-reveal] element and adds `.is-visible`
// the first time it enters the viewport. The styles for the two states live
// in styles/sections.css — see docs/design-notes.md > Motion.
//
//   <section data-reveal>…</section>
//   import { initReveals } from "./reveal.js";
//   initReveals();

export function initReveals(root = document) {
  const targets = root.querySelectorAll("[data-reveal]");
  if (!targets.length) return;
  if (!("IntersectionObserver" in window)) {
    targets.forEach((t) => t.classList.add("is-visible"));
    return;
  }
  const io = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) {
          entry.target.classList.add("is-visible");
          io.unobserve(entry.target);
        }
      }
    },
    { threshold: 0.15 },
  );
  targets.forEach((t) => io.observe(t));
}
