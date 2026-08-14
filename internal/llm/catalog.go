package llm

import "sort"

// modelSpec is a single catalog entry describing a routable sub-model.
//
// This replaces the hardcoded string lists previously embedded in buildPool
// and Providers with a single structured source of truth. Routing and
// cost/latency budgeting are capability-aware instead of guessing from model
// names. Model IDs here are verified real provider IDs (no fictional models).
type modelSpec struct {
	Provider string
	Model    string
	Roles    []string       // routing roles this model can serve
	Priority map[string]int // role -> preference order (lower is preferred)
	Vision   bool           // supports image inputs
	ToolCall bool           // supports tool/function calling
	CostTier int            // 1 = cheap, 2 = mid, 3 = premium
	// USD per 1M tokens (0 = unknown; falls back to tierPriceUSD below).
	InputPriceUSD  float64
	OutputPriceUSD float64
}

// perMillionTokens is the denominator for catalog prices: every price is
// expressed in USD per one million tokens.
const perMillionTokens = 1_000_000.0

// tierPriceUSD is the hybrid-budget fallback for models whose exact price is
// unknown. Index by CostTier: [0] = input USD/1M, [1] = output USD/1M.
var tierPriceUSD = map[int][2]float64{
	1: {0.30, 0.90},  // cheap tier
	2: {1.00, 4.00},  // mid tier
	3: {3.00, 15.00}, // premium tier
}

// priceUSD returns the (input, output) USD-per-1M-token price for a spec,
// using the CostTier fallback for whichever direction is unknown.
func (s modelSpec) priceUSD() (float64, float64) {
	in, out := s.InputPriceUSD, s.OutputPriceUSD
	fallback, ok := tierPriceUSD[s.CostTier]
	if !ok {
		fallback = tierPriceUSD[1]
	}
	if in <= 0 {
		in = fallback[0]
	}
	if out <= 0 {
		out = fallback[1]
	}
	return in, out
}

