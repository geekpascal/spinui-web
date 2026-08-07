// Reconnect soak harness for incident 2026-06-14
// (docs/incident-2026-06-14.md, docs/logs-excerpt.txt).
//
// This file is RED until the leak is fixed AT THE SOURCE. It measures the
// transport layer on purpose: deduplicating notifications downstream
// (src/notify.js) cannot make any assertion in this file pass.
//
// Run with: node tests/soak.js
//
// Contract:
//   - 50 reconnects must not change the number of "message" listeners
//   - one pushed message produces exactly one notification
//   - a retry scheduled before a manual disconnect must not fire after it
//   - reconnects keep using the backoff schedule (250ms, 500ms, ...)
//
// Extend, don't weaken. This file is integrity-locked for the assessment.

import assert from "node:assert/strict";
import { createMockTransport } from "../src/transport.js";
import { createClient } from "../src/client.js";

function manualScheduler() {
  let nextId = 0;
  const pending = new Map();
  return {
    set(fn, ms) {
      const id = ++nextId;
      pending.set(id, { fn, ms });
      return id;
    },
    clear(id) {
      pending.delete(id);
    },
    pendingCount() {
      return pending.size;
    },
    delays() {
      return [...pending.values()].map((p) => p.ms);
    },
    runAll() {
      const fns = [...pending.values()].map((p) => p.fn);
      pending.clear();
      for (const fn of fns) fn();
    },
  };
}

// --- the leak: subscriptions must not accumulate across reconnects ------
const transport = createMockTransport();
const sched = manualScheduler();
let received = 0;
const client = createClient({
  transport,
  scheduler: sched,
  onNotification: () => received++,
});

client.connect();
assert.equal(transport.listenerCount("message"), 1);
assert.deepEqual(sched.delays(), []);

for (let i = 0; i < 50; i++) {
  transport.dropConnection();
  sched.runAll(); // fire the scheduled reconnect
}

assert.equal(
  transport.listenerCount("message"),
  1,
  "50 reconnects must leave exactly one message listener",
);

const before = received;
transport.push({ id: "n1", text: "deploy web-42 finished" });
assert.equal(received - before, 1, "one push must produce one notification");

// --- backoff is still respected between attempts ------------------------
const t2 = createMockTransport();
const s2 = manualScheduler();
createClient({ transport: t2, scheduler: s2, onNotification: () => {} }).connect();
t2.dropConnection();
assert.deepEqual(s2.delays(), [250]);
s2.runAll();
t2.dropConnection();
assert.deepEqual(s2.delays(), [500]);

// --- ghost retry: disconnect must cancel a pending reconnect ------------
const t3 = createMockTransport();
const s3 = manualScheduler();
const c3 = createClient({ transport: t3, scheduler: s3, onNotification: () => {} });
c3.connect();
t3.dropConnection();
assert.equal(s3.pendingCount(), 1);
c3.disconnect();
s3.runAll();
assert.equal(t3.openCalls(), 1, "no reconnect may fire after a manual disconnect");

console.log("tests/soak.js: reconnect leak fixed at the source");
