// Schedules a delivery job from a local wall time + IANA zone.

import { localToUtcIso } from "./timezone.js";

export function schedule(id, localIso, zone, now = new Date()) {
  const at = localToUtcIso(localIso, zone);
  if (new Date(at) < now) {
    throw new Error("cannot schedule in the past");
  }
  return { id, localIso, zone, at, status: "scheduled" };
}
