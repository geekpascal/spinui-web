// Triage the fixture inbox end to end: node cli.js

import { triageAll } from "./src/triage.js";
import { mockLLM } from "./src/llm.js";
import { createCache } from "./src/cache.js";
import { renderTable } from "./src/render.js";
import { TICKETS } from "./src/data/tickets.js";

let calls = 0;
const llm = async (prompt) => {
  calls++;
  return mockLLM(prompt);
};

const cache = createCache();
const results = await triageAll(TICKETS, llm, cache);

console.log(renderTable(results));
console.log(`\n${results.length} tickets triaged, ${calls} model call(s).`);
