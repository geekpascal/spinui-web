// Measures, for MatchStyles, how one part of a page is styled: its box, its
// text by role (heading, body, small, link, button) with the style most of
// that text has, the fonts and colours it uses and how much of each, its
// first button, and what in it moves. It marks one element per text role
// and per font with data-spinui-match, so the browser can say which font
// really drew it. It runs in an isolated world.
(() => {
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
		if (!m) return "";
		const a = m[4] === undefined ? 1 : Number(m[4]);
		if (a === 0) return "transparent";
		const h = [m[1], m[2], m[3]].map((n) => Math.max(0, Math.min(255, Math.round(Number(n)))).toString(16).padStart(2, "0")).join("");
		return a < 1 ? `#${h}${Math.round(a * 255).toString(16).padStart(2, "0")}` : `#${h}`;
	};
	const shown = (el) => {
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) return false;
		return el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true }) : true;
	};
	const family = (cs) => cs.fontFamily.split(",")[0].trim().replace(/^["']|["']$/g, "");
	const px = (v) => (v === "normal" ? 0 : parseFloat(v) || 0);
	const lineHeight = (cs) => (cs.lineHeight === "normal" ? Math.round(parseFloat(cs.fontSize) * 1.2 * 10) / 10 : px(cs.lineHeight));
	const style = (cs) => ({
		family: family(cs), size: px(cs.fontSize), weight: Number(cs.fontWeight) || 400, lineHeight: lineHeight(cs),
		letterSpacing: px(cs.letterSpacing), color: hex(cs.color), transform: cs.textTransform, italic: cs.fontStyle !== "normal",
	});
	const key = (s) => [s.family, s.size, s.weight, s.lineHeight, s.letterSpacing, s.color, s.transform, s.italic].join("|");
	const bgOf = (el) => {
		for (let e = el; e; e = e.parentElement) {
			const b = hex(getComputedStyle(e).backgroundColor);
			if (b && b !== "transparent") return b;
		}
		return "#ffffff";
	};

	const measure = (sel) => {
		document.querySelectorAll("[data-spinui-match]").forEach((e) => e.removeAttribute("data-spinui-match"));
		let root;
		try { root = sel ? document.querySelector(sel) : document.body; } catch (e) { return { error: "not a CSS selector: " + sel }; }
		if (!root) return { error: "nothing on the page matches " + sel };
		const rr = root.getBoundingClientRect();
		const cs = getComputedStyle(root);
		const out = { found: true, marks: [] };
		const cols = cs.gridTemplateColumns && cs.gridTemplateColumns !== "none" ? cs.gridTemplateColumns.split(" ").length : 0;
		out.box = {
			x: Math.round(rr.left + scrollX), y: Math.round(rr.top + scrollY), width: Math.round(rr.width), height: Math.round(rr.height),
			padding: [cs.paddingTop, cs.paddingRight, cs.paddingBottom, cs.paddingLeft].map(px),
			background: bgOf(root), image: cs.backgroundImage !== "none",
			radius: px(cs.borderTopLeftRadius), shadow: cs.boxShadow !== "none",
			border: px(cs.borderTopWidth) > 0 && cs.borderTopStyle !== "none" ? `${cs.borderTopWidth} ${cs.borderTopStyle} ${hex(cs.borderTopColor)}` : "",
			display: cs.display, direction: cs.display.includes("flex") ? cs.flexDirection : "", gap: px(cs.columnGap === "normal" ? cs.rowGap : cs.columnGap), columns: cols,
		};

		// Text, run by run.
		const runs = [];
		const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
		for (let n = walker.nextNode(); n && runs.length < 4000; n = walker.nextNode()) {
			const text = n.textContent.replace(/\s+/g, " ").trim();
			const el = n.parentElement;
			if (!text || !el || el.closest("script,style,noscript,template,svg") || !shown(el)) continue;
			const ecs = getComputedStyle(el);
			if (Number(ecs.opacity) === 0) continue;
			const s = style(ecs);
			const tag = el.closest("h1,h2,h3,h4,h5,h6") ? "heading" : el.closest("button,[role=button],input[type=submit]") ? "button" : el.closest("a[href]") ? "link" : "text";
			runs.push({ el, s, k: key(s), chars: text.length, text, tag });
		}
		const sizes = new Map();
		for (const r of runs) if (r.tag === "text") sizes.set(r.s.size, (sizes.get(r.s.size) || 0) + r.chars);
		if (!sizes.size) for (const r of runs) sizes.set(r.s.size, (sizes.get(r.s.size) || 0) + r.chars);
		const body = [...sizes.entries()].sort((a, b) => b[1] - a[1])[0];
		const bodySize = body ? body[0] : 16;
		const roles = {};
		for (const r of runs) {
			let role = r.tag;
			if (role === "heading" || r.s.size >= bodySize * 1.35) role = r.tag === "button" ? "button" : "heading";
			else if (role === "text") role = r.s.size <= bodySize * 0.88 ? "small" : "body";
			const groups = (roles[role] ||= new Map());
			if (!groups.has(r.k)) groups.set(r.k, { s: r.s, chars: 0, el: r.el, text: r.text, best: 0 });
			const g = groups.get(r.k);
			g.chars += r.chars;
			if (r.chars > g.best) { g.best = r.chars; g.el = r.el; g.text = r.text; }
		}
		let total = 0;
		for (const r of runs) total += r.chars;
		out.chars = total;
		out.text = {};
		let mark = 0;
		const marked = new Map();
		const markEl = (el) => {
			if (marked.has(el)) return marked.get(el);
			const id = "m" + mark++;
			el.setAttribute("data-spinui-match", id);
			marked.set(el, id);
			return id;
		};
		for (const [role, groups] of Object.entries(roles)) {
			const g = [...groups.values()].sort((a, b) => b.chars - a.chars)[0];
			let roleChars = 0;
			for (const x of groups.values()) roleChars += x.chars;
			out.text[role] = { ...g.s, share: Math.round((g.chars / roleChars) * 100), sample: g.text.slice(0, 48), mark: markEl(g.el) };
		}
		// Fonts by share of the text, each with one element to ask about.
		const fams = new Map();
		for (const r of runs) {
			const f = fams.get(r.s.family) || { family: r.s.family, chars: 0, el: r.el, best: 0 };
			f.chars += r.chars;
			if (r.chars > f.best) { f.best = r.chars; f.el = r.el; }
			fams.set(r.s.family, f);
		}
		out.fonts = [...fams.values()].sort((a, b) => b.chars - a.chars).slice(0, 6)
			.map((f) => ({ family: f.family, share: total ? Math.round((f.chars / total) * 100) : 0, mark: markEl(f.el) }));

		// Colours: text by characters, backgrounds by area.
		const text = new Map();
		for (const r of runs) text.set(r.s.color, (text.get(r.s.color) || 0) + r.chars);
		const area = rr.width * rr.height || 1;
		const bgs = new Map();
		bgs.set(out.box.background, area);
		let n = 0;
		for (const el of root.querySelectorAll("*")) {
			if (++n > 3000) break;
			const b = hex(getComputedStyle(el).backgroundColor);
			if (!b || b === "transparent") continue;
			const r = el.getBoundingClientRect();
			const w = Math.max(0, Math.min(r.right, rr.right) - Math.max(r.left, rr.left));
			const h = Math.max(0, Math.min(r.bottom, rr.bottom) - Math.max(r.top, rr.top));
			if (w * h > 0 && shown(el)) bgs.set(b, (bgs.get(b) || 0) + w * h);
		}
		const shares = (m, of) => [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8).map(([c, v]) => ({ color: c, share: Math.round((v / of) * 1000) / 10 }));
		out.colours = { text: shares(text, total || 1), backgrounds: shares(bgs, [...bgs.values()].reduce((a, b) => a + b, 0)) };

		// The first button-like thing.
		for (const el of root.querySelectorAll("button, [role=button], a[href], input[type=submit]")) {
			if (!shown(el)) continue;
			const b = getComputedStyle(el);
			const filled = hex(b.backgroundColor) !== "transparent" || b.backgroundImage !== "none";
			const edged = px(b.borderTopWidth) > 0 && b.borderTopStyle !== "none" && px(b.borderLeftWidth) > 0;
			if (!filled && !edged) continue;
			// A link is a button when it's shaped like one: padded on both
			// sides, one line of a few words. Not an underlined link or a card.
			if (el.tagName === "A") {
				const r = el.getBoundingClientRect();
				const words = el.textContent.replace(/\s+/g, " ").trim();
				if (px(b.paddingLeft) < 6 || px(b.paddingRight) < 6 || r.height > 64 || words.length > 32) continue;
			}
			out.button = {
				text: el.textContent.replace(/\s+/g, " ").trim().slice(0, 40), background: hex(b.backgroundColor), image: b.backgroundImage !== "none",
				color: hex(b.color), radius: px(b.borderTopLeftRadius), padding: [b.paddingTop, b.paddingRight, b.paddingBottom, b.paddingLeft].map(px),
				size: px(b.fontSize), weight: Number(b.fontWeight) || 400, border: edged ? `${b.borderTopWidth} ${b.borderTopStyle} ${hex(b.borderTopColor)}` : "",
			};
			break;
		}

		// What moves: CSS animations, transitions and their easing curves.
		const motion = { animated: 0, transitions: 0, names: [], easings: [] };
		const names = new Set(), easings = new Map();
		const curve = (e) => e.replace(/\s+/g, " ");
		n = 0;
		for (const el of [root, ...root.querySelectorAll("*")]) {
			if (++n > 4000) break;
			for (const pseudo of [null, "::before", "::after"]) {
				const m = getComputedStyle(el, pseudo);
				if (pseudo && (m.content === "none" || m.content === "normal")) continue;
				if (m.animationName && m.animationName !== "none") {
					motion.animated++;
					const list = m.animationName.split(",");
					list.forEach((a, i) => {
						names.add(a.trim() + " " + (m.animationDuration.split(",")[i] || m.animationDuration).trim());
					});
					splitTop(m.animationTimingFunction).forEach((e) => easings.set(curve(e), (easings.get(curve(e)) || 0) + 1));
				}
				const durs = m.transitionDuration.split(",").map((d) => parseFloat(d) || 0);
				if (durs.some((d) => d > 0)) {
					motion.transitions++;
					splitTop(m.transitionTimingFunction).forEach((e, i) => {
						if ((durs[i % durs.length] || 0) > 0) easings.set(curve(e), (easings.get(curve(e)) || 0) + 1);
					});
				}
			}
		}
		motion.names = [...names].slice(0, 12);
		motion.easings = [...easings.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8).map(([e]) => e);
		out.motion = motion;
		return out;
	};
	// splitTop splits a comma list, leaving commas inside brackets.
	const splitTop = (list) => {
		const out = [];
		let depth = 0, start = 0;
		for (let i = 0; i < list.length; i++) {
			const c = list[i];
			if (c === "(") depth++;
			else if (c === ")") depth--;
			else if (c === "," && depth === 0) { out.push(list.slice(start, i).trim()); start = i + 1; }
		}
		out.push(list.slice(start).trim());
		return out.filter(Boolean);
	};
	const reveal = (sel) => {
		let el;
		try { el = sel ? document.querySelector(sel) : document.body; } catch { return false; }
		if (!el) return false;
		el.scrollIntoView({ block: "start", behavior: "instant" });
		return true;
	};
	const unmark = () => { document.querySelectorAll("[data-spinui-match]").forEach((e) => e.removeAttribute("data-spinui-match")); return true; };
	return { measure, reveal, unmark };
})()
