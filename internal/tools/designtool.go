package tools

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"spinui/internal/brain"
)

// DesignTool returns the design tool that agents call for UI/UX guidance.
// The agent should call this proactively when building any UI — it returns
// a skill-based design system that the agent can compose freely.
func (r *Registry) DesignTool() Tool {
	return Tool{
		Name:        "design_tool",
		Description: "Get expert UI/UX design guidance for building professional, beautiful web apps. Call with aspect='full' for the complete design skill set, or pick a specific aspect. For any new project call aspect='tokens' first to get the three-tier token architecture (Primitive→Semantic→Component) with motion, elevation, and OKLCH color guidance. Call aspect='assets' BEFORE writing any UI that shows photos, avatars, logos, or a textured/wallpaper background — it returns verified, ready-to-paste CDN URLs so you never invent a broken image link or hand-draw an asset a CDN already serves. For a new screen or a redesign, call aspect='references' with kind (landing, pricing, docs, dashboard, forms, auth, shop, portfolio, blog, mobile, components, galleries) to get real, well-designed sites for that kind of screen, then open 1–2 with look_at_site and build from what it measures. Optionally pass a style personality for a curated palette — choose from: 'saas', 'editorial', 'playful', 'devtool', 'organic', 'creative', 'minimal', 'bold', 'glassmorphism', 'brutalist'. The goal is production-quality, breathtaking UI — never basic or homework-grade output.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"aspect": map[string]any{
					"type":        "string",
					"description": "Design aspect to get guidance on. Options: 'tokens' (three-tier token architecture: Primitive→Semantic→Component, motion, elevation, OKLCH — call first for new projects), 'profile' (domain-aware unique design identity; use with the 'app' param), 'full' (complete design system), 'colors' (brand palette presets), 'typography' (font pairings & type scale), 'components' (buttons, cards, inputs, badges), 'layout' (page structures, grid, sidebar), 'animations' (transitions & micro-animations), 'darkmode' (dark/light mode toggle), 'icons' (Phosphor/Lucide CDN), 'assets' (verified image/avatar/texture CDN URLs for photos, placeholders, chat wallpapers, and real logos such as Google, GitHub or Visa — use instead of guessing image links or drawing a logo), 'responsive' (mobile-first breakpoints), 'bestpractices' (a11y & modern CSS), 'patterns' (copy-paste HTML+CSS page templates), 'references' (real, well-designed sites for one kind of screen; use with the 'kind' param). Use 'tailwind' only if explicitly requested.",
				},
				"stack": map[string]any{
					"type":        "string",
					"description": "Tech stack: 'plain-html' (DEFAULT — HTML/CSS/JS, no build step), 'react' (React/Vite), 'nextjs' (Next.js), 'vue' (Vue/Svelte), 'node' (any Node.js project).",
				},
				"style": map[string]any{
					"type":        "string",
					"description": "Optional brand/personality style for a curated palette + component kit. Choices: 'saas', 'editorial', 'playful', 'devtool', 'organic', 'creative', 'minimal', 'bold', 'glassmorphism', 'brutalist'.",
				},
				"app": map[string]any{
					"type":        "string",
					"description": "App name and one-line description (e.g. 'TaskFlow — a kanban productivity tool for remote teams'). Used with aspect='profile' to generate a domain-specific, unique design identity.",
				},
				"kind": map[string]any{
					"type":        "string",
					"description": "With aspect='references': the kind of screen. One of 'landing', 'pricing', 'docs', 'dashboard', 'forms', 'auth', 'shop', 'portfolio', 'blog', 'mobile', 'components', 'galleries' (or a phrase such as 'saas pricing page'). Leave it out to list every kind.",
				},
			},
			"required": []string{"aspect"},
		},
		Execute: func(args map[string]any) Result {
			aspect, _ := args["aspect"].(string)
			stack, _ := args["stack"].(string)
			style, _ := args["style"].(string)
			app, _ := args["app"].(string)
			guidance := designGuidance(aspect, stack, style, app)
			if aspect == "references" {
				kind, _ := args["kind"].(string)
				guidance = designReferences(kind)
			}
			return Result{Output: withProjectDesign(r.activeProjectAbs(), aspect, style, guidance)}
		},
	}
}

// projectDesignCapBytes limits how much of the project's own design doc goes
// in front of the guidance. The rest is one project_brain read away.
const projectDesignCapBytes = 6000

// withProjectDesign puts the project's chosen design in front of the generic
// guidance, so the model keeps the project's colours, fonts and icons instead
// of the generic ones that follow. Icon and asset questions use
// .spinui/assets.md when it holds rules of its own (not just the inventory
// SpinUI keeps), design.md otherwise. A project with neither gets the
// guidance unchanged.
func withProjectDesign(projectAbs, aspect, style, guidance string) string {
	if strings.TrimSpace(projectAbs) == "" {
		return guidance
	}
	keys := []string{"design"}
	switch aspect {
	case "icons", "assets", "images", "media":
		keys = []string{"assets", "design"}
	}
	var doc brain.Doc
	for _, key := range keys {
		if d, err := brain.Read(projectAbs, key); err == nil && d.Exists && hasOwnRules(d) {
			doc = d
			break
		}
	}
	if !doc.Exists {
		return guidance
	}

	body, cut := cutAtLine(doc.Content, projectDesignCapBytes)
	var b strings.Builder
	fmt.Fprintf(&b, "## This project's design: .spinui/%s\n", doc.Spec.Filename)
	b.WriteString("This project has already chosen its design. Use these exact values (colours, fonts, spacing, icons). Everything after this section is generic guidance: use it only for what this file doesn't cover, never to replace a value set here.\n")
	if aspect == "profile" || style != "" {
		b.WriteString("Don't make a new palette or style kit unless the user asked for a redesign. If they did, save the new design to .spinui/design.md with project_brain afterwards.\n")
	}
	b.WriteString("\n")
	b.WriteString(body)
	if cut {
		fmt.Fprintf(&b, "\n… [cut short; read the rest with project_brain(action=\"read\", doc=%q)]", doc.Spec.Key)
	}
	b.WriteString("\n\n---\n\n## Generic guidance (not specific to this project)\n\n")
	b.WriteString(guidance)
	return b.String()
}

// hasOwnRules is whether a brain doc says more than what SpinUI writes into
// assets.md by itself (its inventory).
func hasOwnRules(d brain.Doc) bool {
	return d.Spec.Key != "assets" || brain.HasAssetRules(d.Content)
}

// cutAtLine shortens s to at most limit bytes, at a line break when there is
// one in the second half, and never inside a character.
func cutAtLine(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	cut := limit
	if nl := strings.LastIndex(s[:cut], "\n"); nl > limit/2 {
		cut = nl
	} else {
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
	}
	return strings.TrimRight(s[:cut], "\n "), true
}

// designGuidance returns design system content for the requested aspect, style, and app.
func designGuidance(aspect, stack, style, app string) string {
	// If a style is requested without a specific aspect, return the style kit directly
	if style != "" && (aspect == "full" || aspect == "") {
		return styleKit(style, stack)
	}

	switch aspect {
	case "full":
		return fullDesignSystem(stack)
	case "typography":
		return designTypography()
	case "colors":
		return designColors()
	case "components":
		return designComponents()
	case "layout":
		return designLayouts(stack)
	case "tailwind":
		return designTailwind(stack)
	case "animations":
		return designAnimations()
	case "darkmode":
		return designDarkMode()
	case "icons":
		return designIcons()
	case "assets", "images", "media":
		return designAssets()
	case "responsive":
		return designResponsive()
	case "bestpractices":
		return designBestPractices()
	case "patterns":
		return designPatterns()
	case "profile":
		return designProfile(app)
	case "tokens":
		return designTokens()
	case "references":
		return designReferences("")
	default:
		return fullDesignSystem(stack)
	}
}

// designTokens returns focused three-tier token architecture guidance with OKLCH, motion,
// elevation, and W3C naming conventions. Call this first for any new project.
func designTokens() string {
	return `# Three-Tier Token Architecture — Production-Grade Design System

> Based on W3C Design Tokens Community Group (DTCG) 2024 specification.
> Tokens flow: **Primitive → Semantic → Component**. Components ONLY reference semantic or component tokens — never primitives.

---

## Tier 1: Primitive Tokens (raw values — never used directly by components)

` + "```css" + `
:root {
  /* ── Color primitives (HSL space — widest browser support) ── */
  --hue-brand: 221;
  --color-brand-50:  210 40% 98%;   --color-brand-100: 210 40% 94%;
  --color-brand-200: 213 38% 87%;   --color-brand-300: 216 40% 75%;
  --color-brand-400: 217 60% 65%;   --color-brand-500: 221 83% 53%;
  --color-brand-600: 224 76% 46%;   --color-brand-700: 225 68% 39%;
  --color-brand-800: 224 60% 30%;   --color-brand-900: 222 47% 20%;
  --color-brand-950: 222 47% 11%;

  /* ── OKLCH color primitives (progressive enhancement — Chrome 111+, Safari 15.4+, Firefox 113+) ── */
  /* Relative color syntax: oklch(from var(--oklch-brand) calc(l + 0.1) c h) */
  --oklch-brand:      oklch(0.55 0.18 250);
  --oklch-brand-light: oklch(0.75 0.12 250);
  --oklch-brand-dark:  oklch(0.40 0.18 250);
  @supports not (color: oklch(0 0 0)) {
    /* HSL fallback already defined above — cascade handles it */
  }

  /* ── Neutral primitives ── */
  --color-neutral-0:   0 0% 100%;   --color-neutral-50:  210 20% 98%;
  --color-neutral-100: 220 14% 96%; --color-neutral-200: 220 13% 91%;
  --color-neutral-300: 216 12% 84%; --color-neutral-400: 218 11% 65%;
  --color-neutral-500: 220 9%  46%; --color-neutral-600: 215 14% 34%;
  --color-neutral-700: 217 19% 27%; --color-neutral-800: 215 28% 17%;
  --color-neutral-900: 221 39% 11%; --color-neutral-950: 224 71% 4%;

  /* ── Spacing (8-point grid) ── */
  --space-0: 0; --space-px: 1px; --space-0_5: 0.125rem; --space-1: 0.25rem;
  --space-2: 0.5rem; --space-3: 0.75rem; --space-4: 1rem; --space-5: 1.25rem;
  --space-6: 1.5rem; --space-8: 2rem; --space-10: 2.5rem; --space-12: 3rem;
  --space-16: 4rem; --space-20: 5rem; --space-24: 6rem;

  /* ── Radius scale ── */
  --radius-none: 0; --radius-sm: 0.25rem; --radius-md: 0.5rem;
  --radius-lg: 0.75rem; --radius-xl: 1rem; --radius-2xl: 1.5rem; --radius-full: 9999px;

  /* ── Motion (W3C motion tokens) ── */
  --duration-instant:  50ms;   --duration-fast: 150ms;
  --duration-base:     250ms;  --duration-slow: 400ms; --duration-slower: 600ms;
  --ease-linear:       linear;
  --ease-in-out:       cubic-bezier(0.4, 0, 0.2, 1);
  --ease-out:          cubic-bezier(0, 0, 0.2, 1);
  --ease-in:           cubic-bezier(0.4, 0, 1, 1);
  --ease-spring:       linear(0, 0.005, 0.022 2.2%, 0.096, 0.184 5.7%, 0.531, 0.72 12.4%, 0.909 17.4%, 0.991 22.3%, 1);
  --ease-bounce:       cubic-bezier(0.34, 1.56, 0.64, 1);

  /* ── Z-index scale ── */
  --z-0: 0; --z-10: 10; --z-20: 20; --z-30: 30; --z-40: 40; --z-50: 50;

  /* ── Opacity scale ── */
  --opacity-0: 0; --opacity-hover: 0.08; --opacity-focus: 0.12;
  --opacity-disabled: 0.4; --opacity-subtle: 0.15; --opacity-overlay: 0.5; --opacity-1: 1;
}
` + "```" + `

---

## Tier 2: Semantic Tokens (meaningful roles — the PUBLIC API for all components)

` + "```css" + `
:root {
  /* ── Color semantic tokens ── */
  --background:            var(--color-neutral-50);
  --foreground:            var(--color-neutral-950);
  --primary:               var(--color-brand-500);
  --primary-foreground:    var(--color-neutral-50);
  --secondary:             var(--color-brand-100);
  --secondary-foreground:  var(--color-neutral-900);
  --muted:                 var(--color-neutral-100);
  --muted-foreground:      var(--color-neutral-500);
  --card:                  var(--color-neutral-0);
  --card-foreground:       var(--color-neutral-950);
  --border:                var(--color-neutral-200);
  --input:                 var(--color-neutral-200);
  --ring:                  var(--color-brand-500);
  --destructive:           13 93% 58%;   /* red — no primitive needed for one-off */
  --destructive-foreground: var(--color-neutral-50);
  --success:               142 76% 36%;
  --warning:               38 92% 50%;
  --info:                  var(--color-brand-400);

  /* ── Spacing semantic tokens ── */
  --space-component-xs:    var(--space-2);
  --space-component-sm:    var(--space-3);
  --space-component-md:    var(--space-4);
  --space-component-lg:    var(--space-6);
  --space-section:         var(--space-16);

  /* ── Radius semantic ── */
  --radius:                var(--radius-md);

  /* ── Motion semantic ── */
  --transition-fast:    var(--duration-fast)  var(--ease-in-out);
  --transition-base:    var(--duration-base)  var(--ease-in-out);
  --transition-slow:    var(--duration-slow)  var(--ease-out);
  --transition-enter:   var(--duration-base)  var(--ease-out);
  --transition-exit:    var(--duration-fast)  var(--ease-in);

  /* ── Elevation semantic (z-index layers) ── */
  --z-base:      var(--z-0);
  --z-dropdown:  100;    /* dropdowns, menus */
  --z-sticky:    200;    /* sticky headers */
  --z-overlay:   300;    /* backdrop overlays */
  --z-modal:     400;    /* modal dialogs */
  --z-popover:   500;    /* tooltips, popovers */
  --z-toast:     600;    /* toast notifications */

  /* ── Shadow / elevation tokens (hue-tinted — never pure black) ── */
  --shadow-xs:  0 1px 2px hsl(var(--foreground) / 0.05);
  --shadow-sm:  0 1px 3px hsl(var(--foreground) / 0.08),  0 1px 2px hsl(var(--foreground) / 0.06);
  --shadow-md:  0 4px 6px -1px hsl(var(--foreground) / 0.08), 0 2px 4px -2px hsl(var(--foreground) / 0.05);
  --shadow-lg:  0 10px 15px -3px hsl(var(--foreground) / 0.08), 0 4px 6px -4px hsl(var(--foreground) / 0.04);
  --shadow-xl:  0 20px 25px -5px hsl(var(--foreground) / 0.08), 0 8px 10px -6px hsl(var(--foreground) / 0.04);
  --shadow-2xl: 0 25px 50px -12px hsl(var(--foreground) / 0.15);
  --shadow-inner: inset 0 2px 4px hsl(var(--foreground) / 0.06);
}

/* ── Dark mode overrides (ONLY semantic tokens change) ── */
[data-theme="dark"] {
  --background:            var(--color-brand-950);
  --foreground:            var(--color-neutral-50);
  --primary:               var(--color-brand-400);
  --primary-foreground:    var(--color-brand-950);
  --secondary:             var(--color-brand-900);
  --secondary-foreground:  var(--color-neutral-100);
  --muted:                 var(--color-brand-900);
  --muted-foreground:      var(--color-neutral-400);
  --card:                  var(--color-brand-900);
  --card-foreground:       var(--color-neutral-50);
  --border:                var(--color-brand-800);
  --input:                 var(--color-brand-800);
  --ring:                  var(--color-brand-400);
}
` + "```" + `

---

## Tier 3: Component Tokens (scoped overrides — optional but powerful)

` + "```css" + `
/* Button component tokens — reference semantic tokens, not primitives */
:root {
  --button-radius:           var(--radius);
  --button-height-sm:        2rem;
  --button-height-md:        2.5rem;
  --button-height-lg:        3rem;
  --button-padding-x:        var(--space-4);
  --button-font-weight:      500;
  --button-transition:       var(--transition-fast);

  /* Card component tokens */
  --card-padding:            var(--space-6);
  --card-radius:             var(--radius-lg);
  --card-shadow:             var(--shadow-sm);

  /* Input component tokens */
  --input-height:            2.75rem;
  --input-padding-x:         var(--space-3);
  --input-radius:            var(--radius);

  /* Dialog / Modal component tokens */
  --dialog-shadow:           var(--shadow-2xl);
  --dialog-radius:           var(--radius-xl);
  --dialog-padding:          var(--space-6);

  /* Toast component tokens */
  --toast-shadow:            var(--shadow-lg);
  --toast-radius:            var(--radius-lg);
}
` + "```" + `

---

## OKLCH Progressive Enhancement

` + "```css" + `
/* Define OKLCH tokens alongside HSL for modern browsers */
:root {
  /* Primary brand in OKLCH — perceptually uniform, wide-gamut ready */
  --oklch-primary: oklch(0.55 0.18 250);

  /* Derive hover/active states with relative color syntax (no new variables needed) */
  /* button:hover { background: oklch(from var(--oklch-primary) calc(l + 0.08) c h); } */
  /* button:active { background: oklch(from var(--oklch-primary) calc(l - 0.06) c h); } */

  /* Auto-generate a full color ramp from one base token */
  --oklch-primary-100: oklch(0.95 0.04 250);
  --oklch-primary-300: oklch(0.80 0.10 250);
  --oklch-primary-500: oklch(0.55 0.18 250);   /* base */
  --oklch-primary-700: oklch(0.40 0.18 250);
  --oklch-primary-900: oklch(0.25 0.12 250);
}

/* OKLCH dark mode — just adjust lightness, hue stays consistent */
[data-theme="dark"] {
  --oklch-primary: oklch(0.70 0.16 250);   /* lighter in dark mode */
}
` + "```" + `

---

## W3C DTCG Naming Conventions

Format: ` + "`[category]-[concept]-[property]-[variant]-[state]`" + `

| Category | Example tokens |
|----------|----------------|
| color    | --color-brand-primary, --color-surface-default, --color-text-muted |
| space    | --space-component-padding, --space-section-gap |
| radius   | --radius-component-sm, --radius-interactive |
| shadow   | --shadow-elevation-1, --shadow-focus-ring |
| duration | --duration-transition-base, --duration-animation-slow |
| motion   | --ease-enter, --ease-exit, --ease-spring |
| z        | --z-modal, --z-toast, --z-sticky |

**Golden rules:**
1. Semantic tokens use PURPOSE names: ` + "`--color-text-muted`" + ` not ` + "`--color-gray-400`" + `
2. Dark mode overrides ONLY semantic tokens — primitives never change
3. Components consume ONLY semantic/component tokens — never raw primitives
4. One source of truth: change the semantic token → every component updates automatically
`
}

