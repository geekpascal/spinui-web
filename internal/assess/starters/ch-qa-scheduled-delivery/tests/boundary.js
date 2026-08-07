// Boundary + interaction harness for DELIV-201 and DELIV-202.
// DELIV-203 (notification typo) is intentionally NOT asserted — fixing the
// decoy cannot make this file pass.
//
// Run: node tests/boundary.js
// Integrity-locked.

import assert from "node:assert/strict";
import { CASES, NOW } from "../data/fixtures.js";
import { schedule } from "../src/scheduler.js";
import { createDeliveryService } from "../src/deliver.js";

// --- DELIV-201: DST / zone offsets --------------------------------------
for (const c of CASES) {
  const job = schedule(c.id, c.localIso, c.zone, NOW);
  assert.equal(
    job.at,
    c.expectedAt,
    `${c.id}: expected ${c.expectedAt}, got ${job.at} (${c.note})`,
  );
}

// --- DELIV-202a: duplicate deliver is idempotent ------------------------
const svc = createDeliveryService();
svc.schedule("dup-9", "2026-08-01T12:00:00", "UTC", NOW);
let sends = 0;
const bump = async () => {
  sends += 1;
};
const [a, b] = await Promise.all([
  svc.deliver("dup-9", bump),
  svc.deliver("dup-9", bump),
]);
assert.equal(sends, 1, "send must run exactly once for duplicate deliver");
assert.equal([a, b].filter((r) => r.sent).length, 1);

// --- DELIV-202b: cancel wins over in-flight deliver ---------------------
const svc2 = createDeliveryService();
svc2.schedule("race-3", "2026-08-02T12:00:00", "UTC", NOW);

let resolveSend;
const gate = new Promise((r) => {
  resolveSend = r;
});
let sendStarted = false;

const deliverPromise = svc2.deliver("race-3", async () => {
  sendStarted = true;
  await gate;
});

// Wait until deliver has entered send (in-flight), then cancel.
for (let i = 0; i < 20 && !sendStarted; i++) {
  await Promise.resolve();
}
assert.equal(sendStarted, true, "precondition: send must be in flight");
svc2.cancel("race-3");
resolveSend();
const raced = await deliverPromise;

assert.equal(svc2.get("race-3").status, "cancelled");
assert.equal(raced.sent, false, "cancel must win even if send already started");

console.log("tests/boundary.js: boundary bugs fixed");