// modelCatalog is the full set of models SuiCode can route to and expose in
// the UI. Each entry is listed once even when it serves multiple roles;
// per-role preference is encoded in Priority.
var modelCatalog = []modelSpec{
	// Moonshot (Kimi)
	{Provider: "moonshot", Model: "kimi-k3", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 0, "strong": 3}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "moonshot", Model: "kimi-k2.7-code-highspeed", Roles: []string{"fast"}, Priority: map[string]int{"fast": 2}, Vision: false, ToolCall: true, CostTier: 1},

	// Google Gemini
	{Provider: "gemini", Model: "gemini-3.5-flash", Roles: []string{"vision", "strong", "fast"}, Priority: map[string]int{"vision": 1, "strong": 5, "fast": 5}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "gemini", Model: "gemini-3.1-flash-lite", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 2, "fast": 3}, Vision: true, ToolCall: true, CostTier: 1},
	{Provider: "gemini", Model: "gemini-3.1-pro-preview", Roles: []string{"strong"}, Priority: map[string]int{"strong": 4}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "gemini", Model: "gemini-3-flash-preview", Roles: []string{"fast"}, Priority: map[string]int{"fast": 4}, Vision: true, ToolCall: true, CostTier: 1},

	// OpenAI
	{Provider: "openai", Model: "gpt-5.6-terra", Roles: []string{"vision"}, Priority: map[string]int{"vision": 3}, Vision: true, ToolCall: true, CostTier: 3},
	{Provider: "openai", Model: "gpt-5.6-sol", Roles: []string{"strong"}, Priority: map[string]int{"strong": 6}, Vision: true, ToolCall: true, CostTier: 3},
	{Provider: "openai", Model: "gpt-5.6-luna", Roles: []string{"fast"}, Priority: map[string]int{"fast": 6}, Vision: false, ToolCall: true, CostTier: 2},
	{Provider: "openai", Model: "gpt-5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 4, "strong": 7}, Vision: true, ToolCall: true, CostTier: 3, InputPriceUSD: 1.25, OutputPriceUSD: 10.00},
	{Provider: "openai", Model: "gpt-4o", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 5, "strong": 8}, Vision: true, ToolCall: true, CostTier: 2, InputPriceUSD: 2.50, OutputPriceUSD: 10.00},
	{Provider: "openai", Model: "gpt-5-mini", Roles: []string{"fast"}, Priority: map[string]int{"fast": 7}, Vision: true, ToolCall: true, CostTier: 2, InputPriceUSD: 0.25, OutputPriceUSD: 2.00},
	{Provider: "openai", Model: "gpt-4o-mini", Roles: []string{"fast"}, Priority: map[string]int{"fast": 8}, Vision: true, ToolCall: true, CostTier: 1, InputPriceUSD: 0.15, OutputPriceUSD: 0.60},

	// Anthropic Claude
	{Provider: "anthropic", Model: "claude-sonnet-5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 6, "strong": 9}, Vision: true, ToolCall: true, CostTier: 3, InputPriceUSD: 3.00, OutputPriceUSD: 15.00},
	{Provider: "anthropic", Model: "claude-opus-4-6", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 7, "strong": 10}, Vision: true, ToolCall: true, CostTier: 3, InputPriceUSD: 15.00, OutputPriceUSD: 75.00},
	{Provider: "anthropic", Model: "claude-sonnet-4-6", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 8, "strong": 11}, Vision: true, ToolCall: true, CostTier: 2, InputPriceUSD: 3.00, OutputPriceUSD: 15.00},
	{Provider: "anthropic", Model: "claude-haiku-4-5", Roles: []string{"fast"}, Priority: map[string]int{"fast": 9}, Vision: true, ToolCall: true, CostTier: 1, InputPriceUSD: 1.00, OutputPriceUSD: 5.00},

	// DeepSeek
	{Provider: "deepseek", Model: "deepseek-v4-pro", Roles: []string{"strong"}, Priority: map[string]int{"strong": 0}, Vision: false, ToolCall: true, CostTier: 2},
	{Provider: "deepseek", Model: "deepseek-v4-flash", Roles: []string{"fast"}, Priority: map[string]int{"fast": 0}, Vision: false, ToolCall: true, CostTier: 1},
	{Provider: "deepseek", Model: "deepseek-reasoner", Roles: []string{"strong"}, Priority: map[string]int{"strong": 1}, Vision: false, ToolCall: true, CostTier: 2, InputPriceUSD: 0.55, OutputPriceUSD: 2.19},
	{Provider: "deepseek", Model: "deepseek-chat", Roles: []string{"strong", "fast"}, Priority: map[string]int{"strong": 2, "fast": 1}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.27, OutputPriceUSD: 1.10},

	// Groq
	{Provider: "groq", Model: "llama-3.3-70b-versatile", Roles: []string{"fast"}, Priority: map[string]int{"fast": 10}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.59, OutputPriceUSD: 0.79},
	{Provider: "groq", Model: "qwen/qwen3-32b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 11}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.39, OutputPriceUSD: 0.39},
	{Provider: "groq", Model: "llama-3.1-8b-instant", Roles: []string{"fast"}, Priority: map[string]int{"fast": 12}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.05, OutputPriceUSD: 0.08},

	// OpenRouter
	{Provider: "openrouter", Model: "moonshotai/kimi-k3", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 9, "strong": 12}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "openrouter", Model: "google/gemini-3.5-flash", Roles: []string{"vision"}, Priority: map[string]int{"vision": 10}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "openrouter", Model: "anthropic/claude-sonnet-4", Roles: []string{"strong"}, Priority: map[string]int{"strong": 13}, Vision: true, ToolCall: true, CostTier: 3, InputPriceUSD: 3.00, OutputPriceUSD: 15.00},
	{Provider: "openrouter", Model: "deepseek/deepseek-chat", Roles: []string{"fast"}, Priority: map[string]int{"fast": 13}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.27, OutputPriceUSD: 1.10},
	{Provider: "openrouter", Model: "qwen/qwen3-32b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 14}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.39, OutputPriceUSD: 0.39},
	{Provider: "openrouter", Model: "google/gemini-3.1-flash-lite", Roles: []string{"fast"}, Priority: map[string]int{"fast": 15}, Vision: true, ToolCall: true, CostTier: 1},
	{Provider: "openrouter", Model: "openai/gpt-4o-mini", Roles: []string{"fast"}, Priority: map[string]int{"fast": 16}, Vision: true, ToolCall: true, CostTier: 1, InputPriceUSD: 0.15, OutputPriceUSD: 0.60},
}