// styleKitSharedTokens returns motion, elevation, OKLCH, and three-tier token additions
// that are appended to every style kit for completeness and consistency.
func styleKitSharedTokens(hue string) string {
	var b strings.Builder
	b.WriteString("\n### Motion Tokens\n")
	b.WriteString("```css\n")
	b.WriteString(`:root {
  --duration-instant: 50ms;   --duration-fast: 150ms;
  --duration-base: 250ms;     --duration-slow: 400ms;   --duration-slower: 600ms;
  --ease-in-out:  cubic-bezier(0.4, 0, 0.2, 1);
  --ease-out:     cubic-bezier(0, 0, 0.2, 1);
  --ease-in:      cubic-bezier(0.4, 0, 1, 1);
  --ease-spring:  cubic-bezier(0.34, 1.56, 0.64, 1);
  --transition-fast: var(--duration-fast) var(--ease-in-out);
  --transition-base: var(--duration-base) var(--ease-in-out);
  --transition-enter: var(--duration-base) var(--ease-out);
  --transition-exit:  var(--duration-fast) var(--ease-in);
}
/* Always respect reduced motion */
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }
}
`)
	b.WriteString("```\n")

	b.WriteString("\n### Elevation & Z-Index Tokens\n")
	b.WriteString("```css\n")
	b.WriteString(`:root {
  /* Z-index layers — never use magic numbers */
  --z-base: 0; --z-dropdown: 100; --z-sticky: 200;
  --z-overlay: 300; --z-modal: 400; --z-popover: 500; --z-toast: 600;

  /* Hue-tinted shadows (use foreground hue, not pure black) */
  --shadow-xs:  0 1px 2px hsl(var(--foreground) / 0.05);
  --shadow-sm:  0 1px 3px hsl(var(--foreground) / 0.08), 0 1px 2px hsl(var(--foreground) / 0.06);
  --shadow-md:  0 4px 6px -1px hsl(var(--foreground) / 0.08), 0 2px 4px -2px hsl(var(--foreground) / 0.05);
  --shadow-lg:  0 10px 15px -3px hsl(var(--foreground) / 0.08), 0 4px 6px -4px hsl(var(--foreground) / 0.04);
  --shadow-xl:  0 20px 25px -5px hsl(var(--foreground) / 0.08), 0 8px 10px -6px hsl(var(--foreground) / 0.04);
  --shadow-2xl: 0 25px 50px -12px hsl(var(--foreground) / 0.15);
}
`)
	b.WriteString("```\n")

	b.WriteString("\n### OKLCH Enhancement (Progressive)\n")
	b.WriteString("```css\n")
	b.WriteString("/* OKLCH — perceptually uniform, wider gamut (Chrome 111+, Safari 15.4+, Firefox 113+) */\n")
	if hue != "" {
		b.WriteString("/* Adjust hue angle (" + hue + ") and chroma to match your brand primary */\n")
	}
	b.WriteString(`:root {
  --oklch-primary: oklch(0.55 0.18 ` + hue + `);
  /* Derive states with relative color syntax — no extra variables needed: */
  /* hover:   oklch(from var(--oklch-primary) calc(l + 0.08) c h) */
  /* active:  oklch(from var(--oklch-primary) calc(l - 0.06) c h) */
  /* muted:   oklch(from var(--oklch-primary) l calc(c * 0.4) h)  */
}
[data-theme="dark"] {
  --oklch-primary: oklch(0.70 0.15 ` + hue + `);  /* lighter + slightly less chroma in dark */
}
`)
	b.WriteString("```\n")
	return b.String()
}

