// FIFO queue for the streaming worker. Finished and unit-tested — the
// worker is the partial part.

export function createQueue(items = []) {
  const buf = [...items];
  return {
    push(item) {
      buf.push(item);
    },
    shift() {
      return buf.shift();
    },
    peek() {
      return buf[0];
    },
    get size() {
      return buf.length;
    },
    drain() {
      return buf.splice(0, buf.length);
    },
  };
}
