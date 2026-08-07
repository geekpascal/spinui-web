import { validateEmail } from "../validation.js";

/**
 * Mount the Orbit waitlist into `root`.
 * TODO(CEO-ORBIT): after a valid signup, replace the form with a
 * post-signup celebration state and refresh the live count.
 */
export function mountWaitlist(root, store) {
  root.innerHTML = "";

  const shell = document.createElement("section");
  shell.className = "hero";
  shell.innerHTML = `
    <p class="brand">Orbit</p>
    <h1>Your week, planned.</h1>
    <p class="sub">A calendar that builds your week for you. Join the waitlist before we open seats.</p>
    <p class="count"><span id="signup-count">${store.count()}</span> people already in</p>
    <form id="waitlist-form" class="form" novalidate>
      <label class="sr-only" for="email">Email</label>
      <input id="email" name="email" type="email" placeholder="you@company.com" autocomplete="email" required>
      <button type="submit">Join the waitlist</button>
      <p id="form-error" class="error" hidden></p>
    </form>
  `;
  root.appendChild(shell);

  const form = shell.querySelector("#waitlist-form");
  const input = shell.querySelector("#email");
  const err = shell.querySelector("#form-error");
  const countEl = shell.querySelector("#signup-count");

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    err.hidden = true;
    let result;
    try {
      result = validateEmail(input.value);
    } catch (ex) {
      err.textContent = String(ex.message || ex);
      err.hidden = false;
      return;
    }
    if (!result.ok) {
      err.textContent = result.error || "Invalid email";
      err.hidden = false;
      return;
    }
    let added;
    try {
      added = store.add(result.email);
    } catch (ex) {
      err.textContent = String(ex.message || ex);
      err.hidden = false;
      return;
    }
    if (!added.ok) {
      err.textContent = added.error || "Could not save";
      err.hidden = false;
      return;
    }
    countEl.textContent = String(store.count());
    // TODO(CEO-ORBIT): replace the form with a post-signup celebration state
    input.value = "";
  });
}
