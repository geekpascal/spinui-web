// The add-card form.

import { on } from "../utils/dom.js";

export function wireComposer(form, { onCreate }) {
  on(form, "submit", (event) => {
    event.preventDefault();
    const data = new FormData(form);
    onCreate({
      title: data.get("title"),
      description: data.get("description"),
    });
    form.reset();
  });
}
