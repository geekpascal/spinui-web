// Reconnect backoff schedule (pure). Attempts are 1-indexed:
// 250ms, 500ms, 1s, 2s, 4s, then capped at 8s.

export const BASE_MS = 250;
export const MAX_MS = 8000;

export function nextDelay(attempt) {
  const exp = BASE_MS * 2 ** Math.max(0, attempt - 1);
  return Math.min(exp, MAX_MS);
}
