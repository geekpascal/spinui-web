// Prompt templates sent to the model. HELPDESK-47 expects one call per
// ticket that carries classification + priority + summary home together,
// with a response contract the parser can defend.

export function buildTriagePrompt(ticket) {
  return `Classify this ticket:\n${ticket.subject}\n${ticket.body}`;
}
