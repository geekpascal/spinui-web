/**
 * palette.js — Fuzzy Quick Open (Cmd/Ctrl+P) & Command Palette (Cmd/Ctrl+Shift+P).
 * pick() reuses it as a quick pick, as VS Code's Color Theme command does:
 * moving the selection previews, Enter keeps it, Escape goes back.
 */
(() => {
  let deps = {
    getFiles: () => [],
    openFile: async () => {},
    getCommands: () => [],
  };

  let overlay = null;
  let input = null;
  let list = null;
  let mode = "files"; // "files" | "commands" | "pick"
  let picker = null; // pick()'s options while a quick pick is open
  let items = [];
  let activeIndex = 0;

  function flattenFiles(nodes, out = []) {
    if (!Array.isArray(nodes)) return out;
    for (const node of nodes) {
      if (!node) continue;
      if (node.isDir || node.type === "dir" || Array.isArray(node.children)) {
        flattenFiles(node.children, out);
      } else if (node.path) {
        out.push(node.path);
      }
    }
    return out;
  }

  function fuzzyScore(query, candidate) {
    if (!query) return 1;
    const q = query.toLowerCase();
    const c = candidate.toLowerCase();
    const direct = c.indexOf(q);
    if (direct >= 0) {
      // Bonus for filename/segment match
      const bonus = direct === 0 || c[direct - 1] === "/" ? 50 : 20;
      return 100 + bonus - direct * 0.2 - c.length * 0.05;
    }
    let qi = 0;
    let score = 0;
    let streak = 0;
    for (let ci = 0; ci < c.length && qi < q.length; ci++) {
      if (c[ci] === q[qi]) {
        qi++;
        streak++;
        score += streak * 4 + (ci === 0 || c[ci - 1] === "/" || c[ci - 1] === "_" || c[ci - 1] === "-" ? 10 : 0);
      } else {
        streak = 0;
      }
    }
    return qi === q.length ? score - c.length * 0.05 : -1;
  }

  function computeItems(rawQuery) {
    const trimmed = String(rawQuery || "").trim();
    if (mode === "pick" && picker) {
      return picker.items
        .map((item) => ({ ...item, kind: "pick", score: fuzzyScore(trimmed, `${item.label} ${item.detail || ""}`) }))
        .filter((x) => x.score >= 0)
        .sort((a, b) => b.score - a.score);
    }
    const isCommandMode = mode === "commands" || trimmed.startsWith(">");
    const q = trimmed.startsWith(">") ? trimmed.slice(1).trim() : trimmed;

    if (isCommandMode) {
      const cmds = deps.getCommands() || [];
      return cmds
        .map((cmd) => ({
          kind: "command",
          label: cmd.label,
          detail: cmd.shortcut || "",
          icon: cmd.icon || "codicon-terminal",
          run: cmd.run,
          score: fuzzyScore(q, `${cmd.label} ${cmd.keywords || ""}`),
        }))
        .filter((x) => x.score >= 0)
        .sort((a, b) => b.score - a.score)
        .slice(0, 40);
    }

    const files = deps.getFiles() || [];
    return files
      .map((filePath) => {
        const parts = filePath.split("/");
        const name = parts.pop() || filePath;
        const dir = parts.join("/");
        return {
          kind: "file",
          label: name,
          detail: dir,
          path: filePath,
          icon: "codicon-file",
          score: fuzzyScore(q, filePath) + (fuzzyScore(q, name) > 0 ? 30 : 0),
        };
      })
      .filter((x) => x.score >= 0)
      .sort((a, b) => b.score - a.score)
      .slice(0, 60);
  }

  function render() {
    if (!list) return;
    if (items.length === 0) {
      const noun = mode === "pick" ? picker?.noun || "items" : mode === "commands" || input?.value.trim().startsWith(">") ? "commands" : "files";
      list.innerHTML = `<div class="palette-empty">No matching ${noun}.</div>`;
      return;
    }
    if (activeIndex >= items.length) activeIndex = items.length - 1;
    if (activeIndex < 0) activeIndex = 0;

    list.innerHTML = items
      .map(
        (item, idx) => `
        <button type="button" class="palette-item${idx === activeIndex ? " active" : ""}" data-palette-idx="${idx}" role="option" aria-selected="${idx === activeIndex ? "true" : "false"}">
          <span class="codicon ${escapeHTML(item.icon)}" aria-hidden="true"></span>
          <span class="palette-item-label">${escapeHTML(item.label)}</span>
          ${item.detail ? `<span class="palette-item-detail">${escapeHTML(item.detail)}</span>` : ""}
        </button>`
      )
      .join("");

    list.querySelector(".palette-item.active")?.scrollIntoView({ block: "nearest" });
  }

  // preview tells a quick pick which item the selection is on.
  function preview() {
    const item = items[activeIndex];
    if (mode === "pick" && picker && item) picker.onFocus?.(item.id);
  }

  function runSelected() {
    const chosen = items[activeIndex];
    if (!chosen) return;
    if (chosen.kind === "pick") {
      const chosenPicker = picker;
      picker = null;
      close();
      chosenPicker?.onPick?.(chosen.id);
      return;
    }
    close();
    if (chosen.kind === "file") {
      void deps.openFile(chosen.path);
    } else if (typeof chosen.run === "function") {
      void chosen.run();
    }
  }

  function open(nextMode = "files") {
    if (!overlay || !input) return;
    cancelPick();
    mode = nextMode;
    overlay.classList.remove("hidden");
    input.value = mode === "commands" ? "> " : "";
    input.placeholder = mode === "commands" ? "Type a command…" : "Search project files (type > for commands)…";
    activeIndex = 0;
    items = computeItems(input.value);
    render();
    input.focus();
    input.setSelectionRange(input.value.length, input.value.length);
  }

  // pick({ items: [{ id, label, detail, icon }], activeId, placeholder, noun,
  // onFocus, onPick, onCancel }) opens a quick pick on activeId.
  function pick(options) {
    if (!overlay || !input) return;
    cancelPick();
    mode = "pick";
    picker = options;
    overlay.classList.remove("hidden");
    input.value = "";
    input.placeholder = options.placeholder || "";
    items = computeItems("");
    activeIndex = Math.max(0, items.findIndex((item) => item.id === options.activeId));
    render();
    input.focus();
  }

  // cancelPick closes an open quick pick without choosing, so it can undo
  // its preview.
  function cancelPick() {
    if (!picker) return;
    const cancelled = picker;
    picker = null;
    cancelled.onCancel?.();
  }

  function close() {
    cancelPick();
    overlay?.classList.add("hidden");
  }

  function init(injected) {
    deps = { ...deps, ...injected };
    overlay = document.getElementById("commandPaletteOverlay");
    input = document.getElementById("commandPaletteInput");
    list = document.getElementById("commandPaletteList");
    if (!overlay || !input || !list || overlay.dataset.bound === "1") return;
    overlay.dataset.bound = "1";

    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });
    input.addEventListener("input", () => {
      activeIndex = 0;
      items = computeItems(input.value);
      render();
      preview();
    });
    input.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        e.preventDefault();
        close();
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        if (items.length > 0) {
          activeIndex = (activeIndex + 1) % items.length;
          render();
          preview();
        }
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        if (items.length > 0) {
          activeIndex = (activeIndex - 1 + items.length) % items.length;
          render();
          preview();
        }
      } else if (e.key === "Enter") {
        e.preventDefault();
        runSelected();
      }
    });
    list.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-palette-idx]");
      if (!btn) return;
      activeIndex = Number(btn.getAttribute("data-palette-idx")) || 0;
      runSelected();
    });

    document.addEventListener("keydown", (e) => {
      const mod = e.metaKey || e.ctrlKey;
      if (!mod || e.altKey) return;
      if (e.key.toLowerCase() === "p") {
        e.preventDefault();
        open(e.shiftKey ? "commands" : "files");
      }
    });
  }

  window.SpinPalette = { init, open, close, pick, flattenFiles };
})();
