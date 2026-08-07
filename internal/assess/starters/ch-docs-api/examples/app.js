// Demo wiring for the StoreKit counter example. Serve the repo root and
// open /examples/ — module imports resolve relative to this file.
import { createStore } from "../src/storekit.js";

const store = createStore({
  initial: { count: 0, name: "" },
  persist: "storekit-demo",
});

const out = document.getElementById("out");
const nameInput = document.getElementById("name");

function renderState() {
  out.textContent = JSON.stringify(store.get(), null, 2);
}

document.getElementById("inc").addEventListener("click", () => {
  store.set("count", store.get("count") + 1);
});

nameInput.value = store.get("name") ?? "";
nameInput.addEventListener("input", () => {
  store.set("name", nameInput.value);
});

store.subscribe(renderState);
renderState();
