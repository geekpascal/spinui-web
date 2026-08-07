import { CASES, NOW } from "./data/fixtures.js";
import { schedule } from "./src/scheduler.js";
import { notify } from "./src/notifications.js";

for (const c of CASES) {
  try {
    const job = schedule(c.id, c.localIso, c.zone, NOW);
    console.log(c.id, job.at, "expected", c.expectedAt, job.at === c.expectedAt ? "OK" : "MISS");
    console.log("  notify:", notify(job).subject);
  } catch (err) {
    console.error(c.id, err.message);
  }
}
