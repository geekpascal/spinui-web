// Watches, for DesignKit, what moves on a page from the moment it starts to
// load: CSS animations and transitions as they start, animations made with
// element.animate, and elements whose inline style scripts keep changing (as
// GSAP and other animation libraries do), and when: by itself, as the page
// is scrolled, or as the pointer moves. It runs before the page's own
// scripts; DesignKit reads what it saw with __spinuiMotion.take().
(() => {
	if (window.__spinuiMotion) return;
	const seen = new Map();
	const madeUp = /^(svelte-[a-z0-9]+|css-[a-z0-9]+|sc-[a-zA-Z]+|jsx-\d+|_[a-zA-Z0-9_-]{5,}|.*__[a-zA-Z0-9]{5,})$/;
	// Utility classes (Tailwind and the like) say how an element is styled,
	// not what it is, and state classes come and go: an element is named by
	// its tag and first other class, so that alike elements are counted as one.
	const utility = /[:[\]/.]|^-|^(m|p|[mp][xytrbl]|gap|w|h|size|min-w|max-w|min-h|max-h|top|right|bottom|left|inset|z|text|font|leading|tracking|bg|border|rounded|shadow|opacity|flex|grid|col|row|items|justify|self|place|space|overflow|block|inline|hidden|absolute|relative|fixed|sticky|static|order|basis|grow|shrink|translate|rotate|scale|transition|duration|ease|delay|animate|cursor|select|pointer-events|sr-only|truncate|whitespace|break|underline|uppercase|lowercase|capitalize|italic|aspect|object|fill|stroke|ring|outline|decoration|divide|backdrop|blur|drop-shadow|mix-blend|isolate|container|contents|table|visible|invisible|group|peer|dark|light|antialiased)(-|$)/;
	const name = (el, pseudo) => {
		if (!el || !el.tagName) return "";
		let s = el.tagName.toLowerCase();
		const cls = [...(el.classList || [])].find((c) => !madeUp.test(c) && !utility.test(c));
		if (cls) s += "." + cls;
		else if (el.id && el.id.length < 40) s += "#" + el.id;
		return s + (pseudo || "");
	};
	// The n-th value of a comma list, cycling as CSS does; commas inside
	// cubic-bezier() and the like don't count.
	const nth = (list, n) => {
		const out = [];
		let depth = 0, start = 0;
		for (let i = 0; i < list.length; i++) {
			const c = list[i];
			if (c === "(") depth++;
			else if (c === ")") depth--;
			else if (c === "," && depth === 0) { out.push(list.slice(start, i).trim()); start = i + 1; }
		}
		out.push(list.slice(start).trim());
		return out[n % out.length];
	};
	const indexOf = (list, item) => {
		const names = list.split(",").map((s) => s.trim());
		const i = names.indexOf(item);
		return i >= 0 ? i : Math.max(0, names.indexOf("all"));
	};
	// group, when set, keeps one entry per element and timing, and collects
	// what each run moved (the properties of transitions) into its name.
	let scrolled = -1e9, pointed = -1e9;
	addEventListener("scroll", () => { scrolled = performance.now(); }, { capture: true, passive: true });
	addEventListener("mousemove", () => { pointed = performance.now(); }, { capture: true, passive: true });
	const when = () => {
		const t = performance.now();
		return t - pointed < 500 ? "pointer" : t - scrolled < 700 ? "scroll" : "load";
	};
	const rec = (kind, what, el, timing, pseudo, group) => {
		const target = name(el, pseudo);
		const w = when();
		const key = group ? [kind, target, timing.duration, timing.easing, timing.delay].join("|") : kind + "|" + what + "|" + target;
		const had = seen.get(key);
		if (had) {
			had.count++;
			if (!had.when.includes(w)) had.when.push(w);
			if (group && !had.parts.includes(what)) { had.parts.push(what); had.name = had.parts.join(", "); }
			return;
		}
		if (seen.size >= 300) return;
		const entry = { kind, name: String(what).slice(0, 400), target, count: 1, when: [w], ...timing };
		if (group) Object.defineProperty(entry, "parts", { value: [what], enumerable: false });
		seen.set(key, entry);
	};
	addEventListener("animationstart", (e) => {
		const cs = getComputedStyle(e.target, e.pseudoElement || null);
		const i = indexOf(cs.animationName, e.animationName);
		rec("animation", e.animationName, e.target, { duration: nth(cs.animationDuration, i), easing: nth(cs.animationTimingFunction, i), iterations: nth(cs.animationIterationCount, i), delay: nth(cs.animationDelay, i) }, e.pseudoElement);
	}, true);
	addEventListener("transitionrun", (e) => {
		const cs = getComputedStyle(e.target, e.pseudoElement || null);
		const i = indexOf(cs.transitionProperty, e.propertyName);
		rec("transition", e.propertyName, e.target, { duration: nth(cs.transitionDuration, i), easing: nth(cs.transitionTimingFunction, i), delay: nth(cs.transitionDelay, i) }, e.pseudoElement, true);
	}, true);
	// Keyframes given to element.animate, in words: each property and what it
	// goes through.
	const frames = (kf) => {
		const through = new Map();
		const add = (p, v) => {
			if (/^(offset|easing|composite)$/.test(p) || v === null || v === undefined) return;
			const list = through.get(p) || [];
			if (list[list.length - 1] !== String(v)) list.push(String(v));
			through.set(p, list);
		};
		if (Array.isArray(kf)) for (const f of kf) for (const p in f) add(p, f[p]);
		else for (const p in kf || {}) for (const v of [].concat(kf[p])) add(p, v);
		const tidy = (v) => v.replace(/-?\d+\.\d{3,}/g, (n) => String(Math.round(n * 100) / 100));
		return [...through].map(([p, l]) => {
			l = l.map(tidy);
			return p + " " + (l.length > 4 ? `${l[0]} → … → ${l[l.length - 1]} (${l.length} steps)` : (l.length === 1 ? "to " : "") + l.join(" → "));
		}).join(", ");
	};
	const ms = (v) => (Number(v) ? Math.round(Number(v)) + "ms" : "");
	const animate = Element.prototype.animate;
	if (animate) {
		Element.prototype.animate = function (keyframes, options) {
			try {
				const o = typeof options === "number" ? { duration: options } : options || {};
				// Libraries call it with no duration to set where an element starts.
				if (!Number(o.duration)) return animate.apply(this, arguments);
				rec("script animation", frames(keyframes), this, { duration: ms(o.duration), easing: String(o.easing ?? ""), iterations: String(o.iterations ?? ""), delay: ms(o.delay) });
			} catch {}
			return animate.apply(this, arguments);
		};
	}
	// Inline styles a script keeps changing: which properties, how often.
	const props = (s) => new Set(String(s || "").split(";").map((d) => d.split(":")[0].trim()).filter(Boolean));
	const changes = new Map();
	// What scripts moved, frame by frame: once per element, then per kind of
	// element, with when most of it happened.
	const scripted = () => {
		const out = new Map();
		for (const [el, c] of changes) {
			if (c.n < 6) continue;
			const what = [...c.props].join(", "), target = name(el), k = what + "|" + target;
			const w = ["load", "scroll", "pointer"].filter((x) => c[x] >= 5);
			const had = out.get(k);
			if (had) { had.count++; for (const x of w) if (!had.when.includes(x)) had.when.push(x); continue; }
			out.set(k, { kind: "moved by a script", name: what, target, count: 1, when: w });
		}
		return [...out.values()].slice(0, 80);
	};
	const watch = () => {
		new MutationObserver((list) => {
			for (const m of list) {
				const el = m.target;
				const now = el.getAttribute("style");
				if (now === m.oldValue) continue;
				const before = props(m.oldValue), after = props(now);
				const moved = [...new Set([...before, ...after])].filter((p) => /transform|translate|rotate|scale|opacity|clip|filter|top|left|width|height/.test(p));
				if (!moved.length) continue;
				const c = changes.get(el) || { n: 0, props: new Set(), load: 0, scroll: 0, pointer: 0 };
				c.n++;
				c[when()]++;
				moved.forEach((p) => c.props.add(p));
				changes.set(el, c);
			}
		}).observe(document.documentElement, { attributes: true, attributeFilter: ["style"], attributeOldValue: true, subtree: true });
	};
	if (document.documentElement) watch(); else addEventListener("DOMContentLoaded", watch);
	Object.defineProperty(window, "__spinuiMotion", { value: { take: () => [...seen.values(), ...scripted()] }, enumerable: false });
})();
