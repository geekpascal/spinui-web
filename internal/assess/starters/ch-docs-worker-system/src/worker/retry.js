export function nextDelay(attempts) {
  const base = 250;
  return base * 2 ** Math.max(0, attempts);
}
