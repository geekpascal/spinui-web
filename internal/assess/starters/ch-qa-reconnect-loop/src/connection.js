// Connection state machine (DOM-free).
//
//   idle ──▶ connecting ──▶ open ──▶ closed ──▶ connecting ──▶ ...
//             │            │          │
//             └──▶ closed  └──▶ idle  └──▶ idle (manual disconnect)
//
// Illegal transitions throw — the machine exists to make lifecycle bugs
// loud instead of silent.

const LEGAL = {
  idle: ["connecting"],
  connecting: ["open", "closed", "idle"],
  open: ["closed", "idle"],
  closed: ["connecting", "idle"],
};

export function createConnectionMachine(initial = "idle") {
  let state = initial;
  return {
    get state() {
      return state;
    },
    can(next) {
      return (LEGAL[state] ?? []).includes(next);
    },
    transition(next) {
      if (!this.can(next)) {
        throw new Error("illegal transition: " + state + " -> " + next);
      }
      state = next;
      return state;
    },
  };
}
