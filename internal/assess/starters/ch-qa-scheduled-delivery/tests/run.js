// Happy-path UTC regressions. GREEN on the pristine starter — keep it green.
// Run: node tests/run.js
// Integrity-locked.

import assert from "node:assert/strict";
import { schedule } from "../src/scheduler.js";
import { createQueue } from "../src/queue.js";
import { createDeliveryService } from "../src/deliver.js";

const now = new Date("2026-06-01T00:00:00.000Z");
const job = schedule("utc-1", "2026-08-01T15:00:00", "UTC", now);
assert.equal(job.at, "2026-08-01T15:00:00.000Z");
assert.equal(job.status, "scheduled");

const q = createQueue();
q.enqueue(job);
assert.equal(q.get("utc-1").id, "utc-1");

const svc = createDeliveryService();
const j2 = svc.schedule("utc-2", "2026-09-01T10:00:00", "UTC", now);
assert.equal(j2.at, "2026-09-01T10:00:00.000Z");

let sends = 0;
const result = await svc.deliver("utc-2", async () => {
  sends += 1;
});
assert.equal(result.sent, true);
assert.equal(sends, 1);

console.log("tests/run.js: happy-path regressions passed");
