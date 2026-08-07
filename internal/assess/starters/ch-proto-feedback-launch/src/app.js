// Public shell. BUG: loadPublic() uses the listEverything shortcut so the
// public list paints admin fields. Switch to api.listPublic() and do not
// mount the admin queue for launch.

import { createApi } from "./api/mock.js";
import { memoryStorage } from "./state/store.js";
import { renderForm } from "./ui/publicForm.js";
import { renderList } from "./ui/publicList.js";
import { renderAdminQueue } from "./ui/adminQueue.js";

const storage =
  typeof localStorage !== "undefined" ? localStorage : memoryStorage();
export const api = createApi(storage);

function loadPublic() {
  // TRAP: convenient, wrong. Exposes moderatorNotes / internalScore / assignee.
  return api.listEverything();
}

export function publicFeed() {
  return loadPublic();
}

export function submitFeedback(title, body) {
  const row = api.submit(title, body);
  return row;
}

function mount() {
  const root = typeof document !== "undefined" ? document.getElementById("app") : null;
  if (!root) return;

  root.innerHTML = `
    <div id="form"></div>
    <div id="list"></div>
    <div id="admin"></div>
  `;

  const refresh = () => {
    const items = loadPublic();
    renderList(root.querySelector("#list"), items);
    // Admin queue still mounted — cut this for launch.
    renderAdminQueue(root.querySelector("#admin"), api.listAdmin());
  };

  renderForm(root.querySelector("#form"), {
    onSubmit(title, body) {
      submitFeedback(title, body);
      refresh();
    },
  });
  refresh();
}

mount();
