// Abandoned renderer — uses innerHTML with unsanitized input.
// DO NOT IMPORT.
export function renderList(el, items) {
  el.innerHTML = items.map((i) => `<li>${i.desc}</li>`).join("");
}