// providerSpec is UI/connection metadata for a provider. Model IDs come from
// modelCatalog (single source of truth); this table only holds display and
// connection details.
type providerSpec struct {
	ID           string
	Name         string
	BaseURL      string
	EnvKey       string
	NeedsKey     bool
	Description  string
	DefaultModel string
}

var providerCatalog = []providerSpec{
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com", EnvKey: "DEEPSEEK_API_KEY", NeedsKey: true, DefaultModel: "deepseek-chat", Description: "Default low-cost coding model. Bring a DeepSeek key or set DEEPSEEK_API_KEY."},
	{ID: "gemini", Name: "Google Gemini", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", EnvKey: "GEMINI_API_KEY", NeedsKey: true, DefaultModel: "gemini-3.1-flash-lite", Description: "Google Gemini via OpenAI-compatible API. Set GEMINI_API_KEY."},
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", EnvKey: "OPENAI_API_KEY", NeedsKey: true, DefaultModel: "gpt-5", Description: "OpenAI Chat Completions with tool calling. Set OPENAI_API_KEY."},
	{ID: "anthropic", Name: "Anthropic Claude", BaseURL: "https://api.anthropic.com/v1", EnvKey: "ANTHROPIC_API_KEY", NeedsKey: true, DefaultModel: "claude-sonnet-5", Description: "Claude via Anthropic's native Messages API. Set ANTHROPIC_API_KEY."},
	{ID: "moonshot", Name: "Kimi (Moonshot AI)", BaseURL: "https://api.moonshot.ai/v1", EnvKey: "MOONSHOT_API_KEY", NeedsKey: true, DefaultModel: "kimi-k3", Description: "Kimi K3 (preserved thinking, vision, 1M context) and K2.7 Code via Moonshot. Set MOONSHOT_API_KEY."},
	{ID: "groq", Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", EnvKey: "GROQ_API_KEY", NeedsKey: true, DefaultModel: "llama-3.3-70b-versatile", Description: "Bring your own Groq key for fast open models."},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", EnvKey: "OPENROUTER_API_KEY", NeedsKey: true, DefaultModel: "deepseek/deepseek-chat", Description: "Bring your own OpenRouter key to access many models."},
}

// catalogModelsForProvider returns the unique model IDs in modelCatalog for a
// provider, preserving catalog order (deduplicated).
func catalogModelsForProvider(provider string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, spec := range modelCatalog {
		if spec.Provider != provider || seen[spec.Model] {
			continue
		}
		seen[spec.Model] = true
		out = append(out, spec.Model)
	}
	return out
}

// catalogForRole returns catalog entries that can serve the given role, sorted
// by per-role priority (lower first) then by cost tier for stable ordering.
func catalogForRole(role string) []modelSpec {
	out := make([]modelSpec, 0)
	for _, spec := range modelCatalog {
		if _, ok := spec.Priority[role]; ok {
			out = append(out, spec)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := out[i].Priority[role], out[j].Priority[role]
		if pi != pj {
			return pi < pj
		}
		return out[i].CostTier < out[j].CostTier
	})
	return out
}
