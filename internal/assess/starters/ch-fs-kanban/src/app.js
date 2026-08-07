// Entry point: wires the store to the UI and re-renders on every change.

import { localStore } from "./store.js";
import { renderBoard } from "./ui/board.js";
import { wireComposer } from "./ui/composer.js";

const store = localStore();
const boardEl = document.querySelector("#board");
const composerEl = document.querySelector("#composer");

function refresh() {
  renderBoard(boardEl, store.list(), {
    onMove: (id, columnId) => {
      store.move(id, columnId);
      refresh();
    },
    onEdit: (id, patch) => {
      store.update(id, patch);
      refresh();
    },
    onDelete: (id) => {
      store.remove(id);
      refresh();
    },
  });
}

wireComposer(composerEl, {
  onCreate: (input) => {
    store.add(input);
    refresh();
  },
});

refresh();
