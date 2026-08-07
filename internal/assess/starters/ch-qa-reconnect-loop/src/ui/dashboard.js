// Renders the dashboard. DOM layer — connection and notification logic
// live in ../client.js and ../notify.js.

export function renderDashboard(center, transport, client, els) {
  els.status.textContent = client.state;
  els.listeners.textContent = String(transport.listenerCount("message"));

  els.notifications.innerHTML = "";
  for (const note of center.list()) {
    const row = document.createElement("li");
    row.className = "notification";
    row.textContent = note.text;
    els.notifications.appendChild(row);
  }
}
