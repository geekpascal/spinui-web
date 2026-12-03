// Runs inside the page under test (Runtime.evaluate) after it has loaded and
// been scrolled through once. Returns {title, outline, problems, height}.
// Keep it self-contained: no globals are left behind.
(async (isPhone, screenW) => {
  const problems = [];
  const seen = new Set();
  const add = (kind, message, where) => {
    const key = kind + "|" + message + "|" + (where || "");
    if (seen.has(key) || problems.length >= 40) return;
    seen.add(key);
    problems.push({ kind, message, where: where || "" });
  };
  // The real screen width: on a phone Chrome zooms out to fit a page that is
  // too wide, which would hide the overflow from innerWidth.
  const vw = screenW || window.innerWidth;

  const classOf = (el) =>
    (typeof el.className === "string" ? el.className : el.getAttribute("class") || "").trim();
  const describe = (el) => {
    if (!el || el.nodeType !== 1) return "";
    let s = el.tagName.toLowerCase();
    if (el.id) s += "#" + el.id;
    const cls = classOf(el).split(/\s+/).filter(Boolean).slice(0, 2);
    if (cls.length) s += "." + cls.join(".");
    const label = el.getAttribute("aria-label") || el.getAttribute("title") || el.getAttribute("alt") || "";
    const text = (el.innerText || "").trim().replace(/\s+/g, " ").slice(0, 40);
    if (label) s += ` "${label.slice(0, 40)}"`;
    else if (text) s += ` "${text}"`;
    return s;
  };
  const shown = (el) => (el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true }) : true);

  // Any CSS colour (rgb, hex, oklch, color-mix…) to [r, g, b, a] via a canvas.
  const cv = document.createElement("canvas");
  cv.width = cv.height = 1;
  const cx = cv.getContext("2d", { willReadFrequently: true });
  const rgba = (c) => {
    if (!c || c === "transparent") return [0, 0, 0, 0];
    cx.clearRect(0, 0, 1, 1);
    cx.fillStyle = "rgba(0,0,0,0)";
    cx.fillStyle = c;
    cx.fillRect(0, 0, 1, 1);
    const d = cx.getImageData(0, 0, 1, 1).data;
    return [d[0], d[1], d[2], d[3] / 255];
  };
  const over = (top, under) => {
    const a = top[3];
    return [0, 1, 2].map((i) => top[i] * a + under[i] * (1 - a)).concat(1);
  };
  const hex = (c) => "#" + c.slice(0, 3).map((v) => Math.round(v).toString(16).padStart(2, "0")).join("");
  const lum = (c) => {
    const f = (v) => {
      v /= 255;
      return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * f(c[0]) + 0.7152 * f(c[1]) + 0.0722 * f(c[2]);
  };
  const contrast = (a, b) => {
    const l1 = lum(a), l2 = lum(b);
    return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
  };

  // The solid colour behind an element, or null when an image or gradient
  // is in the way (then we can't judge contrast).
  const backgroundOf = (el) => {
    const layers = [];
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) {
      const st = getComputedStyle(n);
      if (st.backgroundImage && st.backgroundImage !== "none") return null;
      const c = rgba(st.backgroundColor);
      if (c[3] > 0) {
        layers.push(c);
        if (c[3] >= 0.99) break;
      }
    }
    let base = [255, 255, 255, 1];
    for (let i = layers.length - 1; i >= 0; i--) base = over(layers[i], base);
    return base;
  };
  const ownOpacity = (n) => parseFloat(getComputedStyle(n).opacity || "1");
  const opacityOf = (el) => {
    let o = 1;
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) o *= ownOpacity(n);
    return o;
  };

  // Text and icons at opacity near 0 are mostly hidden on purpose (a hover
  // arrow, a closed tab, a line that fades in on a timer), so they aren't
  // reported where they're found. noteHidden keeps the element doing the
  // hiding, and "Things that never show" below decides which are stuck.
  const hiders = new Map(); // the faded element → something inside it we found
  const noteHidden = (el) => {
    let hider = null, low = 1;
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) {
      const o = ownOpacity(n);
      if (o < low) { low = o; hider = n; }
    }
    if (hider && !hiders.has(hider) && hiders.size < 40) hiders.set(hider, el);
  };

  // ── Images ───────────────────────────────────────────────────────────────
  let imgTotal = 0, imgBroken = 0;
  for (const img of document.images) {
    if (!shown(img)) continue;
    imgTotal++;
    const src = img.currentSrc || img.getAttribute("src") || "";
    if (!src) {
      imgBroken++;
      add("broken-image", "An image has no src, so it shows nothing", describe(img));
    } else if (img.complete && img.naturalWidth === 0) {
      imgBroken++;
      add("broken-image", `Image didn't load: ${src.slice(0, 160)}`, describe(img));
    }
  }

  // ── Icons ────────────────────────────────────────────────────────────────
  const failedFonts = new Set();
  if (document.fonts) document.fonts.forEach((f) => { if (f.status === "error") failedFonts.add(f.family.replace(/["']/g, "")); });

  const ICON_SEL = [
    "svg", "[data-lucide]", "[data-feather]", "ion-icon", "iconify-icon", "[data-icon]",
    "i[class]", "span[class*='icon']", "span[class*='fa-']", "span[class*='bi-']",
    ".material-icons", ".material-icons-outlined", ".material-icons-round", "[class*='material-symbols']",
  ].join(",");
  const DRAWABLE = "path,circle,rect,line,polyline,polygon,ellipse,use,text,image";
  const glyphOf = (el) => {
    for (const pseudo of ["::before", "::after"]) {
      const c = getComputedStyle(el, pseudo).content;
      if (c && c !== "none" && c !== "normal" && c !== '""' && c !== "''") return c;
    }
    return "";
  };
  const fontFamily = (el) => getComputedStyle(el).fontFamily.split(",")[0].replace(/["']/g, "").trim();
  const iconName = (el) => {
    const d = el.getAttribute("data-lucide") || el.getAttribute("data-feather") || el.getAttribute("data-icon") || el.getAttribute("name") || el.getAttribute("icon");
    if (d) return d;
    const m = classOf(el).match(/\b(fa-[a-z0-9-]+|bi-[a-z0-9-]+|icon-[a-z0-9-]+)\b/g);
    if (m) return m.filter((c) => !/^fa-(solid|regular|brands|light|thin|duotone|sharp|fw|lg|xl|2x|3x)$/.test(c)).join(" ") || m[0];
    return (el.textContent || "").trim().slice(0, 30) || classOf(el).split(/\s+/).slice(0, 2).join(" ") || el.tagName.toLowerCase();
  };
  // An empty <i> or <span> drawn by its box (a colour bar, a dot, a divider)
  // is a CSS shape, not an icon whose font is missing.
  const boxPainted = (st) =>
    rgba(st.backgroundColor)[3] > 0.05 ||
    (st.boxShadow && st.boxShadow !== "none") ||
    ["Top", "Right", "Bottom", "Left"].some((s) => parseFloat(st[`border${s}Width`]) > 0 && rgba(st[`border${s}Color`])[3] > 0.05);
  const isShape = (el) => {
    if (boxPainted(getComputedStyle(el))) return true;
    for (const pseudo of ["::before", "::after"]) {
      const ps = getComputedStyle(el, pseudo);
      if (ps.content && ps.content !== "none" && ps.content !== "normal" && boxPainted(ps)) return true;
    }
    return false;
  };
  const owner = (el) => el.closest("button, a, [role=button], label, li, h1, h2, h3, .card") || el;
  const iconProblem = (el, msg) => add("icon", msg, describe(owner(el)) + (owner(el) !== el ? " → " + describe(el) : ""));

  const colourCheck = (el, colour) => {
    if (opacityOf(el) < 0.15) {
      noteHidden(el);
      return;
    }
    const bg = backgroundOf(el);
    if (!bg || colour[3] < 0.05) return;
    const fg = over(colour, bg);
    if (contrast(fg, bg) < 1.35) {
      iconProblem(el, `Icon is the same colour as its background (${hex(fg)} on ${hex(bg)}), so it's invisible`);
    }
  };

  for (const el of document.querySelectorAll(ICON_SEL)) {
    if (el.closest("svg") && el.tagName.toLowerCase() !== "svg") continue; // parts of an svg
    if (el.tagName.toLowerCase() === "svg" && el.parentElement && el.parentElement.closest("svg")) continue;
    if (!shown(el)) continue;
    const tag = el.tagName.toLowerCase();
    const r = el.getBoundingClientRect();

    if (tag !== "svg" && el.querySelector("svg, img")) continue; // a wrapper; its icon is checked itself

    if (tag !== "svg" && el.hasAttribute("data-lucide")) {
      iconProblem(el, `Lucide icon "${el.getAttribute("data-lucide")}" was never drawn: lucide.createIcons() didn't run. Fix: just before </body>, add <script src="https://unpkg.com/lucide@latest"></script><script>lucide.createIcons();</script> (that exact URL), or replace the tag with an inline <svg>`);
      continue;
    }
    if (tag !== "svg" && el.hasAttribute("data-feather")) {
      iconProblem(el, `Feather icon "${el.getAttribute("data-feather")}" was never drawn: feather.replace() didn't run. Fix: just before </body>, add <script src="https://unpkg.com/feather-icons"></script><script>feather.replace();</script> (that exact URL), or replace the tag with an inline <svg>`);
      continue;
    }
    if ((tag === "ion-icon" || tag === "iconify-icon") && !customElements.get(tag)) {
      iconProblem(el, `<${tag}> "${iconName(el)}" shows nothing: its script didn't load`);
      continue;
    }

    if (tag === "svg") {
      if (r.width < 1 || r.height < 1) {
        if (el.closest("button, a, [role=button]")) iconProblem(el, "Icon (svg) has no size, so it shows nothing");
        continue;
      }
      const parts = el.querySelectorAll(DRAWABLE);
      if (!parts.length) {
        iconProblem(el, "Icon (svg) is empty: it has no shapes inside");
        continue;
      }
      for (const u of el.querySelectorAll("use")) {
        const ref = u.getAttribute("href") || u.getAttribute("xlink:href") || "";
        if (ref.startsWith("#") && !document.getElementById(ref.slice(1))) {
          iconProblem(el, `Icon points at a missing symbol ${ref}`);
        }
      }
      const p = parts[0];
      const ps = getComputedStyle(p);
      const stroked = ps.stroke && ps.stroke !== "none" && parseFloat(ps.strokeWidth || "0") > 0;
      const paint = stroked ? ps.stroke : ps.fill;
      if (paint && !paint.startsWith("url(") && paint !== "none") colourCheck(el, rgba(paint));
      continue;
    }

    // Font / class icons: <i class="fa-solid fa-moon">, <span class="material-icons">home</span>…
    const cls = classOf(el);
    const looksIcon = /\b(fa|fas|far|fab|fal|fa-[a-z]+|bi|bi-[a-z0-9-]+|material-icons[a-z-]*|material-symbols[a-z-]*|icon|icons|glyphicon[a-z-]*|ti|ti-[a-z-]+|ri-[a-z0-9-]+|bx|bx-[a-z-]+|las|la-[a-z-]+)\b/.test(cls);
    if (!looksIcon && !(tag === "i" && !(el.textContent || "").trim())) continue;
    const st = getComputedStyle(el);
    const glyph = glyphOf(el);
    const text = (el.textContent || "").trim();
    const painted = glyph || text || (st.backgroundImage && st.backgroundImage !== "none") || (st.maskImage && st.maskImage !== "none") || (st.webkitMaskImage && st.webkitMaskImage !== "none");
    if (!painted) {
      if (r.width < 1 && !el.closest("button, a, [role=button]") && !looksIcon) continue;
      if (!looksIcon && isShape(el)) continue;
      const lib = /\bfa/.test(cls) ? "Font Awesome" : /\bbi\b|bi-/.test(cls) ? "Bootstrap Icons" : /material/.test(cls) ? "Material" : "The";
      iconProblem(el, `${lib} icon "${iconName(el)}" has no glyph: its stylesheet didn't load, or the class name isn't in the version linked`);
      continue;
    }
    const fam = fontFamily(el);
    if (/material/i.test(fam) && text && document.fonts && !document.fonts.check(`24px "${fam}"`)) {
      iconProblem(el, `The "${fam}" icon font didn't load, so the icon shows as the word "${text.slice(0, 20)}"`);
      continue;
    }
    const glyphFam = glyph ? getComputedStyle(el, "::before").fontFamily.split(",")[0].replace(/["']/g, "").trim() : fam;
    if (failedFonts.has(glyphFam)) {
      iconProblem(el, `Icon font "${glyphFam}" failed to load, so "${iconName(el)}" shows as an empty box`);
      continue;
    }
    colourCheck(el, rgba(glyph ? getComputedStyle(el, "::before").color : st.color));
  }

  // ── Fonts ────────────────────────────────────────────────────────────────
  for (const fam of failedFonts) add("font", `Font "${fam}" failed to load`, "");

  // ── Text you can't read ──────────────────────────────────────────────────
  const checked = new Set();
  let faint = 0;
  const walker = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(), count = 0; n && count < 3000; n = walker.nextNode(), count++) {
    if (!n.textContent || n.textContent.trim().length < 2) continue;
    const el = n.parentElement;
    if (!el || checked.has(el)) continue;
    checked.add(el);
    if (el.closest("svg, script, style, noscript, [aria-hidden=true], .sr-only, .visually-hidden")) continue;
    if (!shown(el)) continue;
    const r = el.getBoundingClientRect();
    if (r.width < 1 || r.height < 1) continue;
    let clipText = false;
    for (let p = el, i = 0; p && i < 3; p = p.parentElement, i++) {
      const s = getComputedStyle(p);
      if (s.webkitBackgroundClip === "text" || s.backgroundClip === "text" || /rgba?\(0, 0, 0, 0\)|transparent/.test(s.webkitTextFillColor || "")) { clipText = true; break; }
    }
    if (clipText) continue;
    if (opacityOf(el) < 0.2) {
      noteHidden(el);
      continue;
    }
    const st = getComputedStyle(el);
    const bg = backgroundOf(el);
    if (!bg) continue;
    const fg = over(rgba(st.color), bg);
    const ratio = contrast(fg, bg);
    if (ratio < 1.6 && ++faint <= 6) {
      add("contrast", `Text is almost the same colour as its background (${hex(fg)} on ${hex(bg)}, ${ratio.toFixed(1)}:1)`, describe(el));
    }
  }

  // ── Fits the screen ──────────────────────────────────────────────────────
  if (isPhone && !document.querySelector('meta[name="viewport"]')) {
    add("viewport", 'No <meta name="viewport" content="width=device-width, initial-scale=1"> tag, so phones show the desktop layout shrunk down', "");
  } else {
    const docW = Math.max(document.documentElement.scrollWidth, document.body ? document.body.scrollWidth : 0);
    const offenders = [];
    for (const el of (document.body || document.documentElement).querySelectorAll("*")) {
      const r = el.getBoundingClientRect();
      if (r.right <= vw + 2 || r.width < 1) continue;
      const pos = getComputedStyle(el).position;
      if (r.left >= vw - 1 && pos === "fixed") continue; // an off-screen drawer
      if (!shown(el)) continue;
      let clipped = false;
      for (let p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
        const ox = getComputedStyle(p).overflowX;
        if (ox !== "visible") { clipped = true; break; }
      }
      if (!clipped) offenders.push(el);
    }
    const outer = offenders.filter((el) => !offenders.some((o) => o !== el && o.contains(el)));
    const list = outer.slice(0, 4).map((el) => `${describe(el)} (${Math.round(el.getBoundingClientRect().width)}px wide, ends at ${Math.round(el.getBoundingClientRect().right)}px)`).join("; ");
    if (docW > vw + 2) {
      add("overflow", `The page is ${docW}px wide on a ${vw}px screen, so it scrolls sideways`, list);
    } else if (outer.some((el) => el.getBoundingClientRect().left < vw - 1)) {
      add("overflow", `Content runs past the right edge of the ${vw}px screen and is cut off`, list);
    }
  }

  // ── The same part twice ──────────────────────────────────────────────────
  // An edit applied twice leaves a whole section on the page two times. The
  // copies a slider or ticker makes are aria-hidden, so they don't count.
  {
    const firstOf = new Map();
    const reported = [];
    const blocks = (document.body || document.documentElement).querySelectorAll("section, article, aside, div, ul, ol, table, form");
    for (let i = 0; i < blocks.length && i < 2000; i++) {
      const el = blocks[i];
      if (reported.some((r) => r.contains(el))) continue;
      if (el.closest("[aria-hidden=true], template") || !el.querySelector("h1, h2, h3, h4") || !shown(el)) continue;
      const text = (el.innerText || "").trim().replace(/\s+/g, " ");
      if (text.length < 60) continue;
      const key = el.tagName + "|" + classOf(el) + "|" + text;
      const first = firstOf.get(key);
      if (!first) {
        firstOf.set(key, el);
      } else if (!first.contains(el)) {
        add("repeat", `The same part of the page is there twice ("${text.slice(0, 50)}…"): an edit probably added it again. Keep one copy and remove the other`, describe(el));
        reported.push(first, el);
      }
    }
  }

  // ── Things that never show ───────────────────────────────────────────────
  // Of the faded-out things found above, the bug is a fade-in whose trigger
  // never fires: the class it waits for is never added, its script didn't
  // load, or its @keyframes are missing, so a whole section stays invisible.
  // Anything that shows on hover, in an open tab, on a timer or when it
  // scrolls into view is hidden on purpose and let go. Anything with no sign
  // that it should ever show is let go too: better quiet than wrong.
  if (hiders.size) {
    const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
    const frame = () => Promise.race([new Promise((r) => requestAnimationFrame(() => r())), sleep(100)]);
    const tryMatch = (el, sel) => { try { return el.matches(sel); } catch { return false; } };
    const tryClosest = (el, sel) => { try { return el.closest(sel); } catch { return null; } };
    const partsOf = (sel) => sel.split(/,(?![^(]*\))/).map((s) => s.trim()).filter(Boolean);
    const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const token = (t) => new RegExp(esc(t) + "(?![\\w-])", "g");
    const compounds = (s) => s.trim().split(/\s*[>+~]\s*|\s+/).filter(Boolean);
    const nameOf = (el) => {
      let s = el.tagName.toLowerCase();
      if (el.id) s += "#" + el.id;
      const cls = classOf(el).split(/\s+/).filter(Boolean).slice(0, 2);
      return cls.length ? s + "." + cls.join(".") : s;
    };

    // Every rule that sets opacity, and how far each @keyframes ends.
    const rules = []; // {sel, show}
    const keyframes = new Map(); // name → opacity at the end (NaN: it doesn't set one)
    let unreadable = false;
    const walk = (list) => {
      for (const r of list) {
        if (r.styleSheet) { try { walk(r.styleSheet.cssRules); } catch { unreadable = true; } continue; } // @import
        if (r instanceof CSSKeyframesRule) {
          const end = r.findRule("100%") || r.findRule("to");
          keyframes.set(r.name, end ? parseFloat(end.style.opacity) : NaN);
        } else if (r.selectorText && r.style) {
          const o = r.style.getPropertyValue("opacity").trim();
          const v = parseFloat(o) / (o.endsWith("%") ? 100 : 1);
          if (!Number.isNaN(v)) rules.push({ sel: r.selectorText, show: v >= 0.5 });
        } else if (r.cssRules) {
          walk(r.cssRules); // @media, @supports, @layer
        }
      }
    };
    for (const sheet of document.styleSheets) {
      try { walk(sheet.cssRules); } catch { unreadable = true; } // another site's stylesheet
    }

    // Shown on hover or focus, or when a menu, tab or <details> opens.
    const STATE = /:(hover|focus-within|focus-visible|focus|active|checked|target|popover-open|open)\b|\[(open|aria-expanded|aria-selected|aria-pressed|aria-current|aria-hidden|data-state|data-active|data-open)(=[^\]]*)?\]/;
    const STATE_ALL = new RegExp(STATE.source, "g");
    const onInteraction = (h) => rules.some((r) => r.show &&
      partsOf(r.sel).some((s) => STATE.test(s) && tryMatch(h, s.replace(STATE_ALL, "").trim() || "*")));

    // A closed tab, an inactive slide: another one just like it is showing.
    const peerShowing = (h) => {
      const cls = classOf(h).split(/\s+/).filter(Boolean);
      if (!cls.length) return false;
      let n = 0;
      for (const p of document.querySelectorAll(h.tagName.toLowerCase() + cls.map((c) => "." + CSS.escape(c)).join(""))) {
        if (p === h || p.contains(h) || h.contains(p)) continue;
        if (++n > 60) break;
        if (shown(p) && (opacityOf(p) >= 0.5 || p.getAnimations().length)) return true;
      }
      return false;
    };

    // The class that would show h, from a rule such as .reveal.visible
    // {opacity:1} or .fade:not(.show) {opacity:0}, and where it would go.
    const OPENS = /^(is-|has-)?(open|opened|expanded|selected|checked|pressed|toggled|current|hover|hovered|focus|focused|menu-open|dropdown-open|nav-open)$/;
    const REVEALS = /reveal|fade|animat|appear|in-?view|visible|show|scroll|enter|load|ready|aos|slide|zoom|active|done|\bin\b/i;
    const waitsFor = (h) => {
      const found = [];
      for (const r of rules) {
        for (const s of partsOf(r.sel)) {
          if (STATE.test(s)) continue;
          if (!r.show) {
            const not = s.match(/:not\(\.([\w-]+)\)/);
            if (not && tryMatch(h, s)) found.push({ cls: not[1], on: h, sel: s });
            continue;
          }
          if (tryMatch(h, s)) continue;
          for (const t of new Set(s.match(/\.[\w-]+/g) || [])) {
            const without = s.replace(token(t), "").trim();
            if (!without || !tryMatch(h, without)) continue;
            let on = h;
            const comps = compounds(s);
            if (!token(t).test(comps[comps.length - 1])) {
              // It goes on a parent: the one matching the rest of its part.
              const comp = comps.find((c) => token(t).test(c)) || "";
              const rest = comp.replace(token(t), "");
              on = (rest && h.parentElement && tryClosest(h.parentElement, rest)) || h.parentElement || h;
            }
            found.push({ cls: t.slice(1), on, sel: s });
          }
        }
      }
      return found;
    };
    const hiddenBy = (h) => {
      const inline = (h.getAttribute("style") || "").match(/opacity\s*:\s*([\d.]+)/);
      if (inline && parseFloat(inline[1]) < 0.5) return "its style attribute";
      let by = "";
      for (const r of rules) {
        if (r.show) continue;
        const s = partsOf(r.sel).find((s) => tryMatch(h, s));
        if (s) by = s;
      }
      return by;
    };

    // Scrolls h into view and watches: a script adding a class, a fade
    // starting, or h showing means whatever reveals it works.
    const reacts = async (h) => {
      let moved = false;
      const mo = new MutationObserver((list) => {
        for (const m of list) {
          const t = m.target;
          if (t === h || (m.attributeName === "class" && t.contains(h) && t !== document.body && t !== document.documentElement)) moved = true;
        }
      });
      mo.observe(document.documentElement, { subtree: true, attributes: true, attributeFilter: ["class", "style"] });
      h.scrollIntoView({ block: "center", behavior: "instant" });
      await frame();
      await frame();
      await sleep(300);
      mo.disconnect();
      return moved || ownOpacity(h) >= 0.5 || h.getAnimations().length > 0;
    };

    const stuck = [];
    let probes = 0;
    for (const h of hiders.keys()) {
      if (!h.isConnected || !shown(h) || h.getAnimations().length) continue; // fading now, or waiting its turn
      const st = getComputedStyle(h);
      if ((st.position === "absolute" || st.position === "fixed") && st.pointerEvents === "none") continue; // a tooltip or menu
      if (onInteraction(h) || peerShowing(h)) continue;

      let why = null;
      const anim = st.animationName.split(",")[0].trim();
      if (anim && anim !== "none") {
        const end = keyframes.get(anim);
        if (!keyframes.has(anim)) { if (!unreadable) why = { kind: "keyframes", name: anim }; }
        else if (end >= 0.5) why = { kind: "fill", name: anim };
        else if (!Number.isNaN(end)) continue; // it fades out and stays out
      }
      if (!why && h.hasAttribute("data-aos")) {
        if (typeof window.AOS === "undefined") why = { kind: "aos-missing" };
        else if (!h.classList.contains("aos-init")) why = { kind: "aos-init" };
      }
      if (!why) {
        const waits = waitsFor(h);
        if (waits.some((w) => OPENS.test(w.cls))) continue; // it opens on a click
        const w = waits.find((w) => REVEALS.test(w.cls));
        if (w) why = { kind: "class", ...w };
        else if (!waits.length && REVEALS.test(classOf(h) + " " + hiddenBy(h))) why = { kind: "script" };
      }
      if (!why) continue;
      if (probes++ >= 8) break;
      if (await reacts(h)) continue;
      stuck.push({ h, why, by: hiddenBy(h) });
    }
    if (probes) {
      scrollTo(0, 0);
      await sleep(250);
    }

    const groups = new Map();
    for (const s of stuck) {
      const key = [s.why.kind, s.why.cls, s.why.name, s.by, s.why.on && s.why.on !== s.h ? nameOf(s.why.on) : ""].join("|");
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key).push(s);
    }
    for (const list of groups.values()) {
      const { h, why, by } = list[0];
      const n = list.length;
      const title = n > 1 ? `${n} parts of the page never show` : "This part of the page never shows";
      const it = n > 1 ? "they" : "it", s = n > 1 ? "" : "s";
      const css = by && by !== "its style attribute" ? by : "";
      const where = describe(h) + (n > 1 ? `, and ${n - 1} more like it` : "");
      const aos = h.getAttribute("data-aos");
      let msg;
      if (why.kind === "class") {
        const on = why.on === h ? `the element${n > 1 ? "s" : ""}` : nameOf(why.on);
        msg = `${title}: ${it} wait${s} at opacity 0 for a "${why.cls}" class that nothing adds, even after scrolling into view (${why.sel} would show ${n > 1 ? "them" : "it"}). Fix: add "${why.cls}" to ${on} once ${why.on === h && n > 1 ? "each" : "it"} scrolls into view (an IntersectionObserver that calls classList.add("${why.cls}")), or make sure the script meant to do that runs${css ? `. Without a script, remove opacity: 0 from ${css}` : ""}`;
      } else if (why.kind === "aos-missing") {
        msg = `${title}: ${it} use${s} AOS (data-aos="${aos}") but AOS's script never loaded, so ${it} stay${s} at opacity 0. Fix: just before </body>, add <script src="https://unpkg.com/aos@2.3.4/dist/aos.js"></script><script>AOS.init();</script> (that exact URL)`;
      } else if (why.kind === "aos-init") {
        msg = `${title}: ${it} use${s} AOS (data-aos="${aos}") but AOS.init() never ran, so ${it} stay${s} at opacity 0. Fix: call AOS.init() once, after aos.js has loaded`;
      } else if (why.kind === "keyframes") {
        msg = `${title}: the animation "${why.name}" doesn't exist (there's no @keyframes ${why.name}), so ${it} stay${s} at opacity 0. Fix: add @keyframes ${why.name} { from { opacity: 0 } to { opacity: 1 } }, or correct the name in the animation${css ? ` on ${css}` : ""}`;
      } else if (why.kind === "fill") {
        msg = `${n > 1 ? `${n} parts of the page show` : "This part of the page shows"} for a moment, then vanish${n > 1 ? "" : "es"}: the "${why.name}" animation ends and ${it} fall${s} back to opacity 0. Fix: add forwards to the animation${css ? ` on ${css}` : ""} (animation-fill-mode: forwards) so ${it} keep${s} the animation's last frame`;
      } else {
        msg = `${title}: ${n > 1 ? "they're" : "it's"} at opacity 0${by ? ` (set by ${by})` : ""} and nothing fades ${n > 1 ? "them" : "it"} in, even after scrolling into view. Fix: find the script meant to show ${n > 1 ? "them" : "it"} and make sure it runs${css ? `, or remove opacity: 0 from ${css} to show ${n > 1 ? "them" : "it"} without one` : ""}`;
      }
      add("hidden", msg, where);
    }
  }

  // ── Blank page ───────────────────────────────────────────────────────────
  const bodyText = (document.body && document.body.innerText || "").trim();
  if (bodyText.length < 3 && !document.querySelector("img, svg, canvas, video, iframe")) {
    add("blank", "The page shows nothing: no text and no images", "");
  }

  // ── Outline, for models that can't see the screenshot ───────────────────
  const texts = (sel, n) => [...document.querySelectorAll(sel)].filter(shown)
    .map((e) => (e.innerText || "").trim().replace(/\s+/g, " ").slice(0, 60)).filter(Boolean).slice(0, n);
  const bodySt = getComputedStyle(document.body || document.documentElement);
  const outline = [
    document.title ? `title "${document.title.slice(0, 80)}"` : "no <title>",
    texts("h1", 2).length ? `h1: ${texts("h1", 2).join(" | ")}` : "no h1",
    texts("h2", 8).length ? `h2: ${texts("h2", 8).join(" | ")}` : "",
    texts("nav a, header a", 8).length ? `nav: ${texts("nav a, header a", 8).join(" | ")}` : "",
    `${imgTotal} images${imgBroken ? ` (${imgBroken} broken)` : ""}, ${document.querySelectorAll("button").length} buttons, ${document.querySelectorAll("form").length} forms`,
    `page background ${hex(backgroundOf(document.body || document.documentElement) || [255, 255, 255])}, text ${hex(rgba(bodySt.color))}, font ${fontFamily(document.body || document.documentElement)}`,
  ].filter(Boolean).join("; ");

  const height = Math.max(document.documentElement.scrollHeight, document.body ? document.body.scrollHeight : 0);
  return { title: document.title || "", outline, problems, height };
})
