// Reads how a page looks, for LookAt: its type, colours, shapes, buttons and
// CSS variables, and one element's styles. It runs in an isolated world, so
// the page's own scripts can't see it or change what it reports.
(() => {
	const hex = (v) => {
		const m = String(v || "").match(/^rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)$/);
		if (!m) return String(v || "");
		const a = m[4] === undefined ? 1 : Number(m[4]);
		if (a === 0) return "transparent";
		const h = [m[1], m[2], m[3]].map((n) => Math.round(Number(n)).toString(16).padStart(2, "0")).join("");
		return a < 1 ? `#${h} at ${Math.round(a * 100)}%` : `#${h}`;
	};
	const colours = (v) => String(v || "").replace(/rgba?\([^)]*\)/g, (c) => hex(c));
	const family = (v) => String(v || "").split(",")[0].trim().replace(/^["']|["']$/g, "");
	const norm = (s) => String(s || "").replace(/\s+/g, " ").trim().toLowerCase();
	const shown = (el) => {
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) return false;
		return el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true, opacityProperty: true }) : true;
	};
	const label = (el) => (el.innerText || el.value || el.getAttribute("aria-label") || el.title || "").replace(/\s+/g, " ").trim();
	const sides = (cs, prop) => {
		const v = ["top", "right", "bottom", "left"].map((s) => cs.getPropertyValue(prop.replace("*", s)));
		if (v.every((x) => x === v[0])) return v[0];
		if (v[0] === v[2] && v[1] === v[3]) return `${v[0]} ${v[1]}`;
		return v.join(" ");
	};
	const corners = (cs) => {
		const v = ["top-left", "top-right", "bottom-right", "bottom-left"].map((s) => cs.getPropertyValue(`border-${s}-radius`));
		return v.every((x) => x === v[0]) ? v[0] : v.join(" ");
	};
	// The sides with a border, e.g. ["1px solid #e5edf5"] for all four or
	// ["bottom 1px solid #e5edf5"] for one.
	const borderSides = (cs) => {
		const all = ["top", "right", "bottom", "left"].map((s) => {
			const w = cs.getPropertyValue(`border-${s}-width`), st = cs.getPropertyValue(`border-${s}-style`);
			return w === "0px" || st === "none" || st === "hidden" ? "" : `${w} ${st} ${hex(cs.getPropertyValue(`border-${s}-color`))}`;
		});
		if (all.every((b) => b === all[0])) return all[0] ? [all[0]] : [];
		return all.map((b, i) => (b ? `${["top", "right", "bottom", "left"][i]} ${b}` : "")).filter(Boolean);
	};
	const border = (cs) => borderSides(cs).join("; ") || "none";

	// The styles that make an element look the way it does.
	const styles = (el) => {
		const cs = getComputedStyle(el);
		const r = el.getBoundingClientRect();
		const out = {
			size: `${Math.round(r.width)}×${Math.round(r.height)}`,
			color: hex(cs.color),
			"background-color": hex(cs.backgroundColor),
			"background-image": colours(cs.backgroundImage),
			"font-family": cs.fontFamily,
			"font-size": cs.fontSize,
			"font-weight": cs.fontWeight,
			"line-height": cs.lineHeight,
			"letter-spacing": cs.letterSpacing,
			"text-transform": cs.textTransform,
			"text-decoration": cs.textDecorationLine,
			padding: sides(cs, "padding-*"),
			border: border(cs),
			"border-radius": corners(cs),
			"box-shadow": colours(cs.boxShadow),
			outline: cs.outlineStyle === "none" || cs.outlineWidth === "0px" || hex(cs.outlineColor) === "transparent"
				? "none" : `${cs.outlineWidth} ${cs.outlineStyle} ${hex(cs.outlineColor)}`,
			opacity: cs.opacity,
			transform: cs.transform,
			filter: cs.filter,
			"backdrop-filter": cs.backdropFilter,
			display: cs.display,
			gap: cs.gap,
			cursor: cs.cursor,
			transition: cs.transition,
		};
		const plain = { "background-image": "none", "text-transform": "none", "text-decoration": "none", "box-shadow": "none",
			outline: "none", opacity: "1", transform: "none", filter: "none", "backdrop-filter": "none", gap: "normal",
			"letter-spacing": "normal", transition: "all 0s ease 0s", cursor: "auto" };
		for (const [k, v] of Object.entries(plain)) if (out[k] === v || out[k] === "") delete out[k];
		return out;
	};

	// How long a hover takes to finish changing the element, in milliseconds.
	const settleMs = (el) => {
		const cs = getComputedStyle(el);
		const ms = (v) => String(v).split(",").map((s) => (s.trim().endsWith("ms") ? parseFloat(s) : parseFloat(s) * 1000) || 0);
		const d = ms(cs.transitionDuration), w = ms(cs.transitionDelay);
		return Math.min(1500, Math.max(0, ...d.map((x, i) => x + (w[i % w.length] || 0))));
	};

	const find = (selector, text) => {
		let el = null;
		if (selector) {
			let all;
			try { all = [...document.querySelectorAll(selector)]; } catch { return { why: "bad" }; }
			el = all.find(shown) || all[0] || null;
		} else {
			const want = norm(text);
			const area = (e) => { const r = e.getBoundingClientRect(); return r.width * r.height; };
			const clickable = [...document.querySelectorAll('a, button, [role="button"], input[type="submit"], input[type="button"], summary, label')].filter(shown);
			el = clickable.find((e) => norm(label(e)) === want) ||
				clickable.filter((e) => norm(label(e)).includes(want)).sort((a, b) => area(a) - area(b))[0] || null;
			if (!el) {
				const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
				const hits = [];
				for (let n = walk.nextNode(); n && hits.length < 50; n = walk.nextNode()) {
					if (norm(n.textContent).includes(want) && n.parentElement && shown(n.parentElement)) hits.push(n.parentElement);
				}
				el = hits.sort((a, b) => area(a) - area(b))[0] || null;
			}
		}
		if (!el) return { why: "missing" };
		if (!shown(el)) return { why: "hidden" };
		globalThis.__spinuiLook = el;
		el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
		const r = el.getBoundingClientRect();
		let path = el.tagName.toLowerCase();
		if (el.id) path += `#${el.id}`;
		else if (typeof el.className === "string" && el.className.trim()) path += "." + el.className.trim().split(/\s+/).slice(0, 3).join(".");
		return {
			tag: el.tagName.toLowerCase(),
			text: label(el).slice(0, 80),
			path,
			x: r.left + r.width / 2,
			y: r.top + r.height / 2,
			box: { x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height },
			styles: styles(el),
			settle: settleMs(el),
		};
	};

	const restyle = () => (globalThis.__spinuiLook ? styles(globalThis.__spinuiLook) : null);

	// The page's design: what its text is set in, its colours by how much of
	// the page they cover, the shapes it uses, its buttons and CSS variables.
	const design = () => {
		const tally = () => new Map();
		const add = (m, k, n) => { if (k) m.set(k, (m.get(k) || 0) + n); };
		const top = (m, n) => [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, n);
		const share = (m, n) => {
			const all = [...m.values()].reduce((a, b) => a + b, 0) || 1;
			return top(m, n).map(([value, v]) => ({ value, share: Math.round((v / all) * 100) }));
		};
		const text = tally(), bg = tally(), borders = tally(), radii = tally(), shadows = tally(), fonts = tally();
		const weights = new Map();
		const els = document.body ? document.body.querySelectorAll("*") : [];
		const docW = Math.max(document.documentElement.scrollWidth, innerWidth);
		let seen = 0;
		for (const el of els) {
			if (++seen > 5000) break;
			if (!shown(el)) continue;
			const cs = getComputedStyle(el);
			const r = el.getBoundingClientRect();
			let chars = 0;
			for (const n of el.childNodes) if (n.nodeType === 3) chars += n.textContent.trim().length;
			if (chars) {
				add(text, hex(cs.color), chars);
				const f = family(cs.fontFamily);
				add(fonts, f, chars);
				if (!weights.has(f)) weights.set(f, new Set());
				weights.get(f).add(cs.fontWeight);
			}
			const area = Math.min(r.width, docW) * r.height;
			const b = hex(cs.backgroundColor);
			if (b !== "transparent") add(bg, b, area);
			if (cs.backgroundImage.includes("gradient")) add(bg, colours(cs.backgroundImage).slice(0, 160), area);
			for (const side of borderSides(cs)) if (!side.endsWith(" transparent")) add(borders, side.replace(/^(top|right|bottom|left) /, ""), 1);
			const rad = corners(cs);
			if (rad !== "0px") add(radii, rad, 1);
			if (cs.boxShadow !== "none") add(shadows, colours(cs.boxShadow).slice(0, 160), 1);
		}
		const bodyCS = getComputedStyle(document.body || document.documentElement);
		const pageBg = [document.documentElement, document.body].map((e) => e && hex(getComputedStyle(e).backgroundColor)).find((c) => c && c !== "transparent") || "#ffffff";
		const type = (el) => {
			const cs = getComputedStyle(el);
			return { font: cs.fontFamily, size: cs.fontSize, weight: cs.fontWeight, lineHeight: cs.lineHeight,
				letterSpacing: cs.letterSpacing, color: hex(cs.color), transform: cs.textTransform };
		};
		const headings = [];
		for (const tag of ["h1", "h2", "h3"]) {
			const el = [...document.querySelectorAll(tag)].find(shown);
			if (el) headings.push({ tag, text: label(el).slice(0, 70), ...type(el) });
		}
		const buttons = [];
		for (const el of document.querySelectorAll('button, a, [role="button"], input[type="submit"]')) {
			if (buttons.length >= 4) break;
			if (!shown(el) || !label(el)) continue;
			const cs = getComputedStyle(el);
			const filled = hex(cs.backgroundColor) !== "transparent" || cs.backgroundImage !== "none";
			const boxed = border(cs) !== "none";
			const padded = parseFloat(cs.paddingLeft) >= 8 && parseFloat(cs.paddingTop) >= 4;
			if (!(padded && (filled || boxed))) continue;
			buttons.push({ tag: el.tagName.toLowerCase(), text: label(el).slice(0, 40), styles: styles(el) });
		}
		const rank = (name, value) => {
			const n = name.toLowerCase();
			if (/brand|primary|accent/.test(n)) return 0;
			if (/radius|shadow|font|heading|text-size|leading/.test(n)) return 1;
			if (/(^|-)(bg|background|surface|fg|foreground|text|border)(-|$)/.test(n)) return 2;
			if (/^#|^rgb|^hsl|^oklch/.test(value)) return 3;
			return 4;
		};
		const rootCS = getComputedStyle(document.documentElement);
		const all = [];
		for (let i = 0; i < rootCS.length && all.length < 2000; i++) {
			const name = rootCS[i];
			if (!name.startsWith("--")) continue;
			const v = rootCS.getPropertyValue(name).trim();
			if (v && v.length <= 120) all.push([name, colours(v)]);
		}
		const vars = all.sort((a, b) => rank(a[0], a[1]) - rank(b[0], b[1]) || a[0].localeCompare(b[0])).slice(0, 60);
		return {
			title: document.title.trim().slice(0, 120),
			body: { ...type(document.body || document.documentElement), background: pageBg },
			headings,
			fonts: share(fonts, 5).map((f) => ({ ...f, weights: [...(weights.get(f.value) || [])].sort() })),
			text: share(text, 6),
			backgrounds: share(bg, 6),
			borders: top(borders, 4).map(([value, count]) => ({ value, count })),
			radii: top(radii, 6).map(([value, count]) => ({ value, count })),
			shadows: top(shadows, 4).map(([value, count]) => ({ value, count })),
			buttons,
			vars,
			varCount: all.length,
			height: Math.max(document.documentElement.scrollHeight, document.body ? document.body.scrollHeight : 0),
		};
	};

	return { find, restyle, design };
})()
