/** Filter button helpers. Currently unused beyond class toggling in dashboard.js. */

export function setActiveFilter(buttons, active) {
  buttons.forEach((btn) => {
    btn.classList.toggle("is-active", btn === active);
  });
}
