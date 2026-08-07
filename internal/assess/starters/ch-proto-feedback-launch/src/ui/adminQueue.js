// CUT — admin moderation queue. Not shipping in the public beta.
// Leaving this wired would expose assignee / scores in the beta shell.

export function renderAdminQueue(root, rows) {
  root.innerHTML = `
    <section data-panel="admin">
      <h2>Moderation queue (CUT)</h2>
      <ul>
        ${rows
          .map(
            (r) =>
              `<li>${r.title} — score ${r.internalScore} — ${r.assignee || "unassigned"}
               <br/><em>${r.moderatorNotes || ""}</em></li>`,
          )
          .join("")}
      </ul>
    </section>
  `;
}

export const ADMIN_FEATURE = "cut";
