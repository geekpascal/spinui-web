/**
 * utils.js — Shared utility helpers + inline SVG icon constants
 * Loaded as a classic <script> before app.js so these are globally available.
 *
 * Exports (globals):
 *   escapeHTML, debounce, clamp, formatFileSize, truncate
 *   CHECK_ICON_SVG, ERROR_ICON_SVG, STOP_ICON_SVG, PAUSE_ICON_SVG,
 *   BRIEF_ICON_SVG, BUILD_COMPLETE_ICON_SVG, TEST_PASSED_ICON_SVG, MORPHING_INFINITY_SVG
 *   renderStatusIcon(status), setCopyActionIcon(icon, mode)
 */

"use strict";

// ── Inline SVG icon constants ────────────────────────────────────────────────

const BRIEF_ICON_SVG = `<svg viewBox="0 0 24 24" fill="none" xmlns="http://www.w3.org/2000/svg"><path d="m8.5 17.5-3 2.5v-4.5H2.462A1.46 1.46 0 0 1 1 14.039V2.462A1.46 1.46 0 0 1 2.462 1h16.077A1.46 1.46 0 0 1 20 2.462v4.35M5 5h11M5 9h5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M17 19a4 4 0 1 0 0-8 4 4 0 0 0 0 8m5 3c-.483-.604-1.204-1.11-2.084-1.462A7.9 7.9 0 0 0 17 20a7.9 7.9 0 0 0-2.915.538c-.881.353-1.602.858-2.085 1.462" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;

const BUILD_COMPLETE_ICON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><path fill="none" stroke="currentColor" stroke-width="2" stroke-miterlimit="10" d="m36 34 5 5m22 16-6 6-19-19 6-6zM12 16l6-6L8 4 6 6zm16 10L15 13m43-.5-8 3.75-4-4.125 3.5-8.062C39.5 4.062 37 9 37 14v4L3.5 52l-1.75 6 2.125 2 6.062-1.5L44 25h4c5 0 10-2.5 10-12.5z"/></svg>`;

const STOP_ICON_SVG = `<svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg" aria-hidden="true"><rect x="2" y="2" width="20" height="20" rx="2" fill="currentColor"/></svg>`;

const PAUSE_ICON_SVG = `<svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg" aria-hidden="true"><rect x="6" y="4" width="4" height="16" rx="1" fill="currentColor"/><rect x="14" y="4" width="4" height="16" rx="1" fill="currentColor"/></svg>`;

const CHECK_ICON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 511.999 511.999" xml:space="preserve" fill="currentColor"><path d="M422.931 230.419a8.1 8.1 0 0 0-11.455 0L224.525 417.371c-8.671 8.669-20.196 13.443-32.456 13.443s-23.787-4.775-32.456-13.443L19.555 277.313l64.911-64.911 22.94 22.94a8.1 8.1 0 1 0 11.455-11.454l-28.668-28.667a8.1 8.1 0 0 0-11.455 0L2.372 271.586a8.1 8.1 0 0 0 0 11.454l145.784 145.785c11.73 11.73 27.324 18.189 43.912 18.189 16.585 0 32.18-6.459 43.911-18.188l186.952-186.953a8.097 8.097 0 0 0 0-11.454"/><path d="m509.627 143.722-76.366-76.366a8.1 8.1 0 0 0-11.455 0l-224.508 224.51a7.35 7.35 0 0 1-5.23 2.166 7.35 7.35 0 0 1-5.229-2.165l-45.068-45.068a8.1 8.1 0 0 0-11.455 11.454l45.068 45.068a23.44 23.44 0 0 0 16.684 6.911 23.44 23.44 0 0 0 16.684-6.911L427.535 84.539l64.91 64.91-58.061 58.06a8.1 8.1 0 1 0 11.455 11.454l63.787-63.787a8.1 8.1 0 0 0 .001-11.454"/></svg>`;

const ERROR_ICON_SVG = `<svg class="error-icon-multicolor" xmlns="http://www.w3.org/2000/svg" viewBox="-24 -24 560 560" xml:space="preserve" aria-hidden="true"><path style="fill:#ff6465" d="M256.001 512C397.385 512 512 397.385 512 255.999 512.001 114.615 397.386 0 256.001 0s-256 114.615-256 256.001S114.616 512 256.001 512"/><path style="opacity:.1" d="M68.873 256.001c0-129.706 96.466-236.866 221.564-253.688A258 258 0 0 0 256.001 0c-141.385 0-256 114.615-256 256.001s114.615 256 255.999 256c11.68 0 23.171-.798 34.436-2.313C165.339 492.865 68.873 385.705 68.873 256.001"/><path style="fill:#fff" d="m313.391 256.001 67.398-67.398c4.899-4.899 4.899-12.842 0-17.74l-39.65-39.65c-4.899-4.899-12.842-4.899-17.74 0l-67.398 67.398-67.398-67.398c-4.899-4.899-12.842-4.899-17.74 0l-39.65 39.65c-4.899 4.899-4.899 12.842 0 17.74l67.398 67.398-67.398 67.398c-4.899 4.899-4.899 12.842 0 17.741l39.65 39.65c4.899 4.899 12.842 4.899 17.74 0l67.398-67.398L323.4 380.79c4.899 4.899 12.842 4.899 17.74 0l39.65-39.65c4.899-4.899 4.899-12.842 0-17.741z"/></svg>`;

