// OBSOLETE. Redis-shaped queue from the v1 worker. Not imported by the live path.

export function createOldQueue() {
  const items = [];
  return {
    push(job) {
      items.push(job);
    },
    pop() {
      return items.shift();
    },
    size() {
      return items.length;
    },
  };
}
