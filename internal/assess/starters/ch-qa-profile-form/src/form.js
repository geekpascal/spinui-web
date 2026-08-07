// DOM wiring for the profile settings form. This is the only layer that
// may touch `document` — validation and record logic live in
// src/validation.js and src/model.js and stay DOM-free.

import { validateProfile } from "./validation.js";
import { createProfile, applyPatch } from "./model.js";

const form = document.getElementById("profile-form");
const errorsEl = document.getElementById("form-errors");
const statusEl = document.getElementById("save-status");

// Fake "server" state: what the profile looked like when the page loaded.
const stored = createProfile({
  id: 42,
  name: "Ada Lovelace",
  email: "ada@example.com",
  role: "admin",
  updatedAt: 1754000000,
});

form.elements.name.value = stored.name;
form.elements.email.value = stored.email;

form.addEventListener("submit", (event) => {
  event.preventDefault();
  const patch = {
    name: form.elements.name.value,
    email: form.elements.email.value,
  };

  const result = validateProfile(patch);
  if (!result.ok) {
    errorsEl.textContent = Object.values(result.errors).join(" ");
    statusEl.textContent = "";
    return;
  }

  const saved = applyPatch(stored, patch);
  errorsEl.textContent = "";
  statusEl.textContent = "Saved. " + JSON.stringify(saved);
});