const TEST_PASSED_ICON_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" xml:space="preserve" fill="currentColor" aria-hidden="true"><path d="M23 24H1v-4.3l7-12V2H6V0h12v2h-2v5.7l7 12zm-11-2h9v-1.7l-3.4-5.9c-2.6-1.5-3.9-.8-5.4-.1s-3.2 1.4-5.7.2l-3.4 5.9V22zm-4.6-9.3c1.6.7 2.6.3 3.9-.3 1.2-.5 2.7-1.2 4.7-.7l-2-3.4V2h-4v6.3z"/><circle cx="14.5" cy="17.5" r="1.5"/><circle cx="9.5" cy="18.5" r="1.5"/></svg>`;

const MORPHING_INFINITY_SVG = `<svg class="morphing-infinity" viewBox="0 0 24 24" width="48" height="48" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" role="status" aria-label="Loading"><path d="M 12 8 C 14.21 8 16 9.79 16 12 C 16 14.21 14.21 16 12 16 C 9.79 16 8 14.21 8 12 C 8 9.79 9.79 8 12 8 Z"><animate attributeName="d" dur="5s" repeatCount="indefinite" calcMode="spline" keyTimes="0;0.25;0.5;0.75;1" keySplines="0.42 0 0.58 1;0.42 0 0.58 1;0.42 0 0.58 1;0.42 0 0.58 1" values="M 12 8 C 14.21 8 16 9.79 16 12 C 16 14.21 14.21 16 12 16 C 9.79 16 8 14.21 8 12 C 8 9.79 9.79 8 12 8 Z;M 12 12 C 14 8.5 19 8.5 19 12 C 19 15.5 14 15.5 12 12 C 10 8.5 5 8.5 5 12 C 5 15.5 10 15.5 12 12 Z;M 12 16 C 14.21 16 16 14.21 16 12 C 16 9.79 14.21 8 12 8 C 9.79 8 8 9.79 8 12 C 8 14.21 9.79 16 12 16 Z;M 12 12 C 14 8.5 19 8.5 19 12 C 19 15.5 14 15.5 12 12 C 10 8.5 5 8.5 5 12 C 5 15.5 10 15.5 12 12 Z;M 12 8 C 14.21 8 16 9.79 16 12 C 16 14.21 14.21 16 12 16 C 9.79 16 8 14.21 8 12 C 8 9.79 9.79 8 12 8 Z" /></path></svg>`;

// ── Icon rendering helpers ───────────────────────────────────────────────────

/**
 * Render a status badge icon (pending/retry → spinner, error → X, else → check).
 * @param {string} status
 * @returns {string} HTML string
 */
function renderStatusIcon(status) {
  if (status === "pending" || status === "retry") return `<span class="codicon codicon-loading"></span>`;
  if (status === "error") return `<span class="error-icon">${ERROR_ICON_SVG}</span>`;
  return `<span class="check-icon">${CHECK_ICON_SVG}</span>`;
}

/**
 * Toggle a copy-action button between its copy and check states.
 * @param {Element|null} icon
 * @param {"check"|"copy"} mode
 */
function setCopyActionIcon(icon, mode) {
  if (!icon) return;
  if (mode === "check") {
    icon.className = "copy-action-icon check-icon";
    icon.innerHTML = CHECK_ICON_SVG;
    return;
  }
  icon.className = "codicon codicon-copy copy-action-icon";
  icon.innerHTML = "";
}

/**
 * Escape a string for safe insertion into HTML.
 * @param {*} value
 * @returns {string}
 */
function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

/**
 * Debounce a function — returns a version that delays invocation until
 * `wait` ms have passed since the last call.
 * @param {Function} fn
 * @param {number} wait
 * @returns {Function}
 */
function debounce(fn, wait) {
  let timer;
  return function (...args) {
    clearTimeout(timer);
    timer = setTimeout(() => fn.apply(this, args), wait);
  };
}

/**
 * Clamp a number between min and max.
 * @param {number} value
 * @param {number} min
 * @param {number} max
 * @returns {number}
 */
function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

/**
 * Format a byte size into a human-readable string (e.g., "1.2 KB").
 * @param {number} bytes
 * @returns {string}
 */
function formatFileSize(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * Truncate a string to `max` chars, appending ellipsis if needed.
 * @param {string} str
 * @param {number} max
 * @returns {string}
 */
function truncate(str, max) {
  return str.length <= max ? str : str.slice(0, max - 1) + "…";
}
