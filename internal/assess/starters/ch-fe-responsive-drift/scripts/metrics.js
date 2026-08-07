/** Fixture metrics for the dashboard cards. DOM-free data, DOM render here. */

export const METRICS = [
  { label: "Activation", value: "72%" },
  {
    label: "Enterprise workspace with an unusually long customer name",
    value: "18,204",
  },
  { label: "Retention", value: "88%" },
];

export function renderMetrics(container) {
  container.innerHTML = "";
  for (const m of METRICS) {
    const article = document.createElement("article");
    const strong = document.createElement("strong");
    strong.textContent = m.label;
    const span = document.createElement("span");
    span.textContent = m.value;
    article.appendChild(strong);
    article.appendChild(span);
    container.appendChild(article);
  }
}
