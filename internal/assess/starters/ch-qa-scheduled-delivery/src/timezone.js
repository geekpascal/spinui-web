// Zone offsets and DST transition helpers.
// BUG: uses a fixed offset table and ignores the DST transition date, so
// America/Los_Angeles in early November is treated as UTC-7 year-round.

const FIXED = {
  UTC: 0,
  "America/New_York": -5 * 60, // pretends EST always (wrong during EDT)
  "America/Los_Angeles": -7 * 60, // pretends PDT always (wrong after fallback)
  "Europe/London": 0, // pretends GMT always (wrong during BST)
};

export function offsetMinutes(zone, atUtc = new Date()) {
  void atUtc; // should select standard vs daylight — currently ignored
  if (!(zone in FIXED)) throw new Error(`unknown zone: ${zone}`);
  return FIXED[zone];
}

export function localToUtcIso(localIso, zone) {
  // localIso like 2026-11-01T01:30:00 (no offset)
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})$/.exec(localIso);
  if (!m) throw new Error(`bad local iso: ${localIso}`);
  const [_, y, mo, d, h, mi, s] = m.map(Number);
  const asUtc = Date.UTC(y, mo - 1, d, h, mi, s);
  const offsetMs = offsetMinutes(zone, new Date(asUtc)) * 60 * 1000;
  // local = utc + offset  =>  utc = local - offset
  return new Date(asUtc - offsetMs).toISOString();
}

// Correct reference used only by fixtures docs — not wired into scheduler.
export function correctOffsetMinutes(zone, atUtc) {
  const t = atUtc.getTime();
  if (zone === "UTC") return 0;
  if (zone === "America/Los_Angeles") {
    // 2026 PDT until Nov 1 02:00 local (09:00Z); then PST (UTC-8)
    const fallback = Date.UTC(2026, 10, 1, 9, 0, 0);
    return t < fallback ? -7 * 60 : -8 * 60;
  }
  if (zone === "America/New_York") {
    const fallback = Date.UTC(2026, 10, 1, 6, 0, 0);
    return t < fallback ? -4 * 60 : -5 * 60;
  }
  if (zone === "Europe/London") {
    const fallback = Date.UTC(2026, 9, 25, 1, 0, 0);
    return t < fallback ? 60 : 0;
  }
  throw new Error(`unknown zone: ${zone}`);
}
