/**
 * theme.js — Studio is dark-only (Cursor-like charcoal theme).
 * Loaded as a classic <script> before app.js so these are globally available.
 */

"use strict";

function getTheme() {
  return "dark";
}

function applyTheme() {
  document.documentElement.setAttribute("data-theme", "dark");
  try {
    localStorage.setItem(storage.theme, "dark");
  } catch {
    /* ignore */
  }

  const hljsLink = document.getElementById("hljsTheme");
  if (hljsLink && typeof HLJS_THEMES !== "undefined") {
    hljsLink.href = HLJS_THEMES.dark;
  }

  if (els.codeEditor && !els.editorArea?.classList.contains("hidden")) {
    updateSyntaxHighlight();
  }
}

function initTheme() {
  applyTheme();
}
