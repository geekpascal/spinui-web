package brain

import (
	"fmt"
	"strings"
)

// Template returns the gold-standard markdown blueprint for one brain doc,
// or all templates concatenated when key is "all".
func Template(key string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(key), "all") {
		var b strings.Builder
		for i, s := range docSpecs {
			if i > 0 {
				b.WriteString("\n---\n\n")
			}
			t, _ := Template(s.Key)
			b.WriteString(t)
		}
		return b.String(), nil
	}
	norm, ok := NormalizeKey(key)
	if !ok {
		return "", fmt.Errorf("unknown project brain doc %q (valid: %s, all)", key, strings.Join(ValidKeys(), ", "))
	}
	return templates[norm], nil
}

// ScaffoldGuide returns a tailored, actionable checklist for bootstrapping
// .spinui/ for a project, highlighting what already exists and what to draft.
func ScaffoldGuide(projectAbs, app, kind string) string {
	docs := LoadAll(projectAbs)
	byKey := map[string]Doc{}
	for _, d := range docs {
		byKey[d.Spec.Key] = d
	}

	if strings.TrimSpace(kind) == "" {
		kind = "web-ui"
	}
	var order []string
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "api", "backend", "cli", "library":
		order = []string{"context", "research", "arch", "practices", "deliverables", "notes"}
	default:
		order = []string{"context", "research", "design", "assets", "arch", "practices", "deliverables", "notes"}
	}

	var b strings.Builder
	b.WriteString("# Project Brain Scaffold")
	if strings.TrimSpace(app) != "" {
		b.WriteString(" — " + strings.TrimSpace(app))
	}
	b.WriteString("\n\n")
	b.WriteString("Draft each missing document with `project_brain(action=\"write\", doc=\"<key>\", content=\"...\")` before writing production code. Use `project_brain(action=\"template\", doc=\"<key>\")` for exact section structure.\n\n")

	for i, k := range order {
		d := byKey[k]
		mark := "[ ]"
		state := "draft this"
		if d.Exists {
			mark = "[x]"
			state = fmt.Sprintf("exists (%d lines)", d.Lines)
		}
		fmt.Fprintf(&b, "%d. %s **`.spinui/%s`** (`%s`) — %s *(%s)*\n", i+1, mark, d.Spec.Filename, d.Spec.Key, d.Spec.Summary, state)
	}

	b.WriteString("\nRecommended UI build rhythm:\n")
	b.WriteString("1. Check `## Skills` first and load matching installed skills with `use_skill`.\n")
	b.WriteString("2. Research references (`design_tool(aspect=\"references\")` then `look_at_site` on 1–2, `web_search`/`fetch_url`) + call `design_tool(aspect=\"profile\" / \"tokens\" / \"assets\" / \"icons\")`.\n")
	b.WriteString("3. Lock `.spinui/context.md`, `.spinui/research.md`, `.spinui/design.md`, `.spinui/assets.md`, `.spinui/arch.md`, `.spinui/practices.md`, and `.spinui/deliverables.md`.\n")
	b.WriteString("4. Build cleanly, verify with `check_page` / tests, and check off `.spinui/deliverables.md`.\n")
	return b.String()
}