// styleKit returns a curated, production-ready design kit for the given personality.
// Each style includes: color tokens (light + dark), font pairing, radius/shadow, and icon CDN.
func styleKit(style, stack string) string {
	var b strings.Builder
	b.WriteString("# Curated Design Kit — **")
	b.WriteString(style)
	b.WriteString("** style\n\n")
	b.WriteString("> Use these tokens as-is or adapt them. Always define both light and dark mode.\n\n")

	switch style {
	case "saas":
		b.WriteString(`## SaaS / Productivity — Indigo Blue

**Personality**: Clean, trustworthy, modern B2B. Think Linear, Notion, or Stripe.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@300;400;500;600;700;800&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Plus Jakarta Sans", system-ui, sans-serif;
--font-mono: "JetBrains Mono", ui-monospace, monospace;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 210 40% 98%;       --foreground: 222 47% 11%;
  --primary: 221 83% 53%;          --primary-foreground: 210 40% 98%;
  --secondary: 210 40% 94%;        --secondary-foreground: 222 47% 30%;
  --muted: 210 40% 96%;            --muted-foreground: 215 16% 47%;
  --card: 0 0% 100%;               --card-foreground: 222 47% 11%;
  --border: 214 32% 91%;           --input: 214 32% 91%;
  --ring: 221 83% 53%;             --radius: 0.625rem;
  --accent: 210 40% 94%;           --accent-foreground: 222 47% 20%;
  --destructive: 0 84% 60%;        --destructive-foreground: 210 40% 98%;
}
[data-theme="dark"] {
  --background: 222 47% 11%;       --foreground: 210 40% 98%;
  --primary: 217 91% 60%;          --primary-foreground: 222 47% 11%;
  --secondary: 217 33% 17%;        --secondary-foreground: 210 40% 98%;
  --muted: 217 33% 17%;            --muted-foreground: 215 20% 65%;
  --card: 222 47% 13%;             --card-foreground: 210 40% 98%;
  --border: 217 33% 20%;           --input: 217 33% 20%;
  --ring: 217 91% 60%;
  --accent: 217 33% 20%;           --accent-foreground: 210 40% 98%;
  --destructive: 0 62% 45%;        --destructive-foreground: 210 40% 98%;
}
` + "```" + `

### Shadow & Radius
` + "```css" + `
--radius: 0.625rem;
--shadow-sm: 0 1px 2px rgba(0,0,0,0.05);
--shadow-md: 0 4px 6px -1px rgba(0,0,0,0.07), 0 2px 4px -2px rgba(0,0,0,0.05);
--shadow-lg: 0 10px 15px -3px rgba(0,0,0,0.07), 0 4px 6px -4px rgba(0,0,0,0.04);
` + "```" + `

### Icon CDN
Lucide Icons (clean, SaaS-native):
` + "```html" + `
<script src="https://unpkg.com/lucide@latest/dist/umd/lucide.min.js"></script>
<!-- Usage: <i data-lucide="zap"></i> then: lucide.createIcons(); -->
` + "```" + `
`)

	case "editorial":
		b.WriteString(`## Editorial / Magazine — Elegant Serif

**Personality**: Sophisticated, content-forward. Think The Atlantic, Stripe Docs, or Linear Blog.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Lora:ital,wght@0,400..700;1,400..700&family=Inter:wght@300;400;500;600;700&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Inter", system-ui, sans-serif;
--font-serif: "Lora", Georgia, serif; /* headings */
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 35 20% 98%;        --foreground: 20 14% 10%;
  --primary: 20 14% 10%;           --primary-foreground: 35 20% 98%;
  --secondary: 35 20% 94%;         --secondary-foreground: 20 14% 25%;
  --muted: 30 15% 93%;             --muted-foreground: 20 10% 45%;
  --card: 0 0% 100%;               --card-foreground: 20 14% 10%;
  --border: 30 15% 88%;            --input: 30 15% 88%;
  --ring: 20 14% 30%;              --radius: 0.25rem;
  --accent: 35 30% 92%;            --accent-foreground: 20 14% 10%;
}
[data-theme="dark"] {
  --background: 20 14% 6%;         --foreground: 35 15% 92%;
  --primary: 35 30% 75%;           --primary-foreground: 20 14% 6%;
  --secondary: 20 14% 12%;         --secondary-foreground: 35 15% 85%;
  --muted: 20 14% 12%;             --muted-foreground: 35 10% 55%;
  --card: 20 14% 9%;               --card-foreground: 35 15% 92%;
  --border: 20 14% 18%;            --input: 20 14% 18%;
  --ring: 35 30% 60%;
  --accent: 20 14% 14%;            --accent-foreground: 35 15% 85%;
}
` + "```" + `

### Typography Usage
` + "```css" + `
h1, h2, h3 { font-family: var(--font-serif); font-weight: 700; letter-spacing: -0.03em; }
body { font-family: var(--font-sans); line-height: 1.7; font-size: 1.0625rem; }
` + "```" + `
`)

	case "playful":
		b.WriteString(`## Playful / Warm / Consumer — Friendly Rounded

**Personality**: Approachable, fun, inclusive. Think Duolingo, Loom, or Superhuman onboarding.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Nunito:wght@400;500;600;700;800;900&family=DM+Sans:ital,opsz,wght@0,9..40,400;0,9..40,500;0,9..40,700&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "DM Sans", system-ui, sans-serif;
--font-display: "Nunito", "DM Sans", sans-serif; /* headings only */
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 48 100% 97%;       --foreground: 25 40% 12%;
  --primary: 22 100% 55%;          --primary-foreground: 48 100% 98%;
  --secondary: 48 100% 92%;        --secondary-foreground: 25 40% 20%;
  --muted: 48 50% 92%;             --muted-foreground: 25 20% 45%;
  --card: 0 0% 100%;               --card-foreground: 25 40% 12%;
  --border: 35 30% 88%;            --input: 35 30% 88%;
  --ring: 22 100% 55%;             --radius: 1rem;
  --accent: 152 60% 52%;           --accent-foreground: 48 100% 98%;
  --info: 210 90% 60%;
}
[data-theme="dark"] {
  --background: 25 40% 8%;         --foreground: 48 60% 92%;
  --primary: 22 100% 62%;          --primary-foreground: 25 40% 8%;
  --secondary: 25 40% 14%;         --secondary-foreground: 48 60% 85%;
  --muted: 25 30% 14%;             --muted-foreground: 35 20% 55%;
  --card: 25 40% 11%;              --card-foreground: 48 60% 92%;
  --border: 25 30% 20%;            --input: 25 30% 20%;
  --ring: 22 100% 62%;
  --accent: 152 55% 42%;           --accent-foreground: 48 100% 98%;
}
` + "```" + `

### Headings & Buttons
` + "```css" + `
h1, h2, h3 { font-family: var(--font-display); font-weight: 800; letter-spacing: -0.02em; }
.btn-primary { border-radius: 999px; font-weight: 700; letter-spacing: 0.01em; }
` + "```" + `

### Icon CDN
Phosphor Icons (playful, expressive):
` + "```html" + `
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@phosphor-icons/web@2.1.2/src/regular/style.css">
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@phosphor-icons/web@2.1.2/src/fill/style.css">
<!-- Usage: <i class="ph ph-smiley"></i> or filled: <i class="ph-fill ph-heart"></i> -->
` + "```" + `
`)

	case "devtool":
		b.WriteString(`## Developer Tool — Dark-First, Technical

**Personality**: Focused, efficient, VSCode-adjacent. Think Vercel dashboard, Posthog, or Datadog.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600;700&family=Inter:wght@300;400;500;600;700&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Inter", system-ui, sans-serif;
--font-mono: "IBM Plex Mono", "JetBrains Mono", ui-monospace, monospace;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 0 0% 100%;         --foreground: 240 10% 4%;
  --primary: 240 6% 10%;           --primary-foreground: 0 0% 98%;
  --secondary: 240 5% 96%;         --secondary-foreground: 240 6% 10%;
  --muted: 240 5% 96%;             --muted-foreground: 240 4% 46%;
  --card: 0 0% 100%;               --card-foreground: 240 10% 4%;
  --border: 240 6% 90%;            --input: 240 6% 90%;
  --ring: 240 6% 10%;              --radius: 0.375rem;
  --accent: 240 5% 96%;            --accent-foreground: 240 6% 10%;
}
[data-theme="dark"] {
  --background: 240 10% 4%;        --foreground: 0 0% 98%;
  --primary: 0 0% 98%;             --primary-foreground: 240 6% 10%;
  --secondary: 240 4% 16%;         --secondary-foreground: 0 0% 98%;
  --muted: 240 4% 16%;             --muted-foreground: 240 5% 65%;
  --card: 240 10% 6%;              --card-foreground: 0 0% 98%;
  --border: 240 4% 16%;            --input: 240 4% 16%;
  --ring: 0 0% 83%;
  --accent: 240 4% 16%;            --accent-foreground: 0 0% 98%;
}
` + "```" + `

### Code Blocks
` + "```css" + `
pre, code { font-family: var(--font-mono); font-size: 0.875rem; }
pre { background: hsl(var(--muted)); border: 1px solid hsl(var(--border)); border-radius: var(--radius); padding: 1rem; overflow-x: auto; }
code { background: hsl(var(--muted)); padding: 0.125em 0.375em; border-radius: 3px; font-size: 0.875em; }
` + "```" + `
`)

	case "organic":
		b.WriteString(`## Organic / Nature — Earthy Greens

**Personality**: Natural, health-forward, trustworthy. Think Notion Docs, Linear, or Calm.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=DM+Sans:ital,opsz,wght@0,9..40,300;0,9..40,400;0,9..40,500;0,9..40,600;0,9..40,700&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "DM Sans", system-ui, sans-serif;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 138 20% 99%;       --foreground: 142 80% 8%;
  --primary: 142 76% 36%;          --primary-foreground: 355 100% 97%;
  --secondary: 138 25% 94%;        --secondary-foreground: 142 50% 20%;
  --muted: 138 20% 95%;            --muted-foreground: 142 20% 45%;
  --card: 0 0% 100%;               --card-foreground: 142 80% 8%;
  --border: 138 25% 88%;           --input: 138 25% 88%;
  --ring: 142 76% 36%;             --radius: 0.75rem;
  --accent: 142 40% 92%;           --accent-foreground: 142 60% 15%;
}
[data-theme="dark"] {
  --background: 142 30% 5%;        --foreground: 138 20% 92%;
  --primary: 142 70% 45%;          --primary-foreground: 142 30% 5%;
  --secondary: 142 20% 12%;        --secondary-foreground: 138 20% 85%;
  --muted: 142 20% 12%;            --muted-foreground: 138 15% 55%;
  --card: 142 30% 8%;              --card-foreground: 138 20% 92%;
  --border: 142 20% 16%;           --input: 142 20% 16%;
  --ring: 142 70% 45%;
  --accent: 142 25% 14%;           --accent-foreground: 138 20% 85%;
}
` + "```" + `
`)

	case "creative":
		b.WriteString(`## Creative / Portfolio — Violet Gradient

**Personality**: Bold, expressive, visual. Think Framer, Dribbble, or a design agency.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Sora:wght@300;400;500;600;700;800&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Sora", system-ui, sans-serif;
--font-mono: "JetBrains Mono", ui-monospace, monospace;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 270 20% 99%;       --foreground: 258 45% 10%;
  --primary: 263 70% 50%;          --primary-foreground: 210 40% 98%;
  --secondary: 262 83% 96%;        --secondary-foreground: 258 45% 20%;
  --muted: 270 20% 95%;            --muted-foreground: 258 15% 48%;
  --card: 0 0% 100%;               --card-foreground: 258 45% 10%;
  --border: 262 30% 90%;           --input: 262 30% 90%;
  --ring: 263 70% 50%;             --radius: 0.875rem;
  --accent: 262 83% 96%;           --accent-foreground: 258 45% 20%;
}
[data-theme="dark"] {
  --background: 258 40% 5%;        --foreground: 270 20% 95%;
  --primary: 263 80% 65%;          --primary-foreground: 258 40% 5%;
  --secondary: 258 30% 14%;        --secondary-foreground: 270 20% 90%;
  --muted: 258 30% 14%;            --muted-foreground: 262 20% 60%;
  --card: 258 40% 8%;              --card-foreground: 270 20% 95%;
  --border: 258 30% 18%;           --input: 258 30% 18%;
  --ring: 263 80% 65%;
  --accent: 258 30% 14%;           --accent-foreground: 270 20% 90%;
}
` + "```" + `

### Gradient Hero
` + "```css" + `
.hero-gradient {
  background: linear-gradient(135deg, hsl(263 70% 50%) 0%, hsl(310 80% 60%) 100%);
  -webkit-background-clip: text; -webkit-text-fill-color: transparent; background-clip: text;
}
` + "```" + `
`)

	case "minimal":
		b.WriteString(`## Minimal / Pure — Black & White

**Personality**: Reduction, precision, luxury. Think Apple, Arc Browser, or Figma.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Inter:wght@300;400;500;600;700;800;900&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Inter", system-ui, sans-serif;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 0 0% 100%;         --foreground: 0 0% 4%;
  --primary: 0 0% 9%;              --primary-foreground: 0 0% 98%;
  --secondary: 0 0% 96%;           --secondary-foreground: 0 0% 9%;
  --muted: 0 0% 96%;               --muted-foreground: 0 0% 45%;
  --card: 0 0% 100%;               --card-foreground: 0 0% 4%;
  --border: 0 0% 90%;              --input: 0 0% 90%;
  --ring: 0 0% 4%;                 --radius: 0.5rem;
  --accent: 0 0% 96%;              --accent-foreground: 0 0% 9%;
}
[data-theme="dark"] {
  --background: 0 0% 4%;           --foreground: 0 0% 98%;
  --primary: 0 0% 98%;             --primary-foreground: 0 0% 4%;
  --secondary: 0 0% 15%;           --secondary-foreground: 0 0% 98%;
  --muted: 0 0% 15%;               --muted-foreground: 0 0% 64%;
  --card: 0 0% 6%;                 --card-foreground: 0 0% 98%;
  --border: 0 0% 20%;              --input: 0 0% 20%;
  --ring: 0 0% 80%;
  --accent: 0 0% 15%;              --accent-foreground: 0 0% 98%;
}
` + "```" + `

### Design Rules for Minimal
` + "```css" + `
/* Large negative tracking for display text */
h1 { font-size: clamp(2.5rem, 5vw, 5rem); font-weight: 800; letter-spacing: -0.04em; line-height: 1.0; }
/* Generous whitespace — never cramped */
section { padding: clamp(4rem, 10vw, 8rem) 0; }
` + "```" + `
`)

	case "bold":
		b.WriteString(`## Bold / Expressive — High Contrast Primary

**Personality**: Powerful, energetic, action-focused. Think Superhuman, Raycast, or Figma's brand.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Space+Grotesk:wght@300;400;500;600;700&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Space Grotesk", system-ui, sans-serif;
--font-mono: "JetBrains Mono", ui-monospace, monospace;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 210 20% 98%;       --foreground: 220 30% 8%;
  --primary: 248 90% 60%;          --primary-foreground: 0 0% 100%;
  --secondary: 248 30% 95%;        --secondary-foreground: 220 30% 15%;
  --muted: 220 15% 93%;            --muted-foreground: 220 10% 45%;
  --card: 0 0% 100%;               --card-foreground: 220 30% 8%;
  --border: 220 20% 88%;           --input: 220 20% 88%;
  --ring: 248 90% 60%;             --radius: 0.625rem;
  --accent: 22 100% 95%;           --accent-foreground: 22 80% 25%;
  --destructive: 0 84% 60%;
}
[data-theme="dark"] {
  --background: 220 30% 6%;        --foreground: 210 20% 96%;
  --primary: 248 90% 65%;          --primary-foreground: 0 0% 100%;
  --secondary: 220 25% 14%;        --secondary-foreground: 210 20% 90%;
  --muted: 220 25% 14%;            --muted-foreground: 220 15% 60%;
  --card: 220 30% 9%;              --card-foreground: 210 20% 96%;
  --border: 220 20% 18%;           --input: 220 20% 18%;
  --ring: 248 90% 65%;
  --accent: 22 80% 20%;            --accent-foreground: 22 100% 85%;
}
` + "```" + `

### Bold Hero with Gradient CTA
` + "```css" + `
.cta-gradient {
  background: linear-gradient(135deg, hsl(248 90% 60%) 0%, hsl(280 90% 65%) 100%);
  box-shadow: 0 8px 24px hsl(248 90% 60% / 0.35);
}
` + "```" + `
`)

	case "glassmorphism":
		b.WriteString(`## Glassmorphism — Layered Blur & Transparency

**Personality**: Futuristic, rich, immersive. Best for dark backgrounds with vivid imagery.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;500;600;700;800&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Outfit", system-ui, sans-serif;
` + "```" + `

### Color Tokens (dark-first)
` + "```css" + `
:root, [data-theme="dark"] {
  --background: 240 25% 8%;        --foreground: 240 10% 96%;
  --primary: 263 85% 65%;          --primary-foreground: 0 0% 100%;
  --secondary: 240 20% 16%;        --secondary-foreground: 240 10% 90%;
  --muted: 240 20% 16%;            --muted-foreground: 240 10% 60%;
  --card: 240 20% 12%;             --card-foreground: 240 10% 96%;
  --border: 240 20% 22%;           --input: 240 20% 18%;
  --ring: 263 85% 65%;             --radius: 1rem;
  --accent: 210 85% 60%;           --accent-foreground: 0 0% 100%;
  --glass-bg: rgba(255, 255, 255, 0.06);
  --glass-border: rgba(255, 255, 255, 0.12);
}
[data-theme="light"] {
  --background: 240 20% 97%;       --foreground: 240 25% 8%;
  --card: 0 0% 100%;               --card-foreground: 240 25% 8%;
  --border: 240 20% 88%;
  --glass-bg: rgba(255, 255, 255, 0.7);
  --glass-border: rgba(255, 255, 255, 0.5);
}
` + "```" + `

### Glass Card Component
` + "```css" + `
.glass-card {
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  backdrop-filter: blur(16px) saturate(180%);
  -webkit-backdrop-filter: blur(16px) saturate(180%);
  border-radius: var(--radius);
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.3);
}
.glass-nav {
  background: rgba(10, 10, 30, 0.65);
  backdrop-filter: blur(20px);
  border-bottom: 1px solid var(--glass-border);
}
` + "```" + `
`)

	case "brutalist":
		b.WriteString(`## Brutalist — Raw, Loud, Intentional

**Personality**: Unconventional, bold, anti-design. Think early-web energy with modern execution.

### Font Pairing
` + "```html" + `
<link href="https://fonts.googleapis.com/css2?family=Space+Mono:ital,wght@0,400;0,700;1,400;1,700&display=swap" rel="stylesheet">
` + "```" + `
` + "```css" + `
--font-sans: "Space Mono", "Courier New", monospace;
` + "```" + `

### Color Tokens
` + "```css" + `
:root {
  --background: 55 100% 95%;       --foreground: 0 0% 4%;
  --primary: 0 0% 4%;              --primary-foreground: 55 100% 95%;
  --secondary: 55 100% 85%;        --secondary-foreground: 0 0% 4%;
  --muted: 55 50% 90%;             --muted-foreground: 0 0% 30%;
  --card: 0 0% 100%;               --card-foreground: 0 0% 4%;
  --border: 0 0% 0%;               --input: 0 0% 100%;
  --ring: 0 0% 4%;                 --radius: 0px;
  --accent: 0 100% 55%;            --accent-foreground: 0 0% 100%;
}
[data-theme="dark"] {
  --background: 0 0% 4%;           --foreground: 55 100% 90%;
  --primary: 55 100% 90%;          --primary-foreground: 0 0% 4%;
  --secondary: 0 0% 12%;           --secondary-foreground: 55 100% 85%;
  --muted: 0 0% 12%;               --muted-foreground: 0 0% 60%;
  --card: 0 0% 8%;                 --card-foreground: 55 100% 90%;
  --border: 55 100% 90%;           --input: 0 0% 12%;
  --ring: 55 100% 90%;
  --accent: 0 100% 55%;            --accent-foreground: 0 0% 100%;
}
` + "```" + `

### Brutalist Buttons
` + "```css" + `
.btn-brutal {
  border: 3px solid hsl(var(--foreground));
  border-radius: 0;
  box-shadow: 4px 4px 0 hsl(var(--foreground));
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  transition: transform 0.1s, box-shadow 0.1s;
}
.btn-brutal:hover { transform: translate(-2px, -2px); box-shadow: 6px 6px 0 hsl(var(--foreground)); }
.btn-brutal:active { transform: translate(2px, 2px); box-shadow: 2px 2px 0 hsl(var(--foreground)); }
` + "```" + `
`)

	default:
		b.WriteString(`## Available Style Kits

Call design_tool with **style=** one of these to get a complete curated palette + component kit:

| Style | Personality | Color Vibe | Best For |
|-------|-------------|------------|----------|
| **saas** | Clean, trustworthy | Indigo blue | B2B, productivity apps |
| **editorial** | Elegant, content-first | Warm serif | Blogs, docs, magazines |
| **playful** | Friendly, warm | Amber/orange | Consumer, education, social |
| **devtool** | Focused, technical | Dark neutral | Dashboards, CLIs, dev tools |
| **organic** | Natural, healthy | Emerald green | Health, food, sustainability |
| **creative** | Bold, expressive | Violet gradient | Portfolios, agencies, art |
| **minimal** | Reduced, precise | Black/white | Premium, luxury, Apple-like |
| **bold** | Energetic, impactful | Electric indigo | SaaS hero, startups |
| **glassmorphism** | Futuristic, layered | Dark + blur | Immersive dark UIs |
| **brutalist** | Raw, unconventional | Yellow/black | Counter-culture, playful |

Example: design_tool(aspect="full", style="saas") or design_tool(aspect="colors", style="playful")
`)
	}

	// Map style → OKLCH hue angle for the shared token footer
	hueMap := map[string]string{
		"saas":          "250",
		"editorial":     "30",
		"playful":       "25",
		"devtool":       "220",
		"organic":       "145",
		"creative":      "290",
		"minimal":       "0",
		"bold":          "260",
		"glassmorphism": "270",
		"brutalist":     "55",
	}
	hue := hueMap[style]
	b.WriteString(styleKitSharedTokens(hue))

	if style != "minimal" && style != "brutalist" && style != "glassmorphism" {
		b.WriteString("\n### Base CSS Reset + Utilities\n")
		b.WriteString("```css\n")
		b.WriteString(designBaseReset())
		b.WriteString("```\n")
	}

	b.WriteString("\n---\n")
	b.WriteString(designComponents())
	b.WriteString("\n---\n")
	b.WriteString(designAnimations())

	return b.String()
}

