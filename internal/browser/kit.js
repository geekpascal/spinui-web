// Reads, for DesignKit, how a page's main parts are built: an outline of
// each part's elements with the styles that matter for building it again,
// and the script-made animations still running. It runs in an isolated
// world, so the page's own scripts can't see it or change what it reports.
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
		if (!m) return String(v || "");
		const a = m[4] === undefined ? 1 : Number(m[4]);
		if (a === 0) return "transparent";
		const h = [m[1], m[2], m[3]].map((n) => Math.round(Number(n)).toString(16).padStart(2, "0")).join("");
		// Valid CSS, so a value can be used as it is.
		return a < 1 ? `#${h}${Math.round(a * 255).toString(16).padStart(2, "0")}` : `#${h}`;
	};
	const colours = (v) => String(v || "").replace(/\b(?:rgba?|color|lch|lab|oklch|oklab|hsla?|hwb)\([^)]*\)/g, (c) => hex(c));
	const short = (s, n) => (s.length > n ? s.slice(0, n - 1) + "…" : s);
	const shown = (el) => {
		const r = el.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) return false;
		return el.checkVisibility ? el.checkVisibility({ checkVisibilityCSS: true }) : true;
	};
	// Class names a build tool made up say nothing about the design.
	const madeUp = /^(svelte-[a-z0-9]+|css-[a-z0-9]+|sc-[a-zA-Z]+|jsx-\d+|_[a-zA-Z0-9_-]{5,}|.*__[a-zA-Z0-9]{5,})$/;
	const name = (el) => {
		let s = el.tagName.toLowerCase();
		if (el.id && el.id.length < 40) s += "#" + el.id;
		const cls = [...el.classList].filter((c) => !madeUp.test(c));
		if (cls.length) s += "." + cls.slice(0, 4).map((c) => short(c, 32)).join(".") + (cls.length > 4 ? "…" : "");
		return s;
	};
	const path = (src) => {
		try {
			const u = new URL(src, location.href);
			return u.origin === location.origin ? u.pathname + u.search : u.href;
		} catch { return String(src); }
	};
	const urls = (v) => String(v).replace(/url\(["']?([^"')]+)["']?\)/g, (_, u) => `url(${path(u)})`);
	const sides = (cs, prop) => {
		const v = ["top", "right", "bottom", "left"].map((s) => cs.getPropertyValue(prop.replace("*", s)));
		if (v.every((x) => x === v[0])) return v[0];
		if (v[0] === v[2] && v[1] === v[3]) return `${v[0]} ${v[1]}`;
		return v.join(" ");
	};
	const blockTags = /^(DIV|SECTION|HEADER|FOOTER|MAIN|NAV|ARTICLE|ASIDE|P|H[1-6]|UL|OL|FORM|FIGURE|BLOCKQUOTE|PRE|DL|DT|DD|HR|FIELDSET|ADDRESS|DETAILS|SUMMARY|BODY|HTML)$/;
	const font = (cs) => {
		let s = `${cs.fontWeight} ${cs.fontSize}/${cs.lineHeight} ${cs.fontFamily}`;
		if (cs.fontStyle !== "normal") s = cs.fontStyle + " " + s;
		return s;
	};

	// The styles that matter for building el again: what makes its box, its
	// layout, its look and its motion, and its text styles where they differ
	// from its parent's (they're inherited).
	const styles = (el, cs, pcs, root) => {
		const out = [];
		const put = (k, v) => out.push(`${k}: ${v}`);
		const d = cs.display;
		const inlineTag = !blockTags.test(el.tagName);
		const inFlow = !pcs || !/flex|grid/.test(pcs.display); // a flex or grid item is made a block anyway
		if (/flex|grid|inline-block|table|contents/.test(d) || (inlineTag && d === "block" && inFlow) || (!inlineTag && d === "inline")) put("display", d);
		if (/flex/.test(d)) {
			if (cs.flexDirection !== "row") put("flex-direction", cs.flexDirection);
			if (cs.flexWrap !== "nowrap") put("flex-wrap", cs.flexWrap);
		}
		if (/grid/.test(d)) {
			const cols = cs.gridTemplateColumns.split(" ");
			put("grid-template-columns", cols.every((c) => c === cols[0]) && cols.length > 1 ? `repeat(${cols.length}, ${cols[0]})` : short(cs.gridTemplateColumns, 80));
			if (cs.gridTemplateAreas !== "none") put("grid-template-areas", short(cs.gridTemplateAreas, 120));
		}
		if (/flex|grid/.test(d)) {
			if (!/^(normal|flex-start|start)$/.test(cs.justifyContent)) put("justify-content", cs.justifyContent);
			if (!/^(normal|stretch)$/.test(cs.alignItems)) put("align-items", cs.alignItems);
			const gap = cs.rowGap === cs.columnGap ? cs.rowGap : `${cs.rowGap} ${cs.columnGap}`;
			if (!/^(normal|0px)( (normal|0px))?$/.test(gap)) put("gap", gap);
		}
		if (cs.flexGrow !== "0" && pcs && /flex/.test(pcs.display)) put("flex", `${cs.flexGrow} ${cs.flexShrink} ${cs.flexBasis}`);
		if (cs.position !== "static") {
			let p = cs.position;
			const offsets = /absolute|fixed/.test(p);
			for (const s of ["top", "right", "bottom", "left"]) if (cs[s] !== "auto" && (offsets || cs[s] !== "0px")) p += ` ${s} ${cs[s]}`;
			put("position", p);
			if (cs.zIndex !== "auto") put("z-index", cs.zIndex);
		}
		if (cs.maxWidth !== "none") put("max-width", cs.maxWidth);
		if (cs.minHeight !== "auto" && cs.minHeight !== "0px") put("min-height", cs.minHeight);
		if (cs.aspectRatio !== "auto" && !cs.aspectRatio.startsWith("auto ")) put("aspect-ratio", cs.aspectRatio);
		const pad = sides(cs, "padding-*");
		if (pad !== "0px") put("padding", pad);
		const mar = sides(cs, "margin-*");
		if (mar !== "0px") put("margin", mar);
		if (hex(cs.backgroundColor) !== "transparent") put("background", hex(cs.backgroundColor));
		if (cs.backgroundImage !== "none") {
			put("background-image", short(urls(colours(cs.backgroundImage)), 400));
			if (cs.backgroundSize !== "auto") put("background-size", cs.backgroundSize);
			if (!/^0% 0%$/.test(cs.backgroundPosition)) put("background-position", cs.backgroundPosition);
			if (cs.backgroundRepeat !== "repeat") put("background-repeat", cs.backgroundRepeat);
		}
		const bw = sides(cs, "border-*-width");
		if (bw !== "0px") put("border", `${bw} ${sides(cs, "border-*-style")} ${colours(sides(cs, "border-*-color"))}`);
		const rad = [cs.borderTopLeftRadius, cs.borderTopRightRadius, cs.borderBottomRightRadius, cs.borderBottomLeftRadius];
		if (rad.some((x) => x !== "0px")) put("border-radius", rad.every((x) => x === rad[0]) ? rad[0] : rad.join(" "));
		if (cs.boxShadow !== "none") put("box-shadow", short(colours(cs.boxShadow), 300));
		if (cs.outlineStyle !== "none" && cs.outlineWidth !== "0px") put("outline", `${cs.outlineWidth} ${cs.outlineStyle} ${hex(cs.outlineColor)}`);
		const replaced = /^(IMG|VIDEO|CANVAS|IFRAME|svg|SVG|INPUT|TEXTAREA|SELECT)$/.test(el.tagName);
		if (cs.overflow !== "visible" && !replaced) put("overflow", cs.overflow);
		if (cs.opacity !== "1") put("opacity", cs.opacity);
		// An animated element's transform is one moment of its animation.
		if (cs.transform !== "none" && cs.animationName === "none") put("transform", short(cs.transform, 100));
		if (cs.rotate !== "none") put("rotate", cs.rotate);
		if (cs.scale && cs.scale !== "none") put("scale", cs.scale);
		if (cs.translate && cs.translate !== "none" && cs.animationName === "none") put("translate", cs.translate);
		if (cs.filter !== "none") put("filter", short(cs.filter, 100));
		if (cs.backdropFilter && cs.backdropFilter !== "none") put("backdrop-filter", cs.backdropFilter);
		if (cs.mixBlendMode !== "normal") put("mix-blend-mode", cs.mixBlendMode);
		if (cs.clipPath !== "none") put("clip-path", short(cs.clipPath, 100));
		const mask = cs.maskImage || cs.webkitMaskImage;
		if (mask && mask !== "none") put("mask-image", short(urls(colours(mask)), 240));
		if (/text/.test(cs.webkitBackgroundClip || cs.backgroundClip) && cs.backgroundImage !== "none") put("background-clip", "text");
		if (cs.objectFit !== "fill" && /IMG|VIDEO|PICTURE|CANVAS/.test(el.tagName)) {
			put("object-fit", cs.objectFit);
			if (cs.objectPosition !== "50% 50%") put("object-position", cs.objectPosition);
		}
		if (cs.writingMode !== "horizontal-tb" && (!pcs || cs.writingMode !== pcs.writingMode)) put("writing-mode", cs.writingMode);
		if (parseFloat(cs.webkitTextStrokeWidth) > 0) put("-webkit-text-stroke", `${cs.webkitTextStrokeWidth} ${hex(cs.webkitTextStrokeColor)}`);
		if (cs.textShadow !== "none" && (!pcs || cs.textShadow !== pcs.textShadow)) put("text-shadow", short(colours(cs.textShadow), 160));
		if (cs.scrollSnapType && cs.scrollSnapType !== "none") put("scroll-snap-type", cs.scrollSnapType);
		if (cs.pointerEvents === "none" && (!pcs || pcs.pointerEvents !== "none") && /absolute|fixed/.test(cs.position)) put("pointer-events", "none");
		const tr = cs.transition;
		if (tr && !/^(all|none)?( ?0s)?( ease)?( 0s)?$/.test(tr)) put("transition", short(tr, 400));
		if (cs.animationName !== "none") put("animation", short(`${cs.animationName} ${cs.animationDuration} ${cs.animationTimingFunction} ${cs.animationDelay} ${cs.animationIterationCount} ${cs.animationDirection}`.replace(/ 0s /, " "), 160));
		if (cs.animationTimeline && cs.animationTimeline !== "auto") put("animation-timeline", `${cs.animationTimeline}${cs.animationRange && cs.animationRange !== "normal" ? " range " + cs.animationRange : ""}`);
		if (cs.cursor !== "auto" && (!pcs || cs.cursor !== pcs.cursor)) put("cursor", cs.cursor);
		// Text: in full at the part's top, then where it changes.
		const top = el === root || !pcs;
		if (top || !pcs || font(cs) !== font(pcs)) put("font", font(cs));
		if (top || !pcs || cs.color !== pcs.color) put("color", hex(cs.color));
		if (cs.letterSpacing !== "normal" && (top || !pcs || cs.letterSpacing !== pcs.letterSpacing)) put("letter-spacing", cs.letterSpacing);
		if (cs.textTransform !== "none" && (top || !pcs || cs.textTransform !== pcs.textTransform)) put("text-transform", cs.textTransform);
		if (!/^(start|left)$/.test(cs.textAlign) && (top || !pcs || cs.textAlign !== pcs.textAlign)) put("text-align", cs.textAlign);
		const deco = cs.textDecorationLine;
		if (deco !== "none" && (!pcs || deco !== pcs.textDecorationLine)) put("text-decoration", `${deco} ${cs.textDecorationStyle} ${hex(cs.textDecorationColor)} ${cs.textDecorationThickness}`);
		if (cs.fontFeatureSettings !== "normal") put("font-feature-settings", cs.fontFeatureSettings);
		if (cs.fontVariationSettings && cs.fontVariationSettings !== "normal") put("font-variation-settings", cs.fontVariationSettings);
		if (cs.whiteSpace !== "normal" && (!pcs || cs.whiteSpace !== pcs.whiteSpace)) put("white-space", cs.whiteSpace);
		return out;
	};

	const pseudo = (el, which) => {
		const cs = getComputedStyle(el, which);
		if (!cs || cs.content === "none" || cs.content === "normal" || cs.display === "none") return null;
		const out = [`content: ${short(cs.content, 60)}`];
		const keep = styles(el, cs, getComputedStyle(el), null).filter((s) => !/^(font|color|cursor|letter-spacing|text-)/.test(s));
		if (cs.width !== "auto") keep.unshift(`size: ${cs.width} × ${cs.height}`);
		return out.concat(keep);
	};

	const text = (el) => {
		let t = "";
		for (const n of el.childNodes) if (n.nodeType === 3) t += n.textContent;
		t = t.replace(/\s+/g, " ").trim();
		return t ? ` "${short(t, 60)}"` : "";
	};

	const extra = (el) => {
		const t = el.tagName;
		if (t === "IMG") return ` src=${path(el.currentSrc || el.src)}${el.alt ? ` alt="${short(el.alt, 40)}"` : ""}`;
		if (t === "VIDEO" || t === "AUDIO") return ` src=${path(el.currentSrc || el.src || (el.querySelector("source") || {}).src || "")}`;
		if (t === "A" && el.getAttribute("href")) return ` href=${short(el.getAttribute("href"), 60)}`;
		if (t === "svg" || t === "SVG") {
			const vb = el.getAttribute("viewBox");
			const cs = getComputedStyle(el);
			const file = globalThis.__spinuiArt ? globalThis.__spinuiArt.fileOf(el) : "";
			if (file) return ` → ${file}${hex(cs.color) !== "#000000" ? ` in ${hex(cs.color)}` : ""}`;
			return `${vb ? ` viewBox="${vb}"` : ""} fill=${hex(cs.fill)} stroke=${hex(cs.stroke)} (${el.querySelectorAll("*").length} shapes)`;
		}
		if (t === "INPUT" || t === "TEXTAREA") return ` type=${el.type}${el.placeholder ? ` placeholder="${short(el.placeholder, 40)}"` : ""}`;
		if (t === "CANVAS") return " (drawn by a script)";
		if (t === "IFRAME") return ` src=${short(path(el.src), 80)}`;
		return "";
	};

	// outline writes the page's elements, one a line, indented by depth,
	// with their size and styles, and a heading at each section (header,
	// section, footer…). Runs of siblings built alike are shown three times
	// and counted.
	const isSection = (el) => /^(SECTION|HEADER|FOOTER|NAV|ARTICLE|ASIDE|MAIN|FORM|DIALOG)$/.test(el.tagName) ||
		/^(region|banner|contentinfo|navigation|main)$/.test(el.getAttribute("role") || "");
	const outline = (maxElements) => {
		const lines = [];
		let count = 0;
		const walk = (el, depth, pcs) => {
			if (count >= maxElements) return;
			const cs = getComputedStyle(el);
			if (cs.display === "contents") { // a wrapper with no box of its own
				for (const kid of el.children) walk(kid, depth, pcs);
				return;
			}
			if (!shown(el)) return;
			count++;
			const box = el.getBoundingClientRect();
			const pad = "  ".repeat(depth);
			if (isSection(el) && box.height >= 40) {
				lines.push("", `## ${name(el)}  (${Math.round(box.width)}×${Math.round(box.height)} at y ${Math.round(box.top + scrollY)})`);
			}
			const st = styles(el, cs, pcs, el === document.body ? el : null);
			lines.push(`${pad}${name(el)}${text(el)}${extra(el)}  [${Math.round(box.width)}×${Math.round(box.height)}]${st.length ? "  " + st.join("; ") : ""}`);
			for (const which of ["::before", "::after"]) {
				const ps = pseudo(el, which);
				if (ps) lines.push(`${pad}  ${which}  ${ps.join("; ")}`);
			}
			if (/^(svg|SVG|SELECT|CANVAS|VIDEO|PICTURE|IFRAME|NOSCRIPT|SCRIPT|STYLE)$/.test(el.tagName) || depth >= 28) return;
			let prev = "", run = 0, skipped = 0;
			for (const kid of el.children) {
				const sig = name(kid);
				if (sig === prev) {
					run++;
					if (run >= 3) { if (shown(kid)) skipped++; continue; }
				} else {
					if (skipped) lines.push(`${pad}  … ${skipped} more ${prev}`);
					prev = sig; run = 0; skipped = 0;
				}
				walk(kid, depth + 1, cs);
			}
			if (skipped) lines.push(`${pad}  … ${skipped} more ${prev}`);
		};
		if (document.body) walk(document.body, 0, null);
		if (count >= maxElements) lines.push("", `(stopped after ${maxElements} elements)`);
		return lines.join("\n").trim() + "\n";
	};

	return { outline };
})()
