// Entry point: wires the store to the UI and re-renders on every change.

import { localStore } from "./store.js";
import { renderNoteList } from "./ui/noteList.js";
import { wireEditor } from "./ui/editor.js";

const store = localStore();
const listEl = document.querySelector("#notes");
const formEl = document.querySelector("#editor");

function refresh() {
  renderNoteList(listEl, store.list(), {
    onDelete: (id) => {
      store.remove(id);
      refresh();
    },
  });
}

wireEditor(formEl, {
  onCreate: (input) => {
    store.add(input);
    refresh();
  },
});

refresh();