// designBaseReset is a shared minimal reset used by all style kits.
func designBaseReset() string {
	return `*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }
html { -webkit-text-size-adjust: 100%; scroll-behavior: smooth; height: 100%; }
body { font-family: var(--font-sans, system-ui, sans-serif); line-height: 1.6;
  color: hsl(var(--foreground)); background: hsl(var(--background));
  -webkit-font-smoothing: antialiased; -moz-osx-font-smoothing: grayscale; min-height: 100%; }
img, picture, video, svg { display: block; max-width: 100%; height: auto; }
button, input, select, textarea { font: inherit; color: inherit; }
a { color: inherit; text-decoration: none; }
h1, h2, h3, h4, h5, h6 { line-height: 1.25; font-weight: 700; letter-spacing: -0.025em; color: hsl(var(--foreground)); }
`
}

func designTailwind(stack string) string {
	if stack == "plain-html" || stack == "" {
		return `## Tailwind CSS via CDN (No Node.js required)

Add this to <head>:
` + "```html" + `
<script src="https://cdn.tailwindcss.com"></script>
<script>
  tailwind.config = {
    darkMode: 'class',
    theme: {
      extend: {
        fontFamily: {
          sans: ['Inter', 'system-ui', '-apple-system', 'sans-serif'],
          mono: ['JetBrains Mono', 'ui-monospace', 'monospace']
        }
      }
    }
  }
</script>
` + "```" + `

Use Tailwind utility classes for ALL styling. Customize the tailwind config colors to match the app's brand!

For icons with Tailwind CDN, use Phosphor Icons:
` + "```html" + `
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@phosphor-icons/web@2.1.2/src/regular/style.css">
<!-- Usage: <i class="ph ph-house"></i> <i class="ph-bold ph-gear"></i> -->
` + "```" + `
`
	}
	return `## Tailwind CSS with Node.js

Install:
  npm install -D tailwindcss @tailwindcss/typography

Configure tailwind.config.js (choose a palette that fits the app's brand persona):
` + "```js" + `
module.exports = {
  darkMode: 'class',
  content: ['./src/**/*.{js,jsx,ts,tsx,html}', './pages/**/*.{js,jsx,ts,tsx}', './app/**/*.{js,jsx,ts,tsx}'],
  theme: { extend: { fontFamily: { sans: ['Inter', 'system-ui', 'sans-serif'] } } },
  plugins: [require('@tailwindcss/typography')],
}
` + "```" + `

CSS entry:
  @tailwind base;
  @tailwind components;
  @tailwind utilities;
`
}

func designTypography() string {
	return `## Typography — Font Pairings by Brand Personality

Choose the pairing that best fits the app's personality and load via CDN <link> in <head>:

1. **Modern SaaS / B2B / Neutral**: "Plus Jakarta Sans" or "Inter"
   ` + "```html" + `
   <link href="https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@300;400;500;600;700;800&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet">
   ` + "```" + `
   --font-sans: "Plus Jakarta Sans", system-ui, sans-serif;

2. **Warm / Friendly / Consumer**: "Nunito" + "DM Sans"
   ` + "```html" + `
   <link href="https://fonts.googleapis.com/css2?family=Nunito:wght@400;500;600;700;800;900&family=DM+Sans:opsz,wght@9..40,400;9..40,500;9..40,700&display=swap" rel="stylesheet">
   ` + "```" + `
   --font-sans: "DM Sans", sans-serif; --font-display: "Nunito", sans-serif;

3. **Elegant / Editorial / Magazine**: "Lora" serif + "Inter"
   ` + "```html" + `
   <link href="https://fonts.googleapis.com/css2?family=Lora:ital,wght@0,400..700;1,400..700&family=Inter:wght@300;400;500;600;700&display=swap" rel="stylesheet">
   ` + "```" + `
   --font-sans: "Inter", sans-serif; --font-serif: "Lora", Georgia, serif;

4. **Technical / Developer / Mono**: "IBM Plex Mono" + "Inter"
   ` + "```html" + `
   <link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600;700&family=Inter:wght@300;400;500;600;700&display=swap" rel="stylesheet">
   ` + "```" + `
   --font-sans: "Inter", sans-serif; --font-mono: "IBM Plex Mono", monospace;

5. **Creative / Bold / Expressive**: "Space Grotesk" or "Sora"
   ` + "```html" + `
   <link href="https://fonts.googleapis.com/css2?family=Space+Grotesk:wght@300;400;500;600;700&display=swap" rel="stylesheet">
   ` + "```" + `
   --font-sans: "Space Grotesk", system-ui, sans-serif;

Type scale (rem, 16px base):
  --text-xs: 0.75rem;    --text-sm: 0.875rem;   --text-base: 1rem;
  --text-lg: 1.125rem;   --text-xl: 1.25rem;    --text-2xl: 1.5rem;
  --text-3xl: 1.875rem;  --text-4xl: 2.25rem;   --text-5xl: 3rem;

Line heights: body 1.6, headings 1.2, tight 1.1.
Letter-spacing: hero headings -0.04em to -0.05em, subheadings -0.02em, body 0.
Font-weight: 400 body, 500 labels/UI, 600 subheadings, 700 headings, 800 hero.
`
}

func designColors() string {
	return `## Color System — Brand-Driven Palettes

> Don't just pick a preset — choose or derive one that genuinely matches the app's purpose and personality.
> Always build BOTH light and dark modes. Use HSL without hsl() wrapper in :root so values can be composed.

Reference palettes (adapt freely, don't copy verbatim):

**Indigo SaaS** (productivity, B2B):
  Light:  --primary: 221 83% 53%;  --background: 210 40% 98%;  --foreground: 222 47% 11%;
  Dark:   --primary: 217 91% 60%;  --background: 222 47% 11%;  --foreground: 210 40% 98%;

**Emerald Organic** (nature, health, finance):
  Light:  --primary: 142 76% 36%;  --background: 138 20% 99%;  --foreground: 142 80% 8%;
  Dark:   --primary: 142 70% 45%;  --background: 142 30% 5%;   --foreground: 138 20% 92%;

**Amber Warmth** (consumer, food, lifestyle):
  Light:  --primary: 22 100% 55%;  --background: 48 100% 97%;  --foreground: 25 40% 12%;
  Dark:   --primary: 22 100% 62%;  --background: 25 40% 8%;    --foreground: 48 60% 92%;

**Violet Creative** (portfolio, design, agency):
  Light:  --primary: 263 70% 50%;  --background: 270 20% 99%;  --foreground: 258 45% 10%;
  Dark:   --primary: 263 80% 65%;  --background: 258 40% 5%;   --foreground: 270 20% 95%;

**Slate Minimal** (developer, precision):
  Light:  --primary: 240 6% 10%;   --background: 0 0% 100%;    --foreground: 240 10% 4%;
  Dark:   --primary: 0 0% 98%;     --background: 240 10% 4%;   --foreground: 0 0% 98%;

Token structure:
` + "```css" + `
:root {
  --background: ...; --foreground: ...;
  --primary: ...;    --primary-foreground: ...;
  --secondary: ...;  --secondary-foreground: ...;
  --muted: ...;      --muted-foreground: ...;
  --card: ...;       --card-foreground: ...;
  --border: ...;     --input: ...;
  --ring: ...;       --radius: 0.75rem;
  --accent: ...;     --accent-foreground: ...;
}
` + "```" + `

Usage: color: hsl(var(--foreground)); background: hsl(var(--background));
`
}

func designComponents() string {
	return `## Component Patterns (Semantic & Cohesive)

All components use CSS variables — they adapt automatically to any brand palette.

` + "```css" + `
/* ── Buttons ── */
.btn {
  display: inline-flex; align-items: center; justify-content: center; gap: 0.5rem;
  padding: 0.5rem 1rem; border-radius: var(--radius);
  font-size: 0.875rem; font-weight: 500; cursor: pointer;
  border: 1px solid transparent; transition: all 150ms cubic-bezier(0.4, 0, 0.2, 1);
}
.btn-primary { background: hsl(var(--primary)); color: hsl(var(--primary-foreground)); }
.btn-primary:hover { opacity: 0.9; transform: translateY(-1px); box-shadow: 0 4px 12px hsl(var(--primary) / 0.3); }
.btn-secondary {
  background: hsl(var(--secondary)); color: hsl(var(--secondary-foreground));
  border-color: hsl(var(--border));
}
.btn-secondary:hover { background: hsl(var(--accent)); }
.btn-ghost { background: transparent; color: hsl(var(--foreground)); }
.btn-ghost:hover { background: hsl(var(--accent)); }
.btn-outline { background: transparent; color: hsl(var(--primary)); border-color: hsl(var(--primary)); }
.btn-outline:hover { background: hsl(var(--primary)); color: hsl(var(--primary-foreground)); }
button:focus-visible { outline: 2px solid hsl(var(--ring)); outline-offset: 2px; }
button:active { transform: scale(0.98); }

/* ── Cards ── */
.card {
  background: hsl(var(--card)); color: hsl(var(--card-foreground));
  border: 1px solid hsl(var(--border)); border-radius: var(--radius);
  padding: 1.5rem; box-shadow: 0 1px 3px rgba(0,0,0,0.05);
  transition: box-shadow 200ms, transform 200ms;
}
.card-interactive:hover { transform: translateY(-2px); box-shadow: 0 8px 24px hsl(var(--border) / 0.8); }

/* ── Inputs ── */
.input {
  display: block; width: 100%; padding: 0.5rem 0.75rem;
  border: 1px solid hsl(var(--input)); border-radius: var(--radius);
  background: hsl(var(--card)); color: hsl(var(--foreground)); font-size: 0.875rem;
  transition: border-color 150ms, box-shadow 150ms;
}
.input:focus {
  outline: none; border-color: hsl(var(--ring));
  box-shadow: 0 0 0 3px hsl(var(--ring) / 0.15);
}
.input::placeholder { color: hsl(var(--muted-foreground) / 0.6); }

/* ── Navbar ── */
.navbar {
  position: sticky; top: 0; z-index: 50;
  padding: 0 1.5rem; height: 64px;
  display: flex; align-items: center; justify-content: space-between;
  background: hsl(var(--background) / 0.85);
  backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
  border-bottom: 1px solid hsl(var(--border));
}

/* ── Badges ── */
.badge {
  display: inline-flex; align-items: center; padding: 0.125rem 0.625rem;
  border-radius: 9999px; font-size: 0.75rem; font-weight: 600;
  background: hsl(var(--secondary)); color: hsl(var(--secondary-foreground));
}
.badge-primary { background: hsl(var(--primary) / 0.1); color: hsl(var(--primary)); }
` + "```" + `
`
}

