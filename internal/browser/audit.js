// Runs inside the page under test (Runtime.evaluate) after it has loaded and
// been scrolled through once. Returns {title, outline, problems, height}.
// Keep it self-contained: no globals are left behind.
(async (isPhone, screenW) => {
  const problems = [];
  const seen = new Set();
  // fixes, when given, are the CSS changes that fix it (see fixOf below).
  const add = (kind, message, where, fixes) => {
    const key = kind + "|" + message + "|" + (where || "");
    if (seen.has(key) || problems.length >= 40) return;
    seen.add(key);
    const pr = { kind, message, where: where || "" };
    if (fixes && fixes.length) pr.fixes = fixes.slice(0, 3);
    problems.push(pr);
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
  // tag#id.class, for naming an element inside a sentence.
  const short = (el) => {
    let s = el.tagName.toLowerCase();
    if (el.id) s += "#" + el.id;
    const cls = classOf(el).split(/\s+/).filter(Boolean).slice(0, 2);
    return cls.length ? s + "." + cls.join(".") : s;
  };
  const snip = (t) => {
    const s = String(t || "").replace(/\s+/g, " ").trim();
    return s.length > 32 ? s.slice(0, 30).trim() + "…" : s;
  };
  const textOf = (el) => snip(el.innerText || el.textContent);
  const andList = (xs) => (xs.length < 2 ? xs.join("") : xs.slice(0, -1).join(", ") + " and " + xs[xs.length - 1]);

  // A fix is a CSS change on one element. check.go finds the rule that
  // gives the element props (at is a selector for it) and says which file
  // and line to change, and how: put set in place of what's there, or
  // beside it, or (add) in the element's own rule when nothing sets props.
  const pathOf = (el) => {
    const parts = [];
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) {
      if (n === document.documentElement) { parts.unshift("html"); break; }
      if (n.id && document.getElementById(n.id) === n) { parts.unshift("#" + CSS.escape(n.id)); break; }
      let i = 1;
      for (let s = n.previousElementSibling; s; s = s.previousElementSibling) i++;
      parts.unshift(`${CSS.escape(n.localName)}:nth-child(${i})`);
    }
    return parts.join(" > ");
  };
  // A selector for a new rule for el: its own, or with its parent's when
  // it's a bare tag (footer a, not every a on the page).
  const scopeOf = (el) => {
    const own = short(el);
    if (own !== el.localName) return own;
    if (el.localName === "img" && el.getAttribute("src") && !el.getAttribute("src").startsWith("data:")) return `img[src="${el.getAttribute("src").replace(/"/g, '\\"')}"]`;
    const up = el.parentElement;
    return !up || up === document.body || up === document.documentElement ? own : short(up) + " " + own;
  };
  const upOf = (el) => {
    const out = [];
    for (let n = el.parentElement; n && n !== document.documentElement && out.length < 8; n = n.parentElement) out.push(short(n));
    return out;
  };
  const fixOf = (el, props, set, more) => ({ at: pathOf(el), el: short(el), up: upOf(el), scope: scopeOf(el), props, set, ...(more || {}) });
  // Elements moving right now (a marquee, a pulse, a fade still running).
  const moving = (document.getAnimations ? document.getAnimations() : [])
    .filter((a) => a.playState === "running" && a.effect && a.effect.target)
    .map((a) => a.effect.target);
  const animating = (el) => moving.some((t) => t === el || (t.nodeType === 1 && t.contains(el)));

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
  const ratioText = (r) => (Math.floor(r * 10) / 10).toFixed(1) + ":1";

  // The colour nearest fg, in the same hue, that reaches need:1 on bg:
  // darker text on a light background, lighter on a dark one.
  const hslOf = ([r, g, b]) => {
    r /= 255; g /= 255; b /= 255;
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2;
    if (mx === mn) return [0, 0, l];
    const d = mx - mn, s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
    const h = mx === r ? (g - b) / d + (g < b ? 6 : 0) : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
    return [h / 6, s, l];
  };
  const rgbOf = (h, s, l) => {
    const q = l < 0.5 ? l * (1 + s) : l + s - l * s, p = 2 * l - q;
    const f = (t) => {
      t = (t + 1) % 1;
      return t < 1 / 6 ? p + (q - p) * 6 * t : t < 1 / 2 ? q : t < 2 / 3 ? p + (q - p) * (2 / 3 - t) * 6 : p;
    };
    return [f(h + 1 / 3), f(h), f(h - 1 / 3)].map((v) => Math.round(Math.min(1, Math.max(0, v)) * 255));
  };
  const passing = (fg, bg, need) => {
    const [h, s, l] = hslOf(fg);
    const along = (dir) => {
      for (let k = 1; k <= 100; k++) {
        const L = Math.round((l + dir * k / 100) * 1000) / 1000;
        if (L < 0 || L > 1) break;
        const c = rgbOf(h, s, L);
        if (contrast(c, bg) >= need) return c;
      }
      return null;
    };
    const dir = lum(fg) <= lum(bg) ? -1 : 1;
    return along(dir) || along(-dir) || (contrast([0, 0, 0], bg) >= contrast([255, 255, 255], bg) ? [0, 0, 0] : [255, 255, 255]);
  };

  // The solid colour behind an element, or null when an image or gradient
  // is in the way (then we can't judge contrast). Besides its parents, a
  // positioned layer laid under it counts: a dark backdrop, a hero photo.
  // Such a layer paints under the text only when the text's own branch is
  // positioned too (or the layer has a negative z-index); otherwise it
  // paints on top, like a fixed header over the page.
  const PICTURE = /^(IMG|VIDEO|CANVAS|PICTURE|IFRAME|svg)$/;
  const zOf = (st) => (st.zIndex === "auto" ? 0 : parseInt(st.zIndex, 10) || 0);
  const backgroundOf = (el) => {
    const layers = [];
    const r = el.getBoundingClientRect();
    const x = r.left + r.width / 2, y = r.top + r.height / 2;
    let pathZ = null; // z-index of the nearest positioned element on el's branch so far
    const under = (n) => { // what a positioned earlier sibling paints under n: a colour, null for a picture, or nothing
      let k = 0;
      for (let sib = n.previousElementSibling; sib && k < 20; sib = sib.previousElementSibling, k++) {
        const ss = getComputedStyle(sib);
        if (ss.position !== "absolute" && ss.position !== "fixed") continue;
        const sz = zOf(ss);
        if (!(sz < 0 || (pathZ !== null && sz <= pathZ))) continue; // it paints over n, not under
        const b = sib.getBoundingClientRect();
        if (x < b.left || x > b.right || y < b.top || y > b.bottom || !shown(sib) || parseFloat(ss.opacity) < 0.1) continue;
        if (PICTURE.test(sib.tagName) || (ss.backgroundImage && ss.backgroundImage !== "none") || sib.querySelector("img, video, canvas, picture")) return null;
        const c = rgba(ss.backgroundColor);
        if (c[3] > 0) return [c[0], c[1], c[2], c[3] * parseFloat(ss.opacity)];
      }
      return undefined;
    };
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) {
      const st = getComputedStyle(n);
      if (st.backgroundImage && st.backgroundImage !== "none") return null;
      const c = rgba(st.backgroundColor);
      if (c[3] > 0) {
        layers.push(c);
        if (c[3] >= 0.99) break;
      }
      if (n === document.body || n === document.documentElement) continue;
      if (st.position !== "static") pathZ = zOf(st);
      const u = under(n);
      if (u === null) return null;
      if (u) {
        layers.push(u);
        if (u[3] >= 0.99) break;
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

  // How to make el (text, or an icon: what) at colour c reach need:1 on bg:
  // undo the opacity that fades it, then give it a colour that passes.
  // props is the property to set (color, or an svg's fill); words says the
  // same in a sentence, for when check.go finds no rule to point at.
  const colourFixes = (el, c, bg, need, what, props, at) => {
    const fixes = [], words = [];
    let hider = null, low = 0.95;
    for (let n = el; n && n.nodeType === 1; n = n.parentElement) {
      const o = ownOpacity(n);
      if (o < low) { low = o; hider = n; }
    }
    if (hider) {
      fixes.push(fixOf(hider, ["opacity"], "opacity: 1"));
      words.push(`raise the opacity of ${short(hider)} to 1`);
      if (contrast(over(c, bg), bg) >= need) return { fixes, words: words[0] };
    }
    const to = passing(over(c, bg), bg, need);
    const dark = lum(to) < lum(bg);
    const prop = (props || ["color"])[0];
    fixes.push(fixOf(at || el, props || ["color"], `${prop}: ${hex(to)}`, { inherit: true, add: true, note: `${ratioText(contrast(to, bg))} on ${hex(bg)}` }));
    words.push(`make ${what} ${hex(to)} (${ratioText(contrast(to, bg))}) or ${dark ? "darker" : "lighter"}, or the background ${dark ? "lighter" : "darker"}`);
    return { fixes, words: words.join(", and ") };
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
  const iconProblem = (el, msg, fixes) => add("icon", msg, describe(owner(el)) + (owner(el) !== el ? " → " + describe(el) : ""), fixes);

  // An icon needs 3:1 against its background (WCAG's non-text contrast).
  // at and props say what paints it: the svg's color, a path's fill.
  const colourCheck = (el, colour, at, props) => {
    if (opacityOf(el) < 0.15) {
      noteHidden(el);
      return;
    }
    const bg = backgroundOf(el);
    if (!bg || colour[3] < 0.05) return;
    const fg = over(colour, bg);
    if (contrast(fg, bg) < 1.35) {
      const fx = colourFixes(el, colour, bg, 3, "it", props, at);
      iconProblem(el, `Icon is the same colour as its background (${hex(fg)} on ${hex(bg)}), so it's invisible. Fix: ${fx.words}`, fx.fixes);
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
      if (paint && !paint.startsWith("url(") && paint !== "none") {
        const viaColour = paint === ps.color; // fill="currentColor"
        colourCheck(el, rgba(paint), viaColour ? el : p, viaColour ? ["color"] : [stroked ? "stroke" : "fill"]);
      }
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
  const low = []; // text under AA contrast: {el, fg, bg, ratio}
  const tiny = []; // text under 12px
  const ownText = (el) => [...el.childNodes].filter((c) => c.nodeType === 3).map((c) => c.textContent).join("").replace(/\s+/g, " ").trim();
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
    const px = parseFloat(st.fontSize);
    if (px < 12 && !el.closest("sup, sub") && ownText(el).length >= 20) tiny.push(el);
    const bg = backgroundOf(el);
    if (!bg) continue;
    const c = rgba(st.color);
    const fg = over(c, bg);
    const ratio = contrast(fg, bg);
    // AA asks 4.5:1 of text under 24px (under 18.66px when bold), 3:1 of
    // larger text.
    const large = px >= 24 || (px >= 18.66 && parseInt(st.fontWeight, 10) >= 700);
    if (ratio < 1.6) {
      if (++faint <= 6) {
        const fx = colourFixes(el, c, bg, large ? 3 : 4.5, "the text");
        add("contrast", `Text is almost the same colour as its background (${hex(fg)} on ${hex(bg)}, ${ratio.toFixed(1)}:1). Fix: ${fx.words}`, describe(el), fx.fixes);
      }
      continue;
    }
    // Large text, controls that are switched off and code blocks are let go.
    if (large || el.closest(":disabled, [aria-disabled=true], pre") || animating(el)) continue;
    const seen = over([c[0], c[1], c[2], c[3] * opacityOf(el)], bg);
    const r2 = contrast(seen, bg);
    if (r2 < 4.5) low.push({ el, c, fg: seen, bg, ratio: r2 });
  }

  // The worst colour pairs first, at most three, each with how often it's used.
  {
    const pairs = new Map();
    for (const x of low) {
      const key = hex(x.fg) + hex(x.bg);
      if (!pairs.has(key)) pairs.set(key, []);
      pairs.get(key).push(x);
    }
    const worst = [...pairs.values()].sort((a, b) => a[0].ratio - b[0].ratio).slice(0, 3);
    for (const list of worst) {
      const { el, c, fg, bg, ratio } = list[0];
      const n = list.length;
      const fx = colourFixes(el, c, bg, 4.5, "the text");
      // The same colours set by another rule get their own fix.
      const other = list.find((x) => short(x.el) !== short(el));
      const more = other ? colourFixes(other.el, other.c, bg, 4.5, "the text").fixes : [];
      add("low-contrast",
        `Text has too little contrast: ${hex(fg)} on ${hex(bg)} is ${ratioText(ratio)}, below the 4.5:1 that text this size needs${n > 1 ? `, in ${n} places` : ""}. Fix: ${fx.words}`,
        describe(el) + (n > 1 ? `, and ${n - 1} more` : ""), fx.fixes.concat(more));
    }
  }

  if (tiny.length) {
    const sizes = [...new Set(tiny.map((e) => Math.round(parseFloat(getComputedStyle(e).fontSize) * 10) / 10))].sort((a, b) => a - b);
    const n = tiny.length;
    const rootPx = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
    const fixes = [], named = new Set();
    for (const e of tiny) {
      const key = short(e) + "|" + getComputedStyle(e).fontSize;
      if (named.has(key)) continue;
      named.add(key);
      fixes.push(fixOf(e, ["font-size"], "font-size: 12px", { inherit: true, add: true, rem: `font-size: ${+(12 / rootPx).toFixed(4)}rem` }));
      if (fixes.length >= 3) break;
    }
    add("small-text",
      `Text is too small to read comfortably: ${n === 1 ? "1 place uses" : `${n} places use`} ${andList(sizes.map((x) => x + "px"))}, under 12px. Fix: make it at least 12px (14–16px for body text)`,
      tiny.slice(0, 3).map(describe).join("; ") + (n > 3 ? `, and ${n - 3} more` : ""), fixes);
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
    // The part that ends furthest right is the one to fix: a min-width wider
    // than the screen, a row of boxes that doesn't wrap, grid columns of a
    // fixed size, or a width to cap with max-width: 100%.
    const fixes = [];
    const widest = outer.slice().sort((a, b) => b.getBoundingClientRect().right - a.getBoundingClientRect().right)[0];
    if (widest) {
      const st = getComputedStyle(widest);
      const up = widest.parentElement, ps = up && getComputedStyle(up);
      const media = /^(IMG|VIDEO|CANVAS|IFRAME|EMBED|OBJECT|svg)$/.test(widest.tagName);
      if (parseFloat(st.minWidth) > vw) {
        fixes.push(fixOf(widest, ["min-width", "min-inline-size"], "min-width: 0"));
      } else if (ps && /flex$/.test(ps.display) && ps.flexDirection.startsWith("row") && ps.flexWrap === "nowrap" && up !== document.body) {
        fixes.push(fixOf(up, ["flex-wrap"], "flex-wrap: wrap", { add: true, note: "its boxes go onto a new line on a phone" }));
      } else if (ps && /grid$/.test(ps.display) && up !== document.body) {
        fixes.push(fixOf(up, ["grid-template-columns"], "grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr))", { note: "the columns fold onto new rows on a phone" }));
      } else {
        fixes.push(fixOf(widest, ["width", "inline-size"], media ? "max-width: 100%; height: auto" : "max-width: 100%", { beside: true, add: media }));
      }
    }
    if (docW > vw + 2) {
      add("overflow", `The page is ${docW}px wide on a ${vw}px screen, so it scrolls sideways`, list, fixes);
    } else if (outer.some((el) => el.getBoundingClientRect().left < vw - 1)) {
      add("overflow", `Content runs past the right edge of the ${vw}px screen and is cut off`, list, fixes);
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

  // ── Layout: text on text, text cut off, stretched images ────────────────
  // Every line of text on the page, in page coordinates. The checks below
  // use the part of each line you can actually see.
  const lines = [];
  {
    const tw = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    for (let n = tw.nextNode(), count = 0; n && count < 2500 && lines.length < 4000; n = tw.nextNode(), count++) {
      if (!n.textContent || n.textContent.trim().length < 2) continue;
      const el = n.parentElement;
      if (!el || el.closest("svg, script, style, noscript, template, [aria-hidden=true], .sr-only, .visually-hidden") || !shown(el)) continue;
      if (opacityOf(el) * rgba(getComputedStyle(el).color)[3] < 0.3) continue; // faded out, or a faint backdrop word
      range.selectNodeContents(n);
      for (const r of range.getClientRects()) {
        if (r.width < 2 || r.height < 2) continue;
        lines.push({ n, el, l: r.left + scrollX, t: r.top + scrollY, r: r.right + scrollX, b: r.bottom + scrollY });
      }
    }
  }

  // The boxes that clip an element (overflow other than visible), nearest
  // first, as padding boxes in page coordinates. A fixed element escapes
  // the boxes around it.
  const clipCache = new Map();
  const clipsOf = (el) => {
    if (!el || el === document.body || el === document.documentElement) return [];
    if (clipCache.has(el)) return clipCache.get(el);
    const st = getComputedStyle(el);
    let list = st.position === "fixed" ? [] : clipsOf(el.parentElement);
    if (st.overflowX !== "visible" || st.overflowY !== "visible") {
      const r = el.getBoundingClientRect();
      const l = r.left + el.clientLeft + scrollX, t = r.top + el.clientTop + scrollY;
      list = [{ el, hx: /hidden|clip/.test(st.overflowX), hy: /hidden|clip/.test(st.overflowY), l, t, r: l + el.clientWidth, b: t + el.clientHeight }, ...list];
    }
    clipCache.set(el, list);
    return list;
  };
  const seenPart = (ln) => {
    let { l, t, r, b } = ln;
    for (const c of clipsOf(ln.el)) {
      l = Math.max(l, c.l); t = Math.max(t, c.t); r = Math.min(r, c.r); b = Math.min(b, c.b);
    }
    return r - l > 1 && b - t > 1 ? { l, t, r, b } : null;
  };
  const pinCache = new Map();
  const pinnedOf = (el) => { // the nearest fixed or sticky element around el
    if (!el || el === document.body || el === document.documentElement) return null;
    if (pinCache.has(el)) return pinCache.get(el);
    const pos = getComputedStyle(el).position;
    const v = pos === "fixed" || pos === "sticky" ? el : pinnedOf(el.parentElement);
    pinCache.set(el, v);
    return v;
  };

  // A box too short for its content: lift the max-height that caps it, or
  // turn its height into a min-height so it can grow to the need px.
  const growFix = (el, need) => {
    // height and max-height as written: the content box, or with
    // box-sizing: border-box the border box.
    const st = getComputedStyle(el), h = Math.round(parseFloat(st.height));
    const note = `it grows to the ${Math.ceil(need)}px its content needs`;
    if (st.maxHeight !== "none" && h >= parseFloat(st.maxHeight) - 1) return fixOf(el, ["max-height", "max-block-size"], "max-height: none", { note });
    return fixOf(el, ["height", "block-size"], `min-height: ${h}px`, { note });
  };

  // What's drawn at a point of the page, topmost first (elementsFromPoint),
  // scrolling it into the middle of the window when it's near an edge or
  // outside: a part further down the page is looked at as a reader sees
  // it. Every element takes the pointer meanwhile, as stickers and other
  // decorations often let it through; putBack() undoes both.
  const startX = scrollX, startY = scrollY;
  const hitAll = document.createElement("style");
  hitAll.textContent = "*, *::before, *::after { pointer-events: auto !important; }";
  (document.head || document.documentElement).appendChild(hitAll);
  const stackAt = (px, py) => {
    let x = px - scrollX, y = py - scrollY;
    if (x < 0 || x >= innerWidth || y < innerHeight * 0.15 || y > innerHeight * 0.85) {
      scrollTo({ left: Math.max(0, px - innerWidth / 2), top: Math.max(0, py - innerHeight / 2), behavior: "instant" });
      x = px - scrollX;
      y = py - scrollY;
    }
    if (x < 0 || y < 0 || x >= innerWidth || y >= innerHeight) return null;
    return document.elementsFromPoint(x, y);
  };
  const putBack = () => {
    hitAll.remove();
    if (scrollX !== startX || scrollY !== startY) scrollTo({ left: startX, top: startY, behavior: "instant" });
  };

  // Text on top of other text: a box too short for its words spilling into
  // the next section, something positioned on top, a negative margin. A
  // fixed header over the start of the page is the same bug.
  {
    const scrolled = scrollY > 1 || scrollX > 1; // fixed and sticky parts sit over the page by design then
    const vis = [];
    for (const ln of lines) {
      const s = seenPart(ln);
      if (!s || (s.r - s.l) * (s.b - s.t) < 0.5 * (ln.r - ln.l) * (ln.b - ln.t)) continue; // mostly clipped away
      if (scrolled && pinnedOf(ln.el)) continue;
      vis.push({ el: ln.el, ...s });
    }

    const bars = new Set();
    if (!scrolled) {
      for (const v of vis) {
        const p = pinnedOf(v.el);
        if (p && getComputedStyle(p).position === "fixed") bars.add(p);
      }
    }
    const under = new Set(); // bars reported, so their text isn't reported again below
    for (const bar of bars) {
      const r = bar.getBoundingClientRect();
      if (r.top > 2 || r.width < vw * 0.5 || r.height < 16 || r.height > innerHeight * 0.4) continue;
      if (rgba(getComputedStyle(bar).backgroundColor)[3] < 0.9) continue; // see-through: the page shows through it
      const hit = vis.find((v) => !bar.contains(v.el) && !pinnedOf(v.el) && v.l < r.right && v.r > r.left &&
        Math.min(v.b, r.bottom) - Math.max(v.t, r.top) > 0.4 * (v.b - v.t));
      if (!hit) continue;
      under.add(bar);
      add("overlap",
        `The fixed ${short(bar)} covers the top of the page: "${textOf(hit.el)}" is under it. Fix: add padding-top: ${Math.round(r.bottom)}px to body (or to the first section) so the page starts below it`,
        `${describe(bar)} over ${describe(hit.el)}`,
        [fixOf(document.body, ["padding-top", "padding-block-start"], `padding-top: ${Math.round(r.bottom)}px`, { add: true, note: `the height of the ${short(bar)}` })]);
    }

    const causeOf = (el) => {
      for (let p = el, i = 0; p && p !== document.body && i < 6; p = p.parentElement, i++) {
        const s = getComputedStyle(p);
        if (s.position === "absolute") {
          return { why: `${short(p)} is position: absolute`, fix: `leave room for ${short(p)} (padding on its container), or don't position it absolutely` };
        }
        if (parseFloat(s.marginTop) < -2) {
          return { why: `${short(p)} has margin-top: ${s.marginTop}`, fix: `remove the negative margin on ${short(p)}`,
            fixes: [fixOf(p, ["margin-top", "margin-block-start"], "margin-top: 0")] };
        }
        if (!s.display.startsWith("inline") && s.overflowY === "visible" && p.clientHeight > 0 && p.scrollHeight > p.clientHeight + 4) {
          const borders = p.offsetHeight - p.clientHeight; // sizes as you see them, borders included
          const need = p.scrollHeight + borders;
          return { why: `${short(p)} is ${p.offsetHeight}px tall but its content needs ${need}px`, fix: `let ${short(p)} grow with its content: min-height instead of height, or no fixed height`,
            fixes: [growFix(p, need)] };
        }
      }
      return null;
    };
    const inBar = (el) => [...under].some((b) => b.contains(el));
    vis.sort((a, b) => a.t - b.t);
    const found = new Set();
    let overlaps = 0;
    for (let i = 0; i < vis.length && overlaps < 3; i++) {
      const a = vis[i];
      for (let j = i + 1; j < vis.length && vis[j].t < a.b && overlaps < 3; j++) {
        const b = vis[j];
        if (a.el === b.el || a.el.contains(b.el) || b.el.contains(a.el) || inBar(a.el) || inBar(b.el)) continue;
        const w = Math.min(a.r, b.r) - Math.max(a.l, b.l);
        const h = Math.min(a.b, b.b) - Math.max(a.t, b.t);
        if (w <= 2 || h < 0.4 * Math.min(a.b - a.t, b.b - b.t)) continue;
        // Ask the browser what's painted there. Something else on top of
        // both (a slide over the others), or a solid box over the lower one
        // (a dialog over the page, a list of options, the upper slide's own
        // background), means only one of them, or neither, shows.
        const stack = stackAt((Math.max(a.l, b.l) + Math.min(a.r, b.r)) / 2, (Math.max(a.t, b.t) + Math.min(a.b, b.b)) / 2);
        if (stack) {
          const at = (e) => stack.findIndex((s) => s === e || e.contains(s));
          const ia = at(a.el), ib = at(b.el);
          if (ia < 0 || ib < 0 || Math.min(ia, ib) > 0 && !stack.slice(0, Math.min(ia, ib)).every((s) => s.contains(a.el) || s.contains(b.el))) continue;
          const lower = ia < ib ? b.el : a.el;
          const over = stack.slice(Math.min(ia, ib), Math.max(ia, ib));
          if (over.some((s) => !s.contains(lower) && rgba(getComputedStyle(s).backgroundColor)[3] >= 0.9)) continue;
        }
        const [first, second] = a.el.compareDocumentPosition(b.el) & Node.DOCUMENT_POSITION_FOLLOWING ? [a.el, b.el] : [b.el, a.el];
        const key = short(first) + "|" + short(second);
        if (found.has(key)) continue;
        found.add(key);
        overlaps++;
        const cause = causeOf(second) || causeOf(first);
        add("overlap",
          `Text overlaps other text: "${textOf(first)}" runs into "${textOf(second)}"${cause ? `, because ${cause.why}` : ""}. Fix: ${cause ? cause.fix : "give each its own space: look for a fixed height, a negative margin or position: absolute around them"}`,
          `${describe(first)} and ${describe(second)}`, cause && cause.fixes);
      }
    }
  }

  // Words with something drawn over part of them: a sticker or a stamp on a
  // note, a picture laid on a paragraph. Points along each line are looked
  // up; something solid above the text there covers it. Text that's all
  // under something is hidden on purpose (a slide or card stacked under
  // another); bars, menus and dialogs sit over the page by design; text on
  // text is reported above.
  {
    const OVER = /dropdown|menu|popover|popup|tooltip|modal|dialog|drawer|toast|lightbox|listbox|combobox|autocomplete|suggest/i;
    const onPurpose = new Map();
    const overOnPurpose = (el) => {
      if (onPurpose.has(el)) return onPurpose.get(el);
      let v = !!pinnedOf(el);
      for (let n = el, i = 0; !v && n && n !== document.body && i < 8; n = n.parentElement, i++) {
        v = n.matches("dialog, [popover], nav, [role=menu], [role=menubar], [role=listbox], [role=dialog], [role=alertdialog], [role=tooltip]") || OVER.test(classOf(n));
      }
      onPurpose.set(el, v);
      return v;
    };
    // s draws something solid where it was hit: a shape of a drawing (an
    // <svg> itself only where it has a background), a picture, a filled box.
    const paints = (s) => {
      if (s instanceof SVGElement) {
        if (s instanceof SVGSVGElement) return rgba(getComputedStyle(s).backgroundColor)[3] >= 0.5;
        return s instanceof SVGGeometryElement || s instanceof SVGTextContentElement || s instanceof SVGImageElement || s instanceof SVGUseElement;
      }
      if (/^(IMG|VIDEO|CANVAS|IFRAME|OBJECT|EMBED)$/.test(s.tagName)) return true;
      const st = getComputedStyle(s);
      return rgba(st.backgroundColor)[3] >= 0.5 || /url\(/.test(st.backgroundImage);
    };
    // The part of the page that covers: the outermost box around s that
    // isn't around the text too (the sticker, not the circle in its drawing).
    const ownerOf = (s, text) => {
      let o = s;
      while (o.parentElement && o.parentElement !== document.body && !o.parentElement.contains(text)) o = o.parentElement;
      return o;
    };

    const texts = new Map(); // text element → {total, covered, by: Map(owner → points)}
    const tw = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    let points = 0;
    for (let n = tw.nextNode(), count = 0; n && count < 2500 && points < 12000; n = tw.nextNode(), count++) {
      if (!n.textContent || n.textContent.trim().length < 2) continue;
      const el = n.parentElement;
      if (!el || el.closest("svg, script, style, noscript, template, .sr-only, .visually-hidden") || !shown(el)) continue;
      if (opacityOf(el) * rgba(getComputedStyle(el).color)[3] < 0.3) continue;
      range.selectNodeContents(n);
      for (const r of range.getClientRects()) {
        if (r.width < 8 || r.height < 6) continue;
        const seen = seenPart({ el, l: r.left + scrollX, t: r.top + scrollY, r: r.right + scrollX, b: r.bottom + scrollY });
        if (!seen) continue;
        const y = (seen.t + seen.b) / 2;
        for (let x = seen.l + 4; x <= seen.r - 4 && points < 12000; x += 14) {
          points++;
          const stack = stackAt(x, y);
          if (!stack) continue;
          const i = stack.findIndex((s) => s === el || el.contains(s));
          if (i < 0) continue; // the text isn't hit there: can't tell
          let by = null;
          for (const s of stack.slice(0, i)) {
            if (s.contains(el) || opacityOf(s) < 0.3 || overOnPurpose(s) || !paints(s)) continue;
            by = ownerOf(s, el);
            break;
          }
          if (!texts.has(el)) texts.set(el, { total: 0, covered: 0, by: new Map() });
          const t = texts.get(el);
          t.total++;
          if (by) {
            t.covered++;
            t.by.set(by, (t.by.get(by) || 0) + 1);
          }
        }
      }
    }
    const partly = [...texts].filter(([, t]) => t.covered >= 2 && t.covered < t.total);
    partly.sort((a, b) => b[1].covered / b[1].total - a[1].covered / a[1].total);
    for (const [el, t] of partly.slice(0, 3)) {
      const by = [...t.by].sort((a, b) => b[1] - a[1])[0][0];
      const pct = Math.max(5, Math.round((20 * t.covered) / t.total) * 5);
      const pos = getComputedStyle(by).position;
      const placed = pos === "absolute" || pos === "fixed" ? ` (it's position: ${pos})` : "";
      add("overlap",
        `Part of the text is hidden: ${short(by)}${placed} covers about ${pct}% of "${textOf(el)}". Fix: move ${short(by)} off the words, or make room for it beside them (padding or margin on ${short(el)})`,
        `${describe(by)} over ${describe(el)}`);
    }
  }
  putBack();

  // Text cut off by its box: a button too narrow for its label, a card too
  // short for its words. Cutting on purpose ("…", line-clamp, a "Read more"
  // panel, a slider, a marquee) is let go.
  {
    const ON_PURPOSE = /collaps|truncat|clamp|excerpt|preview|marquee|ticker|slider|carousel|swiper|slick|splide|glide|track|fade|more|accordion|expand|teaser/i;
    const meant = new Map();
    const onPurpose = (box) => {
      if (meant.has(box)) return meant.get(box);
      let yes = false;
      for (let p = box, i = 0; p && i < 3 && !yes; p = p.parentElement, i++) {
        if (ON_PURPOSE.test(classOf(p) + " " + (p.id || ""))) yes = true;
      }
      const st = getComputedStyle(box);
      if (st.webkitLineClamp && st.webkitLineClamp !== "none") yes = true;
      for (const pseudo of ["::before", "::after"]) {
        if (/gradient/.test(getComputedStyle(box, pseudo).backgroundImage || "")) yes = true; // a fade-out over the cut
      }
      if (box.parentElement && box.parentElement.querySelector("[aria-expanded=false]")) yes = true;
      meant.set(box, yes);
      return yes;
    };
    const cut = new Map(); // box → {axis, end, text}: where its text ends, in page coordinates
    const nodes = new Map(); // a text node in a short box → {box, seen, hidden}
    const note = (c, axis, end, el) => {
      const was = cut.get(c);
      if (!was) cut.set(c, { axis, end, text: textOf(el), el });
      else if (was.axis === axis) was.end = Math.max(was.end, end);
    };
    for (const ln of lines) {
      const c = clipsOf(ln.el)[0];
      if (!c || c.r - c.l < 4 || c.b - c.t < 4) continue; // not clipped, or a collapsed or screen-reader-only box
      const across = ln.r > c.l && ln.l < c.r, along = ln.b > c.t && ln.t < c.b;
      if (c.hy && across && ln.t < c.b - 1 && ln.b > c.b + 1) {
        note(c, "y", ln.b, ln.el); // a line cut through at the bottom
      } else if (c.hx && along && ln.l < c.r - 1 && ln.r > c.r + 1) {
        if (getComputedStyle(c.el).textOverflow === "clip") note(c, "x", ln.r, ln.el); // cut at the right, with no "…"
      } else if (c.hy && across && c.b - c.t < 80) {
        // In a button-sized box, a label that wraps onto a line below the
        // box: its first line shows and the rest is gone.
        const e = nodes.get(ln.n) || { box: c, seen: false, hidden: 0, el: ln.el };
        if (ln.t >= c.b - 1) e.hidden = Math.max(e.hidden, ln.b); else e.seen = true;
        nodes.set(ln.n, e);
      }
    }
    for (const e of nodes.values()) {
      if (e.seen && e.hidden) note(e.box, "y", e.hidden, e.el);
    }
    let shownCuts = 0;
    for (const [c, x] of cut) {
      if (shownCuts >= 3) break;
      if (onPurpose(c.el) || animating(c.el)) continue;
      shownCuts++;
      // Sizes of the whole box, borders and padding included, as you see it.
      const st = getComputedStyle(c.el);
      const box = c.el.getBoundingClientRect();
      if (x.axis === "y") {
        const need = x.end - (box.top + scrollY) + parseFloat(st.paddingBottom) + parseFloat(st.borderBottomWidth);
        add("clipped",
          `Text is cut off: ${short(c.el)} is ${Math.round(box.height)}px tall with overflow: ${st.overflowY}, but its text needs ${Math.ceil(need)}px, so the end of "${x.text}" is hidden. Fix: let it grow with its text (min-height instead of height, or no max-height), or make the text shorter`,
          describe(c.el), [growFix(c.el, need)]);
      } else {
        const need = x.end - (box.left + scrollX) + parseFloat(st.paddingRight) + parseFloat(st.borderRightWidth);
        // Kept on one line by white-space: nowrap, or held in by a width.
        const ws = getComputedStyle(x.el);
        const fix = (ws.textWrapMode || ws.whiteSpace) === "nowrap" || /^(nowrap|pre)$/.test(ws.whiteSpace)
          ? fixOf(x.el, ["white-space", "text-wrap-mode"], "white-space: normal", { inherit: true, note: "the text wraps" })
          : st.maxWidth !== "none" && parseFloat(st.width) >= parseFloat(st.maxWidth) - 1
            ? fixOf(c.el, ["max-width", "max-inline-size"], "max-width: none", { note: `it grows to the ${Math.ceil(need)}px its text needs` })
            : fixOf(c.el, ["width", "inline-size"], `min-width: ${Math.round(parseFloat(st.width))}px`, { note: `it grows to the ${Math.ceil(need)}px its text needs` });
        add("clipped",
          `Text is cut off: ${short(c.el)} is ${Math.round(box.width)}px wide with overflow: ${st.overflowX}, but "${x.text}" needs ${Math.ceil(need)}px. Fix: let the text wrap (no white-space: nowrap or fixed width), make it shorter, or add text-overflow: ellipsis if cutting it is meant`,
          describe(c.el), [fix]);
      }
    }
  }

  // Images drawn at another shape than their own, so they look squashed.
  {
    let stretched = 0;
    for (const img of document.images) {
      if (stretched >= 3) break;
      if (!shown(img) || !img.complete || !img.naturalWidth || !img.naturalHeight) continue;
      const src = img.currentSrc || img.getAttribute("src") || "";
      if (/\.svg([?#]|$)|^data:image\/svg/i.test(src)) continue; // a drawing keeps its own shape
      const st = getComputedStyle(img);
      if (st.objectFit !== "fill") continue;
      const w = img.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight);
      const h = img.clientHeight - parseFloat(st.paddingTop) - parseFloat(st.paddingBottom);
      if (w < 24 || h < 24) continue;
      const own = img.naturalWidth / img.naturalHeight, drawn = w / h;
      if (Math.max(own / drawn, drawn / own) < 1.1) continue;
      stretched++;
      const file = /^data:/.test(src) ? "The image" : src.split(/[?#]/)[0].split("/").pop().slice(0, 60) || "The image";
      add("stretched",
        `Image is stretched out of shape: ${file} is ${img.naturalWidth}×${img.naturalHeight} but drawn at ${Math.round(w)}×${Math.round(h)}, so it looks ${drawn > own ? "stretched wide" : "squeezed narrow"}. Fix: add object-fit: cover to keep its shape (it crops to fit), or set height: auto`,
        describe(img), [fixOf(img, ["object-fit"], "object-fit: cover", { add: true, note: "it keeps its shape and crops to fit" })]);
    }
  }

  // ── Links to a part of the page that isn't there ─────────────────────────
  {
    const missing = new Map(); // id → the links to it
    const here = location.href.split("#")[0];
    for (const a of document.querySelectorAll("a[href]")) {
      if (a.closest("template")) continue;
      const href = a.getAttribute("href").trim();
      if (!href.includes("#")) continue;
      let u;
      try { u = new URL(href, document.baseURI); } catch { continue; }
      if (u.href.split("#")[0] !== here) continue;
      const frag = u.hash.slice(1);
      // "#" alone, "#top" (the top of the page), routes like #/about or #!/about,
      // and links a script turns into tabs or toggles are fine.
      if (!frag || /^[!/]/.test(frag) || frag.toLowerCase() === "top") continue;
      if (a.matches("[data-toggle], [data-bs-toggle], [aria-controls], [role=tab], [role=button]")) continue;
      let id = frag;
      try { id = decodeURIComponent(frag); } catch {}
      if (document.getElementById(id) || document.getElementsByName(id).length) continue;
      if (!missing.has(id)) missing.set(id, []);
      missing.get(id).push(a);
    }
    for (const [id, links] of [...missing].slice(0, 3)) {
      const a = links[0];
      const label = snip(a.innerText || a.getAttribute("aria-label") || a.getAttribute("title") || "");
      const more = links.length - 1;
      add("broken-link",
        `Link ${label ? `"${label}"` : `to #${id}`} leads nowhere: nothing on the page has id="${id}"${more ? `, and ${more} more link${more > 1 ? "s go" : " goes"} there too` : ""}. Fix: add id="${id}" to the part of the page it should jump to, or point the link at an id that's there`,
        describe(a));
    }
  }

  // ── Tap targets (phone) ──────────────────────────────────────────────────
  // WCAG's 24×24px minimum: a smaller link or button is fine only with
  // room around it (a 24px circle on it touches no other target). Links
  // inside a sentence are exempt; they can't be bigger than their words.
  if (isPhone) {
    const TARGET = 'a[href], button, input:not([type=hidden]), select, textarea, summary, [role=button], [role=link], [role=checkbox], [role=radio], [role=switch], [role=tab], [role=menuitem], [onclick], [tabindex]:not([tabindex="-1"])';
    const inSentence = (a) => {
      let p = a.parentElement;
      while (p && getComputedStyle(p).display.startsWith("inline")) p = p.parentElement;
      if (!p) return false;
      let rest = p.textContent || "";
      for (const t of p.querySelectorAll("a, button")) rest = rest.replace(t.textContent || "", "");
      return rest.replace(/[\s|·•/,–—-]+/g, "").length >= 12;
    };
    const targets = [];
    for (const el of document.querySelectorAll(TARGET)) {
      if (targets.length >= 400) break;
      if ((el.parentElement && el.parentElement.closest(TARGET)) || el.closest("[aria-hidden=true], [inert]") || el.matches(":disabled, [aria-disabled=true]")) continue;
      if (!shown(el) || opacityOf(el) < 0.2 || getComputedStyle(el).pointerEvents === "none") continue;
      let r = el.getBoundingClientRect();
      const label = el.matches("input[type=checkbox], input[type=radio]") && el.closest("label");
      if (label) r = label.getBoundingClientRect(); // its label is part of what you tap
      if (r.width < 2 || r.height < 2 || r.right <= 0 || r.left >= vw) continue; // screen-reader-only, or off to the side
      if (el.tagName === "A" && inSentence(el)) continue;
      targets.push({ el, l: r.left + scrollX, t: r.top + scrollY, r: r.right + scrollX, b: r.bottom + scrollY, w: r.width, h: r.height });
    }
    const small = (x) => x.w < 23.5 || x.h < 23.5;
    const mid = (x) => [(x.l + x.r) / 2, (x.t + x.b) / 2];
    const crowded = [];
    for (const s of targets) {
      if (!small(s)) continue;
      const [cx, cy] = mid(s);
      const near = targets.some((o) => {
        if (o === s || o.el.contains(s.el) || s.el.contains(o.el)) return false;
        if (small(o)) {
          const [ox, oy] = mid(o);
          return Math.hypot(cx - ox, cy - oy) < 24; // their circles touch
        }
        return Math.hypot(Math.max(o.l - cx, 0, cx - o.r), Math.max(o.t - cy, 0, cy - o.b)) < 12; // its circle touches o
      });
      if (near) crowded.push(s);
    }
    if (crowded.length) {
      const n = crowded.length;
      // An inline link grows with padding; any other box with min-width
      // and min-height, which win over a smaller width or height.
      const px = (v) => (Math.round(v) ? Math.round(v) + "px" : "0");
      const box4 = ([t, r, b, l]) => (t === b && r === l ? (t === r ? t : `${t} ${r}`) : `${t} ${r} ${b} ${l}`);
      const fixes = [], named = new Set();
      for (const x of crowded) {
        if (named.has(scopeOf(x.el))) continue;
        named.add(scopeOf(x.el));
        const st = getComputedStyle(x.el);
        const addW = Math.max(0, Math.ceil((24 - x.w) / 2)), addH = Math.max(0, Math.ceil((24 - x.h) / 2));
        if (st.display === "inline") {
          const pad = box4([parseFloat(st.paddingTop) + addH, parseFloat(st.paddingRight) + addW, parseFloat(st.paddingBottom) + addH, parseFloat(st.paddingLeft) + addW].map(px));
          fixes.push(fixOf(x.el, ["padding", "padding-top", "padding-bottom", "padding-block", "padding-left", "padding-right", "padding-inline"], `padding: ${pad}`, { add: true }));
        } else {
          fixes.push(fixOf(x.el, [], [x.w < 23.5 && "min-width: 24px", x.h < 23.5 && "min-height: 24px"].filter(Boolean).join("; "), { add: true }));
        }
        if (fixes.length >= 3) break;
      }
      add("tap-target",
        `${n === 1 ? "A link or button is" : `${n} links and buttons are`} too small to tap reliably on a phone: under 24×24px, with another one close by. Fix: make each at least 24×24px (44×44px is better) with padding or min-width and min-height, or move them further apart`,
        crowded.slice(0, 4).map((x) => `${describe(x.el)} (${Math.round(x.w)}×${Math.round(x.h)}px)`).join("; ") + (n > 4 ? `, and ${n - 4} more` : ""), fixes);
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
      scrollTo({ top: 0, behavior: "instant" });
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

  // ── Dark mode ────────────────────────────────────────────────────────────
  // Whether the page has styles of its own for a dark screen, so that a
  // check in dark mode can show something the first one didn't.
  const DARK = /prefers-color-scheme\s*:\s*dark/;
  let dark = false;
  const darkIn = (list) => {
    for (const r of list) {
      if (dark) return;
      if (r.media && DARK.test(r.media.mediaText || "")) dark = true;
      else if (r.styleSheet) { try { darkIn(r.styleSheet.cssRules); } catch {} } // @import
      else if (r.cssRules) darkIn(r.cssRules); // @supports, @layer, nesting
    }
  };
  for (const sheet of document.styleSheets) {
    if (dark) break;
    if (sheet.media && DARK.test(sheet.media.mediaText || "")) dark = true; // <link media="(prefers-color-scheme: dark)">
    else { try { darkIn(sheet.cssRules); } catch {} } // another site's stylesheet
  }

  const height = Math.max(document.documentElement.scrollHeight, document.body ? document.body.scrollHeight : 0);
  return { title: document.title || "", outline, problems, height, dark };
})
