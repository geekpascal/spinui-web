// OBSOLETE. Previous runner with a "priority lane". Convincing, unused.

import { createOldQueue } from "./oldQueue.js";
import { processBatch } from "./batchProcessor.js";

export function startLegacyRunner() {
  const queue = createOldQueue();
  return {
    queue,
    flush() {
      const jobs = [];
      while (queue.size()) jobs.push(queue.pop());
      return processBatch(jobs);
    },
  };
}
