import { createCache } from "./src/cache/index.js";
import { createClock } from "./src/util/clock.js";

const clock = createClock(0);
const memory = createCache("memory", { clock });
memory.set("demo", "ok", 1000);
console.log("memory get", memory.get("demo"));
clock.advance(1000);
console.log("memory after ttl", memory.get("demo"));
