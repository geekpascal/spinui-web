package llm

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// suiCodeRouter selects a concrete sub-model for a SuiCode-orchestrated turn.
//
// The server creates one *Client per chat turn, so the router is naturally
// sticky for the lifetime of a turn: the whole agent loop runs on the chosen
// provider/model and provider-specific message formats (Kimi preserved
// thinking, Anthropic native Messages, Gemini thought signatures) stay intact.
type suiCodeRouter struct {
	vision []*Client
	strong []*Client
	fast   []*Client
}

// RouteDecision describes the sub-model SuiCode chose for a turn and why.
type RouteDecision struct {
	Role     string `json:"role"`     // "vision" | "strong" | "fix" | "deep" | "hint" | "fast"
	Provider string `json:"provider"` // e.g. "moonshot"
	Model    string `json:"model"`    // e.g. "kimi-k3"
	Reason   string `json:"reason"`   // human-readable routing explanation
}

// decision builds a RouteDecision for a chosen sub-client.
func decision(role string, c *Client, reason string) RouteDecision {
	if c == nil {
		return RouteDecision{}
	}
	return RouteDecision{
		Role:     role,
		Provider: c.cfg.Provider,
		Model:    c.cfg.Model,
		Reason:   reason,
	}
}

// newSuiCodeRouter builds the available model pool from the provider API keys
// present in the environment (.env). Providers without a key are skipped, and
// the fallback chains below pick the first model that is actually configured.
func newSuiCodeRouter() *suiCodeRouter {
	r := &suiCodeRouter{}
	r.vision = r.buildPool("vision")
	r.strong = r.buildPool("strong")
	r.fast = r.buildPool("fast")
	return r
}

// buildPool returns configured sub-clients for one routing role, sourced from
// the structured model catalog (catalog.go) rather than hardcoded strings.
func (r *suiCodeRouter) buildPool(role string) []*Client {
	out := make([]*Client, 0)
	for _, spec := range catalogForRole(role) {
		p := providerByID(spec.Provider)
		if p.ID != spec.Provider {
			continue
		}
		key := CleanAPIKey(os.Getenv(p.EnvKey))
		if key == "" {
			continue
		}
		sub := NewClientFromConfig(Config{
			Provider: spec.Provider,
			APIKey:   key,
			BaseURL:  p.BaseURL,
			Model:    spec.Model,
			keyEnv:   p.EnvKey,
		})
		sub.failFast = true
		out = append(out, sub)
	}
	return out
}

// route chooses the best available client for the current conversation and
// records the reasoning behind the decision for the UI.
func (r *suiCodeRouter) route(messages []Message) (*Client, RouteDecision) {
	if r == nil {
		return nil, RouteDecision{}
	}

	text := latestUserText(messages)

	// Budget guard: when SPINUI_BUDGET_USD is exceeded, rerank every pool
	// toward cheaper tiers for the rest of the session. Provider hints still
	// win because they are an explicit user override.
	vision, strong, fast := r.vision, r.strong, r.fast
	overBudget := globalMeter.budgetExceeded()
	if overBudget {
		vision = rerankCheaper(vision)
		strong = rerankCheaper(strong)
		fast = rerankCheaper(fast)
	}
	tag := func(base string) string {
		if overBudget {
			return base + " (budget exceeded — preferring cheaper models)"
		}
		return base
	}

	// 1. Explicit "use <provider>" / "@provider" hints win, before images so a
	//    user can override the default vision choice for an image task.
	if hint := providerHint(text); hint != "" {
		if c, sub := r.firstForHint(hint); c != nil {
			return c, decision("hint", c, tag(fmt.Sprintf("user requested %s (%s pool)", hint, sub)))
		}
	}

	// 2. Images always go to a vision-capable model first.
	if hasImageParts(messages) {
		if c := firstClient(vision); c != nil {
			return c, decision("vision", c, tag("image attached — routed to a vision model"))
		}
	}

	// 3. Debug / repair tasks go to a strong code model.
	if suiDebugIntent(text) {
		if c := firstClient(strong); c != nil {
			return c, decision("fix", c, tag("debug/fix task — routed to a strong code model"))
		}
	}

	// 4. Deep reasoning / planning tasks go to a strong model.
	if suiDeepIntent(text) {
		if c := firstClient(strong); c != nil {
			return c, decision("deep", c, tag("deep reasoning/planning task — routed to a strong model"))
		}
	}

	// 5. Complex builds go to a strong reasoning/coding model.
	if suiComplexityScore(text) >= 3 {
		if c := firstClient(strong); c != nil {
			return c, decision("strong", c, tag("complex build — routed to a strong model"))
		}
	}

	// 6. Default: fastest, cheapest available model.
	if c := firstClient(fast); c != nil {
		return c, decision("fast", c, tag("quick task — routed to a fast model"))
	}
	if c := firstClient(strong); c != nil {
		return c, decision("strong", c, tag("no fast model configured — fell back to a strong model"))
	}
	if c := firstClient(vision); c != nil {
		return c, decision("vision", c, tag("no fast/strong model configured — fell back to a vision model"))
	}

	// Last resort: every configured model is cooling down — pick the first one
	// anyway and let the failover loop skip it if it is still unavailable.
	for _, pool := range [][]*Client{fast, strong, vision} {
		for _, c := range pool {
			if c != nil {
				return c, decision("fast", c, tag("all models cooling down — attempting first configured model"))
			}
		}
	}
	return nil, RouteDecision{}
}

