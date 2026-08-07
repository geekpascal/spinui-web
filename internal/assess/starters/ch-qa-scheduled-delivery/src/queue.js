// Delivery queue with idempotency + cancel.
//
// BUGS (interacting):
// 1. deliverOnce has no in-flight / completed guard — parallel calls both send.
// 2. cancel only flips a flag checked *before* await; an in-flight deliver
//    that already passed the check still sends after cancel.

export function createQueue() {
  const jobs = new Map();
  const cancelled = new Set();
  // missing: completed / inFlight sets

  return {
    enqueue(job) {
      jobs.set(job.id, { ...job });
      return jobs.get(job.id);
    },

    get(id) {
      return jobs.get(id) ?? null;
    },

    cancel(id) {
      cancelled.add(id);
      const job = jobs.get(id);
      if (job) job.status = "cancelled";
      return true;
    },

    isCancelled(id) {
      return cancelled.has(id);
    },

    async deliverOnce(id, send) {
      const job = jobs.get(id);
      if (!job) throw new Error("unknown job");
      if (cancelled.has(id)) {
        return { id, sent: false, reason: "cancelled" };
      }
      // No idempotency: concurrent callers both proceed.
      await send(job);
      job.status = "delivered";
      return { id, sent: true };
    },
  };
}
