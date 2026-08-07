// The create-note form.

import { on } from "../utils/dom.js";

export function wireEditor(form, { onCreate }) {
  on(form, "submit", (event) => {
    event.preventDefault();
    const data = new FormData(form);
    onCreate({
      title: data.get("title"),
      body: data.get("body"),
    });
    form.reset();
  });
}
