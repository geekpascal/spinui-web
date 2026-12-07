package tools

import (
	"fmt"
	"strings"
)

// designReference is a real site known for one kind of screen, and what is
// worth studying on it. It holds no measurements on purpose: look_at_site
// reads the real ones (fonts, sizes, spacing, radius, colours) from the live
// page, so nothing here can go stale or be made up.
type designReference struct {
	Name string
	URL  string
	Look string
}

type referenceKind struct {
	Key     string
	Title   string
	Aliases []string
	Sites   []designReference
}

// designReferenceKinds is the built-in library. Every URL answered with a
// page (not a block or a 404) when it was added; keep it to sites that let
// a browser in without signing in.
var designReferenceKinds = []referenceKind{
	{
		Key: "landing", Title: "landing and home pages",
		Aliases: []string{"home", "homepage", "hero", "marketing", "startup"},
		Sites: []designReference{
			{"Linear", "https://linear.app", "Product-first dark hero with a real app screenshot, large tight headline type, thin borders and quiet gradients; each section shows one capability."},
			{"Stripe", "https://stripe.com", "A strict grid and one rhythm of spacing that keeps a long, dense page readable; colour used as an accent, not a background."},
			{"Vercel", "https://vercel.com", "Black and white with visible grid lines, Geist type and mono accents; hierarchy from size and weight rather than colour."},
			{"Raycast", "https://www.raycast.com", "Dark page where depth comes from light and glow around product shots, not heavy shadows; keyboard-first details."},
			{"Resend", "https://resend.com", "Minimal dark page with generous space around few elements and code as the proof."},
			{"Framer", "https://www.framer.com", "Big display type, motion on scroll and showcase grids; how far one bold headline carries a section."},
		},
	},
	{
		Key: "pricing", Title: "pricing pages",
		Aliases: []string{"plans", "plan", "billing", "tiers"},
		Sites: []designReference{
			{"Linear", "https://linear.app/pricing", "Plan columns that line up, then a full comparison table; the accent marks one plan and nothing else."},
			{"Vercel", "https://vercel.com/pricing", "A few tiers with short feature lists and clear usage limits; how the paid tier is set apart."},
			{"Notion", "https://www.notion.com/pricing", "Several plans, a monthly/yearly switch, one highlighted plan and an FAQ to close."},
			{"Supabase", "https://supabase.com/pricing", "Usage-based pricing explained in a long, scannable comparison table, with add-ons on their own."},
			{"Raycast", "https://www.raycast.com/pricing", "Plans on dark cards; how a free plan is shown without looking cheap."},
			{"PostHog", "https://posthog.com/pricing", "Usage pricing with plain-spoken copy and a way to estimate the bill."},
		},
	},
	{
		Key: "docs", Title: "documentation",
		Aliases: []string{"documentation", "guide", "guides", "reference", "api", "handbook", "knowledge"},
		Sites: []designReference{
			{"Stripe Docs", "https://docs.stripe.com", "Prose beside code, language switchers and a calm multi-column layout."},
			{"Tailwind CSS", "https://tailwindcss.com/docs", "Sidebar navigation, an on-this-page outline and examples with their code under them."},
			{"VitePress", "https://vitepress.dev/guide/what-is-vitepress", "The standard docs look: top nav, sidebar, outline, tip and warning blocks, light and dark."},
			{"MDN", "https://developer.mozilla.org/en-US/docs/Web/CSS", "Reference pages that always run in the same order: syntax, values, examples, browser support."},
			{"Next.js", "https://nextjs.org/docs", "Search-first header, versioned docs and clear previous/next links."},
		},
	},
	{
		Key: "dashboard", Title: "dashboards and app screens",
		Aliases: []string{"admin", "analytics", "metrics", "console", "crm", "table"},
		Sites: []designReference{
			{"shadcn/ui dashboard", "https://ui.shadcn.com/examples/dashboard", "KPI cards, a chart and a table in a sidebar layout; neutral palette, 1px borders, small radius."},
			{"shadcn/ui tasks", "https://ui.shadcn.com/examples/tasks", "A data table with filters, sorting, status badges and pagination."},
			{"Plausible", "https://plausible.io/plausible.io", "A real public analytics dashboard: one main chart, top lists beneath, a date picker."},
			{"Tremor", "https://www.tremor.so", "Chart and KPI components; how numbers, changes and sparklines line up."},
			{"Grafana Play", "https://play.grafana.org", "Dense operational panels; many charts on one page without noise."},
		},
	},
	{
		Key: "forms", Title: "forms, settings, checkout and onboarding",
		Aliases: []string{"form", "settings", "preferences", "checkout", "onboarding", "wizard", "survey"},
		Sites: []designReference{
			{"GOV.UK Design System", "https://design-system.service.gov.uk/patterns/", "Patterns tested with real users for questions, errors and confirmation pages; one thing per page."},
			{"Stripe Checkout", "https://checkout.stripe.dev", "A payment form: grouped fields, inline validation and an order summary beside the form."},
			{"Radix Themes playground", "https://www.radix-ui.com/themes/playground", "Every control in several sizes, light and dark; good for measuring inputs, selects and switches."},
			{"shadcn/ui blocks", "https://ui.shadcn.com/blocks", "Ready app layouts with consistent spacing and controls."},
		},
	},
	{
		Key: "auth", Title: "sign-in and sign-up pages",
		Aliases: []string{"login", "signin", "signup", "register", "password"},
		Sites: []designReference{
			{"Linear", "https://linear.app/login", "A nearly empty, centred page: logo, one heading, sign-in choices."},
			{"Vercel", "https://vercel.com/login", "Provider buttons first, email after, a quiet link to sign up."},
			{"GitHub", "https://github.com/login", "The classic form: labels above fields, the forgot-password link beside its label, a passkey option."},
			{"Supabase", "https://supabase.com/dashboard/sign-in", "How the space beside the form is used when the form itself is small."},
			{"shadcn/ui login blocks", "https://ui.shadcn.com/blocks/login", "Several sign-in layouts (centred, card, split with an image) side by side."},
		},
	},
	{
		Key: "shop", Title: "shops and product pages",
		Aliases: []string{"ecommerce", "store", "cart", "catalog", "catalogue", "products", "pdp"},
		Sites: []designReference{
			{"Apple", "https://www.apple.com/shop/buy-iphone", "A step-by-step product configurator: choices as large cards, a summary that stays in view."},
			{"Allbirds", "https://www.allbirds.com", "A product grid with colour swatches and lifestyle photos; simple, friendly type."},
			{"Glossier", "https://www.glossier.com", "Soft palette, big product photography and short copy with a voice."},
			{"Shopify Dawn", "https://themes.shopify.com/themes/dawn/presets/dawn", "Shopify's reference theme: the standard collection, product and cart layouts."},
		},
	},
	{
		Key: "portfolio", Title: "portfolios and personal sites",
		Aliases: []string{"personal", "resume", "cv", "agency", "studio"},
		Sites: []designReference{
			{"Brittany Chiang", "https://brittanychiang.com", "A developer portfolio: a fixed intro column, a scrolling list of work, careful hover states."},
			{"Rauno Freiberg", "https://rauno.me", "Small, precise interface details and motion; craft over volume."},
			{"Lee Robinson", "https://leerob.com", "Text-first and minimal: type and spacing do all the work."},
			{"One Page Love", "https://onepagelove.com", "A gallery of one-page sites, many of them portfolios, to find more."},
		},
	},
	{
		Key: "blog", Title: "blogs and editorial pages",
		Aliases: []string{"article", "articles", "editorial", "news", "magazine", "newsletter", "writing"},
		Sites: []designReference{
			{"Stripe Press", "https://stripe.press", "Book-like editorial design: serif type, wide margins, rich covers."},
			{"Linear Now", "https://linear.app/now", "Company writing in the product's own visual language; a readable line length and quiet chrome."},
			{"Vercel blog", "https://vercel.com/blog", "A clean index with authors, dates and categories; posts with code."},
			{"The Verge", "https://www.theverge.com", "Bold editorial: strong colour, big headlines and a varied homepage grid."},
		},
	},
	{
		Key: "mobile", Title: "mobile app screens",
		Aliases: []string{"ios", "android", "phone", "native"},
		Sites: []designReference{
			{"Apple Human Interface Guidelines", "https://developer.apple.com/design/human-interface-guidelines", "iOS rules for navigation, tab bars, sheets, type sizes and tap targets."},
			{"Material 3", "https://m3.material.io", "Android's system: components, colour roles, type scale and layout grids."},
			{"Android mobile design", "https://developer.android.com/design/ui/mobile", "Layouts and patterns for Android phones."},
			{"Mobbin", "https://mobbin.com", "Real app screens by flow (onboarding, checkout, settings); some of it needs an account."},
		},
	},
	{
		Key: "components", Title: "design systems and components",
		Aliases: []string{"component", "system", "ui", "kit", "tokens"},
		Sites: []designReference{
			{"Radix Themes", "https://www.radix-ui.com/themes/docs/overview/getting-started", "A complete, accessible component set with one scale for size, radius and colour."},
			{"shadcn/ui", "https://ui.shadcn.com", "Neutral, well-spaced components that many modern apps borrow from."},
			{"Primer", "https://primer.style", "GitHub's system: dense, practical components for tools used all day."},
			{"Atlassian Design", "https://atlassian.design", "Tokens, spacing and patterns for complex work apps."},
			{"GOV.UK Design System", "https://design-system.service.gov.uk", "Plain, accessible components tested with real users."},
		},
	},
	{
		Key: "galleries", Title: "galleries for finding more",
		Aliases: []string{"gallery", "inspiration", "more", "examples"},
		Sites: []designReference{
			{"SaaS Landing Page", "https://saaslandingpage.com", "Landing pages from software companies, by section."},
			{"SaaSFrame", "https://www.saasframe.io", "Screens and flows from real software products."},
			{"Landingfolio", "https://www.landingfolio.com", "Landing pages and components, by type."},
			{"Refero", "https://refero.design", "Real product screens, searchable by pattern."},
			{"Minimal Gallery", "https://minimal.gallery", "Minimal sites, for a quieter direction."},
		},
	},
}

