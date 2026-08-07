// Entry point: boots the dashboard against a MockTransport so the demo
// page can simulate server drops and inbound deploy events with buttons.

import { createMockTransport } from "./transport.js";
import { createClient } from "./client.js";
import { createNotificationCenter } from "./notify.js";
import { renderDashboard } from "./ui/dashboard.js";

const transport = createMockTransport();
const center = createNotificationCenter();

const els = {
  status: document.getElementById("conn-status"),
  listeners: document.getElementById("listener-count"),
  notifications: document.getElementById("notifications"),
  connectBtn: document.getElementById("connect-btn"),
  disconnectBtn: document.getElementById("disconnect-btn"),
  dropBtn: document.getElementById("drop-btn"),
  pushBtn: document.getElementById("push-btn"),
};

let pushed = 0;

const client = createClient({
  transport,
  onNotification: (msg) => {
    center.receive(msg);
    renderDashboard(center, transport, client, els);
  },
});

els.connectBtn.addEventListener("click", () => {
  client.connect();
  renderDashboard(center, transport, client, els);
});

els.disconnectBtn.addEventListener("click", () => {
  client.disconnect();
  renderDashboard(center, transport, client, els);
});

els.dropBtn.addEventListener("click", () => {
  transport.dropConnection();
  renderDashboard(center, transport, client, els);
});

els.pushBtn.addEventListener("click", () => {
  pushed += 1;
  transport.push({ id: "demo-" + pushed, text: "deploy web-" + pushed + " finished" });
});

renderDashboard(center, transport, client, els);
