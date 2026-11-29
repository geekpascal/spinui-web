/**
 * Resizable panels: drag the right edge of the explorer or the left edge of
 * the agent panel. Widths are remembered between visits. Double-click an edge
 * to reset it; with an edge focused, the arrow keys nudge it (Shift for
 * bigger steps).
 */
(() => {
  const workspace = document.getElementById("workspace");
  if (!workspace) return;

  const panes = {
    sidebar: { handle: "sidebarResizer", panel: "sidebarPanel", cssVar: "--sidebar-width", key: "spinui.layout.sidebarWidth", min: 180, fallback: 280 },
    agent: { handle: "agentResizer", panel: "agentPanel", cssVar: "--agent-width", key: "spinui.layout.agentWidth", min: 320, fallback: 400 },
  };
  const EDITOR_MIN = 360; // keep the editor usable whatever the panels do

  const widthOf = (name) => {
    const el = document.getElementById(panes[name].panel);
    const w = el ? el.getBoundingClientRect().width : 0;
    return w > 0 ? w : panes[name].fallback;
  };

  const clamp = (name, px) => {
    const other = name === "sidebar" ? "agent" : "sidebar";
    const total = workspace.getBoundingClientRect().width;
    const max = Math.max(panes[name].min, total - widthOf(other) - EDITOR_MIN);
    return Math.round(Math.min(Math.max(px, panes[name].min), max));
  };

  const apply = (name, px, { save = false } = {}) => {
    const pane = panes[name];
    workspace.style.setProperty(pane.cssVar, `${px}px`);
    document.getElementById(pane.handle)?.setAttribute("aria-valuenow", String(px));
    if (save) localStorage.setItem(pane.key, String(px));
  };

  // Editors, terminals and previews size themselves on window resize.
  const relayout = () => window.dispatchEvent(new Event("resize"));

  const reset = (name) => {
    const pane = panes[name];
    workspace.style.removeProperty(pane.cssVar);
    localStorage.removeItem(pane.key);
    relayout();
  };

  for (const [name, pane] of Object.entries(panes)) {
    const saved = parseInt(localStorage.getItem(pane.key) || "", 10);
    if (saved > 0) apply(name, saved);

    const handle = document.getElementById(pane.handle);
    if (!handle) continue;
    handle.setAttribute("aria-valuemin", String(pane.min));

    handle.addEventListener("pointerdown", (event) => {
      if (event.button !== 0) return;
      event.preventDefault();
      handle.setPointerCapture(event.pointerId);
      document.body.classList.add("is-resizing");
      handle.classList.add("is-active");
      const rect = workspace.getBoundingClientRect();
      let target = widthOf(name);
      let frame = 0;

      const move = (e) => {
        target = name === "sidebar" ? e.clientX - rect.left : rect.right - e.clientX;
        if (!frame) {
          frame = requestAnimationFrame(() => {
            frame = 0;
            apply(name, clamp(name, target));
          });
        }
      };
      const end = () => {
        handle.removeEventListener("pointermove", move);
        handle.removeEventListener("pointerup", end);
        handle.removeEventListener("pointercancel", end);
        if (frame) cancelAnimationFrame(frame);
        document.body.classList.remove("is-resizing");
        handle.classList.remove("is-active");
        apply(name, clamp(name, target), { save: true });
        relayout();
      };
      handle.addEventListener("pointermove", move);
      handle.addEventListener("pointerup", end);
      handle.addEventListener("pointercancel", end);
    });

    handle.addEventListener("dblclick", () => reset(name));

    handle.addEventListener("keydown", (event) => {
      const step = event.shiftKey ? 64 : 16;
      const grow = name === "sidebar" ? "ArrowRight" : "ArrowLeft";
      const shrink = name === "sidebar" ? "ArrowLeft" : "ArrowRight";
      let delta = 0;
      if (event.key === grow) delta = step;
      else if (event.key === shrink) delta = -step;
      else if (event.key === "Home") {
        event.preventDefault();
        reset(name);
        return;
      } else return;
      event.preventDefault();
      apply(name, clamp(name, widthOf(name) + delta), { save: true });
      relayout();
    });
  }

  window.SpinPanes = { reset };
})();