// referenceKindFor finds the kind a request names: its key or an alias, or
// the first word (or pair of words) of a longer phrase that is one, so
// "saas pricing page" is pricing and "sign up page" is auth.
func referenceKindFor(kind string) (referenceKind, bool) {
	words := strings.FieldsFunc(strings.ToLower(kind), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	// The whole phrase, then each word and each pair ("sign up" → signup).
	candidates := []string{strings.Join(words, "")}
	for i, w := range words {
		candidates = append(candidates, w)
		if i+1 < len(words) {
			candidates = append(candidates, w+words[i+1])
		}
	}
	for _, candidate := range candidates {
		for _, k := range designReferenceKinds {
			if candidate == k.Key {
				return k, true
			}
			for _, alias := range k.Aliases {
				if candidate == alias {
					return k, true
				}
			}
		}
	}
	return referenceKind{}, false
}

// designReferences is design_tool's "references" aspect: real, well-made
// sites for one kind of screen, and how to turn them into a grounded design.
func designReferences(kind string) string {
	var b strings.Builder
	k, ok := referenceKindFor(kind)
	if !ok {
		b.WriteString("# Design references\n\n")
		if strings.TrimSpace(kind) != "" {
			fmt.Fprintf(&b, "No list for %q. ", kind)
		}
		b.WriteString("Call again with kind set to the screen you're designing. Kinds and their sites:\n\n")
		for _, k := range designReferenceKinds {
			names := make([]string, len(k.Sites))
			for i, s := range k.Sites {
				names[i] = s.Name
			}
			fmt.Fprintf(&b, "- %s (%s): %s\n", k.Key, k.Title, strings.Join(names, ", "))
		}
		b.WriteString("\n")
		b.WriteString(referencesMethod)
		return b.String()
	}

	fmt.Fprintf(&b, "# Design references: %s\n\n", k.Title)
	b.WriteString("Real sites known for doing this well. Ground the design in them; don't copy one.\n\n")
	b.WriteString("| Site | Link | Look at |\n| --- | --- | --- |\n")
	for _, s := range k.Sites {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", s.Name, s.URL, s.Look)
	}
	b.WriteString("\n")
	if k.Key == "galleries" {
		b.WriteString("These are collections. Open one to find an example that fits, then run look_at_site on that example itself.\n\n")
	}
	b.WriteString(referencesMethod)
	return b.String()
}

const referencesMethod = `## How to use them
1. Pick the 1–2 that fit the user's product and audience, and open each with look_at_site. Pass a selector or a button's text (e.g. "Get started") to measure one part.
2. Take real values from what it measures: font families and sizes, line heights, spacing, corner radius, shadows, colours, content width.
3. In the plan, add a Research table: the link, what you're taking from it, and the values.
4. Build the mockups and tokens from those values, with real copy and the states that matter (hover, selected, empty, error, loading).
5. If look_at_site can't open one, use another from the list.

Never put their names, logos, copy or images in the user's product. If the project has .spinui/design.md, its colours and fonts win; take layout, spacing and structure from the references.
`