// firstForHint prefers the strong pool for a requested provider, then falls
// back to fast and vision pools so a hint still resolves when possible.
func (r *suiCodeRouter) firstForHint(providerID string) (*Client, string) {
	if c := firstByProvider(r.strong, providerID); c != nil {
		return c, "strong"
	}
	if c := firstByProvider(r.fast, providerID); c != nil {
		return c, "fast"
	}
	if c := firstByProvider(r.vision, providerID); c != nil {
		return c, "vision"
	}
	return nil, ""
}

func firstByProvider(clients []*Client, providerID string) *Client {
	for _, c := range clients {
		if c != nil && c.cfg.Provider == providerID && c.healthAvailable() {
			return c
		}
	}
	return nil
}

// rerankCheaper returns a copy of a pool re-sorted by ascending cost tier so
// the cheapest eligible model is tried first. Used only when the spend budget
// is exceeded; it never mutates the router's stored pool.
func rerankCheaper(clients []*Client) []*Client {
	out := make([]*Client, len(clients))
	copy(out, clients)
	sort.SliceStable(out, func(i, j int) bool {
		return catalogCostTier(out[i].cfg.Provider, out[i].cfg.Model) <
			catalogCostTier(out[j].cfg.Provider, out[j].cfg.Model)
	})
	return out
}

// orchestratorTarget resolves the sub-client to delegate to, or returns the
// client itself when this is a normal (non-orchestrator) client.
func (c *Client) orchestratorTarget(messages []Message) (*Client, error) {
	if c.router == nil {
		return c, nil
	}
	if c.routed == nil {
		c.routed, c.routeInfo = c.router.route(messages)
		c.failover = c.router.failoverChain(c.routed)
	}
	if c.routed == nil {
		return nil, fmt.Errorf(
			"SuiCode orchestrator has no configured models: add at least one provider API key to .env (e.g. DEEPSEEK_API_KEY, MOONSHOT_API_KEY, GEMINI_API_KEY)",
		)
	}
	return c.routed, nil
}

// IsOrchestrator reports whether this client routes to a sub-model pool.
func (c *Client) IsOrchestrator() bool {
	return c.router != nil
}

// ResolveRoute pre-computes the SuiCode routing decision for a turn without
// sending a request. The decision is sticky, so the next StreamChat /
// ChatWithRetry / QuickComplete reuses the same sub-client.
func (c *Client) ResolveRoute(messages []Message) (RouteDecision, bool) {
	if c == nil || c.router == nil {
		return RouteDecision{}, false
	}
	if c.routed == nil {
		if _, err := c.orchestratorTarget(messages); err != nil {
			return RouteDecision{}, false
		}
	}
	return c.routeInfo, c.routed != nil
}

// LastRoute reports the sub-model SuiCode chose for this turn, if any.
func (c *Client) LastRoute() (RouteDecision, bool) {
	if c == nil || c.routed == nil {
		return RouteDecision{}, false
	}
	return c.routeInfo, true
}