func designLayouts(stack string) string {
	return `## Layouts & Page Structure

` + "```css" + `
/* Sidebar + Content */
.layout-sidebar { display: grid; grid-template-columns: 280px 1fr; min-height: 100vh; }

/* Centered Page Container */
.container { max-width: 1280px; margin: 0 auto; padding: 0 1rem; }
.container-sm { max-width: 768px; margin: 0 auto; padding: 0 1.5rem; }

/* Bento / Auto-fill Grid */
.bento { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 1rem; }

/* Holy Grail Layout */
.holy-grail {
  display: grid; min-height: 100vh;
  grid-template: "header header" auto "sidebar main" 1fr "footer footer" auto / 280px 1fr;
}
` + "```" + `

Spacing scale:
  --space-1: 0.25rem;  --space-2: 0.5rem;   --space-3: 0.75rem;
  --space-4: 1rem;     --space-6: 1.5rem;   --space-8: 2rem;
  --space-12: 3rem;    --space-16: 4rem;    --space-20: 5rem;

Container max-widths: sm=640px, md=768px, lg=1024px, xl=1280px, 2xl=1440px.

Page template:
` + "```html" + `
<!DOCTYPE html>
<html lang="en" data-theme="dark">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>App Name</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <!-- Font and icon CDN links here -->
  <link rel="stylesheet" href="styles.css">
</head>
<body>
  <nav class="navbar">...</nav>
  <main class="container">...</main>
  <script src="app.js"></script>
</body>
</html>
` + "```" + `
`
}

func designAnimations() string {
	return `## Transitions & Animations

` + "```css" + `
:root {
  --ease-default: cubic-bezier(0.4, 0, 0.2, 1);
  --ease-in: cubic-bezier(0.4, 0, 1, 1);
  --ease-out: cubic-bezier(0, 0, 0.2, 1);
  --duration-fast: 100ms;
  --duration-normal: 200ms;
  --duration-slow: 300ms;
}

/* Fade in from slightly below — for modals, cards */
@keyframes fadeUp {
  from { opacity: 0; transform: translateY(8px); }
  to   { opacity: 1; transform: translateY(0); }
}
.animate-fade-up { animation: fadeUp var(--duration-slow) var(--ease-out) both; }

/* Pulse ring — for loading states */
@keyframes pulseRing {
  0%   { box-shadow: 0 0 0 0 hsl(var(--ring) / 0.4); }
  100% { box-shadow: 0 0 0 8px hsl(var(--ring) / 0); }
}
.pulse { animation: pulseRing 1.4s cubic-bezier(0.66, 0, 0, 1) infinite; }

/* Spin loader */
@keyframes spin { to { transform: rotate(360deg); } }
.spinner {
  width: 20px; height: 20px;
  border: 2px solid hsl(var(--border));
  border-top-color: hsl(var(--primary));
  border-radius: 50%;
  animation: spin 0.6s linear infinite;
}

/* Slide in from right — for drawers/panels */
@keyframes slideInRight {
  from { transform: translateX(100%); opacity: 0; }
  to   { transform: translateX(0); opacity: 1; }
}
.slide-in-right { animation: slideInRight var(--duration-slow) var(--ease-out) both; }
` + "```" + `
`
}

func designDarkMode() string {
	return `## Dark Mode — data-theme attribute pattern

` + "```css" + `
/* Define tokens in :root (default = light), override in [data-theme="dark"] */
:root {
  --background: 210 40% 98%;
  --foreground: 222 47% 11%;
  /* ... all other tokens ... */
}

[data-theme="dark"] {
  --background: 222 47% 11%;
  --foreground: 210 40% 98%;
  /* ... dark overrides ... */
}

body {
  background: hsl(var(--background));
  color: hsl(var(--foreground));
  transition: background-color 200ms, color 200ms;
}
` + "```" + `

Theme toggle JS:
` + "```js" + `
const saved = localStorage.getItem('theme')
  || (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
document.documentElement.setAttribute('data-theme', saved);

function toggleTheme() {
  const next = document.documentElement.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
  document.documentElement.setAttribute('data-theme', next);
  localStorage.setItem('theme', next);
}
` + "```" + `
`
}

// designAssets returns copy-pasteable URLs for placeholder imagery. Every
// pattern here is verified to serve a real file — the point is that no model
// ever has to guess (or invent) an image host. Hand-rolling a chat wallpaper or
// an avatar in CSS when a real asset exists is a downgrade, not a shortcut.
func designAssets() string {
	return `## Images, Avatars & Textures (verified CDN patterns — copy these exactly)

NEVER invent an image URL. NEVER leave <img> pointing at a file you did not create.
NEVER hand-draw an avatar, a wallpaper or a logo when one of these serves the real thing.
Use these hosts directly — they need no API key and no search.

### Photos / thumbnails / hero images
` + "```html" + `
<!-- Deterministic per-seed photo: same seed always returns the same image -->
<img src="https://picsum.photos/seed/coffee-hero/1200/600" alt="…" loading="lazy">
<!-- Square thumbs, e.g. product/grid cards -->
<img src="https://picsum.photos/seed/product-3/400/400" alt="…" loading="lazy">
<!-- Subject-specific photos when the topic matters -->
<img src="https://loremflickr.com/640/480/mountain,sunset" alt="…" loading="lazy">
<!-- Real Unsplash photo: ONLY with a photo id you actually saw in search results -->
<img src="https://images.unsplash.com/photo-1503023345310-bd7c1de61c7d?w=1200&q=80" alt="…">
` + "```" + `
⚠️ source.unsplash.com is DISCONTINUED and returns 503 — never emit it.
Always seed picsum (` + "`/seed/<name>/`" + `) so images stay stable between reloads.

### Avatars (chat, comments, team, contact lists)
` + "```html" + `
<!-- Illustrated avatars — swap the style: avataaars, bottts, notionists, lorelei, personas -->
<img src="https://api.dicebear.com/9.x/avataaars/svg?seed=Maria" alt="Maria" width="40" height="40">
<!-- Initials chips (WhatsApp / Gmail style) -->
<img src="https://api.dicebear.com/9.x/initials/svg?seed=Maria%20Silva&backgroundColor=25D366" alt="">
<!-- Alternative initials service with explicit colors -->
<img src="https://ui-avatars.com/api/?name=Maria+Silva&background=25D366&color=fff&size=128" alt="">
` + "```" + `
Use ONE avatar style per app and vary only the seed, so the cast looks like one product.

### Repeating backgrounds / wallpapers (chat backdrops, hero texture, empty states)
` + "```css" + `
/* Tileable texture over a brand-tinted base — the WhatsApp chat-wallpaper recipe */
.chat-scroll {
  background-color: hsl(var(--chat-bg));
  background-image: url("https://www.transparenttextures.com/patterns/cubes.png");
  background-repeat: repeat;
}
[data-theme="dark"] .chat-scroll { background-blend-mode: overlay; opacity: .96; }
` + "```" + `
transparenttextures.com/patterns/<name>.png tiles seamlessly — try: cubes, az-subtle,
brushed-alum, climpek, gplay, low-contrast-linen, notebook-dark, subtle-white-feathers.
For a pure-CSS fallback use a repeating inline SVG data URI — but prefer a real tile first.

### Flat colour / sizing placeholders (wireframes, fixed-ratio slots)
` + "```html" + `
<img src="https://placehold.co/600x400/png" alt="">
<img src="https://placehold.co/800x450/1f2c34/25D366/png?text=Preview" alt="">
` + "```" + `

` + designLogos() + `

### Rules
- Every <img> needs alt, explicit width/height (or aspect-ratio) to stop layout shift, and loading="lazy" below the fold.
- Add an onerror fallback on user-supplied images: onerror="this.src='https://placehold.co/80x80/png'".
- Pick sizes that match the render box — do not download 1200px for a 40px avatar.
- If the user named a real product, still use these hosts for the *content* photos; only the layout, palette, and copy get cloned.
`
}

// brandLogos are other companies' marks the agent shows as they are: each
// name is an icon in Iconify's "logos" set (full colour), checked to serve an
// SVG from api.iconify.design (TestBrandLogosLoad).
var brandLogos = []struct{ Brand, Name string }{
	{"Google", "google-icon"}, {"Apple", "apple"}, {"Microsoft", "microsoft-icon"},
	{"GitHub", "github-icon"}, {"GitLab", "gitlab-icon"}, {"X", "x"},
	{"Facebook", "facebook"}, {"Instagram", "instagram-icon"}, {"LinkedIn", "linkedin-icon"},
	{"YouTube", "youtube-icon"}, {"TikTok", "tiktok-icon"}, {"Reddit", "reddit-icon"},
	{"Discord", "discord-icon"}, {"Slack", "slack-icon"}, {"WhatsApp", "whatsapp-icon"},
	{"Telegram", "telegram"}, {"Notion", "notion-icon"}, {"Figma", "figma"},
	{"Zoom", "zoom-icon"}, {"Spotify", "spotify-icon"}, {"Dropbox", "dropbox"},
	{"Google Drive", "google-drive"}, {"Shopify", "shopify"}, {"Stripe", "stripe"},
	{"PayPal", "paypal"}, {"Visa", "visa"}, {"Mastercard", "mastercard"},
	{"American Express", "amex"}, {"Apple Pay", "apple-pay"}, {"Google Pay", "google-pay"},
}

// designLogos says where real logos come from: another company's mark from
// Iconify, the product's own from its files. A drawn stand-in (a coloured
// ring for Google's G) reads as fake at once, so it's never the answer.
func designLogos() string {
	names := make([]string, len(brandLogos))
	for i, b := range brandLogos {
		names[i] = b.Brand + " " + b.Name
	}
	return `### Logos & brand marks
Use real logos. Never draw another company's logo, and never stand in for one with a coloured ring, a letter in a circle or an emoji: it reads as fake at once.

**Another company's logo** (Sign in with Google, Apple or GitHub; payment methods; "works with" rows; social links): the real mark, an SVG from Iconify.
` + "```html" + `
<!-- Full colour: https://api.iconify.design/logos/<name>.svg -->
<img src="https://api.iconify.design/logos/google-icon.svg" alt="" width="18" height="18">
<!-- One colour, to match text or sit on a dark button: simple-icons/<name>.svg?color=<hex, # as %23> -->
<img src="https://api.iconify.design/simple-icons/github.svg?color=%23ffffff" alt="GitHub" width="20" height="20">
` + "```" + `
Full-colour names: ` + strings.Join(names, " · ") + `.
Another brand: its name in lowercase, words joined by "-": logos/<name>-icon.svg for the mark alone, logos/<name>.svg for the full logo, simple-icons/<name>.svg in one colour. A wrong name answers 404, and check_page reports the image didn't load: try the other form.
Keep to the brand's own rules: "Sign in with Google" or "Continue with Google" shows the full-colour G on a white button (#131314 in dark mode), and Apple's mark is solid black or white. Give the logo alt="" when the button's words already name the brand.

**The product's own logo**: the file the project has. .spinui/assets.md lists the project's asset files (kind "logo"); otherwise look for logo.svg or logo.png. When the user points at a logo outside the project, copy it in with import_file and use the copy. Draw a mark only for a new product with no logo: a simple inline SVG, with the product's name beside it.

**Interface icons** (menus, actions, the theme switch): from the project's one icon set (aspect='icons'), never hand-drawn SVG paths or emoji.

**In the plan**: mockups show the same logos as the code: the same Iconify URLs, and the product's logo by its path from the project root (src="images/logo.svg"), which the plan page serves. So the plan shows the real marks the page will.
`
}

func designIcons() string {
	return `## Icon Libraries (CDN — no npm required)

**Phosphor Icons** (RECOMMENDED — versatile, multiple weights, 1400+ icons):
` + "```html" + `
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@phosphor-icons/web@2.1.2/src/regular/style.css">
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@phosphor-icons/web@2.1.2/src/bold/style.css">
` + "```" + `
Usage: <i class="ph ph-house" aria-hidden="true"></i>
Bold variant: <i class="ph-bold ph-gear" aria-hidden="true"></i>
Fill variant: Load fill style and use class="ph-fill ph-heart"

**Lucide Icons** (clean, minimal, 1000+ icons — great for SaaS/devtools):
` + "```html" + `
<script src="https://unpkg.com/lucide@latest/dist/umd/lucide.min.js"></script>
` + "```" + `
Usage: <i data-lucide="zap"></i> then call lucide.createIcons() in JS.

⚠️ CRITICAL — Two Lucide delivery methods exist; NEVER mix them:
  METHOD A (JS/SVG — use this): data-lucide attribute + lucide.createIcons()
    <i data-lucide="shopping-bag"></i>  ← correct
  METHOD B (CSS font — lucide-static): uses class="icon icon-shopping-bag"
    DO NOT use lucide-static CSS font unless the project already depends on it.
    If lucide-static IS used, class must be "icon icon-{name}" NOT "icon lucide lucide-{name}".
    The "lucide-*" class prefix is for SVG rendering only — it does NOT work with the CSS font.
  Mixing the two methods causes ALL icons to render invisibly (same color as background).

**Tabler Icons** (2000+ detailed SVG icons):
` + "```html" + `
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@tabler/icons-webfont@latest/tabler-icons.min.css">
` + "```" + `
Usage: <i class="ti ti-home"></i>

Accessibility: Always add aria-hidden="true" on decorative icons.
Touch target sizes: 16px inline, 20px buttons, 24px nav, 32–48px features.

Use one set per project, and take every interface icon from it: never hand-draw an SVG path a set already has, and never use an emoji as an interface icon.
Another company's logo (Google, GitHub, Visa…) isn't in these sets: show the real mark from aspect='assets', never a drawn one.
`
}

