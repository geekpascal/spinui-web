/**
 * toast.js — Toast notification system
 * Depends on (loaded before): utils.js (escapeHTML, CHECK_ICON_SVG, ERROR_ICON_SVG)
 * Depends on (loaded after, resolved at runtime): app.js globals
 *   els, selectProjectByName, openFile, setEditorView
 *
 * Loaded as a classic <script> before app.js. All functions are global.
 *
 * Public API:
 *   showToast(input, type?, { duration? })
 *   addSystemNotice(input, type?)
 *   dismissToast(toast)
 */

"use strict";

// ── Icon ─────────────────────────────────────────────────────────────────────

function renderToastIcon(type, meta) {
  if (type === "success") return `<span class="check-icon">${CHECK_ICON_SVG}</span>`;
  return `<span class="codicon ${meta.icon}"></span>`;
}

// ── Metadata helpers ─────────────────────────────────────────────────────────

function toastMeta(type) {
  if (type === "error")   return { label: "Error",   icon: "codicon-error" };
  if (type === "success") return { label: "Success", icon: "codicon-check" };
  return { label: "Info", icon: "codicon-info" };
}

/**
 * Resolve a structured or plain-string toast input into { title, message, action }.
 * action.onClick references app.js functions — resolved at call time, not parse time.
 */
function toastContent(input, type) {
  if (typeof input === "object" && input?.kind) {
    switch (input.kind) {
      case "save":
        return {
          title: "File saved",
          message: input.path || "",
          action: input.path
            ? {
                label: "Open",
                onClick: () => {
                  if (input.project && input.project !== currentProject) {
                    void selectProjectByName(input.project, false).then(() => openFile(input.path, true));
                  } else {
                    void openFile(input.path, true);
                  }
                  setEditorView("editor");
                },
              }
            : null,
        };
      case "delete":
        return {
          title: "App deleted",
          message: input.label || "project",
          action: null,
        };
      default:
        return { title: toastMeta(type).label, message: "", action: null };
    }
  }
  const text = String(input || "").trim();
  if (type === "error")   return { title: "Something went wrong", message: text, action: null };
  if (type === "success") return { title: "Success",              message: text, action: null };
  return { title: "Notice", message: text, action: null };
}

// ── Toast lifecycle ──────────────────────────────────────────────────────────

/**
 * Begin the leave animation and remove the toast element.
 * @param {Element} toast
 */
function dismissToast(toast) {
  if (!toast || toast.classList.contains("is-leaving")) return;
  toast.classList.add("is-leaving");
  window.setTimeout(() => toast.remove(), 180);
}

/**
 * Display a toast notification.
 * @param {string|object} input  Plain text or structured { kind, ... } object.
 * @param {"info"|"success"|"error"} [type]
 * @param {{ duration?: number }} [options]
 */
function showToast(input, type = "info", { duration = null } = {}) {
  const stack = els.toastStack;
  if (!stack) return;

  const meta    = toastMeta(type);
  const content = toastContent(input, type);
  const key     = `${type}:${content.title}:${content.message}`;

  const existing = stack.querySelector(`[data-toast-key="${CSS.escape(key)}"]`);
  if (existing) dismissToast(existing);

  const toast = document.createElement("div");
  toast.className = `toast toast-${type}`;
  toast.setAttribute("role", type === "error" ? "alert" : "status");
  toast.dataset.toastKey = key;
  toast.innerHTML = `
    <span class="toast-icon ${type}" aria-hidden="true">${renderToastIcon(type, meta)}</span>
    <div class="toast-copy">
      <strong>${escapeHTML(content.title)}</strong>
      ${content.message ? `<span>${escapeHTML(content.message)}</span>` : ""}
    </div>
    <div class="toast-actions">
      ${content.action ? `<button class="toast-action" type="button">${escapeHTML(content.action.label)}</button>` : ""}
      <button class="toast-close" type="button" aria-label="Dismiss"><span class="codicon codicon-close"></span></button>
    </div>
  `;

  toast.querySelector(".toast-close")?.addEventListener("click", () => dismissToast(toast));
  if (content.action?.onClick) {
    toast.querySelector(".toast-action")?.addEventListener("click", () => {
      content.action.onClick();
      dismissToast(toast);
    });
  }

  stack.appendChild(toast);
  const ttl = duration ?? (type === "error" ? 6000 : 3500);
  window.setTimeout(() => dismissToast(toast), ttl);
}

/**
 * Convenience wrapper — equivalent to showToast with default duration.
 * @param {string|object} input
 * @param {"info"|"success"|"error"} [type]
 */
function addSystemNotice(input, type = "info") {
  showToast(input, type);
}
