// SpinUI plan page: shows the plan the terminal (or the IDE) links to, keeps
// it live as the agent ticks its steps, and lets the user edit it, approve
// it or send it back.
"use strict";

(() => {
  const $ = (sel, root = document) => root.querySelector(sel);
  const main = $("#main");

  let state = null;          // the plan as the server last sent it
  let shown = null;          // the state on screen (a preview while editing)
  let editing = false;       // the whole-plan editor is open
  let busy = false;          // a save or decision is on its way
  let stale = false;         // the plan changed under an edit
  let mermaidReady = null;   // loads Mermaid once, when a plan has a diagram
  let renderSeq = 0;

  // ---- Small helpers --------------------------------------------------

  const icons = {
    flow: '<path d="M4 6h6v4H4zM14 14h6v4h-6zM7 10v4a2 2 0 0 0 2 2h5"/>',
    design: '<circle cx="12" cy="12" r="9"/><circle cx="8" cy="10" r="1.3"/><circle cx="12" cy="7.5" r="1.3"/><circle cx="16" cy="10" r="1.3"/><path d="M12 21a2.5 2.5 0 0 1 0-5h1.5a2.5 2.5 0 0 0 2.5-2.5"/>',
    steps: '<path d="M9 6h11M9 12h11M9 18h11"/><path d="m3.5 6 1.5 1.5L7.5 5M3.5 12l1.5 1.5L7.5 11M3.5 18l1.5 1.5L7.5 17"/>',
    risks: '<path d="M12 4 2.5 20h19L12 4Z"/><path d="M12 10v4.5M12 17.5v.01"/>',
    checks: '<circle cx="12" cy="12" r="9"/><path d="m8 12.5 2.8 2.8L16.5 9.5"/>',
    overview: '<path d="M4 5h16M4 10h16M4 15h10M4 20h7"/>',
    other: '<path d="M6 3h9l4 4v14H6z"/><path d="M14 3v5h5"/>',
    mockup: '<rect x="3" y="4" width="18" height="14" rx="2"/><path d="M3 8h18M8 21h8"/>',
    image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m21 16-5-5-8 8"/>',
    desktop: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M9 20h6M12 16v4"/>',
    tablet: '<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M11 18h2"/>',
    phone: '<rect x="7" y="3" width="10" height="18" rx="2"/><path d="M11 18h2"/>',
    open: '<path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>',
    edit: '<path d="M4 20h4L19 9l-4-4L4 16v4Z"/><path d="m13.5 6.5 4 4"/>',
    copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>',
    zoom: '<circle cx="11" cy="11" r="6"/><path d="m20 20-4.3-4.3M11 8v6M8 11h6"/>',
    up: '<path d="m6 15 6-6 6 6"/>',
    down: '<path d="m6 9 6 6 6-6"/>',
    trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
    camera: '<path d="M4 8h3l2-3h6l2 3h3v11H4z"/><circle cx="12" cy="13" r="3.5"/>',
  };
  const icon = (name) => `<svg viewBox="0 0 24 24" aria-hidden="true">${icons[name] || icons.other}</svg>`;

  function h(tag, attrs = {}, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      if (k === "class") el.className = v;
      else if (k === "html") el.innerHTML = v;
      else if (k === "text") el.textContent = v;
      else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? "" : v);
    }
    for (const kid of kids.flat()) {
      if (kid == null || kid === false) continue;
      el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }

  function toast(msg, err = false) {
    const t = $("#toast");
    t.textContent = msg;
    t.classList.toggle("err", err);
    t.classList.add("show");
    clearTimeout(toast.timer);
    toast.timer = setTimeout(() => t.classList.remove("show"), err ? 5000 : 2600);
  }

  async function api(path, body) {
    const res = await fetch(path, body === undefined ? {} : {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
    });
    let data = null;
    try { data = await res.json(); } catch { /* not JSON */ }
    tidy(data);
    tidy(data && data.state);
    if (!res.ok) {
      const err = new Error((data && data.error) || `${res.status} ${res.statusText}`);
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  }

  // In the IDE the page sits in its Plan tab, or in a tab of its own, and
  // tells the IDE what happened here, so its own Build button and step counts
  // stay in step. Both are the IDE's origin, so a broadcast reaches it from
  // either; from the terminal's page it reaches no one.
  const embedded = new URLSearchParams(location.search).has("embed") && window.parent !== window;
  document.documentElement.classList.toggle("embedded", embedded);
  const channel = "BroadcastChannel" in window ? new BroadcastChannel("spinui-plan") : null;
  function tell(type, data) {
    if (channel) channel.postMessage({ source: "spinui-plan", page: location.pathname, type, ...data });
  }

  // tidy makes a plan's lists lists, whatever the server sent, so one
  // missing list can't stop the page drawing.
  function tidy(s) {
    if (!s || typeof s !== "object" || !("markdown" in s)) return;
    for (const k of ["palette", "fonts", "sections"]) if (!Array.isArray(s[k])) s[k] = [];
    if (s.design) for (const k of ["palette", "fonts"]) if (!Array.isArray(s.design[k])) s.design[k] = [];
    for (const sec of s.sections) if (!Array.isArray(sec.blocks)) sec.blocks = [];
  }

  const slug = (s, i) => (String(s || "part").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "part") + "-" + i;

  // ---- Colour -----------------------------------------------------------

  function rgb(hex) {
    const n = parseInt(hex.slice(1), 16);
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  }
  function luminance(hex) {
    const [r, g, b] = rgb(hex).map((v) => {
      v /= 255;
      return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  }
  function contrast(a, b) {
    const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
    return (x + 0.05) / (y + 0.05);
  }

  // ---- Mermaid ------------------------------------------------------------

  function dark() {
    const t = document.documentElement.dataset.theme;
    return t === "dark" || (t === "auto" && matchMedia("(prefers-color-scheme: dark)").matches);
  }

  function loadMermaid() {
    if (!mermaidReady) {
      mermaidReady = new Promise((resolve, reject) => {
        const s = document.createElement("script");
        s.src = "assets/mermaid.min.js";
        s.onload = () => resolve(window.mermaid);
        s.onerror = () => reject(new Error("Mermaid didn't load"));
        document.head.append(s);
      });
    }
    return mermaidReady.then((m) => {
      const css = getComputedStyle(document.documentElement);
      const v = (name) => css.getPropertyValue(name).trim();
      m.initialize({
        startOnLoad: false,
        securityLevel: "strict",
        theme: "base",
        fontFamily: v("--sans"),
        flowchart: { curve: "basis", padding: 14, htmlLabels: true },
        sequence: { mirrorActors: false },
        themeVariables: {
          darkMode: dark(),
          background: v("--bg-2"),
          primaryColor: v("--accent-soft"),
          primaryTextColor: v("--text"),
          primaryBorderColor: v("--accent"),
          secondaryColor: v("--panel-2"),
          tertiaryColor: v("--panel"),
          lineColor: v("--muted"),
          textColor: v("--text"),
          mainBkg: v("--accent-soft"),
          nodeBorder: v("--accent"),
          clusterBkg: v("--panel-2"),
          clusterBorder: v("--line-2"),
          edgeLabelBackground: v("--bg-2"),
          actorBkg: v("--accent-soft"),
          actorBorder: v("--accent"),
          noteBkgColor: v("--warn-soft"),
          noteTextColor: v("--text"),
          fontSize: "15px",
        },
      });
      return m;
    });
  }

  let diagramSeq = 0;
  async function drawDiagram(target, source) {
    const id = `spin-diagram-${++diagramSeq}`;
    try {
      const m = await loadMermaid();
      const { svg, bindFunctions } = await m.render(id, source);
      target.innerHTML = svg;
      if (bindFunctions) bindFunctions(target);
      // A wide diagram shrinks to fit only so far, then scrolls: its labels
      // stay readable on a narrow screen.
      const el = target.querySelector("svg");
      const vb = el && el.viewBox && el.viewBox.baseVal;
      if (vb && vb.width) {
        el.style.width = vb.width + "px";
        el.style.maxWidth = "100%";
        el.style.minWidth = Math.min(vb.width, 560) + "px";
      }
      return true;
    } catch (e) {
      target.replaceChildren(h("div", { class: "diagram-error", text: "This diagram has a mistake:\n" + String((e && e.message) || e).trim() }));
      // Mermaid leaves its scratch element behind when a diagram fails.
      for (const stray of [document.getElementById(id), document.getElementById("d" + id)]) {
        if (stray && !target.contains(stray)) stray.remove();
      }
      return false;
    }
  }

  // ---- Fonts --------------------------------------------------------------

  const loadedFonts = new Set();
  function loadFont(name) {
    if (loadedFonts.has(name) || /^(system-ui|ui-|serif$|sans-serif$|monospace$)/i.test(name)) return;
    loadedFonts.add(name);
    const fam = encodeURIComponent(name).replace(/%20/g, "+");
    document.head.append(h("link", { rel: "stylesheet", href: `https://fonts.googleapis.com/css2?family=${fam}:wght@400;600;700&display=swap` }));
  }

  // ---- Edits to the markdown ----------------------------------------------

  const stepRe = /^(\s*[-*+]\s+\[)([ xX])(\]\s*)(.*)$/;
  const lines = () => state.markdown.split("\n");

  async function save(markdown, okMsg) {
    if (busy) return false;
    busy = true;
    try {
      state = await api("api/plan", { markdown, base: state.version });
      if (!editing) shown = state;
      render();
      if (okMsg) toast(okMsg);
      tell("saved", { markdown: state.markdown, status: state.status });
      return true;
    } catch (e) {
      if (e.status === 409 && e.data && e.data.state) {
        state = shown = e.data.state;
        render();
        toast("The plan changed meanwhile, so your edit wasn't saved. Here's the latest.", true);
      } else {
        toast("Couldn't save: " + e.message, true);
      }
      return false;
    } finally {
      busy = false;
    }
  }

  function setStepDone(line, done) {
    const ls = lines();
    const m = stepRe.exec(ls[line] || "");
    if (!m) return;
    ls[line] = m[1] + (done ? "x" : " ") + m[3] + m[4];
    save(ls.join("\n"));
  }
  function setStepText(line, text) {
    const ls = lines();
    const m = stepRe.exec(ls[line] || "");
    if (!m || !text.trim()) return;
    ls[line] = m[1] + m[2] + m[3] + text.trim();
    save(ls.join("\n"));
  }
  function removeStep(line) {
    const ls = lines();
    if (!stepRe.test(ls[line] || "")) return;
    ls.splice(line, 1);
    save(ls.join("\n"), "Step removed");
  }
  function moveStep(line, other) {
    const ls = lines();
    if (!stepRe.test(ls[line] || "") || !stepRe.test(ls[other] || "")) return;
    [ls[line], ls[other]] = [ls[other], ls[line]];
    save(ls.join("\n"));
  }
  function addStep(afterLine, text) {
    const ls = lines();
    const m = stepRe.exec(ls[afterLine] || "");
    const indent = m ? m[1].match(/^\s*/)[0] : "";
    ls.splice(afterLine + 1, 0, `${indent}- [ ] ${text.trim()}`);
    save(ls.join("\n"));
  }
  function replaceDiagram(block, source) {
    const ls = lines();
    // The block runs from its opening fence to its closing one.
    const closed = block.end - 1 > block.start && /^\s*(```|~~~)/.test(ls[block.end - 1] || "");
    const endBody = closed ? block.end - 1 : block.end;
    ls.splice(block.start + 1, endBody - block.start - 1, ...source.replace(/\s+$/, "").split("\n"));
    return save(ls.join("\n"), "Diagram saved");
  }

  // ---- Rendering ----------------------------------------------------------

  function statusPill(s) {
    const pill = (cls, text) => h("span", { class: "pill " + cls, title: text }, h("span", { class: "dot" }), h("span", { class: "pill-text" }, text));
    if (!s || s.status === "none") return pill("", "No plan yet");
    if (s.status === "waiting") return pill("waiting", "Waiting for your OK");
    const { steps, done } = s.counts;
    if (steps > 0 && done === steps) return pill("done", "Built");
    if (steps > 0) return pill("building", `Building · ${done} of ${steps}`);
    return pill("building", "Approved");
  }

  function renderBar() {
    const s = shown || state;
    $("#project").textContent = (state && state.project) || "";
    $("#status").replaceChildren(statusPill(s));
    const waiting = state && state.status === "waiting";
    $("#approve").hidden = !waiting;
    $("#changes").hidden = !waiting;
    $("#edit").hidden = !state || state.status === "none";
    $("#edit").setAttribute("aria-pressed", editing ? "true" : "false");
    document.title = (s && s.title ? s.title + " · " : "") + "Plan · SpinUI";
  }

  function ring(done, total) {
    const r = 21, c = 2 * Math.PI * r;
    const frac = total ? done / total : 0;
    const wrap = h("div", { class: "ring" + (total && done === total ? " complete" : "") });
    wrap.innerHTML = `<svg viewBox="0 0 52 52" aria-hidden="true"><circle class="track" cx="26" cy="26" r="${r}"/><circle class="fill" cx="26" cy="26" r="${r}" stroke-dasharray="${c}" stroke-dashoffset="${c}"/></svg>`;
    wrap.append(h("div", { class: "ring-text" }, h("b", { text: `${Math.round(frac * 100)}%` }), h("span", { text: `${done} of ${total} steps` })));
    requestAnimationFrame(() => requestAnimationFrame(() => { const f = wrap.querySelector(".fill"); if (f) f.style.strokeDashoffset = String(c * (1 - frac)); }));
    return wrap;
  }

  function hero(s) {
    const overview = s.sections.find((x) => x.kind === "overview");
    const lede = overview && overview.blocks.filter((b) => b.kind === "text").map((b) => b.html).join("");
    const c = s.counts;
    const chip = (ic, n, word) => n ? h("span", { class: "stat" }, h("span", { html: icon(ic) }), h("b", { text: n }), ` ${word}${n === 1 ? "" : "s"}`) : null;
    return h("header", { class: "hero" },
      h("div", { class: "eyebrow" }, s.status === "waiting" ? "Proposed plan" : "Plan"),
      h("h1", { text: s.title || "Untitled plan" }),
      lede ? h("div", { class: "lede", html: lede }) : null,
      h("div", { class: "stats" },
        c.steps ? ring(c.done, c.steps) : null,
        chip("steps", c.phases, "phase"),
        chip("flow", c.diagrams, "diagram"),
        chip("mockup", c.mockups, "mockup"),
        chip("camera", c.snapshots, "snapshot"),
        s.palette.length ? chip("design", s.palette.length, "colour") : null,
      ));
  }

  function swatchTile(sw) {
    const onWhite = contrast(sw.hex, "#ffffff"), onBlack = contrast(sw.hex, "#000000");
    const ink = onWhite >= onBlack ? "#ffffff" : "#0b0b0f";
    const best = Math.max(onWhite, onBlack);
    const grade = best >= 7 ? "AAA" : best >= 4.5 ? "AA" : best >= 3 ? "AA large" : "low";
    const tile = h("button", { class: "swatch", type: "button", title: `Copy ${sw.hex.toUpperCase()}` },
      h("span", { class: "swatch-chip", style: `background:${sw.hex};color:${ink}` },
        h("span", { text: "Aa" }), h("span", { class: "swatch-aa", text: `${grade} ${best.toFixed(1)}` })),
      h("span", { class: "swatch-meta" },
        h("span", { class: "swatch-name", text: sw.name || "Colour" }),
        h("span", { class: "swatch-hex", text: sw.hex })));
    tile.addEventListener("click", async () => {
      try { await navigator.clipboard.writeText(sw.hex.toUpperCase()); toast(`Copied ${sw.hex.toUpperCase()}`); } catch { toast(sw.hex.toUpperCase()); }
    });
    return tile;
  }

  function fontCard(name) {
    loadFont(name);
    const fam = `"${name.replace(/"/g, "")}", var(--sans)`;
    return h("div", { class: "font" },
      h("div", { class: "font-aa", style: `font-family:${fam}`, text: "Aa Gg" }),
      h("div", { class: "font-name", text: name }),
      h("div", { class: "font-sample", style: `font-family:${fam}`, text: "Spin up something people love." }),
      h("div", { class: "font-sample small", style: `font-family:${fam}`, text: "The quick brown fox jumps over the lazy dog — 0123456789" }));
  }

  function designPanel(s, own) {
    const box = h("div", { class: "block" });
    if (s.palette.length) box.append(h("div", { class: "subhead", text: "Palette" }), h("div", { class: "palette" }, s.palette.map(swatchTile)));
    if (s.fonts.length) box.append(h("div", { class: "subhead", text: "Type" }), h("div", { class: "fonts" }, s.fonts.map(fontCard)));
    if (s.design && own) {
      const extra = s.design.palette.filter((p) => !s.palette.some((q) => q.hex === p.hex));
      const extraFonts = s.design.fonts.filter((f) => !s.fonts.includes(f));
      if (extra.length || extraFonts.length) {
        box.append(h("div", { class: "subhead" }, "From the project's design DNA ", h("code", { text: s.design.path })));
        if (extra.length) box.append(h("div", { class: "palette" }, extra.map(swatchTile)));
        if (extraFonts.length) box.append(h("div", { class: "fonts", style: "margin-top:12px" }, extraFonts.map(fontCard)));
      }
    }
    return box.childNodes.length ? box : null;
  }

  function diagramFigure(b, interactive) {
    const target = h("div", { class: "diagram" });
    const fig = h("div", { class: "figure block" });
    const kind = (b.lang || "diagram").replace(/Diagram$|-v2$|-beta$/, "");
    const bar = h("div", { class: "figure-bar" },
      h("span", { class: "figure-title" }, h("span", { html: icon("flow") }), kind[0].toUpperCase() + kind.slice(1)),
      h("span", { class: "spacer" }));
    const zoom = h("button", { class: "btn small ghost", type: "button", title: "Actual size" }, h("span", { html: icon("zoom") }));
    zoom.addEventListener("click", () => target.classList.toggle("zoomed"));
    const copy = h("button", { class: "btn small ghost", type: "button", title: "Copy the Mermaid source" }, h("span", { html: icon("copy") }));
    copy.addEventListener("click", async () => { try { await navigator.clipboard.writeText(b.text); toast("Copied the diagram's source"); } catch { /* no clipboard */ } });
    bar.append(zoom, copy);
    if (interactive) {
      const edit = h("button", { class: "btn small", type: "button" }, h("span", { html: icon("edit") }), h("span", { text: "Edit diagram" }));
      edit.addEventListener("click", () => openDiagramEditor(fig, b, edit));
      bar.append(edit);
    }
    fig.append(bar, target);
    drawDiagram(target, b.text);
    return fig;
  }

  function openDiagramEditor(fig, b, button) {
    if (fig.querySelector(".diagram-edit")) return;
    button.disabled = true;
    const ta = h("textarea", { spellcheck: "false", "aria-label": "Diagram source" });
    ta.value = b.text;
    const live = h("div", { class: "diagram" });
    const cancel = h("button", { class: "btn small ghost", type: "button", text: "Cancel" });
    const ok = h("button", { class: "btn small primary", type: "button", text: "Save diagram" });
    const panel = h("div", { class: "diagram-edit" }, ta, live, h("div", { class: "diagram-edit-bar" }, cancel, ok));
    fig.append(panel);
    let t = 0, valid = true;
    const redraw = async () => { valid = await drawDiagram(live, ta.value); ok.disabled = !valid; };
    ta.addEventListener("input", () => { clearTimeout(t); t = setTimeout(redraw, 220); });
    ta.addEventListener("keydown", (e) => {
      if (e.key === "Tab") { e.preventDefault(); ta.setRangeText("  ", ta.selectionStart, ta.selectionEnd, "end"); ta.dispatchEvent(new Event("input")); }
      if ((e.metaKey || e.ctrlKey) && e.key === "s") { e.preventDefault(); ok.click(); }
    });
    cancel.addEventListener("click", () => { panel.remove(); button.disabled = false; });
    ok.addEventListener("click", () => { if (valid) replaceDiagram(b, ta.value); });
    redraw();
    ta.focus();
  }

  const devices = { desktop: [1280, 800], tablet: [820, 1100], phone: [390, 844] };
  const deviceChoice = {}; // mockup index -> device

  function mockupFigure(b, s) {
    const which = deviceChoice[b.mockup] || "desktop";
    const src = `mockup/${b.mockup}?${s.draft ? "draft=" + s.draft : "v=" + s.version}`;
    const view = h("div", { class: "device-view" });
    // The server sandboxes the mockup (Content-Security-Policy: sandbox):
    // its own origin, no way to the plan's API. Not a sandbox attribute too:
    // some embedded browsers refuse to load any frame that has one.
    const frame = h("iframe", { src, title: b.title || "Mockup", loading: "lazy", referrerpolicy: "no-referrer" });
    view.append(frame);
    const device = h("div", { class: "device " + which }, h("div", { class: "device-chrome" }, h("i"), h("i"), h("i")), view);
    const fit = () => {
      const [w, ht] = devices[device.classList.contains("phone") ? "phone" : device.classList.contains("tablet") ? "tablet" : "desktop"];
      const scale = Math.min(1, view.clientWidth / w);
      frame.style.width = w + "px";
      frame.style.height = ht + "px";
      frame.style.transform = `scale(${scale})`;
      view.style.height = Math.round(ht * scale) + "px";
    };
    new ResizeObserver(fit).observe(view);
    const seg = h("div", { class: "seg", role: "group", "aria-label": "Screen size" });
    for (const d of ["desktop", "tablet", "phone"]) {
      const btn = h("button", { type: "button", "aria-pressed": d === which ? "true" : "false", title: `${d[0].toUpperCase() + d.slice(1)} · ${devices[d][0]}px` },
        h("span", { html: icon(d) }), h("span", { text: d === "desktop" ? "Desktop" : d === "tablet" ? "Tablet" : "Phone" }));
      btn.addEventListener("click", () => {
        deviceChoice[b.mockup] = d;
        device.className = "device " + d;
        seg.querySelectorAll("button").forEach((x) => x.setAttribute("aria-pressed", x === btn ? "true" : "false"));
        requestAnimationFrame(fit);
        setTimeout(fit, 380);
      });
      seg.append(btn);
    }
    const open = h("a", { class: "btn small ghost", href: src, target: "_blank", rel: "noopener", title: "Open in a new tab" }, h("span", { html: icon("open") }));
    return h("div", { class: "figure block" },
      h("div", { class: "figure-bar" },
        h("span", { class: "figure-title" }, h("span", { html: icon("mockup") }), b.title || "Mockup"),
        h("span", { class: "tag", text: "live HTML" }),
        h("span", { class: "spacer" }), seg, open),
      h("div", { class: "stage" }, device));
  }

  function snapshotFigure(b) {
    const img = h("img", { src: b.src, alt: b.title || "Snapshot", loading: "lazy", decoding: "async" });
    const fig = h("figure", { class: "snap" }, img, h("figcaption", {}, h("span", { html: icon("camera") }), b.title || b.src));
    img.addEventListener("error", () => fig.classList.add("broken"));
    fig.addEventListener("click", () => {
      $("#lightbox-img").src = b.src;
      $("#lightbox-img").alt = b.title || "";
      $("#lightbox-cap").textContent = b.title || "";
      $("#lightbox").hidden = false;
    });
    return fig;
  }

  function phasesView(b, interactive, firstOpen) {
    const wrap = h("div", { class: "phases block" });
    b.phases.forEach((p, pi) => {
      const done = p.steps.filter((x) => x.done).length;
      const complete = p.steps.length > 0 && done === p.steps.length;
      const current = !complete && p.steps.some((x) => x.line === firstOpen);
      const el = h("div", { class: "phase" + (complete ? " complete" : "") + (current ? " current" : "") });
      el.append(h("div", { class: "phase-node", html: complete ? icon("check") : String(pi + 1) }));
      el.append(h("div", { class: "phase-head" },
        h("span", { class: "phase-title", text: p.title || `Phase ${pi + 1}` }),
        h("span", { class: "phase-count", text: `${done}/${p.steps.length}` })));
      el.append(h("div", { class: "bar-track" }, h("div", { class: "bar-fill", style: `width:${p.steps.length ? (100 * done) / p.steps.length : 0}%` })));
      const list = h("ul", { class: "steps" });
      p.steps.forEach((st, si) => {
        const box = h("input", { type: "checkbox", "aria-label": st.text, checked: st.done, disabled: !interactive });
        box.addEventListener("change", () => setStepDone(st.line, box.checked));
        const text = h("span", { class: "step-text", html: st.html });
        const li = h("li", { class: "step" + (st.done ? " done" : "") + (st.line === firstOpen ? " next" : "") }, box, text);
        if (interactive) {
          const tool = (name, title, fn, show = true) => show ? h("button", { type: "button", title, "aria-label": title, html: icon(name), onclick: fn }) : null;
          const edit = () => {
            const input = h("input", { class: "step-edit", value: st.text, "aria-label": "Step" });
            text.replaceWith(input);
            input.focus();
            input.select();
            let finished = false;
            const finish = (keep) => {
              if (finished) return;
              finished = true;
              if (keep && input.value.trim() && input.value.trim() !== st.text) setStepText(st.line, input.value);
              else input.replaceWith(text);
            };
            input.addEventListener("keydown", (e) => { if (e.key === "Enter") finish(true); if (e.key === "Escape") finish(false); });
            input.addEventListener("blur", () => finish(true));
          };
          text.addEventListener("dblclick", edit);
          li.append(h("span", { class: "step-tools" },
            tool("up", "Move up", () => moveStep(st.line, p.steps[si - 1].line), si > 0),
            tool("down", "Move down", () => moveStep(st.line, p.steps[si + 1].line), si < p.steps.length - 1),
            tool("edit", "Edit step", edit),
            tool("trash", "Remove step", () => removeStep(st.line))));
        }
        list.append(li);
      });
      if (interactive && p.steps.length) {
        const input = h("input", { placeholder: "Add a step…", "aria-label": `Add a step to ${p.title || "this phase"}` });
        input.addEventListener("keydown", (e) => {
          if (e.key === "Enter" && input.value.trim()) addStep(p.steps[p.steps.length - 1].line, input.value);
        });
        list.append(h("li", { class: "add-step" }, h("span", { html: icon("plus") }), input));
      }
      el.append(list);
      wrap.append(el);
    });
    return wrap;
  }

  function sectionView(sec, i, s, interactive, firstOpen, ownDesign) {
    const kind = sec.kind || "other";
    const hasFlow = sec.blocks.some((b) => b.kind === "diagram");
    const ic = kind === "other" ? (hasFlow ? "flow" : sec.blocks.some((b) => b.kind === "mockup") ? "mockup" : sec.blocks.some((b) => b.kind === "snapshot") ? "image" : "other") : kind;
    const el = h("section", { class: "section " + kind, id: slug(sec.title, i) });
    if (sec.title) el.append(h("div", { class: "section-head" }, h("span", { class: "section-icon", html: icon(ic) }), h("h2", { text: sec.title })));
    if (kind === "design") {
      const panel = designPanel(s, ownDesign);
      if (panel) el.append(panel);
    }
    let gallery = null;
    for (const b of sec.blocks) {
      if (b.kind !== "snapshot") gallery = null;
      switch (b.kind) {
        case "text": if (b.html.trim()) el.append(h("div", { class: "prose block", html: b.html })); break;
        case "diagram": el.append(diagramFigure(b, interactive)); break;
        case "mockup": el.append(mockupFigure(b, s)); break;
        case "snapshot":
          if (!gallery) { gallery = h("div", { class: "gallery block" }); el.append(gallery); }
          gallery.append(snapshotFigure(b));
          break;
        case "steps": el.append(phasesView(b, interactive, firstOpen)); break;
        case "code": el.append(h("pre", { class: "code block" }, h("code", { text: b.text }))); break;
      }
    }
    return el;
  }

  function render() {
    renderBar();
    const s = shown || state;
    const seq = ++renderSeq;
    if (!s || s.status === "none" && !s.markdown) {
      main.replaceChildren(h("div", { class: "empty" },
        h("div", { class: "orb" }),
        h("h1", { text: "No plan yet" }),
        h("p", { text: "Ask SpinUI to plan something, like “Plan a landing page for a running app”. The plan shows up here, with its diagrams, mockups and steps, as soon as it's ready." })));
      $("#toc").replaceChildren();
      return;
    }
    const interactive = !editing && s === state;
    let firstOpen = -1;
    for (const sec of s.sections) for (const b of sec.blocks) for (const p of b.phases || []) for (const st of p.steps) if (!st.done && firstOpen < 0) firstOpen = st.line;

    const frag = document.createDocumentFragment();
    frag.append(hero(s));
    let designShown = false;
    const lead = s.sections.find((x) => x.kind === "overview");
    s.sections.forEach((sec, i) => {
      if (sec === lead) {
        // Its words are the hero's; anything else in it gets a section.
        const rest = sec.blocks.filter((b) => b.kind !== "text");
        if (!rest.length) return;
        sec = { ...sec, title: sec.title || "Plan", blocks: rest };
      }
      const view = sectionView(sec, i, s, interactive, firstOpen, !designShown);
      if (sec.kind === "design") designShown = true;
      view.style.animationDelay = Math.min(i * 40, 240) + "ms";
      frag.append(view);
    });
    if (!designShown && (s.palette.length || s.fonts.length || s.design)) {
      const panel = designPanel(s, true);
      if (panel) {
        const view = h("section", { class: "section design", id: "design-dna" },
          h("div", { class: "section-head" }, h("span", { class: "section-icon", html: icon("design") }), h("h2", { text: "Design" })), panel);
        frag.append(view);
      }
    }
    if (seq !== renderSeq) return;
    const y = window.scrollY;
    main.replaceChildren(frag);
    window.scrollTo(0, y);
    renderToc(s);
  }

  function renderToc(s) {
    const toc = $("#toc");
    const links = [h("div", { class: "toc-label", text: "On this plan" })];
    main.querySelectorAll("section.section").forEach((sec) => {
      const title = sec.querySelector("h2");
      if (!title) return;
      const steps = sec.querySelectorAll(".step").length;
      const done = sec.querySelectorAll(".step.done").length;
      links.push(h("a", { href: "#" + sec.id }, h("span", { text: title.textContent }), steps ? h("span", { class: "count", text: `${done}/${steps}` }) : null));
    });
    toc.replaceChildren(...links);
    const byId = new Map([...toc.querySelectorAll("a")].map((a) => [a.getAttribute("href").slice(1), a]));
    if (renderToc.io) renderToc.io.disconnect();
    renderToc.io = new IntersectionObserver((entries) => {
      for (const e of entries) {
        if (e.isIntersecting) {
          byId.forEach((a) => a.classList.remove("on"));
          const a = byId.get(e.target.id);
          if (a) a.classList.add("on");
        }
      }
    }, { rootMargin: "-80px 0px -65% 0px" });
    main.querySelectorAll("section.section").forEach((sec) => renderToc.io.observe(sec));
  }

  // ---- The whole-plan editor ----------------------------------------------

  const source = $("#source-text");
  let previewTimer = 0;

  function setEditing(on) {
    if (on === editing) return;
    if (!on && source.value !== state.markdown && !confirm("Drop your changes to the plan?")) return;
    editing = on;
    $("#layout").classList.toggle("editing", on);
    $("#source").hidden = !on;
    if (on) {
      source.value = state.markdown;
      $("#source-state").textContent = "";
      $("#source-state").classList.remove("dirty");
      source.focus();
    } else {
      shown = state;
      if (stale) refresh();
    }
    render();
  }

  source.addEventListener("input", () => {
    const dirty = source.value !== state.markdown;
    $("#source-state").textContent = dirty ? "Unsaved" : "";
    $("#source-state").classList.toggle("dirty", dirty);
    clearTimeout(previewTimer);
    previewTimer = setTimeout(async () => {
      try {
        shown = await api("api/preview", { markdown: source.value });
        render();
      } catch { /* keep the last view */ }
    }, 260);
  });
  source.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "s") { e.preventDefault(); $("#source-save").click(); }
    if (e.key === "Tab" && !e.shiftKey) { e.preventDefault(); source.setRangeText("  ", source.selectionStart, source.selectionEnd, "end"); }
    if (e.key === "Escape") setEditing(false);
  });
  $("#source-save").addEventListener("click", async () => {
    if (await save(source.value, state.status === "waiting" ? "Saved. SpinUI will build this version." : "Plan saved")) {
      editing = true; // keep the editor open on the saved text
      source.value = state.markdown;
      $("#source-state").textContent = "Saved";
      $("#source-state").classList.remove("dirty");
      shown = state;
      render();
    }
  });
  $("#source-cancel").addEventListener("click", () => setEditing(false));
  $("#edit").addEventListener("click", () => setEditing(!editing));

  // ---- Decisions ----------------------------------------------------------

  $("#approve").addEventListener("click", async () => {
    if (busy) return;
    if (editing && source.value !== state.markdown && !(await save(source.value))) return;
    busy = true;
    try {
      await api("api/decide", { action: "approve", markdown: state.markdown });
      toast("Approved. SpinUI is building it now.");
      tell("decided", { approve: true, markdown: state.markdown });
      if (editing) setEditing(false);
    } catch (e) {
      toast(e.message, true);
      refresh();
    } finally {
      busy = false;
    }
  });
  $("#changes").addEventListener("click", () => {
    $("#changes-notes").value = "";
    $("#changes-dialog").showModal();
    $("#changes-notes").focus();
  });
  $("#changes-cancel").addEventListener("click", () => $("#changes-dialog").close());
  $("#changes-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const notes = $("#changes-notes").value.trim();
    if (!notes) return;
    $("#changes-dialog").close();
    try {
      const markdown = editing ? source.value : state.markdown;
      await api("api/decide", { action: "changes", markdown, notes });
      toast("Sent. SpinUI is revising the plan.");
      tell("decided", { approve: false, markdown, notes });
      if (editing) { editing = false; $("#layout").classList.remove("editing"); $("#source").hidden = true; }
    } catch (err) {
      toast(err.message, true);
    }
  });

  // ---- Theme, lightbox, keys ----------------------------------------------

  // The IDE is dark, so in its Plan tab the page starts dark too.
  const savedTheme = localStorage.getItem("spinui-plan-theme") || (embedded ? "dark" : "");
  if (savedTheme) document.documentElement.dataset.theme = savedTheme;
  const popout = $("#popout");
  if (popout && embedded) {
    popout.href = location.pathname; // the same page, in a tab of its own
    popout.hidden = false;
  }
  $("#theme").addEventListener("click", () => {
    const next = dark() ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    localStorage.setItem("spinui-plan-theme", next);
    render(); // diagrams pick up the new colours
  });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => { if (document.documentElement.dataset.theme === "auto") render(); });

  const closeLightbox = () => { $("#lightbox").hidden = true; $("#lightbox-img").removeAttribute("src"); };
  $("#lightbox").addEventListener("click", (e) => { if (e.target.id !== "lightbox-img") closeLightbox(); });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !$("#lightbox").hidden) closeLightbox();
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName) || document.activeElement.isContentEditable;
    if (!typing && !e.metaKey && !e.ctrlKey && !e.altKey && e.key === "e" && state && state.status !== "none") { e.preventDefault(); setEditing(true); }
  });
  $("#banner-reload").addEventListener("click", () => {
    if (editing && source.value !== state.markdown && !confirm("Drop your changes and show the new plan?")) return;
    editing = false;
    $("#layout").classList.remove("editing");
    $("#source").hidden = true;
    refresh();
  });

  // ---- Loading and live updates ---------------------------------------------

  async function refresh() {
    try {
      const next = await api("api/plan");
      const changed = !state || next.version !== state.version || next.status !== state.status;
      state = next;
      stale = false;
      $("#banner").hidden = true;
      if (!editing) {
        shown = state;
        if (changed) render();
        else renderBar();
      }
    } catch (e) {
      if (!state) main.replaceChildren(h("div", { class: "empty" }, h("h1", { text: "Can't reach SpinUI" }), h("p", { text: "This page shows the plan from the SpinUI that opened it. Is it still running?" })));
    }
  }

  function listen() {
    const es = new EventSource("api/events");
    es.addEventListener("plan", async () => {
      if (editing) {
        const next = await api("api/plan").catch(() => null);
        if (next && next.version !== state.version) {
          stale = true;
          $("#banner").hidden = false;
          if (next.status !== state.status) { state.status = next.status; renderBar(); }
        }
        return;
      }
      refresh();
    });
    es.onerror = () => { /* EventSource reconnects by itself */ };
  }

  refresh().then(listen);
})();
