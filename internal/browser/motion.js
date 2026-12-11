// Watches, for DesignKit, what moves on a page from the moment it starts to
// load: CSS animations and transitions as they start, animations made with
// element.animate, and elements whose inline style scripts keep changing (as
// GSAP and other animation libraries do). It runs before the page's own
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
	const rec = (kind, what, el, timing, pseudo, group) => {
		const target = name(el, pseudo);
		const key = group ? [kind, target, timing.duration, timing.easing, timing.delay].join("|") : kind + "|" + what + "|" + target;
		const had = seen.get(key);
		if (had) {
			had.count++;
			if (group && !had.parts.includes(what)) { had.parts.push(what); had.name = had.parts.join(", "); }
			return;
		}
		if (seen.size >= 300) return;
		const entry = { kind, name: String(what).slice(0, 400), target, count: 1, ...timing };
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
	const animate = Element.prototype.animate;
	if (animate) {
		Element.prototype.animate = function (keyframes, options) {
			try {
				let frames = JSON.stringify(keyframes);
				const o = typeof options === "number" ? { duration: options } : options || {};
				// Libraries call it with no duration to set where an element starts.
				if (!Number(o.duration)) return animate.apply(this, arguments);
				rec("script animation", frames, this, { duration: String(o.duration ?? ""), easing: String(o.easing ?? ""), iterations: String(o.iterations ?? ""), delay: String(o.delay ?? "") });
			} catch {}
			return animate.apply(this, arguments);
		};
	}
	// Inline styles a script keeps changing: which properties, how often.
	const props = (s) => new Set(String(s || "").split(";").map((d) => d.split(":")[0].trim()).filter(Boolean));
	const watch = () => {
		const changes = new Map();
		new MutationObserver((list) => {
			for (const m of list) {
				const el = m.target;
				const now = el.getAttribute("style");
				if (now === m.oldValue) continue;
				const before = props(m.oldValue), after = props(now);
				const moved = [...new Set([...before, ...after])].filter((p) => /transform|translate|rotate|scale|opacity|clip|filter|top|left|width|height/.test(p));
				if (!moved.length) continue;
				const c = changes.get(el) || { n: 0, props: new Set() };
				c.n++;
				moved.forEach((p) => c.props.add(p));
				changes.set(el, c);
				if (c.n === 6) rec("moved by a script", [...c.props].join(", "), el, {});
				else if (c.n > 6) { const had = seen.get("moved by a script|" + [...c.props].join(", ") + "|" + name(el)); if (had) had.count++; }
			}
		}).observe(document.documentElement, { attributes: true, attributeFilter: ["style"], attributeOldValue: true, subtree: true });
	};
	if (document.documentElement) watch(); else addEventListener("DOMContentLoaded", watch);
	Object.defineProperty(window, "__spinuiMotion", { value: { take: () => [...seen.values()] }, enumerable: false });
})();
