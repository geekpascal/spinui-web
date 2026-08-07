import { handleEmail } from "./handlers/email.js";
import { handleWebhook } from "./handlers/webhook.js";
import { nextDelay } from "./retry.js";

const HANDLERS = {
  email: handleEmail,
  webhook: handleWebhook,
};

export function runOnce(queue) {
  const job = queue.claim();
  if (!job) return { ok: true, idle: true };

  const handler = HANDLERS[job.type];
  if (!handler) {
    queue.fail(job, `unknown type: ${job.type}`);
    return { ok: false, error: "unknown type", job };
  }

  try {
    const result = handler(job.payload);
    queue.complete(job, result);
    return { ok: true, job, result };
  } catch (err) {
    const delay = nextDelay(job.attempts || 0);
    queue.retry(job, delay, String(err.message || err));
    return { ok: false, job, retryIn: delay };
  }
}

export function supportedTypes() {
  return Object.keys(HANDLERS);
}