func firstClient(clients []*Client) *Client {
	for _, c := range clients {
		if c != nil && c.healthAvailable() {
			return c
		}
	}
	return nil
}

// failoverChain returns the ordered fallback candidates for a primary choice:
// primary first, then every other configured model deduplicated in
// strong → fast → vision preference order. Health filtering happens at
// failover time (not here) so the chain stays stable for the whole turn.
func (r *suiCodeRouter) failoverChain(primary *Client) []*Client {
	seen := map[string]bool{}
	chain := []*Client{}
	if primary != nil {
		seen[primary.healthKey()] = true
		chain = append(chain, primary)
	}
	for _, pool := range [][]*Client{r.strong, r.fast, r.vision} {
		for _, c := range pool {
			if c == nil || seen[c.healthKey()] {
				continue
			}
			seen[c.healthKey()] = true
			chain = append(chain, c)
		}
	}
	return chain
}

// hasImageParts reports whether any message carries vision image content.
func hasImageParts(messages []Message) bool {
	for _, m := range messages {
		parts, ok := m.Content.([]ContentPart)
		if !ok {
			continue
		}
		for _, p := range parts {
			if p.Type == "image_url" && p.ImageURL != nil && p.ImageURL.URL != "" {
				return true
			}
		}
	}
	return false
}

// latestUserText returns the most recent non-empty user message text.
func latestUserText(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		if s := strings.TrimSpace(MessageString(messages[i])); s != "" {
			return s
		}
	}
	return ""
}

// suiComplexityScore estimates task difficulty from the latest user message.
// A higher score means "route to a stronger model".
func suiComplexityScore(text string) int {
	if text == "" {
		return 0
	}
	score := 0
	lower := strings.ToLower(text)

	if len(text) > 400 {
		score += 2
	} else if len(text) > 160 {
		score++
	}

	complexTerms := []string{
		"build", "create", "design", "clone", "rebuild", "refactor", "rewrite",
		"full", "complete", "responsive", "multi", "real-time", "realtime",
		"backend", "frontend", "full-stack", "database", "auth", "authentication",
		"api", "integration", "migration", "deploy", "architecture", "agent",
		"orchestrat", "websocket", "docker", "kubernetes", "landing", "dashboard",
	}
	for _, term := range complexTerms {
		if strings.Contains(lower, term) {
			score++
		}
	}

	// Many requirements (commas / newlines / numbered lists) raise complexity.
	if strings.Count(text, ",") >= 3 || strings.Count(text, "\n") >= 3 {
		score++
	}
	return score
}

// suiDebugIntent reports whether the request is about debugging or repairing.
func suiDebugIntent(text string) bool {
	return matchesAny(text, []string{
		"bug", "debug", "crash", "broken", "failing", "stack trace",
		"error", "fix", "repair", "resolve", "why is", "not working",
		"doesn't work", "trace", "null pointer", "panic",
	})
}

// suiDeepIntent reports whether the request asks for deep reasoning/planning.
func suiDeepIntent(text string) bool {
	return matchesAny(text, []string{
		"think", "reason", "plan", "architecture", "analyze", "evaluate",
		"explain", "compare", "tradeoff", "trade-off", "research", "strategy",
		"design system", "audit",
	})
}

var providerHintNames = map[string]string{
	"claude":     "anthropic",
	"anthropic":  "anthropic",
	"kimi":       "moonshot",
	"moonshot":   "moonshot",
	"gpt":        "openai",
	"openai":     "openai",
	"chatgpt":    "openai",
	"gemini":     "gemini",
	"google":     "gemini",
	"deepseek":   "deepseek",
	"groq":       "groq",
	"openrouter": "openrouter",
}

// providerHint extracts an explicit provider request ("use claude", "via kimi",
// "@gpt", "switch to gemini") from the message, or "".
func providerHint(text string) string {
	lower := strings.ToLower(text)
	for name, id := range providerHintNames {
		for _, prefix := range []string{"use ", "using ", "via ", "@", "switch to "} {
			if strings.Contains(lower, prefix+name) {
				return id
			}
		}
	}
	return ""
}

func matchesAny(text string, terms []string) bool {
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	for _, term := range terms {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}
