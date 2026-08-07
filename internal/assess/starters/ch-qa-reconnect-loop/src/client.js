// RealtimeClient: owns the transport lifecycle. Connects, routes inbound
// messages to onNotification, and reconnects with backoff when the server
// drops the connection.
//
// Time is injected (see README > Conventions): scheduler must expose
// set(fn, ms) -> id and clear(id).

import { createConnectionMachine } from "./connection.js";
import { nextDelay } from "./backoff.js";

export function createClient({ transport, onNotification, scheduler }) {
  const machine = createConnectionMachine();
  const sched = scheduler ?? { set: setTimeout, clear: clearTimeout };
  let attempts = 0;
  let connections = 0;
  let pendingRetry = null;

  function handleMessage(message) {
    onNotification(message);
  }

  function handleClose() {
    if (machine.state === "idle") return; // manual disconnect — stay down
    machine.transition("closed");
    attempts += 1;
    pendingRetry = sched.set(connect, nextDelay(attempts));
  }

  function connect() {
    connections += 1;
    const connectionId = connections;
    machine.transition("connecting");
    // Tag each message with the connection that delivered it. A fresh
    // closure per connection keeps the tag accurate.
    transport.on("message", (message) =>
      handleMessage({ ...message, via: connectionId }),
    );
    transport.on("close", handleClose);
    transport.open();
    machine.transition("open");
  }

  function disconnect() {
    machine.transition("idle");
    transport.off("message", handleMessage);
    transport.off("close", handleClose);
  }

  return {
    connect,
    disconnect,
    get state() {
      return machine.state;
    },
    get attempts() {
      return attempts;
    },
  };
}