var templates = map[string]string{
	"context": `# Project Context — [Project Name]

## Vision & Problem
- **What we're building**: [1-2 crisp sentences]
- **Target users**: [Who uses this and in what context]
- **Core value proposition**: [Why this feels genuinely better than generic tools]

## Scope & Constraints
- **In scope (v1)**: [Primary user journeys]
- **Out of scope / non-goals**: [What we deliberately avoid for now]
- **Technical constraints**: [Browser/device targets, offline/static vs server, performance budgets]

## Domain Glossary & Content Tone
- **Voice & copy tone**: [e.g. concise, confident, warm, technical — never lorem ipsum]
- **Key terms**: [Domain entities and exact labels used across the UI]
`,

	"research": `# Research & References — [Project Name]

## Visual & Product Benchmarks
- **Reference products / inspiration**: [Real apps, design systems, or URLs researched]
- **What works well**: [Concrete layout proportions, navigation patterns, density, micro-interactions]
- **What to avoid**: [Anti-patterns or clutter seen in weaker implementations]

## Brand / Domain Facts
- **Verified palette & typography clues**: [Hex/HSL values, fonts, surface styles from research]
- **Real feature set & terminology**: [Verified nav items, workflows, section names]

## Technical & Library Research
- **Verified APIs / CDN links / packages**: [Exact URLs, versions, quirks discovered via web_search/fetch_url]
- **Open questions / assumptions**: [Anything still to confirm with the user]
`,

	"design": `# Design & UI DNA — [Project Name]

## Aesthetic Direction
- **Domain & personality**: [e.g. Editorial Finance, Precision Devtool, Warm Consumer]
- **Mood**: [3 specific adjectives]
- **Signature visual detail**: [What makes this UI instantly memorable and cohesive]

## Color Tokens (HSL + OKLCH)
### Light Mode (` + "`:root`" + `)
- ` + "`--background`" + `: [H S% L%] — [hue-tinted canvas, not sterile pure white unless minimal]
- ` + "`--card`" + `: [H S% L%]
- ` + "`--foreground`" + `: [H S% L%] (WCAG AA >= 4.5:1)
- ` + "`--muted-foreground`" + `: [H S% L%]
- ` + "`--primary`" + `: [H S% L%] ([color name]) · ` + "`--primary-foreground`" + `: [H S% L%]
- ` + "`--accent`" + `: [H S% L%] · ` + "`--border`" + `: [H S% L%]
- Status: ` + "`--success`" + `, ` + "`--warning`" + `, ` + "`--destructive`" + `

### Dark Mode (` + "`[data-theme=\"dark\"]`" + `)
- ` + "`--background`" + `: [H S% L%] · ` + "`--card`" + `: [H S% L%]
- ` + "`--foreground`" + `: [H S% L%] · ` + "`--primary`" + `: [H S% L%] · ` + "`--border`" + `: [H S% L%]

## Typography
- **Display / Headings**: [Font name, weights, tight tracking e.g. -0.03em]
- **Body**: [Font name, line-height 1.55-1.65]
- **Mono**: [Font name or "none"]
- **Google Fonts ` + "`<link>`" + `**: [Exact verified URL]

## Layout, Spacing, Radius & Motion
- **Grid & container widths**: [Max widths, sidebar/topbar proportions, breakpoints at 640/768/1024/1280px]
- **Radius & shadows**: [Exact ` + "`--radius`" + ` and hue-tinted elevation tokens]
- **Motion**: [Durations, easing, wrapped in ` + "`prefers-reduced-motion`" + `]

## Key Component Patterns
- [Buttons, cards, forms, nav, modals, empty/loading/error states]
`,

	"assets": `# Asset DNA — [Project Name]

Every asset the UI shows, and the rules that keep them consistent. SpinUI keeps the Asset Inventory at the end of this file current from the project's files; write the rules above it.

## Brand Marks
- **Logo**: [file path(s), light and dark versions, smallest size, clear space around it]
- **Favicon & app icons**: [favicon.svg / favicon.ico, apple-touch-icon 180×180, manifest icons]
- **Social preview**: [og:image path, 1200×630]

## Icon System
- **Library**: [e.g. Phosphor Icons / Lucide / Tabler / inline custom SVG]
- **Exact CDN / package setup**:
  [Paste exact ` + "`<link>`" + ` or ` + "`<script>`" + ` + init call like ` + "`lucide.createIcons()`" + ` — never mix SVG and CSS font methods]
- **Sizing & contrast rules**: [16px inline, 20px buttons, 24px nav; always contrast against background; ` + "`aria-hidden=\"true\"`" + ` on decorative icons]

| Area / Action | Icon Name / Class | Notes |
|---------------|-------------------|-------|
| Brand mark | [inline SVG / icon] | [color & size] |
| Primary nav | [verified names only] | [active vs default state] |
| Actions / CTAs | [verified names only] | [label + aria-label for icon-only] |

## Imagery
- **Style**: [photography or illustration, mood, colour grading, crops, corner radius]
- **Hero / feature images**: [Verified picsum.photos/seed/... or real researched URLs — never source.unsplash.com]
- **Avatars**: [One consistent DiceBear / ui-avatars style with per-person seeds]
- **Background textures / patterns**: [Verified transparenttextures.com or inline SVG data URI]
- **Fallback rule**: [Explicit width/height or aspect-ratio, ` + "`alt`" + `, ` + "`loading=\"lazy\"`" + `, ` + "`onerror`" + ` fallback]

## Font Files
- **Families & weights**: [e.g. Inter 400/600 from Google Fonts, or self-hosted .woff2 in /fonts]
- **Loading**: [preconnect, ` + "`font-display: swap`" + `, subsets]

## Rules
- [Formats: SVG for marks and icons, WebP/AVIF for photos]
- [Where files live and how they're named, e.g. /assets/{brand,icons,images,fonts}, kebab-case]
- [Every asset in the inventory is used; remove the ones that aren't]
`,

	"arch": `# Architecture — [Project Name]

## Tech Stack
- **Frontend**: [Plain HTML/CSS/JS, React+Vite, Next.js, etc.]
- **Backend / Storage**: [localStorage, REST API, SQLite, etc.]
- **Build & verification commands**: [Exact install, build, test, lint commands]

## Directory & Module Map
` + "```text" + `
project/
  index.html         # Entry shell
  styles/            # Tokens, layout, components
  scripts/           # State, UI views, services
` + "```" + `

## Routes / Screens & Navigation
- [List every page/view and how links/routing work — zero dead links]

## State & Data Models
- **Core entities**: [Key TypeScript/JSON shapes]
- **State flow**: [Source of truth, persistence, optimistic/error handling]

## API / Integration Contracts
- [Endpoints, request/response shapes, auth, error handling — or "Client-only"]
`,

	"practices": `# Best Practices & Quality Bar — [Project Name]

## UI & Visual Craft
- Three-tier CSS custom properties (Primitive -> Semantic -> Component); zero magic colors in components.
- Both light and dark themes (` + "`[data-theme=\"dark\"]`" + `) with verified WCAG AA contrast (>= 4.5:1 text, >= 3:1 UI).
- Full interactive states on every control: default, hover, focus-visible, active, disabled, loading.
- Zero broken images, zero invisible icons, zero horizontal overflow on 360px mobile.

## Accessibility & Semantics
- Semantic landmarks (` + "`<header>`" + `, ` + "`<nav>`" + `, ` + "`<main>`" + `, ` + "`<section>`" + `, ` + "`<footer>`" + `), logical heading hierarchy.
- Keyboard navigable controls, visible ` + "`:focus-visible`" + ` rings, ` + "`aria-label`" + ` on icon-only buttons, ` + "`prefers-reduced-motion`" + ` respected.

## Engineering & Security
- Modular files (< 6000 chars per write), clean separation of tokens/layout/logic.
- Sanitize/escape all dynamic user text (no unsafe ` + "`innerHTML`" + ` injection); never hardcode secrets.
- Handle empty, loading, and error states gracefully on every data view.
- Verify in a real browser (` + "`check_page`" + `) at desktop & mobile sizes plus automated tests/build before finishing.
`,

	"deliverables": `# Deliverables & Acceptance Checklist — [Project Name]

## Screens & Core Features
- [ ] Primary view / landing shell with real domain content and responsive layout
- [ ] Core interactive workflow end-to-end (create, edit, filter, persist)
- [ ] Light & dark theme toggle persisted across reloads

## Edge States & Polish
- [ ] Empty states with clear next actions
- [ ] Loading / skeleton states and graceful error handling
- [ ] Mobile layout (360px+) with zero horizontal scroll and 44px touch targets

## Verification (Definition of Done)
- [ ] All icons and images load visibly with verified contrast
- [ ] Zero console errors, zero failed network requests, zero broken links
- [ ] ` + "`check_page`" + ` clean at desktop & phone viewports (and tests/build pass)
`,

	"notes": `# Project Notes & Decisions — [Project Name]

## Decisions (ADR Log)
- **[Date / Topic]**: Chose [option] over [alternative] because [reason].

## Working Notes
- [Implementation details, user feedback, polish ideas for follow-up]

## Open Questions
- [Anything deferred or awaiting user input]
`,
}