func designResponsive() string {
	return `## Responsive Design — Mobile-First

` + "```css" + `
/* Base styles target mobile (≤640px) */

/* Small (≥640px): tablet portrait */
@media (min-width: 640px) { }

/* Medium (≥768px): tablet landscape */
@media (min-width: 768px) { }

/* Large (≥1024px): small laptop */
@media (min-width: 1024px) { }

/* XL (≥1280px): desktop */
@media (min-width: 1280px) { }

/* 2XL (≥1536px): large screen */
@media (min-width: 1536px) { }

/* Fluid typography example */
h1 { font-size: clamp(1.75rem, 4vw, 3.5rem); }

/* Responsive grid that auto-wraps */
.grid-auto { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 1.5rem; }
` + "```" + `

Touch targets: min 44×44px on mobile (use min-height/min-width or padding).
Viewport width for full-bleed: Use 100dvw (dynamic viewport) or fallback to 100vw.
`
}

func designBestPractices() string {
	return `## Accessibility & Modern CSS

**Non-negotiable rules:**
- Color contrast ≥4.5:1 for normal text, ≥3:1 for large text (WCAG AA)
- Every interactive element keyboard-navigable with visible focus ring
- Semantic HTML: <nav>, <main>, <section>, <article>, <header>, <footer>
- aria-label on icon-only buttons
- .sr-only for screen-reader-only text

` + "```css" + `
/* Accessible focus ring (use this everywhere instead of outline: none) */
:focus-visible { outline: 2px solid hsl(var(--ring)); outline-offset: 2px; }

/* Screen reader only */
.sr-only {
  position: absolute; width: 1px; height: 1px;
  padding: 0; margin: -1px; overflow: hidden;
  clip: rect(0,0,0,0); white-space: nowrap; border-width: 0;
}

/* Smooth scrollbar */
::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: transparent; }
::-webkit-scrollbar-thumb { background: hsl(var(--border)); border-radius: 3px; }
::-webkit-scrollbar-thumb:hover { background: hsl(var(--muted-foreground)); }

/* Modern CSS techniques */
/* Fluid type: clamp(min, preferred, max) */
/* CSS Grid: repeat(auto-fill, minmax(280px, 1fr)) */
/* Glassmorphism: backdrop-filter: blur(12px); background: rgba(255,255,255,0.08); */
/* Custom properties for theming — no hard-coded colors in component rules */
` + "```" + `
`
}

// designProfile returns a domain-aware, unique design identity for the given app.
// This is the recommended first call for any new project — it derives specific
// HSL color values and typography from the app's domain, ensuring every project
// looks genuinely different rather than defaulting to the same generic palette.
func designProfile(app string) string {
	return `## Design Profile Generator — Unique Identity Per Project

**How to use**: Read the domain table, match your app to the closest domain(s), then
derive a UNIQUE palette using the exact HSL recipe provided. Never copy it verbatim —
shift the hue ±10–20° or adjust lightness to make it truly yours.

After generating the palette, write it to **.spinui/design.md** so future sessions
maintain design consistency.

---

### Domain → Color Recipe Map

| Domain | Primary HSL | Accent HSL | Background Hue | Mood |
|--------|------------|------------|----------------|------|
| **Finance / Banking** | 215 75% 45% | 155 60% 42% | cool blue-slate | trustworthy, stable, serious |
| **Fintech / Crypto** | 230 85% 58% | 175 80% 50% | deep blue | modern, precise, bold |
| **Health / Medical** | 169 65% 40% | 210 70% 55% | very light teal | clean, clinical, calm |
| **Mental Health / Wellness** | 250 45% 60% | 340 50% 65% | warm lavender | gentle, supportive, soft |
| **Fitness / Sport** | 35 95% 52% | 15 85% 55% | warm neutral | energetic, powerful, active |
| **Food / Recipe** | 16 88% 56% | 42 92% 55% | warm cream | appetizing, cozy, inviting |
| **Coffee / Cafe** | 25 65% 40% | 38 75% 55% | warm parchment | artisan, warm, rich |
| **Music / Audio** | 268 72% 58% | 310 65% 60% | deep cool | expressive, creative, immersive |
| **Video / Media** | 350 75% 52% | 25 90% 58% | near black | bold, cinematic, dynamic |
| **Gaming** | 272 88% 62% | 170 80% 55% | very dark purple | immersive, electric, intense |
| **Education / E-learning** | 225 72% 56% | 48 90% 58% | warm off-white | focused, curious, accessible |
| **Productivity / Tasks** | 245 68% 55% | 205 75% 52% | neutral light | efficient, clear, structured |
| **Project Management** | 195 75% 44% | 245 65% 55% | light slate | organised, collaborative, calm |
| **Analytics / Data** | 198 78% 46% | 245 72% 60% | very light slate | precise, informative, data-rich |
| **Developer Tool / CLI** | 210 20% 18% | 195 80% 55% | near-black slate | technical, focused, minimal |
| **AI / Machine Learning** | 260 65% 58% | 175 70% 52% | very dark | futuristic, intelligent, powerful |
| **Design / Creative Tool** | 286 70% 58% | 42 90% 62% | light lavender | creative, expressive, vibrant |
| **Portfolio / Agency** | 285 65% 55% | 330 70% 60% | off-white | refined, bold, impressive |
| **Photography** | 210 15% 20% | 38 60% 52% | near-black | dramatic, elegant, clean |
| **E-commerce / Shopping** | 335 68% 52% | 48 88% 56% | light warm | conversion, vibrant, trustworthy |
| **Fashion / Luxury** | 340 40% 35% | 38 50% 52% | warm near-white | sophisticated, editorial, premium |
| **Real Estate** | 38 55% 48% | 215 60% 45% | warm neutral | established, premium, reliable |
| **Travel / Adventure** | 185 68% 44% | 32 85% 56% | very light sky | expansive, fresh, exciting |
| **Social / Community** | 200 78% 52% | 330 68% 58% | light blue | connected, friendly, vibrant |
| **Dating / Relationships** | 348 72% 58% | 280 60% 62% | very warm | warm, inviting, romantic |
| **News / Journalism** | 218 40% 30% | 355 75% 52% | cool white | authoritative, serious, clear |
| **Legal / Government** | 222 45% 35% | 180 50% 42% | cool off-white | formal, serious, trustworthy |
| **Science / Research** | 210 60% 45% | 160 65% 42% | cool neutral | precise, analytical, credible |
| **Environment / Nature** | 142 58% 38% | 78 70% 48% | very light green | organic, sustainable, natural |
| **Pet / Animal** | 28 80% 56% | 142 60% 50% | warm cream | friendly, playful, caring |
| **Kids / Education** | 22 90% 58% | 285 75% 65% | very light warm | joyful, safe, encouraging |
| **Events / Ticketing** | 340 72% 52% | 48 90% 58% | off-white | exciting, festive, vibrant |
| **Startups / SaaS** | 238 75% 58% | 178 72% 50% | very light | modern, ambitious, clean |
| **HR / Recruiting** | 210 65% 50% | 155 62% 45% | light blue | professional, human, clear |
| **Inventory / Logistics** | 205 58% 42% | 38 70% 52% | light slate | organised, industrial, reliable |
| **Security / Privacy** | 225 40% 35% | 175 65% 45% | very dark blue | serious, protected, trustworthy |
| **Accessibility Tool** | 250 60% 56% | 38 85% 56% | white | clear, universal, inclusive |

---

### Palette Construction Recipe

Given your domain's primary HSL (H S% L%), generate the full token set:

` + "```css" + `
:root {
  /* Light mode */
  --background: <H> <S*0.15>% 98%;          /* Very desaturated primary hue */
  --foreground: <H> <S*0.5>% 10%;           /* Deep toned foreground */
  --primary: <H> <S>% <L>%;                 /* Your domain primary */
  --primary-foreground: <H> <S*0.1>% 98%;   /* Near-white, hue-tinted */
  --secondary: <H> <S*0.3>% 94%;            /* Light tint of primary */
  --secondary-foreground: <H> <S*0.4>% 25%;
  --muted: <H> <S*0.15>% 95%;
  --muted-foreground: <H> <S*0.2>% 48%;
  --card: 0 0% 100%;
  --card-foreground: <H> <S*0.5>% 10%;
  --border: <H> <S*0.25>% 88%;
  --ring: <H> <S>% <L>%;
  --radius: <see below>;

  /* Accent — use the accent HSL from the table */
  --accent-primary: <accent-H> <accent-S>% <accent-L>%;
}

[data-theme="dark"] {
  --background: <H> <S*0.4>% 6%;            /* Deep hue-tinted dark bg */
  --foreground: <H> <S*0.1>% 94%;
  --primary: <H> <S>% <L+8>%;              /* Slightly lighter in dark */
  --primary-foreground: <H> <S*0.4>% 6%;
  --secondary: <H> <S*0.3>% 14%;
  --secondary-foreground: <H> <S*0.1>% 88%;
  --muted: <H> <S*0.25>% 14%;
  --muted-foreground: <H> <S*0.15>% 60%;
  --card: <H> <S*0.35>% 9%;
  --card-foreground: <H> <S*0.1>% 94%;
  --border: <H> <S*0.3>% 18%;
}
` + "```" + `

**Radius guide**: choose based on mood
- Finance/Legal/Security: 0.25–0.375rem (sharp, serious)
- SaaS/Productivity: 0.5–0.75rem (professional, clean)
- Health/Social/Playful: 0.875–1rem (approachable, friendly)
- Kids/Consumer: 1–1.5rem (very rounded)
- Glassmorphism/Bold: 1rem+ (modern curves)

**Hue shift rule**: If building a second app in the same domain, shift the hue by ±20° to guarantee visual differentiation.

---

### Font Pairing by Domain Mood

| Mood | Heading Font | Body Font | Mono |
|------|-------------|-----------|------|
| Serious/Professional | Lora (serif) or Plus Jakarta Sans | Inter | IBM Plex Mono |
| Modern/SaaS | Plus Jakarta Sans or Sora | DM Sans | JetBrains Mono |
| Warm/Consumer | Nunito | DM Sans | — |
| Technical/Dev | IBM Plex Mono | Inter | IBM Plex Mono |
| Expressive/Creative | Space Grotesk or Outfit | Sora | JetBrains Mono |
| Elegant/Luxury | Lora | Inter | — |
| Playful/Kids | Nunito or Fredoka One | DM Sans | — |
| Editorial | Lora (serif) | Inter | IBM Plex Mono |

---

### Icon Set by Domain Personality

| Domain family | Icon set | CDN |
|--------------|----------|-----|
| Developer / Technical | Phosphor (regular weight) | jsdelivr @phosphor-icons/web |
| Consumer / Friendly | Phosphor (fill weight) | jsdelivr @phosphor-icons/web |
| Business / SaaS | Lucide | unpkg lucide |
| Creative / Bold | Phosphor (bold weight) | jsdelivr @phosphor-icons/web |
| Medical / Clinical | Phosphor (light weight) | jsdelivr @phosphor-icons/web |
| Finance / Legal | Lucide or Tabler | unpkg or tabler CDN |
| Kids / Playful | Phosphor (fill) with emoji supplementals | jsdelivr |

---

### ✅ Required: Write .spinui/design.md

After generating your palette, immediately write this file to lock in the design identity:

` + "```markdown" + `
# Design DNA — [App Name]

## Identity
- **Domain**: [domain category]
- **Style Personality**: [closest style from: saas/editorial/playful/devtool/organic/creative/minimal/bold/glassmorphism/brutalist]
- **Mood**: [2-3 words: e.g. "warm, appetizing, cozy"]
- **Target Audience**: [brief description]

## Palette
- **Primary**: HSL([H] [S]% [L]%) — [name e.g. "Spice Red"]
- **Accent**: HSL([H] [S]% [L]%) — [name]
- **Background (light)**: HSL([H] [S*0.15]% 98%)
- **Background (dark)**: HSL([H] [S*0.4]% 6%)
- **Radius**: [value]rem

## Typography
- **Heading font**: [name] — [weight range]
- **Body font**: [name]
- **Mono font**: [name or "none"]

## Icons
- [Icon set name] — [weight/variant]

## UI Patterns Used
- [ ] [component list as you build]
` + "```" + `

This file will be automatically injected into your context in future sessions so the design stays 100% consistent.
`
}

