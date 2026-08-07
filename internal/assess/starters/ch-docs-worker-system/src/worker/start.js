import { createQueue } from "./queue.js";
import { runOnce } from "./runner.js";

export function boot(options = {}) {
  const queue = options.queue ?? createQueue();
  return {
    queue,
    tick() {
      return runOnce(queue);
    },
  };
}

const isMain =
  typeof process !== "undefined" &&
  process.argv[1] &&
  process.argv[1].replace(/\\/g, "/").endsWith("src/worker/start.js");

if (isMain) {
  const system = boot();
  system.queue.enqueue({ type: "email", payload: { to: "ops@example.com" } });
  const result = system.tick();
  console.log(JSON.stringify(result));
}
