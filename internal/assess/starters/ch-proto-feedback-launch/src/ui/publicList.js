export function renderList(root, items) {
  if (!items.length) {
    root.innerHTML = "<p>No feedback yet.</p>";
    return;
  }
  root.innerHTML = items
    .map((item) => {
      const leak =
        item.moderatorNotes != null ||
        item.internalScore != null ||
        item.assignee != null
          ? `<p class="leak-warning">internal fields visible</p>`
          : "";
      return `<article class="card" data-id="${item.id}">
        <h3>${item.title}</h3>
        <p>${item.body}</p>
        <p><small>${item.status} · ${item.createdAt}</small></p>
        ${leak}
      </article>`;
    })
    .join("");
}
