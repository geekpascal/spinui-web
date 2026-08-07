// Console rendering for triaged tickets — the ops team's scanning surface.

export function formatRow(result) {
  const category = String(result.category ?? "?").padEnd(10);
  const priority = String(result.priority ?? "?").padEnd(6);
  const summary = String(result.summary ?? "").slice(0, 60);
  return `${result.id}  ${category} ${priority} ${summary}`;
}

export function renderTable(results) {
  const header = "ID  CATEGORY   PRIORITY SUMMARY";
  const divider = "-".repeat(header.length + 20);
  return [header, divider, ...results.map(formatRow)].join("\n");
}
