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
    edit: '<path d="M4 20h4L19 9l-4-4L4 16v4Z"/><path d="m13.5 6.5 4 4"/>',
    up: '<path d="m6 15 6-6 6 6"/>',
    down: '<path d="m6 9 6 6 6-6"/>',
    trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
    clipboard: '<rect x="8" y="3" width="8" height="4" rx="1"/><path d="M16 5h2a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h2"/>',
    arrow: '<path d="M8 16 16 8M9 8h7v7"/>',
  };
  const icon = (name) => `<svg viewBox="0 0 24 24" aria-hidden="true">${icons[name] || ""}</svg>`;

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

  // tidy makes a plan's lists lists and its blocks' text text, whatever the
  // server sent, so one that's missing can't stop the page drawing.
  function tidy(s) {
    if (!s || typeof s !== "object" || !("markdown" in s)) return;
    for (const k of ["palette", "fonts", "sections"]) if (!Array.isArray(s[k])) s[k] = [];
    if (s.design) for (const k of ["palette", "fonts"]) if (!Array.isArray(s.design[k])) s.design[k] = [];
    for (const sec of s.sections) {
      if (!Array.isArray(sec.blocks)) sec.blocks = [];
      for (const b of sec.blocks) for (const k of ["html", "text"]) if (typeof b[k] !== "string") b[k] = "";
    }
  }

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
      // The look of Mermaid's own docs: crisp outlined boxes with soft offset
      // shadows and mono labels, light or dark with the page.
      const mono = 'ui-monospace, Menlo, Monaco, Consolas, "Liberation Mono", monospace';
      m.initialize({
        startOnLoad: false,
        securityLevel: "strict",
        theme: dark() ? "redux-dark" : "redux",
        look: "neo",
        // Mono labels, as in those docs. The theme's own font isn't on most
        // machines, so it would fall back to Arial.
        fontFamily: mono,
        themeVariables: { fontFamily: mono },
        sequence: { mirrorActors: false },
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
        // Shrunk to fit: a click shows it at its actual size.
        requestAnimationFrame(() => {
          const shrunk = el.getBoundingClientRect().width < vb.width - 1;
          target.classList.toggle("can-zoom", shrunk);
          target.title = shrunk ? "Click for actual size" : "";
        });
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

  // What the plan waits on, or how far its build is.
  function stateOf(s) {
    if (!s || s.status === "none") return ["", "No plan yet"];
    if (s.status === "waiting") return ["waiting", "Waiting for your OK"];
    const { steps, done } = s.counts;
    if (steps > 0 && done === steps) return ["done", "Built"];
    if (steps > 0 && s.paused) return ["paused", `Paused · ${done} of ${steps}`];
    if (steps > 0) return ["building", `Building · ${done} of ${steps}`];
    return ["building", "Approved"];
  }

  function renderBar() {
    const s = shown || state;
    $("#project").textContent = (state && state.project) || "";
    const [cls, text] = stateOf(s);
    $("#status").replaceChildren(h("span", { class: "state " + cls, title: text }, h("span", { class: "dot" }), h("span", { class: "state-text", text })));
    const waiting = state && state.status === "waiting";
    $("#approve").hidden = !waiting;
    $("#changes").hidden = !waiting;
    $("#edit").hidden = !state || state.status === "none";
    $("#edit").setAttribute("aria-pressed", editing ? "true" : "false");
    document.title = (s && s.title ? s.title + " · " : "") + "Plan · SpinUI";
  }

  const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;

  // ids gives each heading a unique id from its words, for links to it.
  function idMaker() {
    const used = new Set();
    return (text) => {
      const base = String(text || "part").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "part";
      let id = base;
      for (let n = 2; used.has(id); n++) id = `${base}-${n}`;
      used.add(id);
      return id;
    };
  }

  // A heading with a # link to itself, as docs pages have.
  function heading(tag, title, id, ...extra) {
    return h(tag, { id, "data-title": title },
      h("a", { class: "header-anchor", href: "#" + id, "aria-label": `Link to ${title}`, text: "#" }), title, ...extra);
  }

  // The plan's summary: the words under its title, or a first section
  // called Overview or Summary. Its text is the page's opening paragraph.
  function leadOf(s) {
    const first = s.sections.find((x) => x.blocks.length);
    return first && first.kind === "overview" ? first : null;
  }

  // "Updated 12:53", or "Updated 3 Dec" for an older plan.
  function updatedText(iso) {
    const t = iso ? new Date(iso) : null;
    if (!t || isNaN(t)) return "";
    const today = t.toDateString() === new Date().toDateString();
    return "Updated " + (today
      ? t.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })
      : t.toLocaleDateString([], { day: "numeric", month: "short", year: t.getFullYear() === new Date().getFullYear() ? undefined : "numeric" }));
  }

  function docHeader(s) {
    const lead = leadOf(s);
    const lede = lead && lead.blocks.filter((b) => b.kind === "text").map((b) => b.html).join("");
    const c = s.counts;
    const scope = c.steps ? plural(c.steps, "step") + (c.phases > 1 ? ` in ${c.phases} phases` : "") : "";
    const meta = [scope, updatedText(s.updated)].filter(Boolean);
    const head = h("header", { class: "doc-header" },
      h("h1", { text: s.title || "Untitled plan" }),
      lede ? h("div", { class: "lede", html: lede }) : null,
      meta.length ? h("div", { class: "meta" }, meta.map((m) => h("span", { text: m }))) : null);
    if (s.status === "waiting") {
      head.append(h("div", { class: "custom-block tip" },
        h("p", { class: "custom-block-title", text: "Waiting for your OK" }),
        h("p", { text: "Read it through, then Approve & build. Or Request changes: SpinUI revises the plan and asks again. Nothing is built until you approve." })));
    } else if (c.steps) {
      const complete = c.done === c.steps;
      head.append(h("div", { class: "progress" + (complete ? " complete" : ""), role: "progressbar", "aria-valuemin": "0", "aria-valuemax": String(c.steps), "aria-valuenow": String(c.done), "aria-label": `${c.done} of ${c.steps} steps done` },
        h("span", { style: `width:${(100 * c.done) / c.steps}%` })));
      if (complete) {
        head.append(h("div", { class: "custom-block success" },
          h("p", { class: "custom-block-title", text: "Built" }),
          h("p", { text: "Every step of this plan is done." })));
      }
    }
    return head;
  }

  // A code block with a copy button, as docs pages show code.
  function codeBlock(text, lang) {
    const pre = h("pre", {}, h("code", { text }));
    const block = h("div", { class: "code-block" });
    const copy = h("button", { class: "copy", type: "button", title: "Copy code", "aria-label": "Copy code", html: icon("clipboard") });
    copy.addEventListener("click", async () => {
      const edit = block.querySelector("textarea");
      try {
        await navigator.clipboard.writeText(edit ? edit.value : pre.textContent);
        copy.classList.add("copied");
        copy.innerHTML = icon("check");
        setTimeout(() => { copy.classList.remove("copied"); copy.innerHTML = icon("clipboard"); }, 1600);
      } catch { toast("Couldn't copy", true); }
    });
    block.append(copy, ...(lang ? [h("span", { class: "code-lang", text: lang })] : []), pre);
    return block;
  }

  function swatchTile(sw) {
    const onWhite = contrast(sw.hex, "#ffffff"), onBlack = contrast(sw.hex, "#000000");
    const best = Math.max(onWhite, onBlack);
    const grade = best >= 7 ? "AAA" : best >= 4.5 ? "AA" : best >= 3 ? "AA large" : "Low";
    const tile = h("button", { class: "swatch", type: "button", title: `Copy ${sw.hex.toUpperCase()}` },
      h("span", { class: "swatch-chip", style: `background:${sw.hex}` }),
      h("span", { class: "swatch-meta" },
        h("span", { class: "swatch-name", text: sw.name || "Colour" }),
        h("span", { class: "swatch-hex", text: sw.hex }),
        h("span", { class: "swatch-aa", text: `${grade} · ${best.toFixed(1)}:1 on ${onWhite >= onBlack ? "white" : "black"}` })));
    tile.addEventListener("click", async () => {
      try { await navigator.clipboard.writeText(sw.hex.toUpperCase()); toast(`Copied ${sw.hex.toUpperCase()}`); } catch { toast(sw.hex.toUpperCase()); }
    });
    return tile;
  }

  function fontCard(name) {
    loadFont(name);
    const fam = `"${name.replace(/"/g, "")}", var(--font)`;
    return h("div", { class: "font" },
      h("div", { class: "font-aa", style: `font-family:${fam}`, text: "Aa" }),
      h("div", { class: "font-name", text: name }),
      h("div", { class: "font-sample", style: `font-family:${fam}`, text: "The quick brown fox jumps over the lazy dog" }));
  }

  function designPanel(s, own, ids) {
    const box = h("div", { class: "design-panel" });
    if (s.palette.length) box.append(heading("h3", "Palette", ids("palette")), h("div", { class: "palette" }, s.palette.map(swatchTile)));
    if (s.fonts.length) box.append(heading("h3", "Type", ids("type")), h("div", { class: "fonts" }, s.fonts.map(fontCard)));
    if (s.design && own) {
      const extra = s.design.palette.filter((p) => !s.palette.some((q) => q.hex === p.hex));
      const extraFonts = s.design.fonts.filter((f) => !s.fonts.includes(f));
      if (extra.length || extraFonts.length) {
        box.append(heading("h3", "From the project's design", ids("project-design")),
          h("p", { class: "dna-note" }, "Also in ", h("code", { text: s.design.path }), ", the project's own design."));
        if (extra.length) box.append(h("div", { class: "palette" }, extra.map(swatchTile)));
        if (extraFonts.length) box.append(h("div", { class: "fonts" }, extraFonts.map(fontCard)));
      }
    }
    return box.childNodes.length ? box : null;
  }

  // A diagram, drawn, with its code folded under it. The code can be
  // edited in place, the drawing following as you type.
  function diagramFigure(b, interactive) {
    const target = h("div", { class: "diagram", title: "" });
    target.addEventListener("click", () => {
      if (target.classList.contains("can-zoom") || target.classList.contains("zoomed")) target.classList.toggle("zoomed");
    });
    const block = codeBlock(b.text, "mermaid");
    if (interactive) {
      const foot = h("div", { class: "code-foot" });
      const edit = h("button", { type: "button", text: "Edit diagram" });
      edit.addEventListener("click", () => editDiagram(block, foot, target, b));
      foot.append(edit);
      block.append(foot);
    }
    drawDiagram(target, b.text);
    return h("figure", { class: "figure" }, target, h("details", { class: "details" }, h("summary", { text: "Code" }), block));
  }

  function editDiagram(block, foot, target, b) {
    const pre = block.querySelector("pre");
    if (!pre) return;
    const ta = h("textarea", { class: "code-edit", spellcheck: "false", "aria-label": "Diagram code" });
    ta.value = b.text;
    ta.rows = Math.min(24, Math.max(6, b.text.split("\n").length + 1));
    pre.replaceWith(ta);
    const save = h("button", { type: "button", title: "Save the diagram (⌘ + Enter)" }, "Save", h("span", { class: "play" }));
    const cancel = h("button", { type: "button", class: "quiet", text: "Cancel" });
    foot.replaceChildren(h("span", { text: "⌘ + Enter" }), h("span", { class: "sep" }), cancel, save);
    let t = 0, valid = true;
    const redraw = async () => { valid = await drawDiagram(target, ta.value); save.disabled = !valid; };
    ta.addEventListener("input", () => { clearTimeout(t); t = setTimeout(redraw, 220); });
    ta.addEventListener("keydown", (e) => {
      if (e.key === "Tab") { e.preventDefault(); ta.setRangeText("  ", ta.selectionStart, ta.selectionEnd, "end"); ta.dispatchEvent(new Event("input")); }
      if ((e.metaKey || e.ctrlKey) && (e.key === "Enter" || e.key === "s")) { e.preventDefault(); save.click(); }
      if (e.key === "Escape") cancel.click();
    });
    cancel.addEventListener("click", () => render()); // the diagram as it is
    save.addEventListener("click", () => { if (valid) replaceDiagram(b, ta.value); });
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
    const device = h("div", { class: "device " + which }, view);
    const fit = () => {
      const [w, ht] = devices[device.classList.contains("phone") ? "phone" : device.classList.contains("tablet") ? "tablet" : "desktop"];
      const scale = Math.min(1, view.clientWidth / w);
      frame.style.width = w + "px";
      frame.style.height = ht + "px";
      frame.style.transform = `scale(${scale})`;
      view.style.height = Math.round(ht * scale) + "px";
    };
    new ResizeObserver(fit).observe(view);
    const tabs = h("div", { class: "tabs", role: "group", "aria-label": "Screen size" });
    for (const d of ["desktop", "tablet", "phone"]) {
      const btn = h("button", { type: "button", "aria-pressed": d === which ? "true" : "false", title: `${devices[d][0]} px wide` },
        d === "desktop" ? "Desktop" : d === "tablet" ? "Tablet" : "Phone");
      btn.addEventListener("click", () => {
        deviceChoice[b.mockup] = d;
        device.className = "device " + d;
        tabs.querySelectorAll("button").forEach((x) => x.setAttribute("aria-pressed", x === btn ? "true" : "false"));
        requestAnimationFrame(fit);
        setTimeout(fit, 320);
      });
      tabs.append(btn);
    }
    tabs.append(h("span", { class: "spacer" }), h("a", { href: src, target: "_blank", rel: "noopener", title: "Open in a new tab" }, "Open", h("span", { html: icon("arrow") })));
    return h("figure", { class: "figure" },
      h("figcaption", { class: "figure-caption" }, h("b", { text: b.title || "Mockup" }), h("span", { class: "badge info", text: "live HTML" })),
      tabs, h("div", { class: "stage" }, device));
  }

  function snapshotFigure(b) {
    const img = h("img", { src: b.src, alt: b.title || "Snapshot", loading: "lazy", decoding: "async" });
    const fig = h("figure", { class: "snap" }, img, h("figcaption", { text: b.title || b.src }));
    img.addEventListener("error", () => fig.classList.add("broken"));
    fig.addEventListener("click", () => {
      $("#lightbox-img").src = b.src;
      $("#lightbox-img").alt = b.title || "";
      $("#lightbox-cap").textContent = b.title || "";
      $("#lightbox").hidden = false;
    });
    return fig;
  }

  function phasesView(b, interactive, firstOpen, ids) {
    const wrap = h("div", { class: "phases" });
    const named = b.phases.length > 1 || b.phases.some((p) => p.title);
    b.phases.forEach((p, pi) => {
      const done = p.steps.filter((x) => x.done).length;
      if (named) {
        const title = p.title || `Phase ${pi + 1}`;
        wrap.append(heading("h3", title, ids(title), h("span", { class: "phase-count", text: `${done} of ${p.steps.length}` })));
      }
      const list = h("ul", { class: "steps" });
      p.steps.forEach((st, si) => {
        const box = h("input", { type: "checkbox", "aria-label": st.text, checked: st.done, disabled: !interactive });
        box.addEventListener("change", () => setStepDone(st.line, box.checked));
        const text = h("span", { class: "step-text", html: st.html });
        if (st.line === firstOpen) text.append(h("span", { class: "badge", text: "Next" }));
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
        const input = h("input", { placeholder: "Add a step", "aria-label": `Add a step to ${p.title || "this phase"}` });
        input.addEventListener("keydown", (e) => {
          if (e.key === "Enter" && input.value.trim()) addStep(p.steps[p.steps.length - 1].line, input.value);
        });
        list.append(h("li", { class: "add-step" }, h("span", { html: icon("plus") }), input));
      }
      wrap.append(list);
    });
    return wrap;
  }

  function sectionView(sec, id, s, interactive, firstOpen, ownDesign, ids) {
    const kind = sec.kind || "other";
    const el = h("section", { class: "section " + kind });
    if (sec.title) {
      const head = heading("h2", sec.title, id);
      const steps = sec.blocks.flatMap((b) => (b.phases || []).flatMap((p) => p.steps));
      if (steps.length) head.dataset.count = `${steps.filter((x) => x.done).length}/${steps.length}`;
      el.append(head);
    }
    if (kind === "design") {
      const panel = designPanel(s, ownDesign, ids);
      if (panel) el.append(panel);
    }
    let gallery = null;
    for (const b of sec.blocks) {
      if (b.kind !== "snapshot") gallery = null;
      switch (b.kind) {
        case "text": if (b.html.trim()) el.append(h("div", { class: "prose", html: b.html })); break;
        case "diagram": el.append(diagramFigure(b, interactive)); break;
        case "mockup": el.append(mockupFigure(b, s)); break;
        case "snapshot":
          if (!gallery) { gallery = h("div", { class: "gallery" }); el.append(gallery); }
          gallery.append(snapshotFigure(b));
          break;
        case "steps": el.append(phasesView(b, interactive, firstOpen, ids)); break;
        case "code": el.append(codeBlock(b.text, b.lang)); break;
      }
    }
    return el;
  }

  // What the page shows of something it can't draw: a note, and the plan's
  // own text. The user is asked to approve the plan, so whatever goes wrong
  // here they can still read it.
  function undrawn(e, title, text) {
    console.error(e);
    const block = codeBlock(text.trim());
    block.classList.add("wrap");
    return [h("div", { class: "custom-block info" },
      h("p", { class: "custom-block-title", text: title }),
      h("p", { text: "Here's its text instead." })), block];
  }

  // A section as sectionView draws it, or its text when that fails.
  function sectionOrText(sec, s, interactive, firstOpen, ownDesign, ids) {
    const id = sec.title && ids(sec.title);
    try {
      return sectionView(sec, id, s, interactive, firstOpen, ownDesign, ids);
    } catch (e) {
      const text = s.markdown.split("\n").slice(
        Math.min(...sec.blocks.map((b) => b.start)), Math.max(...sec.blocks.map((b) => b.end))).join("\n");
      return h("section", { class: "section undrawn" },
        sec.title ? heading("h2", sec.title, id) : null,
        undrawn(e, "This part couldn't be drawn", text));
    }
  }

  function render() {
    renderBar();
    const s = shown || state;
    const seq = ++renderSeq;
    if (!s || s.status === "none" && !s.markdown) {
      main.replaceChildren(h("div", { class: "empty" },
        h("h1", { text: "No plan yet" }),
        h("p", { text: "Ask SpinUI to plan something, like “Plan a landing page for a running app”. The plan shows up here, with its diagrams, mockups and steps, as soon as it's ready." })));
      $("#toc").replaceChildren();
      return;
    }
    let frag;
    try {
      frag = drawPlan(s);
    } catch (e) {
      frag = document.createDocumentFragment();
      frag.append(h("header", { class: "doc-header" }, h("h1", { text: s.title || "Untitled plan" })),
        ...undrawn(e, "This plan couldn't be drawn", s.markdown));
    }
    if (seq !== renderSeq) return;
    const y = window.scrollY;
    main.replaceChildren(frag);
    window.scrollTo(0, y);
    renderToc();
  }

  // The plan as a page: its header, then each of its parts.
  function drawPlan(s) {
    const interactive = !editing && s === state;
    let firstOpen = -1;
    for (const sec of s.sections) for (const b of sec.blocks) for (const p of b.phases || []) for (const st of p.steps) if (!st.done && firstOpen < 0) firstOpen = st.line;

    const ids = idMaker();
    const frag = document.createDocumentFragment();
    frag.append(docHeader(s));
    let designShown = false;
    const lead = leadOf(s);
    s.sections.forEach((sec) => {
      if (sec === lead) {
        // Its words are the header's; anything else in it gets a section.
        const rest = sec.blocks.filter((b) => b.kind !== "text");
        if (!rest.length) return;
        sec = { ...sec, title: sec.title || "Plan", blocks: rest };
      }
      frag.append(sectionOrText(sec, s, interactive, firstOpen, !designShown, ids));
      if (sec.kind === "design") designShown = true;
    });
    if (!designShown && (s.palette.length || s.fonts.length || s.design)) {
      const panel = designPanel(s, true, ids);
      if (panel) frag.append(h("section", { class: "section design" }, heading("h2", "Design", ids("design")), panel));
    }
    return frag;
  }

  // "On this page": the plan's sections, and the parts within them.
  function renderToc() {
    const toc = $("#toc");
    const root = h("ul");
    let last = null, sub = null;
    for (const hd of main.querySelectorAll("h2[id], h3[id]")) {
      const a = h("a", { href: "#" + hd.id, title: hd.dataset.title || "" }, hd.dataset.title || hd.textContent,
        hd.dataset.count ? h("span", { class: "count", text: hd.dataset.count }) : null);
      if (hd.tagName === "H3" && last) {
        if (!sub) { sub = h("ul"); last.append(sub); }
        sub.append(h("li", {}, a));
      } else {
        last = h("li", {}, a);
        sub = null;
        root.append(last);
      }
    }
    if (!root.childNodes.length) { toc.replaceChildren(); return; }
    toc.replaceChildren(h("div", { class: "outline-marker" }), h("div", { class: "outline-title", text: "On this page" }), root);
    trackToc();
  }

  // The outline marks the part of the plan being read.
  function trackToc() {
    const links = [...$("#toc").querySelectorAll("a")];
    const marker = $("#toc .outline-marker");
    trackToc.update = () => {
      const line = $(".nav").getBoundingClientRect().bottom + 40;
      let current = null;
      for (const a of links) {
        const hd = document.getElementById(a.getAttribute("href").slice(1));
        if (hd && hd.getBoundingClientRect().top <= line) current = a;
      }
      if (links.length && window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2) current = links[links.length - 1];
      links.forEach((a) => a.classList.toggle("on", a === current));
      if (marker) {
        marker.style.opacity = current ? "1" : "0";
        if (current) marker.style.top = current.offsetTop + 7 + "px";
      }
    };
    if (!trackToc.bound) {
      trackToc.bound = true;
      addEventListener("scroll", () => trackToc.update(), { passive: true });
      addEventListener("resize", () => trackToc.update());
    }
    trackToc.update();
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
      // A preview still on its way would replace the plan just shown.
      clearTimeout(previewTimer);
      shown = state;
      // While editing, news of the plan only flagged a new version. Catch up
      // on the rest now: the OK, or the agent starting or stopping.
      refresh();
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
        const preview = await api("api/preview", { markdown: source.value });
        if (editing) {
          shown = preview;
          render();
        }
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

  // Light, as a docs page, unless the switch was set to dark.
  const savedTheme = localStorage.getItem("spinui-plan-theme");
  if (savedTheme === "light" || savedTheme === "dark") document.documentElement.dataset.theme = savedTheme;
  const syncSwitch = () => $("#theme").setAttribute("aria-checked", dark() ? "true" : "false");
  syncSwitch();
  const popout = $("#popout");
  if (popout && embedded) {
    popout.href = location.pathname; // the same page, in a tab of its own
    popout.hidden = false;
  }
  $("#theme").addEventListener("click", () => {
    const next = dark() ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    localStorage.setItem("spinui-plan-theme", next);
    syncSwitch();
    render(); // diagrams pick up the new colours
  });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => { if (document.documentElement.dataset.theme === "auto") { syncSwitch(); render(); } });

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
