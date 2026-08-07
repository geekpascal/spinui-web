// Orchestrates schedule -> enqueue -> deliverOnce -> notify.

import { schedule } from "./scheduler.js";
import { createQueue } from "./queue.js";
import { notify } from "./notifications.js";

export function createDeliveryService() {
  const queue = createQueue();

  return {
    schedule(id, localIso, zone, now) {
      const job = schedule(id, localIso, zone, now);
      queue.enqueue(job);
      return job;
    },

    cancel(id) {
      return queue.cancel(id);
    },

    async deliver(id, send = async () => {}) {
      const result = await queue.deliverOnce(id, send);
      if (result.sent) {
        const job = queue.get(id);
        notify(job);
      }
      return result;
    },

    get(id) {
      return queue.get(id);
    },

    queue,
  };
}
