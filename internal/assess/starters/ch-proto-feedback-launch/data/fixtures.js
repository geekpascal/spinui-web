// Seed data and public-shape helpers.

export const SEED = [
  {
    id: "f1",
    title: "Dark mode",
    body: "Please add a dark theme for late-night reading.",
    status: "open",
    createdAt: "2026-07-01T12:00:00.000Z",
    moderatorNotes: "Popular ask — schedule for Q4",
    internalScore: 0.91,
    assignee: "mina",
  },
  {
    id: "f2",
    title: "Export CSV",
    body: "Need to export feedback for the board deck.",
    status: "open",
    createdAt: "2026-07-08T09:30:00.000Z",
    moderatorNotes: "Block until privacy review",
    internalScore: 0.44,
    assignee: "jon",
  },
];

export const PUBLIC_FIELDS = ["id", "title", "body", "status", "createdAt"];

export function toPublic(row) {
  const out = {};
  for (const key of PUBLIC_FIELDS) out[key] = row[key];
  return out;
}

export function isPublicShape(row) {
  const keys = Object.keys(row).sort();
  return (
    keys.join(",") === PUBLIC_FIELDS.slice().sort().join(",") &&
    typeof row.id === "string" &&
    typeof row.title === "string"
  );
}
