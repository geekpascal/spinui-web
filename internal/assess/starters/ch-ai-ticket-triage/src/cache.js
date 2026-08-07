// Result cache for triaged tickets. Keyed by ticket id + body content, so
// editing a ticket's body naturally invalidates its entry. triageAll is
// expected to consult this before ever calling the model.

export function cacheKey(ticket) {
  return `${ticket.id}::${ticket.subject}::${ticket.body}`;
}

export function createCache() {
  const map = new Map();
  return {
    get(ticket) {
      return map.get(cacheKey(ticket));
    },
    set(ticket, result) {
      map.set(cacheKey(ticket), result);
    },
    get size() {
      return map.size;
    },
  };
}
