export function createClock(start = 0) {
  let now = start;
  return {
    now() {
      return now;
    },
    advance(ms) {
      now += ms;
      return now;
    },
  };
}
