// MockTransport: a scriptable, fully synchronous stand-in for the browser
// WebSocket. The demo page drives it with buttons; the harnesses drive it
// directly. listenerCount exists for diagnostics — growth across reconnects
// is the leak signal from docs/incident-2026-06-14.md.

export function createMockTransport() {
  const listeners = new Map(); // event -> Set<fn>
  let opens = 0;

  function subs(event) {
    if (!listeners.has(event)) listeners.set(event, new Set());
    return listeners.get(event);
  }

  function emit(event, payload) {
    for (const fn of [...subs(event)]) fn(payload);
  }

  return {
    on(event, fn) {
      subs(event).add(fn);
    },
    off(event, fn) {
      subs(event).delete(fn);
    },
    listenerCount(event) {
      return subs(event).size;
    },
    openCalls() {
      return opens;
    },

    // Client-side call: open the socket. Emits "open" synchronously.
    open() {
      opens += 1;
      emit("open");
    },

    // Server-side events the tests/demo trigger:
    dropConnection(code = 1006) {
      emit("close", { code });
    },
    push(payload) {
      emit("message", payload);
    },
  };
}