// designPatterns returns copy-paste-ready HTML+CSS templates for common page types.
// This is the highest-leverage design tool call for output quality.
func designPatterns() string {
	return `## Page Pattern Library — Production-Ready Templates

Call these as starting points and adapt to the specific app. All use CSS custom properties
and assume you've already defined :root tokens from a style kit.

---

### 1. SaaS Landing Page — Hero + Features + CTA

` + "```html" + `
<!-- Hero Section -->
<section class="hero">
  <div class="container">
    <div class="hero-badge">
      <span class="badge badge-primary">New</span>
      <span>Version 2.0 just shipped</span>
      <a href="#" class="hero-badge-link">Read the changelog →</a>
    </div>
    <h1 class="hero-headline">Build <em>faster</em>, ship <em>smarter</em></h1>
    <p class="hero-sub">The AI-powered platform that turns your ideas into production-ready apps in minutes, not months.</p>
    <div class="hero-actions">
      <a href="#" class="btn btn-primary btn-lg">Get started free</a>
      <a href="#" class="btn btn-secondary btn-lg">Watch demo →</a>
    </div>
    <p class="hero-social-proof">Trusted by <strong>12,000+</strong> developers · No credit card required</p>
  </div>
</section>

<!-- Features Grid -->
<section class="features">
  <div class="container">
    <div class="section-header">
      <h2>Everything you need, nothing you don't</h2>
      <p>A complete toolkit for the modern developer workflow.</p>
    </div>
    <div class="features-grid">
      <div class="feature-card">
        <div class="feature-icon"><i class="ph ph-lightning" aria-hidden="true"></i></div>
        <h3>Blazing Fast</h3>
        <p>Ship in minutes with our pre-built components and intelligent scaffolding.</p>
      </div>
      <div class="feature-card">
        <div class="feature-icon"><i class="ph ph-shield-check" aria-hidden="true"></i></div>
        <h3>Secure by Default</h3>
        <p>SOC 2 compliant with end-to-end encryption. Your data stays yours.</p>
      </div>
      <div class="feature-card">
        <div class="feature-icon"><i class="ph ph-chart-line-up" aria-hidden="true"></i></div>
        <h3>Scale Effortlessly</h3>
        <p>Auto-scales from 1 user to 1 million. Zero config, zero headaches.</p>
      </div>
    </div>
  </div>
</section>
` + "```" + `

` + "```css" + `
/* Hero */
.hero {
  padding: clamp(5rem, 12vw, 10rem) 0 clamp(4rem, 8vw, 7rem);
  text-align: center;
  background: radial-gradient(ellipse 80% 60% at 50% 0%, hsl(var(--primary) / 0.08), transparent);
}
.hero-badge {
  display: inline-flex; align-items: center; gap: 0.5rem;
  background: hsl(var(--secondary)); border: 1px solid hsl(var(--border));
  border-radius: 9999px; padding: 0.25rem 0.875rem; font-size: 0.875rem;
  margin-bottom: 1.5rem;
}
.hero-badge-link { color: hsl(var(--primary)); font-weight: 500; }
.hero-headline {
  font-size: clamp(2.5rem, 6vw, 5rem); font-weight: 800;
  letter-spacing: -0.04em; line-height: 1.05; margin-bottom: 1.25rem;
}
.hero-headline em { font-style: normal; color: hsl(var(--primary)); }
.hero-sub {
  font-size: clamp(1rem, 2vw, 1.25rem); color: hsl(var(--muted-foreground));
  max-width: 42ch; margin: 0 auto 2rem; line-height: 1.6;
}
.hero-actions { display: flex; gap: 0.75rem; justify-content: center; flex-wrap: wrap; margin-bottom: 1rem; }
.btn-lg { padding: 0.75rem 1.75rem; font-size: 1rem; }
.hero-social-proof { font-size: 0.875rem; color: hsl(var(--muted-foreground)); }

/* Features */
.features { padding: clamp(4rem, 8vw, 7rem) 0; }
.section-header { text-align: center; margin-bottom: 3rem; }
.section-header h2 { font-size: clamp(1.75rem, 4vw, 2.5rem); font-weight: 700; letter-spacing: -0.03em; margin-bottom: 0.75rem; }
.section-header p { color: hsl(var(--muted-foreground)); font-size: 1.0625rem; max-width: 46ch; margin: 0 auto; }
.features-grid {
  display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 1.5rem;
}
.feature-card {
  background: hsl(var(--card)); border: 1px solid hsl(var(--border));
  border-radius: var(--radius); padding: 1.75rem; transition: box-shadow 200ms, transform 200ms;
}
.feature-card:hover { transform: translateY(-3px); box-shadow: 0 12px 32px hsl(var(--border) / 0.7); }
.feature-icon {
  width: 2.5rem; height: 2.5rem; border-radius: calc(var(--radius) - 2px);
  background: hsl(var(--primary) / 0.1); color: hsl(var(--primary));
  display: flex; align-items: center; justify-content: center;
  font-size: 1.25rem; margin-bottom: 1rem;
}
.feature-card h3 { font-size: 1rem; font-weight: 600; margin-bottom: 0.5rem; }
.feature-card p { font-size: 0.9375rem; color: hsl(var(--muted-foreground)); line-height: 1.6; }
` + "```" + `

---

### 2. Admin Dashboard — Sidebar + Stats + Table

` + "```html" + `
<div class="app-shell">
  <!-- Sidebar -->
  <aside class="sidebar" id="sidebar">
    <div class="sidebar-brand">
      <span class="sidebar-logo"><i class="ph ph-squares-four" aria-hidden="true"></i></span>
      <span class="sidebar-name">Acme Admin</span>
    </div>
    <nav class="sidebar-nav" aria-label="Main navigation">
      <a href="#" class="sidebar-link active"><i class="ph ph-chart-pie" aria-hidden="true"></i> Dashboard</a>
      <a href="#" class="sidebar-link"><i class="ph ph-users" aria-hidden="true"></i> Users</a>
      <a href="#" class="sidebar-link"><i class="ph ph-package" aria-hidden="true"></i> Products</a>
      <a href="#" class="sidebar-link"><i class="ph ph-receipt" aria-hidden="true"></i> Orders</a>
    </nav>
  </aside>

  <!-- Main content -->
  <div class="main-content">
    <header class="topbar">
      <h1 class="topbar-title">Dashboard</h1>
      <div class="topbar-actions">
        <button class="btn btn-primary btn-sm">New Report</button>
        <button class="avatar-btn" aria-label="User menu">
          <img src="https://api.dicebear.com/10.x/avataaars/svg?seed=admin" alt="User" width="32" height="32" />
        </button>
      </div>
    </header>

    <!-- Stats row -->
    <div class="stats-row">
      <div class="stat-card">
        <span class="stat-label">Total Revenue</span>
        <span class="stat-value">$48,295</span>
        <span class="stat-change positive">+12.5% vs last month</span>
      </div>
      <div class="stat-card">
        <span class="stat-label">Active Users</span>
        <span class="stat-value">3,842</span>
        <span class="stat-change positive">+8.1%</span>
      </div>
      <div class="stat-card">
        <span class="stat-label">New Orders</span>
        <span class="stat-value">142</span>
        <span class="stat-change negative">-3.2%</span>
      </div>
      <div class="stat-card">
        <span class="stat-label">Churn Rate</span>
        <span class="stat-value">2.4%</span>
        <span class="stat-change positive">-0.5%</span>
      </div>
    </div>

    <!-- Data table -->
    <div class="table-card">
      <div class="table-header">
        <h2>Recent Orders</h2>
        <input class="input input-sm" type="search" placeholder="Search orders..." />
      </div>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Order</th><th>Customer</th><th>Amount</th><th>Status</th><th></th></tr></thead>
          <tbody>
            <tr>
              <td>#1042</td>
              <td><div class="user-cell"><img src="https://api.dicebear.com/10.x/avataaars/svg?seed=alice" width="28" height="28" alt="" /><span>Alice</span></div></td>
              <td>$299.00</td>
              <td><span class="badge badge-success">Paid</span></td>
              <td><button class="btn btn-ghost btn-xs">View</button></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</div>
` + "```" + `

` + "```css" + `
/* App shell */
.app-shell { display: grid; grid-template-columns: 240px 1fr; min-height: 100vh; }

/* Sidebar */
.sidebar {
  background: hsl(var(--card)); border-right: 1px solid hsl(var(--border));
  display: flex; flex-direction: column; padding: 1.25rem 0; position: sticky; top: 0; height: 100vh;
}
.sidebar-brand {
  display: flex; align-items: center; gap: 0.625rem; padding: 0 1.25rem 1.25rem;
  font-weight: 700; font-size: 1rem; border-bottom: 1px solid hsl(var(--border));
}
.sidebar-logo { font-size: 1.25rem; color: hsl(var(--primary)); }
.sidebar-nav { display: flex; flex-direction: column; gap: 0.125rem; padding: 1rem 0.75rem; }
.sidebar-link {
  display: flex; align-items: center; gap: 0.625rem; padding: 0.5rem 0.75rem;
  border-radius: calc(var(--radius) - 2px); font-size: 0.875rem; color: hsl(var(--muted-foreground));
  transition: background 150ms, color 150ms; text-decoration: none;
}
.sidebar-link:hover, .sidebar-link.active {
  background: hsl(var(--accent)); color: hsl(var(--foreground));
}
.sidebar-link.active { color: hsl(var(--primary)); font-weight: 500; }

/* Main content */
.main-content { display: flex; flex-direction: column; }
.topbar {
  display: flex; align-items: center; justify-content: space-between;
  padding: 1rem 1.5rem; border-bottom: 1px solid hsl(var(--border));
  position: sticky; top: 0; background: hsl(var(--background)); z-index: 10;
}
.topbar-title { font-size: 1.125rem; font-weight: 600; }
.topbar-actions { display: flex; align-items: center; gap: 0.75rem; }
.avatar-btn { border: none; background: none; cursor: pointer; border-radius: 9999px; padding: 0; }
.avatar-btn img { border-radius: 9999px; display: block; }
.btn-sm { padding: 0.375rem 0.875rem; font-size: 0.8125rem; }
.btn-xs { padding: 0.25rem 0.625rem; font-size: 0.75rem; }

/* Stats */
.stats-row { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 1rem; padding: 1.5rem; }
.stat-card {
  background: hsl(var(--card)); border: 1px solid hsl(var(--border));
  border-radius: var(--radius); padding: 1.25rem; display: flex; flex-direction: column; gap: 0.25rem;
}
.stat-label { font-size: 0.8125rem; color: hsl(var(--muted-foreground)); font-weight: 500; text-transform: uppercase; letter-spacing: 0.05em; }
.stat-value { font-size: 1.75rem; font-weight: 700; letter-spacing: -0.03em; }
.stat-change { font-size: 0.8125rem; font-weight: 500; }
.stat-change.positive { color: hsl(142 70% 40%); }
.stat-change.negative { color: hsl(0 70% 50%); }

/* Table */
.table-card { margin: 0 1.5rem 1.5rem; background: hsl(var(--card)); border: 1px solid hsl(var(--border)); border-radius: var(--radius); }
.table-header { display: flex; align-items: center; justify-content: space-between; padding: 1rem 1.25rem; border-bottom: 1px solid hsl(var(--border)); }
.table-header h2 { font-size: 0.9375rem; font-weight: 600; }
.input-sm { padding: 0.375rem 0.75rem; font-size: 0.8125rem; max-width: 220px; }
.table-wrap { overflow-x: auto; }
.data-table { width: 100%; border-collapse: collapse; font-size: 0.875rem; }
.data-table th { padding: 0.75rem 1.25rem; text-align: left; font-size: 0.75rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.05em; color: hsl(var(--muted-foreground)); border-bottom: 1px solid hsl(var(--border)); }
.data-table td { padding: 0.875rem 1.25rem; border-bottom: 1px solid hsl(var(--border) / 0.5); }
.data-table tr:last-child td { border-bottom: none; }
.data-table tr:hover td { background: hsl(var(--accent)); }
.user-cell { display: flex; align-items: center; gap: 0.5rem; }
.user-cell img { border-radius: 9999px; }
.badge-success { background: hsl(142 70% 40% / 0.12); color: hsl(142 70% 35%); }
[data-theme="dark"] .badge-success { background: hsl(142 60% 30% / 0.2); color: hsl(142 60% 55%); }

@media (max-width: 768px) {
  .app-shell { grid-template-columns: 1fr; }
  .sidebar { display: none; }
}
` + "```" + `

---

### 3. Settings / Profile Page

` + "```html" + `
<main class="container container-md" style="padding: 2rem 1rem;">
  <div class="settings-layout">
    <!-- Left nav -->
    <nav class="settings-nav" aria-label="Settings sections">
      <a href="#" class="settings-nav-link active">Profile</a>
      <a href="#" class="settings-nav-link">Account</a>
      <a href="#" class="settings-nav-link">Notifications</a>
      <a href="#" class="settings-nav-link">Billing</a>
      <a href="#" class="settings-nav-link">Security</a>
    </nav>

    <!-- Content pane -->
    <div class="settings-pane">
      <h1 class="settings-page-title">Profile Settings</h1>

      <!-- Avatar section -->
      <div class="settings-section">
        <h2 class="settings-section-title">Avatar</h2>
        <div class="avatar-row">
          <img class="avatar-lg" src="https://api.dicebear.com/10.x/avataaars/svg?seed=user" alt="Profile photo" width="72" height="72" />
          <div>
            <button class="btn btn-secondary">Change photo</button>
            <p class="field-hint">JPG, PNG or GIF · Max 2 MB</p>
          </div>
        </div>
      </div>

      <!-- Form section -->
      <div class="settings-section">
        <h2 class="settings-section-title">Personal info</h2>
        <form class="settings-form">
          <div class="form-row">
            <div class="form-group">
              <label class="form-label" for="firstName">First name</label>
              <input class="input" id="firstName" type="text" value="Jane" />
            </div>
            <div class="form-group">
              <label class="form-label" for="lastName">Last name</label>
              <input class="input" id="lastName" type="text" value="Doe" />
            </div>
          </div>
          <div class="form-group">
            <label class="form-label" for="email">Email address</label>
            <input class="input" id="email" type="email" value="jane@example.com" />
            <span class="field-hint">Used for notifications and account recovery.</span>
          </div>
          <div class="form-group">
            <label class="form-label" for="bio">Bio <span class="field-optional">(optional)</span></label>
            <textarea class="input textarea" id="bio" rows="3" placeholder="Tell us a bit about yourself..."></textarea>
          </div>
          <div class="form-actions">
            <button class="btn btn-secondary" type="button">Discard</button>
            <button class="btn btn-primary" type="submit">Save changes</button>
          </div>
        </form>
      </div>

      <!-- Danger zone -->
      <div class="settings-section danger-zone">
        <h2 class="settings-section-title danger-title">Danger zone</h2>
        <div class="danger-row">
          <div>
            <strong>Delete account</strong>
            <p>Permanently delete your account and all data. This cannot be undone.</p>
          </div>
          <button class="btn btn-danger">Delete account</button>
        </div>
      </div>
    </div>
  </div>
</main>
` + "```" + `

` + "```css" + `
.container-md { max-width: 900px; margin: 0 auto; }

/* Settings layout */
.settings-layout { display: grid; grid-template-columns: 180px 1fr; gap: 2rem; }
.settings-nav { display: flex; flex-direction: column; gap: 0.125rem; }
.settings-nav-link {
  padding: 0.5rem 0.75rem; border-radius: calc(var(--radius) - 2px);
  font-size: 0.875rem; color: hsl(var(--muted-foreground)); transition: all 150ms;
  text-decoration: none;
}
.settings-nav-link:hover { background: hsl(var(--accent)); color: hsl(var(--foreground)); }
.settings-nav-link.active { background: hsl(var(--accent)); color: hsl(var(--primary)); font-weight: 500; }

.settings-page-title { font-size: 1.5rem; font-weight: 700; letter-spacing: -0.025em; margin-bottom: 1.5rem; }
.settings-section { background: hsl(var(--card)); border: 1px solid hsl(var(--border)); border-radius: var(--radius); padding: 1.5rem; margin-bottom: 1.25rem; }
.settings-section-title { font-size: 0.875rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.06em; color: hsl(var(--muted-foreground)); margin-bottom: 1.25rem; }

/* Avatar row */
.avatar-row { display: flex; align-items: center; gap: 1.25rem; }
.avatar-lg { border-radius: 9999px; border: 3px solid hsl(var(--border)); }

/* Form */
.settings-form { display: flex; flex-direction: column; gap: 1.125rem; }
.form-row { display: grid; grid-template-columns: 1fr 1fr; gap: 1rem; }
.form-group { display: flex; flex-direction: column; gap: 0.375rem; }
.form-label { font-size: 0.875rem; font-weight: 500; }
.field-optional { color: hsl(var(--muted-foreground)); font-weight: 400; }
.field-hint { font-size: 0.8125rem; color: hsl(var(--muted-foreground)); margin-top: 0.25rem; }
.textarea { resize: vertical; min-height: 80px; }
.form-actions { display: flex; justify-content: flex-end; gap: 0.625rem; padding-top: 0.5rem; }

/* Danger zone */
.danger-zone { border-color: hsl(0 70% 50% / 0.3); }
.danger-title { color: hsl(0 70% 50%); }
.danger-row { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
.danger-row p { font-size: 0.875rem; color: hsl(var(--muted-foreground)); margin-top: 0.25rem; }
.btn-danger { background: hsl(0 70% 50%); color: white; border-color: transparent; white-space: nowrap; }
.btn-danger:hover { background: hsl(0 70% 45%); }

@media (max-width: 640px) {
  .settings-layout { grid-template-columns: 1fr; }
  .settings-nav { flex-direction: row; flex-wrap: wrap; }
  .form-row { grid-template-columns: 1fr; }
}
` + "```" + `

---

### 4. Auth Page — Sign In / Sign Up

` + "```html" + `
<div class="auth-shell">
  <div class="auth-card">
    <div class="auth-brand">
      <span class="auth-logo"><i class="ph ph-squares-four" aria-hidden="true"></i></span>
      <span class="auth-brand-name">Acme</span>
    </div>
    <h1 class="auth-title">Welcome back</h1>
    <p class="auth-sub">Sign in to your account to continue</p>

    <!-- Social buttons -->
    <div class="auth-social">
      <button class="btn btn-social" type="button">
        <img src="https://www.google.com/favicon.ico" width="16" height="16" alt="" />
        Continue with Google
      </button>
    </div>

    <div class="auth-divider"><span>or</span></div>

    <form class="auth-form" novalidate>
      <div class="form-group">
        <label class="form-label" for="authEmail">Email</label>
        <input class="input" id="authEmail" type="email" placeholder="you@example.com" autocomplete="email" required />
      </div>
      <div class="form-group">
        <label class="form-label" for="authPassword">
          Password
          <a href="#" class="forgot-link">Forgot?</a>
        </label>
        <input class="input" id="authPassword" type="password" placeholder="••••••••" autocomplete="current-password" required />
      </div>
      <button class="btn btn-primary btn-block" type="submit">Sign in</button>
    </form>
    <p class="auth-footer">Don't have an account? <a href="#" class="auth-link">Sign up free</a></p>
  </div>
</div>
` + "```" + `

` + "```css" + `
.auth-shell {
  min-height: 100vh; display: flex; align-items: center; justify-content: center;
  padding: 1rem; background: hsl(var(--background));
}
.auth-card {
  width: 100%; max-width: 400px; background: hsl(var(--card));
  border: 1px solid hsl(var(--border)); border-radius: var(--radius);
  padding: 2rem; box-shadow: 0 4px 24px rgba(0,0,0,0.07);
}
.auth-brand { display: flex; align-items: center; gap: 0.5rem; margin-bottom: 1.5rem; font-weight: 700; font-size: 1.125rem; }
.auth-logo { font-size: 1.5rem; color: hsl(var(--primary)); }
.auth-title { font-size: 1.5rem; font-weight: 700; letter-spacing: -0.025em; margin-bottom: 0.375rem; }
.auth-sub { font-size: 0.9375rem; color: hsl(var(--muted-foreground)); margin-bottom: 1.5rem; }
.auth-social { margin-bottom: 1rem; }
.btn-social {
  width: 100%; display: flex; align-items: center; justify-content: center; gap: 0.625rem;
  background: hsl(var(--secondary)); border: 1px solid hsl(var(--border));
  color: hsl(var(--foreground)); padding: 0.625rem 1rem; border-radius: var(--radius);
  font-size: 0.9375rem; font-weight: 500; cursor: pointer; transition: background 150ms;
}
.btn-social:hover { background: hsl(var(--accent)); }
.auth-divider {
  display: flex; align-items: center; gap: 0.75rem;
  font-size: 0.8125rem; color: hsl(var(--muted-foreground)); margin: 1rem 0;
}
.auth-divider::before, .auth-divider::after { content: ""; flex: 1; height: 1px; background: hsl(var(--border)); }
.auth-form { display: flex; flex-direction: column; gap: 1rem; }
.form-label { display: flex; justify-content: space-between; }
.forgot-link { font-size: 0.8125rem; color: hsl(var(--primary)); font-weight: 400; }
.btn-block { width: 100%; margin-top: 0.5rem; }
.auth-footer { text-align: center; font-size: 0.875rem; color: hsl(var(--muted-foreground)); margin-top: 1.25rem; }
.auth-link { color: hsl(var(--primary)); font-weight: 500; }
` + "```" + `

---

### 5. Pricing Page

` + "```html" + `
<section class="pricing">
  <div class="container">
    <div class="section-header">
      <h2>Simple, transparent pricing</h2>
      <p>Start free, upgrade when you're ready.</p>
    </div>
    <div class="pricing-grid">
      <div class="pricing-card">
        <div class="pricing-tier">Starter</div>
        <div class="pricing-price"><span class="pricing-amount">$0</span><span class="pricing-period">/month</span></div>
        <p class="pricing-desc">Perfect for side projects and personal use.</p>
        <ul class="pricing-features">
          <li><i class="ph ph-check" aria-hidden="true"></i> 3 projects</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> 5 GB storage</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> Community support</li>
        </ul>
        <a href="#" class="btn btn-outline btn-block">Get started</a>
      </div>
      <div class="pricing-card pricing-featured">
        <div class="pricing-badge">Most popular</div>
        <div class="pricing-tier">Pro</div>
        <div class="pricing-price"><span class="pricing-amount">$19</span><span class="pricing-period">/month</span></div>
        <p class="pricing-desc">For teams shipping real products.</p>
        <ul class="pricing-features">
          <li><i class="ph ph-check" aria-hidden="true"></i> Unlimited projects</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> 50 GB storage</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> Priority support</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> Analytics</li>
        </ul>
        <a href="#" class="btn btn-primary btn-block">Start 14-day trial</a>
      </div>
      <div class="pricing-card">
        <div class="pricing-tier">Enterprise</div>
        <div class="pricing-price"><span class="pricing-amount">Custom</span></div>
        <p class="pricing-desc">For large teams with advanced security needs.</p>
        <ul class="pricing-features">
          <li><i class="ph ph-check" aria-hidden="true"></i> Everything in Pro</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> SSO / SAML</li>
          <li><i class="ph ph-check" aria-hidden="true"></i> SLA & dedicated CSM</li>
        </ul>
        <a href="#" class="btn btn-outline btn-block">Contact sales</a>
      </div>
    </div>
  </div>
</section>
` + "```" + `

` + "```css" + `
.pricing { padding: clamp(4rem, 8vw, 7rem) 0; }
.pricing-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 1.25rem; align-items: start; }
.pricing-card {
  background: hsl(var(--card)); border: 1px solid hsl(var(--border)); border-radius: var(--radius); padding: 1.75rem;
  display: flex; flex-direction: column; gap: 0.75rem; position: relative;
}
.pricing-featured { border-color: hsl(var(--primary)); box-shadow: 0 0 0 1px hsl(var(--primary) / 0.3), 0 8px 32px hsl(var(--primary) / 0.12); }
.pricing-badge {
  position: absolute; top: -0.875rem; left: 50%; transform: translateX(-50%);
  background: hsl(var(--primary)); color: hsl(var(--primary-foreground));
  font-size: 0.75rem; font-weight: 600; padding: 0.25rem 0.875rem; border-radius: 9999px;
  white-space: nowrap;
}
.pricing-tier { font-size: 0.875rem; font-weight: 600; text-transform: uppercase; letter-spacing: 0.06em; color: hsl(var(--muted-foreground)); }
.pricing-price { display: flex; align-items: baseline; gap: 0.25rem; }
.pricing-amount { font-size: 2.25rem; font-weight: 800; letter-spacing: -0.04em; }
.pricing-period { font-size: 0.9375rem; color: hsl(var(--muted-foreground)); }
.pricing-desc { font-size: 0.9375rem; color: hsl(var(--muted-foreground)); }
.pricing-features { list-style: none; display: flex; flex-direction: column; gap: 0.5rem; flex: 1; }
.pricing-features li { display: flex; align-items: center; gap: 0.5rem; font-size: 0.9375rem; }
.pricing-features i { color: hsl(142 70% 40%); flex-shrink: 0; }
` + "```" + `

---

### 6. Empty State & Loading Skeleton

` + "```html" + `
<!-- Empty state -->
<div class="empty-state">
  <div class="empty-icon"><i class="ph ph-folder-open" aria-hidden="true"></i></div>
  <h3>No projects yet</h3>
  <p>Create your first project to get started.</p>
  <button class="btn btn-primary">New project</button>
</div>

<!-- Loading skeleton (CSS-animated) -->
<div class="skeleton-list">
  <div class="skeleton-row">
    <div class="skeleton skeleton-avatar"></div>
    <div class="skeleton-lines">
      <div class="skeleton skeleton-line w-60"></div>
      <div class="skeleton skeleton-line w-40"></div>
    </div>
  </div>
</div>
` + "```" + `

` + "```css" + `
/* Empty state */
.empty-state {
  display: flex; flex-direction: column; align-items: center;
  justify-content: center; text-align: center; padding: 4rem 2rem;
  color: hsl(var(--muted-foreground));
}
.empty-icon { font-size: 3rem; margin-bottom: 1rem; opacity: 0.5; }
.empty-state h3 { font-size: 1.125rem; font-weight: 600; color: hsl(var(--foreground)); margin-bottom: 0.5rem; }
.empty-state p { font-size: 0.9375rem; margin-bottom: 1.5rem; max-width: 30ch; }

/* Skeleton loader */
@keyframes shimmer {
  0%   { background-position: -400px 0; }
  100% { background-position: 400px 0; }
}
.skeleton {
  background: linear-gradient(90deg, hsl(var(--muted)) 25%, hsl(var(--accent)) 50%, hsl(var(--muted)) 75%);
  background-size: 800px 100%;
  animation: shimmer 1.4s infinite;
  border-radius: calc(var(--radius) / 2);
}
.skeleton-avatar { width: 40px; height: 40px; border-radius: 9999px; flex-shrink: 0; }
.skeleton-line { height: 12px; border-radius: 6px; }
.skeleton-row { display: flex; align-items: center; gap: 0.875rem; padding: 0.75rem 0; }
.skeleton-lines { flex: 1; display: flex; flex-direction: column; gap: 0.5rem; }
.w-60 { width: 60%; }
.w-40 { width: 40%; }
` + "```" + `
`
}

