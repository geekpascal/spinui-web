import { createStore } from "./store.js";
import { mountWaitlist } from "./ui/waitlist.js";

const storage =
  typeof localStorage !== "undefined"
    ? localStorage
    : {
        getItem: () => null,
        setItem: () => {},
        removeItem: () => {},
      };

const store = createStore(storage);
const root = document.getElementById("app");
if (root) mountWaitlist(root, store);
