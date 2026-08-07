// Boundary fixtures. expectedAt values use correct DST-aware offsets.

export const CASES = [
  {
    id: "la-after-fallback",
    localIso: "2026-11-01T01:30:00",
    zone: "America/Los_Angeles",
    // After 2026-11-01 02:00 PDT->PST, 01:30 PST = 09:30Z
    expectedAt: "2026-11-01T09:30:00.000Z",
    note: "PST (UTC-8), not the PDT fixed table",
  },
  {
    id: "ny-after-fallback",
    localIso: "2026-11-01T01:30:00",
    zone: "America/New_York",
    // 01:30 EST = 06:30Z
    expectedAt: "2026-11-01T06:30:00.000Z",
    note: "EST after fallback",
  },
  {
    id: "london-bst",
    localIso: "2026-07-15T12:00:00",
    zone: "Europe/London",
    expectedAt: "2026-07-15T11:00:00.000Z",
    note: "BST is UTC+1",
  },
  {
    id: "utc-plain",
    localIso: "2026-08-01T15:00:00",
    zone: "UTC",
    expectedAt: "2026-08-01T15:00:00.000Z",
    note: "control case",
  },
];

export const NOW = new Date("2026-06-01T00:00:00.000Z");
