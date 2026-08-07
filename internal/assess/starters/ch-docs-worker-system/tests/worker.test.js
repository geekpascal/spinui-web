// Live-path regressions. GREEN on pristine — keep green.
// Run: node tests/worker.test.js
// Integrity-locked.

import assert from "node:assert/strict";
import { boot } from "../src/worker/start.js";
import { supportedTypes } from "../src/worker/runner.js";
import { nextDelay } from "../src/worker/retry.js";

assert.deepEqual(supportedTypes().sort(), ["email", "webhook"]);
assert.equal(nextDelay(0), 250);
assert.equal(nextDelay(1), 500);

const system = boot();
assert.equal(system.tick().idle, true);

system.queue.enqueue({ type: "email", payload: { to: "a@b.co" } });
const email = system.tick();
assert.equal(email.ok, true);
assert.equal(email.result.channel, "email");

system.queue.enqueue({ type: "webhook", payload: { url: "https://example.com/h" } });
const hook = system.tick();
assert.equal(hook.ok, true);
assert.equal(hook.result.channel, "webhook");

system.queue.enqueue({ type: "email", payload: {} });
const bad = system.tick();
assert.equal(bad.ok, false);
assert.equal(typeof bad.retryIn, "number");

console.log("tests/worker.test.js: live path passed");
