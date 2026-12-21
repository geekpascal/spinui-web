// Runs in the page loaded in a tall window: scrolls to the end the way a
// reader would, then returns the parts in view that still wait at opacity 0,
// as [{at, where, name}]. Keep it self-contained.
(async () => {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const frame = () => Promise.race([new Promise((r) => requestAnimationFrame(() => r())), sleep(100)]);
  const to = (top) => scrollTo({ top, behavior: "instant" });
  const step = Math.max(200, Math.floor(innerHeight * 0.8));
  const end = Math.min(document.documentElement.scrollHeight, innerHeight * 12);
  for (let y = 0; y < end; y += step) { to(y); await sleep(90); }
  to(document.documentElement.scrollHeight);
  await frame();
  await frame();
  await sleep(700);

  const classOf = (el) => (typeof el.className === "string" ? el.className : el.getAttribute("class") || "").trim();
  const short = (el) => {
    let s = el.tagName.toLowerCase();
    if (el.id) s += "#" + el.id;
    const cls = classOf(el).split(/\s+/).filter(Boolean).slice(0, 2);
    return cls.length ? s + "." + cls.join(".") : s;
  };
  const describe = (el) => {
    const text = (el.innerText || el.textContent || "").trim().replace(/\s+/g, " ").slice(0, 40);
    return short(el) + (text ? ` "${text}"` : "");
  };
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
  const own = (el) => parseFloat(getComputedStyle(el).opacity || "1");
  // Parts hidden on purpose: slides waiting their turn, menus, dialogs.
  const ASIDE = /slider|carousel|swiper|slick|splide|glide|marquee|ticker|toast|tooltip|popover|popup|dropdown|menu|modal|dialog|drawer|lightbox/i;
  const aside = (el) => {
    for (let n = el, i = 0; n && n !== document.body && i < 8; n = n.parentElement, i++) {
      if (ASIDE.test(classOf(n)) || /menu|dialog|tooltip|listbox/.test(n.getAttribute("role") || "")) return true;
    }
    return false;
  };
  const waiting = () => {
    const out = [];
    let n = 0;
    for (const el of document.body.querySelectorAll("*")) {
      if (++n > 4000) break;
      if (own(el) >= 0.1 || out.some((o) => o.contains(el))) continue;
      const r = el.getBoundingClientRect();
      if (r.width < 8 || r.height < 8 || r.bottom <= 0 || r.top >= innerHeight || r.right <= 0 || r.left >= innerWidth) continue;
      if (el.closest("[aria-hidden=true], template, svg") || (el.checkVisibility && !el.checkVisibility({ checkVisibilityCSS: true }))) continue;
      const st = getComputedStyle(el);
      if ((st.position === "absolute" || st.position === "fixed") && st.pointerEvents === "none") continue; // a tooltip or menu
      if (el.getAnimations().length || aside(el)) continue; // fading in now, or hidden on purpose
      if ((el.innerText || "").trim().length < 2 && !el.querySelector("img, svg, video, picture, canvas")) continue;
      out.push(el);
    }
    return out;
  };
  let found = waiting();
  if (found.length) {
    await sleep(1500); // something on a timer would have shown by now
    found = found.filter((el) => el.isConnected && own(el) < 0.1 && !el.getAnimations().length);
  }
  return found.slice(0, 6).map((el) => ({ at: pathOf(el), where: describe(el), name: short(el) }));
})()
