// Reads, for DesignKit and MatchStyles, what a page is illustrated with and
// what gives it its character: its icons and drawings (each inline SVG as a
// file of its own, with the colours its stylesheets give it), icon fonts,
// how its pictures are shown (size, crop, corners, frame, tilt, filter), the
// details a plain copy of its colours and type would miss, and what changes
// under the pointer. It runs in an isolated world, so the page's own scripts
// can't see it or change what it reports.
(() => {
	const round = (n, to = 1) => Math.round(n * to) / to;
	// Newer colour spaces (oklch, lab, display-p3…) as rgb(): the browser
	// paints one pixel with them.
	let pixel = null;
	const painted = new Map();
	const toRGB = (v) => {
		v = String(v || "");
		if (!/^(lch|lab|oklch|oklab|hsla?|hwb|color)\(/.test(v)) return v;
		if (painted.has(v)) return painted.get(v);
		let out = v;
		try {
			pixel ||= new OffscreenCanvas(1, 1).getContext("2d", { willReadFrequently: true });
			const a = v.match(/\/ ([\d.]+)(%?)\)$/);
			const alpha = a ? Number(a[1]) / (a[2] ? 100 : 1) : 1;
			pixel.fillStyle = "#000";
			pixel.fillStyle = a ? v.replace(/ ?\/ [\d.]+%?\)$/, ")") : v;
			pixel.fillRect(0, 0, 1, 1);
			const [r, g, b] = pixel.getImageData(0, 0, 1, 1).data;
			out = `rgba(${r}, ${g}, ${b}, ${alpha})`;
		} catch {}
		painted.set(v, out);
		return out;
	};
	const hex = (v) => {
		v = toRGB(v);
		const m = String(v || "").match(/^rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)$/);
		if (!m) return String(v || "");
		const a = m[4] === undefined ? 1 : Number(m[4]);
		if (a === 0) return "transparent";
		const h = [m[1], m[2], m[3]].map((n) => Math.max(0, Math.min(255, Math.round(Number(n)))).toString(16).padStart(2, "0")).join("");
		return a < 1 ? `#${h}${Math.round(a * 255).toString(16).padStart(2, "0")}` : `#${h}`;
	};
	const colours = (v) => String(v || "").replace(/\b(?:rgba?|color|lch|lab|oklch|oklab|hsla?|hwb)\([^)]*\)/g, (c) => hex(c));
	const short = (s, n) => (s.length > n ? s.slice(0, n - 1) + "…" : s);
	const clean = (s) => String(s || "").replace(/\s+/g, " ").trim();
	const px = (v) => parseFloat(v) || 0;
	const shown = (el) => {
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) return false;
		return el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true }) : true;
	};
	const classOf = (el) => (typeof el.className === "string" ? el.className : (el.className && el.className.baseVal) || el.getAttribute("class") || "");
	// Class names a build tool made up, and utility classes, don't say what
	// an element is.
	const madeUp = /^(svelte-[a-z0-9]+|sx-[a-z0-9]+|css-[a-z0-9]+|sc-[a-zA-Z]+|jsx-\d+|_[a-zA-Z0-9_-]{5,}|.*__[a-zA-Z0-9]{5,}|[a-zA-Z]{5,7}\d?)$/;
	const utility = /[:[\]/.!]|^-|^(m|p|[mp][xytrblse]|gap|w|h|size|min-w|max-w|min-h|max-h|top|right|bottom|left|inset|z|text|font|leading|tracking|bg|border|rounded|shadow|opacity|flex|grid|col|row|items|justify|self|place|space|overflow|block|inline|hidden|absolute|relative|fixed|sticky|static|order|basis|grow|shrink|translate|rotate|scale|transition|duration|ease|delay|animate|cursor|display|position|select|pointer-events|sr-only|truncate|whitespace|break|underline|uppercase|lowercase|capitalize|italic|aspect|object|fill|stroke|ring|outline|decoration|divide|backdrop|blur|drop-shadow|mix-blend|isolate|container|contents|table|visible|invisible|group|peer|dark|light|antialiased)(-|$)/;
	const plainClass = (el) => classOf(el).split(/\s+/).find((c) => c && !utility.test(c) && (!madeUp.test(c) || /^[a-z]+$/.test(c)));
	const name = (el) => {
		let s = el.tagName.toLowerCase();
		const cls = plainClass(el);
		if (cls) s += "." + short(cls, 32);
		else if (el.id && el.id.length < 40) s += "#" + el.id;
		return s;
	};
	const url = (src) => { try { return new URL(src, document.baseURI).href; } catch { return String(src || ""); } };
	const label = (el) => clean(el.getAttribute("aria-label") || el.getAttribute("title") || el.innerText || el.textContent);

	// The page's elements, those in open shadow roots included.
	const deep = (root, max = 12000) => {
		const out = [];
		const walk = (r) => {
			for (const el of r.querySelectorAll("*")) {
				if (out.length >= max) return;
				out.push(el);
				if (el.shadowRoot) walk(el.shadowRoot);
			}
		};
		walk(root);
		return out;
	};
	const up = (el) => el.parentElement || (el.getRootNode && el.getRootNode().host) || null;
	const isSection = (el) => /^(SECTION|HEADER|FOOTER|NAV|ARTICLE|ASIDE|MAIN|FORM|DIALOG)$/.test(el.tagName) ||
		/^(region|banner|contentinfo|navigation|main)$/.test(el.getAttribute("role") || "");
	const places = new Map();
	// where says which section an element is in, with the section's heading.
	const where = (el) => {
		let s = el;
		while (s && !(isSection(s) && s.tagName !== "MAIN")) s = up(s);
		if (!s) {
			// No sections: the page's own big blocks.
			for (s = el; s && up(s) && !/^(BODY|MAIN)$/.test(up(s).tagName);) s = up(s);
			if (!s || s === document.body) return "the page";
		}
		if (!places.has(s)) {
			const h = s.querySelector("h1, h2, h3");
			places.set(s, name(s) + (h && clean(h.textContent) ? ` ("${short(clean(h.textContent), 32)}")` : ""));
		}
		return places.get(s);
	};

	const turn = (t) => {
		const m = String(t).match(/^matrix\(([^)]+)\)$/);
		if (!m) return 0;
		const [a, b] = m[1].split(",").map(Number);
		return round((Math.atan2(b, a) * 180) / Math.PI, 10);
	};
	const tilt = (cs) => round((cs.animationName === "none" ? turn(cs.transform) : 0) + (cs.rotate && cs.rotate !== "none" ? px(cs.rotate) : 0), 10);

	// sizeOf is an element's size as it's laid out: one that's turned covers
	// more of the page than that.
	const sizeOf = (el) => {
		const r = el.getBoundingClientRect();
		let a = 0;
		for (let e = el, i = 0; e && e !== document.body && i < 5; e = up(e), i++) a += tilt(getComputedStyle(e));
		if (Math.abs(a) < 0.5) return { width: r.width, height: r.height };
		const cs = getComputedStyle(el);
		return { width: el.offsetWidth || px(cs.width) || r.width, height: el.offsetHeight || px(cs.height) || r.height };
	};

	const logoish = /(^|[^a-z])(logo|logos|logotype|wordmark|brandmark|brand-mark)([^a-z]|$)/i;
	const isLogo = (el) => {
		for (let e = el, i = 0; e && i < 6 && !/^(SECTION|MAIN|BODY)$/.test(e.tagName); e = up(e), i++) {
			if (logoish.test([classOf(e).replace(/([a-z])([A-Z])/g, "$1-$2"), e.id, e.getAttribute("aria-label"), e.getAttribute("alt"), e.getAttribute("data-testid")].join(" "))) return true;
			if (e.tagName === "A" && i > 0 && e.closest("header, nav, footer, [role=banner]")) {
				try { const u = new URL(e.getAttribute("href") || "", document.baseURI); if (u.origin === location.origin && u.pathname === "/" && !u.hash) return true; } catch {}
			}
		}
		const t = el.querySelector && el.querySelector(":scope > title");
		return !!t && logoish.test(t.textContent);
	};

	// ── Icons and drawings ──

	const INHERITED = ["fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "stroke-dasharray", "stroke-miterlimit", "fill-rule", "clip-rule", "fill-opacity", "stroke-opacity", "visibility"];
	const OWN = ["opacity", "stop-color", "stop-opacity", "mix-blend-mode"];
	const INITIAL = {
		fill: "rgb(0, 0, 0)", stroke: "none", "stroke-width": "1px", "stroke-linecap": "butt", "stroke-linejoin": "miter", "stroke-dasharray": "none",
		"stroke-miterlimit": "4", "fill-rule": "nonzero", "clip-rule": "nonzero", "fill-opacity": "1", "stroke-opacity": "1", visibility: "visible",
		opacity: "1", "stop-color": "rgb(0, 0, 0)", "stop-opacity": "1", "mix-blend-mode": "normal",
	};
	const TEXTY = ["font-family", "font-size", "font-weight", "letter-spacing", "text-anchor"];
	const XLINK = "http://www.w3.org/1999/xlink";
	const hrefOf = (el) => el.getAttribute("href") || el.getAttributeNS(XLINK, "href") || el.getAttribute("xlink:href") || "";

	const sprites = new Map();
	const sprite = async (href) => {
		const u = url(href).split("#")[0];
		if (!sprites.has(u)) {
			let doc = null;
			try {
				const stop = new AbortController();
				setTimeout(() => stop.abort(), 4000);
				const r = await fetch(u, { signal: stop.signal });
				if (r.ok) doc = new DOMParser().parseFromString(await r.text(), "image/svg+xml");
			} catch {}
			sprites.set(u, doc);
		}
		return sprites.get(u);
	};
	const byId = async (el, href) => {
		const i = href.indexOf("#");
		if (i < 0) return null;
		const id = decodeURIComponent(href.slice(i + 1));
		if (i > 0) { const doc = await sprite(href); return doc && doc.getElementById(id); }
		const root = el.getRootNode();
		return (root.getElementById && root.getElementById(id)) || document.getElementById(id);
	};

	// standalone writes an inline SVG as a file that looks the same on its
	// own: the colours and strokes its stylesheets give it are written on it,
	// what it uses from elsewhere in the page is put in it, and what only the
	// page needs (classes, handlers, data) is left out. Text colour stays
	// currentColor, so an icon takes the colour of what it's put in.
	const standalone = async (svg, keepCurrent) => {
		const copy = svg.cloneNode(true);
		const pairs = [[svg, copy, null]];
		let shapes = 0;
		const paint = { fills: new Set(), strokes: new Set(), widths: new Map(), caps: "", joins: "" };
		while (pairs.length) {
			const [from, to, parent] = pairs.shift();
			const kids = [...from.children], copies = [...to.children];
			kids.forEach((k, i) => { if (copies[i]) pairs.push([k, copies[i], from]); });
			const tag = from.tagName.toLowerCase();
			if (/^(title|desc|metadata|script|style|defs|symbol|lineargradient|radialgradient|clippath|mask|pattern|filter|animate|animatetransform|animatemotion|set|mpath)$/.test(tag) || tag.startsWith("fe")) {
				if (/^(script|metadata|desc)$/.test(tag) || tag === "style") to.remove();
				continue;
			}
			const cs = getComputedStyle(from);
			const pcs = parent ? getComputedStyle(parent) : null;
			if (cs.display === "none" && parent) { to.remove(); continue; }
			const value = (p) => {
				const v = cs.getPropertyValue(p);
				if (/^(fill|stroke|stop-color)$/.test(p) && /^(rgb|color)/.test(v)) return keepCurrent && v === cs.color ? "currentColor" : hex(v);
				if (/^url\(/.test(v)) return v.replace(/url\(["']?[^"')#]*#([^"')]+)["']?\)/, "url(#$1)");
				return p === "stroke-width" ? String(round(px(v), 1000)) : v;
			};
			const start = (p, c) => (c ? c.getPropertyValue(p) : INITIAL[p]);
			for (const p of INHERITED) {
				const v = cs.getPropertyValue(p);
				if (v && v !== start(p, pcs)) to.setAttribute(p, value(p));
				else to.removeAttribute(p);
			}
			for (const p of OWN) {
				const v = cs.getPropertyValue(p);
				if (v && v !== INITIAL[p]) to.setAttribute(p, value(p));
				else to.removeAttribute(p);
			}
			if (/^(text|tspan)$/.test(tag)) for (const p of TEXTY) { const v = cs.getPropertyValue(p); if (v && v !== "normal") to.setAttribute(p, v); }
			// A transform from a stylesheet, when it isn't one moment of an animation.
			if (parent && !from.hasAttribute("transform") && cs.transform !== "none" && cs.animationName === "none" && cs.transform.startsWith("matrix(")) {
				const [ox, oy] = cs.transformOrigin.split(" ").map(px);
				let dx = ox, dy = oy;
				if (cs.transformBox === "fill-box") { try { const b = from.getBBox(); dx += b.x; dy += b.y; } catch {} }
				to.setAttribute("transform", (dx || dy ? `translate(${round(dx, 100)} ${round(dy, 100)}) ` : "") + cs.transform + (dx || dy ? ` translate(${round(-dx, 100)} ${round(-dy, 100)})` : ""));
			}
			if (/^(path|rect|circle|ellipse|line|polyline|polygon|text|use|image)$/.test(tag)) {
				shapes++;
				const f = cs.fill, s = cs.stroke;
				if (f !== "none" && cs.fillOpacity !== "0" && hex(f) !== "transparent") paint.fills.add(f.startsWith("url") ? "gradient" : hex(f));
				if (s !== "none" && px(cs.strokeWidth) > 0) {
					paint.strokes.add(hex(s));
					const w = round(px(cs.strokeWidth), 100);
					paint.widths.set(w, (paint.widths.get(w) || 0) + 1);
					paint.caps = cs.strokeLinecap; paint.joins = cs.strokeLinejoin;
				}
			}
		}

		// What it uses from elsewhere: symbols, gradients, clips, masks.
		let symbolName = "";
		for (const use of [...copy.querySelectorAll("use")].slice(0, 40)) {
			const href = hrefOf(use);
			if (href.startsWith("#") && copy.querySelector("#" + CSS.escape(href.slice(1)))) continue;
			const target = await byId(svg, href);
			if (!target) { if (href && !href.startsWith("#")) use.setAttribute("href", url(href)); continue; }
			if (!symbolName) symbolName = href.slice(href.indexOf("#") + 1);
			const inner = document.createElementNS("http://www.w3.org/2000/svg", "g");
			for (const a of target.attributes) if (/^(fill|stroke|stroke-.*|fill-.*|clip-rule|opacity|transform)$/.test(a.name)) inner.setAttribute(a.name, a.value);
			for (const n of target.tagName.toLowerCase() === "symbol" || target.tagName.toLowerCase() === "svg" ? target.childNodes : [target]) inner.appendChild(document.importNode(n, true));
			const vb = target.getAttribute("viewBox");
			if (vb) {
				if (!copy.getAttribute("viewBox") && copy.children.length === 1) copy.setAttribute("viewBox", vb);
				else if (copy.getAttribute("viewBox") !== vb) {
					const box = document.createElementNS("http://www.w3.org/2000/svg", "svg");
					box.setAttribute("viewBox", vb);
					for (const a of ["x", "y", "width", "height"]) if (use.getAttribute(a)) box.setAttribute(a, use.getAttribute(a));
					box.append(...inner.childNodes);
					inner.appendChild(box);
				}
			}
			const x = px(use.getAttribute("x")), y = px(use.getAttribute("y"));
			if ((x || y) && !vb) inner.setAttribute("transform", `translate(${x} ${y})`);
			shapes += inner.querySelectorAll("path,rect,circle,ellipse,line,polyline,polygon").length;
			use.replaceWith(inner);
		}
		const needed = () => {
			const ids = new Set();
			for (const el of [copy, ...copy.querySelectorAll("*")]) for (const a of el.attributes) {
				for (const m of a.value.matchAll(/url\(["']?#([^"')]+)["']?\)/g)) ids.add(m[1]);
				if (/^(xlink:)?href$/.test(a.name) && a.value.startsWith("#")) ids.add(a.value.slice(1));
				if (/^(begin|end)$/.test(a.name)) for (const m of a.value.matchAll(/([\w-]+)\.(begin|end|click)/g)) ids.add(m[1]);
			}
			return ids;
		};
		for (let pass = 0; pass < 3; pass++) {
			let added = false;
			for (const id of needed()) {
				if (copy.querySelector("#" + CSS.escape(id))) continue;
				const t = await byId(svg, "#" + id);
				if (!t) continue;
				let defs = copy.querySelector(":scope > defs");
				if (!defs) { defs = document.createElementNS("http://www.w3.org/2000/svg", "defs"); copy.prepend(defs); }
				defs.appendChild(document.importNode(t, true));
				added = true;
			}
			if (!added) break;
		}
		// What only the page needs.
		const ids = needed();
		for (const el of [copy, ...copy.querySelectorAll("*")]) {
			for (const a of [...el.attributes]) {
				const n = a.name;
				if (n === "id" ? !ids.has(a.value) : /^(class|style|role|tabindex|focusable|jsx|data-.*|aria-.*|on.*|svelte-.*|_ng.*|slot|part)$/i.test(n)) el.removeAttribute(n);
			}
			if (/^(script|foreignobject)$/i.test(el.tagName) && el !== copy) el.remove();
		}
		const t = copy.querySelector(":scope > title");
		const title = t ? clean(t.textContent) : "";
		if (t) t.remove();
		copy.setAttribute("xmlns", "http://www.w3.org/2000/svg");
		const r = sizeOf(svg), cs = getComputedStyle(svg);
		const w = round(r.width || px(svg.getAttribute("width")) || px(cs.width)), h = round(r.height || px(svg.getAttribute("height")) || px(cs.height));
		if (!copy.getAttribute("viewBox")) copy.setAttribute("viewBox", `0 0 ${px(svg.getAttribute("width")) || w || 24} ${px(svg.getAttribute("height")) || h || 24}`);
		if (w) copy.setAttribute("width", w); else copy.removeAttribute("width");
		if (h) copy.setAttribute("height", h); else copy.removeAttribute("height");
		for (const a of ["x", "y", "xml:space", "version", "enable-background", "visibility"]) copy.removeAttribute(a);
		let markup = new XMLSerializer().serializeToString(copy).replace(/<!--[\s\S]*?-->/g, "").replace(/>\s+</g, "><").replace(/ xmlns:(?!xlink)[\w-]+="[^"]*"/g, "");
		const key = markup.replace(/^<svg[^>]*>/, (m) => m.replace(/ (width|height)="[^"]*"/g, "")).replace(/ id="[^"]*"/g, "").replace(/url\(#[^)]*\)/g, "url()");
		const width = [...paint.widths.entries()].sort((a, b) => b[1] - a[1])[0];
		return {
			markup, key, shapes, title, symbolName, width: w, height: h, viewBox: copy.getAttribute("viewBox"),
			fills: [...paint.fills].slice(0, 8), strokes: [...paint.strokes].slice(0, 8), strokeWidth: width ? width[0] : 0, caps: paint.caps, joins: paint.joins,
			texture: !!copy.querySelector("feTurbulence"), moves: !!copy.querySelector("animate, animateTransform, animateMotion"),
		};
	};

	// The icon set an SVG says it's from, and its name there.
	const setOf = (svg) => {
		const classes = classOf(svg).split(/\s+/);
		const sets = [["lucide", "Lucide"], ["tabler-icon", "Tabler Icons"], ["icon-tabler", "Tabler Icons"], ["feather", "Feather"], ["bi", "Bootstrap Icons"], ["fa", "Font Awesome"],
			["ph", "Phosphor"], ["octicon", "Octicons"], ["iconoir", "Iconoir"], ["ri", "Remix Icon"], ["remixicon", "Remix Icon"], ["heroicon", "Heroicons"], ["ionicon", "Ionicons"], ["mdi", "Material Design Icons"], ["hgi", "Hugeicons"], ["solar", "Solar"]];
		for (const [prefix, set] of sets) {
			const c = classes.find((c) => c.startsWith(prefix + "-") && c !== prefix + "-icon" && !/^(fa-(w-\d+|fw|lg|[0-9]x|solid|regular|brands|light|thin|duotone)|lucide-icon)$/.test(c));
			if (c) return { set, icon: c.slice(prefix.length + 1) };
		}
		for (const c of classes) if (/^(lucide|feather|tabler-icon)$/.test(c)) return { set: { lucide: "Lucide", feather: "Feather", "tabler-icon": "Tabler Icons" }[c], icon: "" };
		if (svg.getAttribute("data-icon") && /svg-inline--fa|fa/.test(classOf(svg))) return { set: "Font Awesome", icon: svg.getAttribute("data-icon") };
		const iconify = svg.getAttribute("data-icon") || "";
		if (/^[a-z0-9-]+:[a-z0-9-]+$/.test(iconify)) return { set: "Iconify " + iconify.split(":")[0], icon: iconify.split(":")[1] };
		if (classes.some((c) => /^MuiSvgIcon/.test(c))) return { set: "Material Icons (MUI)", icon: (svg.getAttribute("data-testid") || "").replace(/Icon$/, "") };
		if (svg.getAttribute("data-slot") === "icon") return { set: "Heroicons", icon: "" };
		if (classes.some((c) => c === "anticon" || c.startsWith("anticon-"))) return { set: "Ant Design Icons", icon: "" };
		return { set: "", icon: "" };
	};
	const unhashed = (c) => c.replace(/^(?=[A-Za-z0-9-]*[A-Z0-9])[A-Za-z0-9-]{4,8}_(?=[a-zA-Z])/, "").replace(/__[A-Za-z0-9_-]{4,8}$/, ""); // a CSS module's "x1Y2z3_icon"
	const slug = (s) => clean(s).replace(/([a-z])([A-Z])/g, "$1-$2").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 36).replace(/-+$/, "");

	// files says, for the outline, which kit file an element's drawing is in.
	const files = new WeakMap();
	const fileOf = (el) => files.get(el) || "";

	// iconSized tells an icon from a drawing: small, or a little larger and
	// about square with few shapes.
	const iconSized = (svg, r) => {
		const size = Math.max(r.width, r.height), ratio = r.width / Math.max(1, r.height);
		return size <= 48 || (size <= 80 && ratio > 0.6 && ratio < 1.7 && svg.querySelectorAll("*").length <= 14);
	};

	// lettering tells an SVG that's a word drawn as shapes: "word" when it's
	// the words of the link it's in, "mark" when it's another name, as in a
	// row of customers' logos.
	const lettering = (svg, beside) => {
		if (svg.querySelector("text") && !svg.querySelector("path,rect,circle,ellipse,line,polyline,polygon,image,use")) return "word";
		let parts = 0, paths = 0, x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
		for (const p of svg.querySelectorAll("path")) {
			const cs = getComputedStyle(p);
			if (cs.fill === "none" && cs.stroke === "none") continue;
			paths++;
			parts += (p.getAttribute("d") || "").split(/[Mm]/).length - 1;
			try { const b = p.getBBox(); x0 = Math.min(x0, b.x); y0 = Math.min(y0, b.y); x1 = Math.max(x1, b.x + b.width); y1 = Math.max(y1, b.y + b.height); } catch {}
		}
		const linked = !!svg.closest("a, button, [role=button]"); // elsewhere letters can be an icon: PHP's, TypeScript's
		const letters = linked ? beside.replace(/\bmenu\b/i, "").replace(/[^\p{L}\p{N}]/gu, "").length : 0;
		if (parts < 3) return "";
		// In a menu that isn't open there's no telling its shape.
		if (!shown(svg)) return letters >= 3 && paths <= 2 && parts >= letters && parts <= letters * 2.4 ? "word" : "";
		if (!(x1 > x0) || !(y1 > y0)) return "";
		const wide = (x1 - x0) / (y1 - y0);
		const r = svg.getBoundingClientRect();
		if (letters >= 3 && letters <= 24 && r.height <= 60 && parts >= letters && parts <= letters * 2.4 && wide >= letters * 0.35 && wide <= letters * 1.05) return "word";
		if (parts >= 5 && wide >= 2.6 && r.height <= 64 && r.width >= 52 && r.width <= 260 && [...svg.querySelectorAll("path")].every((p) => getComputedStyle(p).stroke === "none")) return "mark";
		return "";
	};

	// drawings returns every distinct inline SVG as a file. known are those
	// found before, at another size: the same drawing keeps its name.
	const drawings = async (known) => {
		const byKey = new Map((known || []).map((d) => [d.key, { ...d, old: true }]));
		const names = new Set((known || []).map((d) => d.file));
		const list = [];
		let bytes = 0;
		const svgs = deep(document.documentElement).filter((e) => e.tagName.toLowerCase() === "svg" && !e.ownerSVGElement);
		// Those on show first, then those in menus that aren't open.
		const open = svgs.filter(shown);
		const closed = svgs.filter((e) => !shown(e) && e.querySelector("path,rect,circle,line,polyline,polygon,use,ellipse") && !e.querySelector(":scope > symbol, :scope > defs > symbol") &&
			!(e.getAttribute("width") === "0" || e.getAttribute("height") === "0"));
		for (const svg of [...open, ...closed.slice(0, 120)]) {
			if (list.length >= 260 || bytes > 6e6) break;
			const visible = shown(svg);
			const r = svg.getBoundingClientRect();
			const size = Math.max(r.width, r.height);
			if (visible && size < 5) continue;
			const holder = svg.closest("button, a, [role=button], label, summary, li") || up(svg);
			const beside = holder ? short(label(holder), 40) : "";
			const words = lettering(svg, beside);
			const logo = isLogo(svg) || words === "mark";
			if (words === "word" && !logo) continue;
			const small = !visible || iconSized(svg, r);
			let d;
			try { d = await standalone(svg, small || logo); } catch { continue; }
			if (!d.shapes && !d.texture) continue;
			if (!small && !logo && !svg.querySelector("path,circle,ellipse,line,polyline,polygon,text,image,use")) continue; // boxes of gradient: a shade over something
			const kind = logo ? "logo" : d.texture && d.shapes <= 2 ? "texture" : small ? "icon" : "drawing";
			const colour = hex(getComputedStyle(svg).color);
			const key = kind + d.key;
			const had = byKey.get(key);
			if (had) {
				if (!had.old) had.count++;
				had.seen = had.seen || visible;
				const w = where(svg);
				if (!had.places.includes(w) && had.places.length < 6) had.places.push(w);
				if (beside && !had.beside.includes(beside) && had.beside.length < 4) had.beside.push(beside);
				const s = `${d.width}×${d.height}`;
				if (visible && !had.sizes.includes(s) && had.sizes.length < 5) had.sizes.push(s);
				files.set(svg, had.file);
				continue;
			}
			if (d.markup.length > 4e5) continue;
			const { set, icon } = setOf(svg);
			let base = slug(icon) || slug(d.symbolName) || slug(d.title) || slug(svg.getAttribute("aria-label") || "");
			if (!base && kind !== "drawing" && beside.length <= 24) base = slug(beside);
			if (kind === "logo" && !base) base = slug(beside.replace(/^(show|view|read|see)\b.*\b(from|for|by)\b/i, "").slice(0, 24));
			if (!base) { const c = plainClass(svg) || (up(svg) && plainClass(up(svg))); if (c) base = slug(unhashed(c)); }
			if (!base || /^(icon|svg|logo|display-.*)$/.test(base) && base !== "logo" || base === "logo" && kind !== "logo") base = kind;
			const dir = { icon: "icons/", logo: "logos/", drawing: "drawings/", texture: "drawings/" }[kind];
			let file = dir + base + ".svg";
			for (let i = 2; names.has(file); i++) file = `${dir}${base}-${i}.svg`;
			names.add(file);
			bytes += d.markup.length;
			const item = {
				file, kind, key, set, icon, colour, markup: d.markup, viewBox: d.viewBox, shapes: d.shapes, fills: d.fills, strokes: d.strokes, strokeWidth: d.strokeWidth,
				caps: d.caps, joins: d.joins, moves: d.moves, grain: d.texture && kind !== "texture", count: 1, seen: visible, sizes: visible ? [`${d.width}×${d.height}`] : [], places: [where(svg)], beside: beside ? [beside] : [],
				tilt: tilt(getComputedStyle(svg)),
			};
			byKey.set(key, item);
			list.push(item);
			files.set(svg, file);
		}
		return [...byKey.values()].map(({ old, ...d }) => d);
	};

	// glyphs are icons drawn by a font: by class with a ::before, or by name.
	const iconFont = /material (icons|symbols)|font ?awesome|^fa-|phosphor|remixicon|bootstrap-icons|tabler-icons|codicon|ionicons|icomoon|iconfont|glyph|[- ]icons?\b|^icons?$/i;
	const firstFamily = (cs) => cs.fontFamily.split(",")[0].trim().replace(/^["']|["']$/g, "");
	// glyphFont is the icon font an element's own glyph is drawn with, or "".
	const glyphFont = (el) => {
		const own = getComputedStyle(el);
		if (iconFont.test(firstFamily(own)) && el.children.length === 0 && clean(el.textContent)) return firstFamily(own);
		for (const p of ["::before", "::after"]) {
			const cs = getComputedStyle(el, p);
			const c = (cs.content || "").replace(/^["']|["']$/g, "");
			if (!c || c === "none" || c === "normal") continue;
			const code = c.codePointAt(0);
			if ((code >= 0xe000 && code <= 0xf8ff) || code >= 0xf0000 || (iconFont.test(firstFamily(cs)) && c.length <= 2)) return firstFamily(cs);
		}
		return "";
	};
	const glyphs = () => {
		const fams = new Map();
		for (const el of deep(document.body || document.documentElement)) {
			if (!/^(I|SPAN|EM|B|DIV|A|BUTTON|LI)$/.test(el.tagName) || el.children.length > 2) continue;
			const font = glyphFont(el);
			if (!font || !shown(el)) continue;
			const own = getComputedStyle(el);
			const word = el.children.length ? "" : clean(el.textContent);
			const cls = classOf(el).split(/\s+/).filter((c) => c && !utility.test(c));
			const what = /^[a-z_0-9]{2,40}$/.test(word) ? word : cls.find((c) => /-/.test(c)) || cls[0] || "a glyph";
			const f = fams.get(font) || { font, count: 0, names: [], sizes: [], colours: [], places: [] };
			f.count++;
			const add = (l, v, n) => { if (v && !l.includes(v) && l.length < n) l.push(v); };
			add(f.names, what, 60); add(f.sizes, own.fontSize, 5); add(f.colours, hex(own.color), 5); add(f.places, where(el), 6);
			fams.set(font, f);
		}
		return [...fams.values()];
	};

	// ── Pictures ──

	const cover = (a, b) => {
		const w = Math.min(a.right, b.right) - Math.max(a.left, b.left), h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
		return w > 0 && h > 0 ? (w * h) / Math.max(1, b.width * b.height) : 0;
	};
	// treatment is how a picture is shown: its own styles, and those of the
	// boxes drawn tightly around it (the one that rounds and clips it, its
	// frame), and what's laid over it.
	const treatment = (el, background) => {
		const out = [];
		const cs = getComputedStyle(el), r = el.getBoundingClientRect();
		if (background) {
			if (!/^auto( auto)?$/.test(cs.backgroundSize)) out.push(`background-size ${cs.backgroundSize}`);
			if (!/^0% 0%$/.test(cs.backgroundPosition)) out.push(`at ${cs.backgroundPosition}`);
			if (/^repeat/.test(cs.backgroundRepeat)) out.push("tiled");
		} else {
			if (cs.objectFit !== "fill") out.push(`object-fit ${cs.objectFit}`);
			if (cs.objectPosition !== "50% 50%") out.push(`object-position ${cs.objectPosition}`);
		}
		const done = new Set();
		const once = (k, v) => { if (!done.has(k)) { done.add(k); out.push(v); } };
		let angle = 0;
		for (let e = el, i = 0; e && e !== document.body && i < 5; e = up(e), i++) {
			const b = e.getBoundingClientRect(), s = i ? getComputedStyle(e) : cs;
			if (i && (b.width * b.height > r.width * r.height * 1.7 || b.width > r.width + 120)) break;
			const rad = px(s.borderTopLeftRadius) || px(s.borderBottomRightRadius);
			if (rad && (i === 0 || s.overflow !== "visible" || s.clipPath !== "none" || hex(s.backgroundColor) !== "transparent")) {
				once("radius", /%/.test(s.borderTopLeftRadius) && px(s.borderTopLeftRadius) >= 50 || rad * 2 >= Math.min(b.width, b.height) - 1 ? "fully round" : `corner radius ${s.borderRadius}`);
			}
			if (px(s.borderTopWidth) + px(s.borderBottomWidth) > 0 && s.borderTopStyle !== "none" && hex(s.borderTopColor) !== "transparent") once("border", `border ${s.borderTopWidth} ${s.borderTopStyle} ${hex(s.borderTopColor)}`);
			if (s.boxShadow !== "none") once("shadow", `shadow ${short(colours(s.boxShadow), 120)}`);
			if (s.filter !== "none") once("filter", `filter ${short(s.filter, 240)}`);
			if (s.mixBlendMode !== "normal") once("blend", `mix-blend-mode ${s.mixBlendMode}`);
			if (s.opacity !== "1" && s.animationName === "none") once("opacity", `opacity ${round(Number(s.opacity), 100)}`);
			const mask = s.maskImage || s.webkitMaskImage;
			if (mask && mask !== "none") once("mask", /gradient/.test(mask) ? `fades out (mask ${short(colours(mask), 90)})` : "cut to a shape by a mask");
			if (s.clipPath !== "none") once("clip", `clip-path ${short(s.clipPath, 400)}`);
			if (i && px(s.paddingTop) >= 3 && px(s.paddingLeft) >= 3 && hex(s.backgroundColor) !== "transparent") once("frame", `in a frame: ${s.padding} of ${hex(s.backgroundColor)}`);
			angle += tilt(s);
		}
		if (Math.abs(angle) >= 0.5 && Math.abs(angle) < 90) out.push(`tilted ${round(angle, 10)}deg`);
		// Gradients and tints laid over it.
		const box = up(el);
		if (box) {
			for (const p of ["::before", "::after"]) {
				const s = getComputedStyle(box, p);
				if (s.content !== "none" && s.content !== "normal" && s.position === "absolute" && (s.backgroundImage !== "none" || hex(s.backgroundColor) !== "transparent") && px(s.width) >= r.width * 0.8 && px(s.height) >= r.height * 0.4) {
					once("over", `overlaid with ${short(s.backgroundImage !== "none" ? colours(s.backgroundImage) : hex(s.backgroundColor), 110)}`);
				}
			}
			for (const sib of box.children) {
				if (sib === el || sib.contains(el) || clean(sib.textContent)) continue;
				const s = getComputedStyle(sib);
				if (s.position === "absolute" && (s.backgroundImage.includes("gradient") || /^#.{8}$/.test(hex(s.backgroundColor))) && cover(sib.getBoundingClientRect(), r) > 0.7) once("over", `overlaid with ${short(s.backgroundImage !== "none" ? colours(s.backgroundImage) : hex(s.backgroundColor), 110)}`);
			}
		}
		return out;
	};
	const captionOf = (el) => {
		const f = el.closest("figure");
		const c = f && f.querySelector("figcaption");
		if (!c || !clean(c.textContent)) return "";
		const cs = getComputedStyle(c);
		return `caption "${short(clean(c.textContent), 40)}" in ${cs.fontSize} ${cs.fontFamily.split(",")[0]} ${hex(cs.color)}`;
	};
	const shape = (w, h) => {
		const r = w / h;
		for (const [a, b] of [[1, 1], [4, 3], [3, 2], [16, 9], [16, 10], [2, 1], [21, 9], [5, 4], [3, 4], [2, 3], [9, 16], [4, 5], [1, 2], [3, 1]]) if (Math.abs(r - a / b) / (a / b) < 0.03) return `${a}:${b}`;
		return round(r, 100) + ":1";
	};
	const pictures = (root) => {
		const out = [];
		const add = (el, src, o) => {
			const r = sizeOf(el);
			const w = o.pseudo ? round(px(o.pseudo.width)) || round(r.width) : round(r.width), h = o.pseudo ? round(px(o.pseudo.height)) || round(r.height) : round(r.height), size = Math.max(w, h);
			if (!src || size < 5) return;
			const own = o.pseudo || getComputedStyle(el);
			const covers = own.pointerEvents === "none" && /absolute|fixed/.test(own.position) && w >= innerWidth * 0.8 && h >= innerHeight * 0.5;
			const round50 = o.treatment.includes("fully round");
			const vector = /\.svg([?#]|$)|^data:image\/svg/i.test(src);
			const person = /avatar|author|profile|headshot|portrait|team|member|user/i.test([classOf(el), el.alt, classOf(up(el) || el), src.startsWith("data:") ? "" : src].join(" "));
			let role;
			if (isLogo(el) && o.tag !== "video") role = "logo";
			else if (o.tag === "video") role = size >= 64 ? "video" : "icon";
			else if (o.background && o.treatment.includes("tiled") && !/cover|contain/.test(own.backgroundSize) && size > 64) role = "texture";
			else if (covers && (Number(own.opacity) < 0.7 || own.mixBlendMode !== "normal")) role = "texture";
			else if (o.masked) role = size <= 64 ? "icon" : "drawing";
			else if (round50 && size <= 220 && Math.abs(w - h) <= 2 && !vector || person && size <= 120) role = "portrait";
			else if (size <= 48 || vector && size <= 64) role = "icon";
			else if (vector) role = "drawing";
			else if (o.background && w >= innerWidth * 0.9) role = "background";
			else role = "picture";
			out.push({
				src: src.startsWith("data:") ? short(src, 2e5) : url(src), role, tag: o.tag, width: w, height: h, shape: shape(w || 1, h || 1), natural: o.natural || "", alt: short(clean(el.alt || el.getAttribute("aria-label") || ""), 80),
				treatment: o.treatment, caption: captionOf(el), where: where(el), name: name(el), loop: !!o.loop,
			});
		};
		const urlsIn = (v) => [...String(v).matchAll(/url\((?:"([^"]+)"|'([^']+)'|([^)]+))\)/g)].map((m) => m[1] || m[2] || m[3]).filter((u) => u && !u.startsWith("#") && !/^[^?]*#/.test(u.startsWith("data:") ? "" : u.replace(/^[^#]*\.svg/, "")));
		for (const el of [root, ...deep(root)]) {
			if (out.length >= 400) break;
			if (!shown(el)) continue;
			if (el.tagName === "IMG") add(el, el.currentSrc || el.src, { tag: "img", treatment: treatment(el), natural: el.naturalWidth ? `${el.naturalWidth}×${el.naturalHeight}` : "" });
			else if (el.tagName === "VIDEO") add(el, el.poster || el.currentSrc || el.src || (el.querySelector("source") || {}).src, { tag: "video", treatment: treatment(el), loop: el.autoplay && el.loop });
			else if (el.tagName === "svg" || el.ownerSVGElement) continue;
			else {
				for (const p of [null, "::before", "::after"]) {
					const cs = getComputedStyle(el, p);
					if (p && (cs.content === "none" || cs.content === "normal")) continue;
					for (const u of urlsIn(cs.backgroundImage)) {
						if (!p) { add(el, u, { tag: "background", background: true, treatment: treatment(el, true) }); continue; }
						const over = [`on its ${p}`, `${cs.width} × ${cs.height}`];
						if (/^repeat/.test(cs.backgroundRepeat)) over.push("tiled");
						if (cs.backgroundSize !== "auto") over.push(`background-size ${cs.backgroundSize}`);
						if (cs.position === "fixed") over.push("fixed over the page");
						if (cs.mixBlendMode !== "normal") over.push(`mix-blend-mode ${cs.mixBlendMode}`);
						if (cs.opacity !== "1") over.push(`opacity ${round(Number(cs.opacity), 1000)}`);
						if (cs.filter !== "none") over.push(`filter ${cs.filter}`);
						add(el, u, { tag: "background", background: true, pseudo: cs, treatment: over });
					}
					for (const u of urlsIn(cs.maskImage || cs.webkitMaskImage || "")) add(el, u, { tag: "mask", masked: true, background: true, treatment: [...(p ? [p] : []), `drawn in ${hex(cs.backgroundColor)}`] });
					if (p) for (const u of urlsIn(cs.content)) add(el, u, { tag: p, treatment: [p] });
				}
			}
		}
		return out;
	};

	// ── What sets the page apart ──

	const details = (root) => {
		const found = new Map();
		// sample is the words it's on, when the same thing is done to several.
		// key is what makes two the same, when it isn't all of text.
		const note = (kind, text, el, sample, key) => {
			const k = kind + "|" + (key || text);
			sample = sample ? short(clean(sample), 32) : "";
			const had = found.get(k);
			if (had) {
				had.count++;
				if (sample && had.samples.length < 3 && !had.samples.includes(sample)) had.samples.push(sample);
				return;
			}
			if ([...found.values()].filter((f) => f.kind === kind).length >= 8) return;
			found.set(k, { kind, text, count: 1, where: el ? where(el) : "", samples: sample ? [sample] : [] });
		};
		const vw = innerWidth, vh = innerHeight;
		const emoji = /^(?:\p{Emoji_Presentation}|\p{Emoji}\uFE0F|\u200D)+$/u;
		for (const el of [root, ...deep(root, 8000)]) {
			if (!el.tagName || el.ownerSVGElement || /^(HEAD|SCRIPT|STYLE|META|LINK|TITLE|BR|OPTION|TEMPLATE|NOSCRIPT)$/.test(el.tagName) || !shown(el)) continue;
			const cs = getComputedStyle(el), r = el.getBoundingClientRect(), n = name(el);
			const parent = up(el), pcs = parent ? getComputedStyle(parent) : null;
			if (/url\(/.test(cs.cursor) && (!pcs || pcs.cursor !== cs.cursor)) note("cursor", `its own pointer on ${n}: ${short(cs.cursor.replace(/url\("?(data:[^"),]{0,30})[^")]*"?\)/, "url($1…)"), 120)}`, el);
			if (cs.cursor === "none" && (!pcs || pcs.cursor !== "none")) note("cursor", `the pointer is hidden over ${n}, and something drawn by a script stands in for it`, el);
			const a = tilt(cs);
			if (Math.abs(a) >= 0.5 && Math.abs(a) <= 60 && r.width >= 16 && el.tagName !== "svg") note("tilted", `${n} is turned ${a}deg`, el, el.textContent);
			const glass = cs.backdropFilter || cs.webkitBackdropFilter;
			if (glass && glass !== "none") note("glass", `${n}: backdrop-filter ${glass} on ${hex(cs.backgroundColor)}`, el);
			const clip = cs.webkitBackgroundClip || cs.backgroundClip;
			if (/text/.test(clip) && cs.backgroundImage !== "none") note("text", `"${short(clean(el.textContent), 32)}" is filled with ${short(colours(cs.backgroundImage), 140)} (background-clip: text)`, el);
			if (px(cs.webkitTextStrokeWidth) > 0) note("text", `"${short(clean(el.textContent), 32)}" is outlined: -webkit-text-stroke ${cs.webkitTextStrokeWidth} ${hex(cs.webkitTextStrokeColor)}`, el);
			if (cs.writingMode !== "horizontal-tb") note("text", `"${short(clean(el.textContent), 32)}" runs vertically (${cs.writingMode})`, el);
			if (cs.textShadow !== "none" && (!pcs || pcs.textShadow !== cs.textShadow)) note("text", `${n}: text-shadow ${short(colours(cs.textShadow), 100)}`, el);
			const own = [...el.childNodes].some((c) => c.nodeType === 3 && clean(c.textContent));
			if (own && px(cs.fontSize) >= 120) note("text", `"${short(clean(el.textContent), 32)}" is set very large: ${cs.fontSize} ${cs.fontFamily.split(",")[0]}`, el);
			if (own && pcs && /^(EM|I|SPAN|STRONG|B|MARK|U|A|CODE|KBD|SUP|SMALL|S|DEL|INS)$/.test(el.tagName) && el.closest("h1, h2, h3, p, blockquote") && !el.closest("a, button, [role=button]") && clean(el.textContent).length > 2 && el.textContent.length < 90) {
				const diff = [];
				if (cs.fontFamily !== pcs.fontFamily) diff.push(cs.fontFamily.split(",")[0]);
				if (cs.fontStyle !== pcs.fontStyle) diff.push(cs.fontStyle);
				if (el.closest("h1, h2, h3") && cs.color !== pcs.color && el.tagName !== "A") diff.push(hex(cs.color));
				if (hex(cs.backgroundColor) !== "transparent" && el.tagName !== "CODE" && el.tagName !== "KBD") diff.push(`highlighted ${hex(cs.backgroundColor)}`);
				if (diff.length) note("phrase", `words inside ${el.closest("h1, h2, h3, p, blockquote").tagName.toLowerCase()} set apart: ${diff.join(", ")}`, el, el.textContent);
			}
			if (cs.textDecorationLine !== "none" && (cs.textDecorationStyle !== "solid" || px(cs.textDecorationThickness) >= 2 || px(cs.textUnderlineOffset) >= 3) && (!pcs || pcs.textDecorationLine !== cs.textDecorationLine)) note("underline", `${el.tagName.toLowerCase()} underlined ${cs.textDecorationStyle} ${cs.textDecorationThickness} ${hex(cs.textDecorationColor)}, ${cs.textUnderlineOffset} below`, el);
			if (/dashed|dotted|double|groove|ridge/.test(cs.borderTopStyle + cs.borderBottomStyle + cs.borderLeftStyle) && px(cs.borderTopWidth) + px(cs.borderBottomWidth) + px(cs.borderLeftWidth) > 0) {
				const side = px(cs.borderTopWidth) && /dash|dot|doub/.test(cs.borderTopStyle) ? "Top" : px(cs.borderBottomWidth) && /dash|dot|doub/.test(cs.borderBottomStyle) ? "Bottom" : "Left";
				const line = `${cs[`border${side}Width`]} ${cs[`border${side}Style`]} ${hex(cs[`border${side}Color`])} lines`;
				if (hex(cs[`border${side}Color`]) !== "transparent") note("lines", `${n}: ${line}`, el, "", line);
			}
			const big = r.width >= vw * 0.5 && r.height >= 120;
			for (const p of [null, "::before", "::after"]) {
				const s = p ? getComputedStyle(el, p) : cs;
				if (p && (s.content === "none" || s.content === "normal")) continue;
				if (s.mixBlendMode !== "normal") note("blended", `${n}${p || ""}: mix-blend-mode ${s.mixBlendMode}${s.opacity !== "1" ? `, opacity ${round(Number(s.opacity), 1000)}` : ""}${s.filter !== "none" ? `, filter ${s.filter}` : ""}${/url\(/.test(s.backgroundImage) ? ", drawn with an image" : ""}`, el);
				const bi = s.backgroundImage;
				const tile = /^\d+(\.\d+)?px( \d+(\.\d+)?px)?/.test(s.backgroundSize) && px(s.backgroundSize) <= 160;
				if (/gradient/.test(bi) && !/url\(/.test(bi) && (tile || /repeating-/.test(bi))) note("pattern", `${n}${p || ""}: a repeating pattern, ${short(colours(bi), 160)} at ${s.backgroundSize}`, el);
				else if (/gradient/.test(bi) && new Set(colours(bi).match(/#[0-9a-f]{6,8}|transparent/g) || []).size > 1 && (big || p && px(s.width) >= vw * 0.4) && !/text/.test(s.webkitBackgroundClip || "")) note("gradient", `${n}${p || ""}: ${short(colours(bi), 200)}`, el);
				if (p) {
					const c = s.content.replace(/^["']|["']$/g, "");
					const code = c.codePointAt(0) || 0;
					if (c && c.length <= 3 && el.tagName !== "Q" && /[\p{S}\p{P}]/u.test(c) && !(code >= 0xe000 && code <= 0xf8ff)) note("mark", `${n}${p} draws "${c}"`, el);
					if (c === "" && px(s.width) > 0 && px(s.height) > 0 && px(s.width) <= 60 && px(s.height) <= 60 && (hex(s.backgroundColor) !== "transparent" || px(s.borderTopWidth) > 0 && hex(s.borderTopColor) !== "transparent")) note("mark", `${n}${p} draws a ${s.width} × ${s.height} ${px(s.borderTopLeftRadius) * 2 >= px(s.width) - 1 ? "dot" : "mark"} in ${hex(s.backgroundColor) !== "transparent" ? hex(s.backgroundColor) : hex(s.borderTopColor)}`, el);
				}
			}
			const mask = cs.maskImage || cs.webkitMaskImage;
			if (mask && /gradient/.test(mask)) note("fade", `${n} fades out at its edge: mask-image ${short(colours(mask), 120)}`, el);
			if (cs.clipPath !== "none" && r.width >= 24 && r.height >= 24 && !/^(inset|rect)\(/.test(cs.clipPath)) note("cut", `${n} is cut to a shape: clip-path ${short(cs.clipPath, 400)}`, el);
			if (/blur\((\d{2,})/.test(cs.filter) && r.width >= 60) note("glow", `${n}: a soft glow, ${cs.filter} on ${hex(cs.backgroundColor) !== "transparent" ? hex(cs.backgroundColor) : short(colours(cs.backgroundImage), 80)}, ${round(r.width)}×${round(r.height)}`, el);
			if (cs.position === "sticky" && r.height >= 60) note("scroll", `${n} stays in view while the page scrolls (sticky, top ${cs.top})`, el);
			if (cs.scrollSnapType && cs.scrollSnapType !== "none") note("scroll", `${n} snaps as it's scrolled: ${cs.scrollSnapType}`, el);
			if (cs.animationTimeline && cs.animationTimeline !== "auto") note("scroll", `${n}: ${cs.animationName.replace(/(, none)+$/, "")} plays as the page scrolls (animation-timeline ${cs.animationTimeline.replace(/(, auto)+$/, "")})`, el);
			if (el.tagName === "CANVAS" && r.width >= 40) note("canvas", `${n}: a ${round(r.width)}×${round(r.height)} canvas a script draws on`, el);
			if (el.tagName === "VIDEO" && el.autoplay && r.width >= 100) note("video", `${n}: a ${round(r.width)}×${round(r.height)} video that plays by itself${el.loop ? ", looping" : ""}`, el);
			if (el.children.length === 0 && own && emoji.test(clean(el.textContent)) && clean(el.textContent)) note("emoji", `"${clean(el.textContent)}" used as a picture, ${cs.fontSize}`, el);
			if ((px(cs.marginLeft) <= -6 || px(cs.marginTop) <= -10) && r.width < vw * 0.8 && (hex(cs.backgroundColor) !== "transparent" || cs.borderTopStyle !== "none" && px(cs.borderTopWidth) > 0 || el.tagName === "IMG" || el.querySelector(":scope > img"))) note("overlap", `${n} overlaps what's beside it: margin ${cs.margin}`, el);
		}
		return [...found.values()];
	};

	// sections are the page's main parts, top to bottom, for a picture of
	// each: together they cover the page. A tall part is taken apart, and a
	// small one (a headline on its own) goes with what follows it.
	const sections = () => {
		const bands = [];
		const kidsOf = (el) => [...el.children].flatMap((k) => (getComputedStyle(k).display === "contents" ? [...k.children] : [k]))
			.filter((k) => !/^(SCRIPT|STYLE|TEMPLATE|NOSCRIPT|svg)$/.test(k.tagName) && shown(k) && getComputedStyle(k).position !== "fixed");
		const walk = (el, depth) => {
			for (const k of kidsOf(el)) {
				const r = k.getBoundingClientRect();
				if (r.height < 24 || r.width < innerWidth * 0.18 || r.bottom + scrollY <= 0) continue;
				if (r.height > innerHeight * 1.5 && depth < 14 && kidsOf(k).some((c) => c.getBoundingClientRect().height >= 100)) { walk(k, depth + 1); continue; }
				bands.push({ els: [k], top: Math.max(0, r.top + scrollY), bottom: r.bottom + scrollY });
			}
		};
		if (document.body) walk(document.body, 0);
		bands.sort((a, b) => a.top - b.top || b.bottom - a.bottom);
		const tall = (b) => b.bottom - b.top;
		const join = (a, b) => { a.els.push(...b.els); a.bottom = Math.max(a.bottom, b.bottom); a.top = Math.min(a.top, b.top); };
		const out = [];
		for (const b of bands) {
			const p = out[out.length - 1];
			const over = p ? Math.min(p.bottom, b.bottom) - b.top : 0;
			if (p && (over > tall(b) * 0.5 || ((tall(p) < 300 || tall(b) < 140) && b.bottom - p.top < innerHeight * 2))) join(p, b);
			else out.push(b);
		}
		while (out.length > 16) {
			let i = 0;
			for (let j = 1; j < out.length - 1; j++) if (out[j + 1].bottom - out[j].top < out[i + 1].bottom - out[i].top) i = j;
			join(out[i], out[i + 1]);
			out.splice(i + 1, 1);
		}
		return out.map((b) => {
			const main = b.els.slice().sort((x, y) => y.getBoundingClientRect().height - x.getBoundingClientRect().height)[0];
			const h = b.els.map((e) => (/^H[1-3]$/.test(e.tagName) ? e : e.querySelector("h1, h2, h3"))).find((e) => e && clean(e.textContent));
			const s = main.closest("section, header, footer, nav, article, form, aside");
			return { name: name(isSection(main) || !s || s.getBoundingClientRect().height > tall(b) * 1.5 ? main : s), heading: h ? short(clean(h.textContent), 48) : "", x: 0, y: round(b.top), width: innerWidth, height: round(tall(b)) };
		});
	};

	// styleText is the rules scripts put in the page, which are in no file.
	const styleText = () => {
		const out = [];
		for (const s of [...document.styleSheets, ...(document.adoptedStyleSheets || [])]) {
			try {
				if (s.href) continue;
				const own = s.ownerNode ? clean(s.ownerNode.textContent) : "";
				const css = [...s.cssRules].map((r) => r.cssText).join("\n");
				if (css && css.length < 3e6) out.push({ own: own.slice(0, 200), css });
			} catch {}
		}
		return out;
	};

	// ── Under the pointer ──

	const REACTS = ["color", "background-color", "background-image", "background-position", "background-size", "border-top-color", "border-bottom-color", "border-top-width", "border-bottom-width", "border-top-left-radius",
		"box-shadow", "transform", "translate", "scale", "rotate", "opacity", "filter", "backdrop-filter", "text-decoration-line", "text-decoration-color", "text-underline-offset", "text-decoration-thickness", "outline-style", "outline-color", "outline-width", "outline-offset",
		"fill", "stroke", "stroke-dashoffset", "letter-spacing", "font-weight", "clip-path", "visibility", "width", "height", "max-height", "grid-template-rows", "gap", "cursor", "mask-position", "font-variation-settings"];
	let targets = [];
	let still = null;
	const signature = (el) => el.tagName + "|" + classOf(el);
	// hoverTargets finds, for each selector a :hover rule is on, the first
	// element of each kind it reacts on, and stops transitions so what
	// changes can be read at once.
	const hoverTargets = (selectors, root, max) => {
		const seen = new Map();
		targets = [];
		const inRoot = (el) => !root || root === el || root.contains(el);
		for (const sel of selectors) {
			if (targets.length >= 400) break;
			let els;
			try { els = [...document.querySelectorAll(sel)]; } catch { continue; }
			els = els.filter((e) => inRoot(e) && shown(e) && e !== document.documentElement && e !== document.body);
			for (const el of els.slice(0, 200)) {
				const k = signature(el);
				if (seen.has(k)) { seen.get(k).els.add(el); continue; }
				if (targets.length >= 400) break;
				const cs = getComputedStyle(el);
				const t = { el, els: new Set([el]), transition: cs.transitionDuration.split(",").some((d) => px(d) > 0) ? short(cs.transition, 160) : "" };
				seen.set(k, t);
				targets.push(t);
			}
		}
		// Some from every part of the page, rather than all from its menu.
		const byPlace = new Map();
		targets.sort((a, b) => a.el.getBoundingClientRect().top - b.el.getBoundingClientRect().top);
		for (const t of targets) { const w = where(t.el); byPlace.set(w, [...(byPlace.get(w) || []), t]); }
		const chosen = [];
		for (let i = 0; chosen.length < max && chosen.length < targets.length; i++) for (const l of byPlace.values()) if (l[i] && chosen.length < max) chosen.push(l[i]);
		targets = chosen;
		targets.forEach((t, i) => t.el.setAttribute("data-spinui-hover", "h" + i));
		try {
			still = new CSSStyleSheet();
			still.replaceSync("*, *::before, *::after { transition-duration: 0s !important; transition-delay: 0s !important; }");
			document.adoptedStyleSheets = [...document.adoptedStyleSheets, still];
		} catch {}
		return targets.map((t, i) => ({
			mark: "h" + i, target: name(t.el), text: short(clean(t.el.getAttribute("aria-label") || t.el.textContent), 32), where: where(t.el), count: t.els.size, transition: t.transition,
			press: /^(BUTTON|A|INPUT|SUMMARY)$/.test(t.el.tagName) || t.el.getAttribute("role") === "button",
		}));
	};
	const snap = (el) => {
		const out = [];
		const take = (e, pseudo, label) => {
			const cs = getComputedStyle(e, pseudo);
			if (pseudo && (cs.content === "none" || cs.content === "normal")) { out.push([label, null]); return; }
			const v = {};
			for (const p of REACTS) v[p] = cs.getPropertyValue(p);
			out.push([label, v]);
		};
		take(el, null, "");
		take(el, "::before", "its ::before");
		take(el, "::after", "its ::after");
		for (const k of [...el.querySelectorAll("*")].slice(0, 60)) if (!/^(defs|clippath|lineargradient|radialgradient|mask|stop|title|desc|style|script)$/i.test(k.tagName) && !k.closest("defs, clipPath, mask")) take(k, null, name(k));
		return out;
	};
	let before = null;
	const plain = (p, v) => {
		const m = p === "transform" && v.match(/^matrix\(([^)]+)\)$/);
		if (!m) return short(colours(v), 110);
		const [a, b, c, d, x, y] = m[1].split(",").map(Number);
		const s = [];
		if (round(x, 10) || round(y, 10)) s.push(`translate(${round(x, 10)}px, ${round(y, 10)}px)`);
		const sx = Math.hypot(a, b), sy = Math.hypot(c, d), deg = round((Math.atan2(b, a) * 180) / Math.PI, 10);
		if (deg) s.push(`rotate(${deg}deg)`);
		if (Math.abs(sx - 1) > 0.002 || Math.abs(sy - 1) > 0.002) s.push(Math.abs(sx - sy) < 0.002 ? `scale(${round(sx, 1000)})` : `scale(${round(sx, 1000)}, ${round(sy, 1000)})`);
		return s.join(" ") || "none";
	};
	const hoverBefore = (i) => { before = targets[i] ? snap(targets[i].el) : null; return true; };
	// hoverAfter says what's different from hoverBefore.
	const hoverAfter = (i) => {
		if (!before || !targets[i]) return [];
		const after = snap(targets[i].el);
		const out = [];
		const seen = new Set();
		after.forEach(([lab, v], n) => {
			const was = before[n] && before[n][0] === lab ? before[n][1] : null;
			if (!v || !was) { if (v && !was && /::/.test(lab)) out.push(`${lab} appears`); return; }
			const ch = [];
			for (const p of REACTS) {
				if (v[p] === was[p]) continue;
				if (/^(width|height)$/.test(p) && (n === 0 || Math.abs(px(v[p]) - px(was[p])) < 2)) continue;
				// It follows the text colour, its own or the whole element's.
				if (n > 0 && /^(color|fill|stroke)$/.test(p) && after[0][1].color !== before[0][1].color && v.color === after[0][1].color && was.color === before[0][1].color) continue;
				if (/^(fill|stroke)$/.test(p) && v[p] === v.color && was[p] === was.color) continue;
				if (/^background-(position|size)$/.test(p) && v["background-image"] === "none" && was["background-image"] === "none") continue;
				if (/^outline-/.test(p) && v["outline-style"] === "none") continue;
				if (/^(border-.*-color|outline-color|text-decoration-color)$/.test(p) && hex(v[p]) === hex(v.color) && hex(was[p]) === hex(was.color)) continue;
				if (p === "border-bottom-color" && v[p] === v["border-top-color"] && was[p] === was["border-top-color"]) continue;
				if (plain(p, was[p]) === plain(p, v[p])) continue;
				if (p === "color" && hex(v[p]) === "#ff0000" && hex(was[p]) === "#0000ee") continue; // the browser's own, for a pressed link
				ch.push(`${p.replace("border-top-", "border-").replace("border-left-radius", "border-radius")} ${plain(p, was[p])} → ${plain(p, v[p])}`);
			}
			if (v["outline-style"] !== "none" && was["outline-style"] === "none") {
				for (let i = ch.length - 1; i >= 0; i--) if (/^(outline-|border-radius)/.test(ch[i])) ch.splice(i, 1);
				ch.push(`an outline of ${v["outline-width"]} ${v["outline-style"]} ${hex(v["outline-color"])}, ${v["outline-offset"]} away`);
			}
			const line = (lab ? lab + ": " : "") + ch.join(", ");
			if (ch.length && !seen.has(line)) { seen.add(line); out.push(line); }
		});
		return out.slice(0, 8);
	};
	const hoverDone = () => {
		for (const t of targets) t.el.removeAttribute("data-spinui-hover");
		if (still) document.adoptedStyleSheets = document.adoptedStyleSheets.filter((s) => s !== still);
		targets = []; still = null; before = null;
		return true;
	};

	// part is what one part of the page is illustrated with, to compare it
	// with another page's part.
	const part = (sel) => {
		let root;
		try { root = sel ? document.querySelector(sel) : document.body; } catch { return null; }
		if (!root) return null;
		const icons = { count: 0, sizes: [], lines: 0, solid: 0, widths: [], names: [] };
		const out = { icons, logos: 0, drawings: 0, textures: [], pictures: [], details: [] };
		const icon = (size, lines, width, called) => {
			icons.count++;
			icons.sizes.push(size);
			if (lines) { icons.lines++; if (width) icons.widths.push(width); } else icons.solid++;
			if (called && icons.names.length < 8 && !icons.names.includes(called)) icons.names.push(called);
		};
		for (const svg of [root, ...deep(root)]) {
			if (svg.tagName.toLowerCase() !== "svg" || svg.ownerSVGElement || !shown(svg)) continue;
			const r = svg.getBoundingClientRect(), size = Math.max(r.width, r.height);
			if (size < 5) continue;
			const holder = svg.closest("button, a, [role=button], label, summary, li") || up(svg);
			const words = lettering(svg, holder ? short(label(holder), 40) : "");
			if (isLogo(svg) || words === "mark") { out.logos++; continue; }
			if (words === "word") continue;
			const shapes = [...svg.querySelectorAll("path,rect,circle,ellipse,line,polyline,polygon,use")];
			if (svg.querySelector("feTurbulence") && shapes.length <= 2) { out.textures.push(name(svg)); continue; }
			if (!shapes.length) continue;
			if (!iconSized(svg, r)) { if (svg.querySelector("path,circle,ellipse,line,polyline,polygon,image,use")) out.drawings++; continue; }
			const vb = (svg.getAttribute("viewBox") || "").split(/[\s,]+/).map(Number);
			const lines = shapes.filter((s) => { const cs = getComputedStyle(s); return cs.stroke !== "none" && px(cs.strokeWidth) > 0; });
			icon(round(size), lines.length > shapes.length / 2, lines.length ? round(px(getComputedStyle(lines[0]).strokeWidth) * (vb[2] ? r.width / vb[2] : 1), 100) : 0,
				setOf(svg).icon || short(label(svg.closest("a, button, li, label") || svg), 20));
		}
		for (const g of root.querySelectorAll("i, span, em, b")) {
			const font = glyphFont(g);
			if (font && shown(g)) icon(round(px(getComputedStyle(g).fontSize)), false, 0, "");
		}
		for (const p of pictures(root)) {
			if (p.role === "icon") icon(Math.max(p.width, p.height), false, 0, p.alt);
			else if (p.role === "logo") out.logos++;
			else if (p.role === "drawing") out.drawings++;
			else if (p.role === "texture") out.textures.push(p.name);
			else out.pictures.push({ role: p.role, width: p.width, height: p.height, shape: p.shape, treatment: p.treatment });
		}
		out.details = details(root).map(({ kind, text }) => ({ kind, text }));
		for (const l of [icons.sizes, icons.widths]) l.sort((a, b) => a - b);
		return out;
	};

	// unseen is the page's main parts that none of sels covers.
	const unseen = (sels) => {
		const boxes = [];
		for (const s of sels) { try { const r = document.querySelector(s).getBoundingClientRect(); boxes.push([r.top + scrollY, r.bottom + scrollY]); } catch {} }
		return sections().filter((s) => {
			const over = boxes.reduce((n, [a, b]) => n + Math.max(0, Math.min(b, s.y + s.height) - Math.max(a, s.y)), 0);
			return over < s.height * 0.3;
		});
	};

	return { unseen, drawings, glyphs, pictures, details, sections, styleText, fileOf, hoverTargets, hoverBefore, hoverAfter, hoverDone, part };
})()
