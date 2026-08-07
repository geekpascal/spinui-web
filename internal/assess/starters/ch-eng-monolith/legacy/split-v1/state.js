// Abandoned state module. Mutates a global differently than MEGASTATE.
// DO NOT IMPORT.
export const state = { items: [], seq: 0 };
export function reset() {
  state.items = [];
  state.seq = 0;
}
