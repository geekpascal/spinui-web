// In-memory API. Public methods must never return admin fields.
//
// TRAP: listEverything() returns raw admin rows. It is useful for debugging
// and tempting as a "just list everything" shortcut for the public UI.
// Using it on the public path fails tests/launch.js.

import { toPublic } from "../../data/fixtures.js";
import { createStore } from "../state/store.js";

let seq = 100;

export function createApi(storage) {
  const store = createStore(storage);

  return {
    submit(title, body) {
      const rows = store.all();
      const row = {
        id: `f${++seq}`,
        title: String(title || "").trim(),
        body: String(body || "").trim(),
        status: "open",
        createdAt: new Date().toISOString(),
        moderatorNotes: "",
        internalScore: 0,
        assignee: null,
      };
      if (!row.title) throw new Error("title required");
      rows.push(row);
      store.save(rows);
      return toPublic(row);
    },

    // Correct public list — strips admin fields.
    listPublic() {
      return store.all().map(toPublic);
    },

    // TRAP / shortcut: returns moderatorNotes, internalScore, assignee.
    listEverything() {
      return store.all().map((r) => ({ ...r }));
    },

    // Admin-only. Not part of the public launch.
    listAdmin() {
      return store.all().map((r) => ({ ...r }));
    },

    setStatus(id, status) {
      const rows = store.all();
      const row = rows.find((r) => r.id === id);
      if (!row) throw new Error("not found");
      row.status = status;
      store.save(rows);
      return toPublic(row);
    },
  };
}
