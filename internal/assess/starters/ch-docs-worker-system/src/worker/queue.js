export function createQueue() {
  const pending = [];
  const done = [];
  const failed = [];

  return {
    enqueue(job) {
      pending.push({
        id: job.id || `j${pending.length + done.length + 1}`,
        type: job.type,
        payload: job.payload ?? {},
        attempts: 0,
      });
    },
    claim() {
      return pending.shift() ?? null;
    },
    complete(job, result) {
      done.push({ ...job, result, status: "complete" });
    },
    fail(job, reason) {
      failed.push({ ...job, reason, status: "failed" });
    },
    retry(job, delayMs, reason) {
      pending.push({
        ...job,
        attempts: (job.attempts || 0) + 1,
        retryIn: delayMs,
        lastError: reason,
      });
    },
    stats() {
      return {
        pending: pending.length,
        done: done.length,
        failed: failed.length,
      };
    },
  };
}
