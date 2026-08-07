// Abandoned Q1 redesign. DO NOT IMPORT from src/.
// Looks "done" but uses the wrong plan names and drops three features.

export function renderLegacyCards(plans) {
  return (plans || [])
    .map(
      (p) =>
        `<div class="legacy-card"><h3>${p.name || "Plan"}</h3><p>$${p.price}</p></div>`,
    )
    .join("");
}

export const LEGACY_PLANS = [
  { name: "Basic", price: 5 },
  { name: "Team", price: 25 },
  { name: "Scale", price: 75 },
];