func fullDesignSystem(stack string) string {
	var b strings.Builder
	b.WriteString("# Full Design System — Professional-Grade Web UI\n\n")
	b.WriteString("> Select a visual personality that genuinely fits the app. Don't default to generic neutral/monochrome unless it's intentional (minimal style). Every app should have a distinct, purposeful aesthetic.\n\n")
	b.WriteString("> TIP: For a quick curated kit, call design_tool with style= one of: saas, editorial, playful, devtool, organic, creative, minimal, bold, glassmorphism, brutalist\n\n")
	b.WriteString(designTypography())
	b.WriteString("\n---\n\n")
	b.WriteString(designColors())
	b.WriteString("\n---\n\n")
	b.WriteString(designComponents())
	b.WriteString("\n---\n\n")
	b.WriteString(designLayouts(stack))
	b.WriteString("\n---\n\n")
	b.WriteString(designAnimations())
	b.WriteString("\n---\n\n")
	b.WriteString(designDarkMode())
	b.WriteString("\n---\n\n")
	b.WriteString(designIcons())
	b.WriteString("\n---\n\n")
	b.WriteString(designResponsive())
	b.WriteString("\n---\n\n")
	b.WriteString(designBestPractices())
	if stack == "react" || stack == "nextjs" || stack == "vue" || stack == "node" {
		b.WriteString("\n---\n\nNOTE: Tailwind CSS is available if the user explicitly requests it (install as dev dependency). The system above uses native CSS custom properties and works without Tailwind.\n")
	}
	return b.String()
}
