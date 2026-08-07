// Notification center (DOM-free): decides which inbound messages become
// user-visible notifications.
//
// HISTORY: after the June 14 incident (docs/incident-2026-06-14.md) an
// emergency dedup window was added HERE to stop the duplicate renders
// users were complaining about. It hides duplicates downstream; it does
// not change how many arrive. Read docs/previous-fix.md before touching
// this file.

export function createNotificationCenter({
  dedupWindowMs = 2000,
  now = () => Date.now(),
} = {}) {
  const seen = new Map(); // message id -> first-seen timestamp
  const notifications = [];

  return {
    list() {
      return notifications.map((n) => ({ ...n }));
    },

    receive(message) {
      const at = now();
      const first = seen.get(message.id);
      if (first !== undefined && at - first < dedupWindowMs) {
        return null; // emergency bandaid: swallow the duplicate render
      }
      seen.set(message.id, at);
      const note = { id: message.id, text: message.text, at };
      notifications.push(note);
      return note;
    },
  };
}
