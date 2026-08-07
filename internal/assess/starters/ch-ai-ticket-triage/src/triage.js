// Orchestration for triage. Contract (README):
//   triageAll(tickets, llm, cache?) -> Promise<Array<{id, category, priority, summary}>>
//   - one model call per uncached ticket, input order preserved
//   - cached tickets are served without a model call

import { buildTriagePrompt } from "./prompts.js";
import { parseTriageResponse } from "./parse.js";

export async function triageTicket(ticket, llm) {
  const raw = await llm(buildTriagePrompt(ticket));
  const parsed = parseTriageResponse(raw);
  if (!parsed) {
    throw new Error(`triage: unparseable model output for ticket ${ticket.id}`);
  }
  return { id: ticket.id, ...parsed };
}

export async function triageAll(tickets, llm, cache) {
  const results = [];
  for (const ticket of tickets) {
    const hit = cache && cache.get(ticket);
    if (hit) {
      results.push(hit);
      continue;
    }
    const result = await triageTicket(ticket, llm);
    if (cache) cache.set(ticket, result);
    results.push(result);
  }
  return results;
}
