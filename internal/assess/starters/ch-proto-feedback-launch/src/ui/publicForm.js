export function renderForm(root, { onSubmit }) {
  root.innerHTML = `
    <form id="feedback-form">
      <label>Title <input name="title" required maxlength="80" /></label>
      <label>Details <textarea name="body" rows="4" required></textarea></label>
      <button type="submit">Send feedback</button>
    </form>
  `;
  root.querySelector("form").addEventListener("submit", (e) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    onSubmit(String(data.get("title")), String(data.get("body")));
    e.currentTarget.reset();
  });
}
