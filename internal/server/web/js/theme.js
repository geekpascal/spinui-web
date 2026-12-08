/**
 * theme.js — the IDE's colour theme.
 *
 * SpinUI Dark is tokens.css as it stands. Every other theme in themes.js
 * gives its own values for those variables, written here into one <style>
 * on :root[data-color-theme], which outranks tokens.css. Loaded in <head>
 * after themes.js, so the saved theme is on the page before it is drawn.
 * The page stays data-theme="dark": every theme is a dark one.
 */

"use strict";

const COLOR_THEME_KEY = "spinui.colorTheme";
const DEFAULT_COLOR_THEME = "spinui-dark";

function colorThemes() {
  return typeof SPINUI_THEMES !== "undefined" ? SPINUI_THEMES : [];
}

function colorThemeById(id) {
  return colorThemes().find((theme) => theme.id === id) || null;
}

// getColorTheme is the saved theme's id, or SpinUI Dark's.
function getColorTheme() {
  let id = DEFAULT_COLOR_THEME;
  try {
    id = localStorage.getItem(COLOR_THEME_KEY) || id;
  } catch {
    /* storage blocked: the default */
  }
  return colorThemeById(id) ? id : DEFAULT_COLOR_THEME;
}

// paintColorTheme puts a theme's colours on the page without saving it, as
// the Color Theme picker does while the selection moves. The terminal
// listens for spinui:color-theme, since xterm draws on a canvas and doesn't
// read CSS.
function paintColorTheme(id) {
  const theme = colorThemeById(id) || colorThemeById(DEFAULT_COLOR_THEME);
  const themeId = theme ? theme.id : DEFAULT_COLOR_THEME;
  let style = document.getElementById("colorThemeVars");
  if (!style) {
    style = document.createElement("style");
    style.id = "colorThemeVars";
    document.head.appendChild(style);
  }
  const vars = Object.entries((theme && theme.vars) || {})
    .map(([name, value]) => `  ${name}: ${value};`)
    .join("\n");
  style.textContent = vars ? `:root[data-color-theme] {\n${vars}\n}` : "";
  document.documentElement.setAttribute("data-color-theme", themeId);
  window.dispatchEvent(new CustomEvent("spinui:color-theme", { detail: { id: themeId } }));
}

// setColorTheme keeps a theme for next time and paints it. It saves first,
// so listeners to spinui:color-theme read the new theme from getColorTheme.
function setColorTheme(id) {
  const themeId = colorThemeById(id) ? id : DEFAULT_COLOR_THEME;
  try {
    localStorage.setItem(COLOR_THEME_KEY, themeId);
  } catch {
    /* not kept, but shown */
  }
  paintColorTheme(themeId);
}

// pickColorTheme is the palette's Preferences: Color Theme, as in VS Code:
// moving through the list shows each theme, Enter keeps one, Escape puts the
// saved one back.
function pickColorTheme() {
  const saved = getColorTheme();
  window.SpinPalette?.pick({
    placeholder: "Select Color Theme (Up/Down Keys to Preview)",
    noun: "themes",
    items: colorThemes().map((theme) => ({
      id: theme.id,
      label: theme.name,
      detail: theme.id === saved ? `${theme.author} · current` : theme.author,
      icon: "codicon-symbol-color",
    })),
    activeId: saved,
    onFocus: (id) => paintColorTheme(id),
    onPick: (id) => setColorTheme(id),
    onCancel: () => paintColorTheme(saved),
  });
}

function getTheme() {
  return "dark";
}

function applyTheme() {
  document.documentElement.setAttribute("data-theme", "dark");
  try {
    localStorage.setItem("spinui.theme", "dark");
  } catch {
    /* ignore */
  }

  const hljsLink = document.getElementById("hljsTheme");
  if (hljsLink && typeof HLJS_THEMES !== "undefined") {
    hljsLink.href = HLJS_THEMES.dark;
  }
}

function initTheme() {
  applyTheme();
}

paintColorTheme(getColorTheme());
