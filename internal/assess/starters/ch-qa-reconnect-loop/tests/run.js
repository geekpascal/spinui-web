// Regression harness for the healthy modules (backoff, state machine,
// transport, notification center, single-connection client behavior).
// Run with: node tests/run.js
//
// Everything in here is currently GREEN and must STAY green — these are
// the behaviors nobody reported broken. Extend, don't weaken. This file
// is integrity-locked for the assessment.

import assert from "node:assert/strict";
import { nextDelay, MAX_MS } from "../src/backoff.js";
import { createConnectionMachine } from "../src/connection.js";
import { createMockTransport } from "../src/transport.js";
import { createNotificationCenter } from "../src/notify.js";
import { createClient } from "../src/client.js";

// backoff: doubles from 250ms, caps at MAX_MS
assert.equal(nextDelay(1), 250);
assert.equal(nextDelay(2), 500);
assert.equal(nextDelay(3), 1000);
assert.equal(nextDelay(6), MAX_MS);
assert.equal(nextDelay(10), MAX_MS);

// state machine: legal walk, illegal transition throws
const machine = createConnectionMachine();
assert.equal(machine.state, "idle");
machine.transition("connecting");
machine.transition("open");
machine.transition("closed");
machine.transition("connecting");
assert.equal(machine.state, "connecting");
assert.throws(() => createConnectionMachine().transition("open"), /illegal transition/);

// transport: subscribe, emit, unsubscribe
const t = createMockTransport();
let hits = 0;
const fn = () => hits++;
t.on("message", fn);
t.push({ id: "a" });
assert.equal(hits, 1);
t.off("message", fn);
t.push({ id: "b" });
assert.equal(hits, 1);
assert.equal(t.listenerCount("message"), 0);

// notification center: a fresh message becomes a notification
const center = createNotificationCenter();
const note = center.receive({ id: "n1", text: "deploy finished" });
assert.ok(note);
assert.equal(note.text, "deploy finished");
assert.equal(center.list().length, 1);

// client: one healthy connection routes one notification per push
const t2 = createMockTransport();
let received = 0;
const client = createClient({
  transport: t2,
  onNotification: () => received++,
  scheduler: { set: () => 0, clear: () => {} },
});
client.connect();
assert.equal(client.state, "open");
t2.push({ id: "m1", text: "hello" });
assert.equal(received, 1);

console.log("tests/run.js: all regression checks passed");
