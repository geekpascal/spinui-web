package llm

import (
	"sort"
	"strings"
)

// modelSpec is a single catalog entry describing a routable sub-model.
//
// This replaces the hardcoded string lists previously embedded in buildPool
// and Providers with a single structured source of truth. Routing and
// cost/latency budgeting are capability-aware instead of guessing from model
// names. Model IDs here are checked against each provider's own model list
// and docs (last refreshed 2026-12-22); see retiredModels for old names.
type modelSpec struct {
	Provider string
	Model    string
	Roles    []string       // routing roles this model can serve
	Priority map[string]int // role -> preference order (lower is preferred)
	Vision   bool           // supports image inputs
	ToolCall bool           // supports tool/function calling
	CostTier int            // 1 = cheap, 2 = mid, 3 = premium
	// ContextWindow is the model's context window in tokens (0 = provider
	// default). The tools, the conversation and the reply share it.
	ContextWindow int
	// TrimTokens is where SpinUI starts trimming the conversation when that
	// is well before the window fills (0 = only when it fills). A long history
	// is billed again on every step, and at the cache-write price after a
	// pause, so a model with a very large window needn't use all of it.
	TrimTokens int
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
// per-role preference is encoded in Priority. One without roles can be picked,
// but SuiCode never routes to it on its own.
var modelCatalog = []modelSpec{
	// Moonshot (Kimi). K3.x always thinks; effort via reasoning_effort.
	{Provider: "moonshot", Model: "kimi-k3.1-pro", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 0, "strong": 3}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "moonshot", Model: "kimi-k3.1-pro-highspeed", Roles: []string{"fast"}, Priority: map[string]int{"fast": 8}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},

	// Google Gemini (OpenAI-compatible endpoint). Gemini 3+ always thinks.
	{Provider: "gemini", Model: "gemini-4-hydrogen", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 1, "fast": 3}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.50, OutputPriceUSD: 7.50},
	{Provider: "gemini", Model: "gemini-helium", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.50, OutputPriceUSD: 7.50},
	{Provider: "gemini", Model: "gemini-4-neon", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 2, "strong": 4}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, InputPriceUSD: 3.00, OutputPriceUSD: 15.00},
	{Provider: "gemini", Model: "gemini-4-carbon", Roles: []string{"strong"}, Priority: map[string]int{"strong": 5}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},
	{Provider: "gemini", Model: "gemini-3.5-flash-lite", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 3, "fast": 4}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_000_000, InputPriceUSD: 0.30, OutputPriceUSD: 2.50},

	// OpenAI: every GPT-6 model uses the native Responses API (/v1/responses),
	// where it can think and call tools in one request (usesOpenAIResponses).
	{Provider: "openai", Model: "gpt-6-sol", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 4, "strong": 6}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openai", Model: "gpt-6.3-astra", Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 8.00, OutputPriceUSD: 40.00},
	{Provider: "openai", Model: "gpt-6.2-sol", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 6, "strong": 7}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openai", Model: "gpt-6.1-terra", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 1.00, OutputPriceUSD: 5.00},
	{Provider: "openai", Model: "gpt-6-luna", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 5, "fast": 5}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 0.10, OutputPriceUSD: 0.50},

	// Anthropic Claude (native Messages API). Opus 5.5 is the default.
	{Provider: "anthropic", Model: "claude-opus-5-5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 6, "strong": 7}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},
	{Provider: "anthropic", Model: "claude-opus-5-6", Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},
	{Provider: "anthropic", Model: "claude-sonnet-5-5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 7, "strong": 8}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "anthropic", Model: "claude-sonnet-5-6", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "anthropic", Model: "claude-haiku-5-5", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 8, "fast": 9}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 0.10, OutputPriceUSD: 0.50},
	{Provider: "anthropic", Model: "claude-fable-5-2", Roles: []string{"strong"}, Priority: map[string]int{"strong": 10}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 8.00, OutputPriceUSD: 40.00},

	// DeepSeek. Prices are the peak-hour rates (off-peak is half).
	{Provider: "deepseek", Model: "deepseek-v4-pro", Roles: []string{"strong"}, Priority: map[string]int{"strong": 0}, Vision: false, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.32, OutputPriceUSD: 3.96},
	{Provider: "deepseek", Model: "deepseek-flash", Roles: []string{"strong", "fast"}, Priority: map[string]int{"strong": 1, "fast": 0}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_000_000, InputPriceUSD: 0.30, OutputPriceUSD: 1.20},

	// Groq. The gpt-oss models are its production models with tool calling.
	{Provider: "groq", Model: "openai/gpt-oss-120b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 10}, Vision: false, ToolCall: true, CostTier: 1, ContextWindow: 128_000, InputPriceUSD: 0.33, OutputPriceUSD: 0.71},
	{Provider: "groq", Model: "openai/gpt-oss-20b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 11}, Vision: false, ToolCall: true, CostTier: 1, ContextWindow: 128_000, InputPriceUSD: 0.17, OutputPriceUSD: 0.36},

	// OpenRouter (slugs; Anthropic's use a dot: claude-opus-5.5).
	{Provider: "openrouter", Model: "deepseek/deepseek-v4.1-flash", Roles: []string{"fast"}, Priority: map[string]int{"fast": 12}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_000_000, InputPriceUSD: 0.30, OutputPriceUSD: 1.20},
	{Provider: "openrouter", Model: "deepseek/deepseek-v4-pro-0813", Roles: []string{"strong"}, Priority: map[string]int{"strong": 11}, Vision: false, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.32, OutputPriceUSD: 3.96},
	{Provider: "openrouter", Model: "moonshotai/kimi-k3.1-pro", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 9, "strong": 12}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openrouter", Model: "google/gemini-4-hydrogen", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 10, "fast": 13}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.50, OutputPriceUSD: 7.50},
	{Provider: "openrouter", Model: "google/gemini-helium", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, InputPriceUSD: 1.50, OutputPriceUSD: 7.50},
	{Provider: "openrouter", Model: "anthropic/claude-sonnet-5.5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 11, "strong": 13}, Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openrouter", Model: "anthropic/claude-sonnet-5.6", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openrouter", Model: "anthropic/claude-opus-5.5", Roles: []string{"strong"}, Priority: map[string]int{"strong": 14}, Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},
	{Provider: "openrouter", Model: "anthropic/claude-opus-5.6", Vision: true, ToolCall: true, CostTier: 3, ContextWindow: 1_000_000, TrimTokens: 200_000, InputPriceUSD: 4.00, OutputPriceUSD: 20.00},
	{Provider: "openrouter", Model: "openai/gpt-oss-120b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 14}, Vision: false, ToolCall: true, CostTier: 1, ContextWindow: 128_000, InputPriceUSD: 0.15, OutputPriceUSD: 0.60},
	{Provider: "openrouter", Model: "openai/gpt-6.2-sol", Vision: true, ToolCall: true, CostTier: 2, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 2.00, OutputPriceUSD: 10.00},
	{Provider: "openrouter", Model: "openai/gpt-6-luna", Roles: []string{"fast"}, Priority: map[string]int{"fast": 15}, Vision: true, ToolCall: true, CostTier: 1, ContextWindow: 1_050_000, TrimTokens: 400_000, InputPriceUSD: 0.10, OutputPriceUSD: 0.50},
}

// contextLimitsFor returns a model's context window in tokens, and where to
// start trimming the conversation (0 = only when the window fills).
func contextLimitsFor(provider, model string) (window, trim int) {
	p := strings.ToLower(strings.TrimSpace(provider))
	m := strings.TrimSpace(model)
	for _, spec := range modelCatalog {
		if spec.Provider == p && spec.Model == m && spec.ContextWindow > 0 {
			return spec.ContextWindow, spec.TrimTokens
		}
	}
	switch p {
	case LocalProviderID:
		return 32_000, 0
	case "anthropic":
		// Every Claude model that thinks adaptively has a 1M window; the
		// older ones have 200K.
		if claudeProfileFor(m).adaptive {
			return 1_000_000, 200_000
		}
		return 200_000, 0
	case "openai":
		return 200_000, 0
	case "gemini", "moonshot", "deepseek":
		return 1_000_000, 0
	default:
		return 128_000, 0
	}
}

// providerSpec is UI/connection metadata for a provider. Model IDs come from
// modelCatalog (single source of truth); this table only holds display and
// connection details.
type providerSpec struct {
	ID           string
	Name         string
	BaseURL      string
	EnvKey       string
	KeyURL       string // the page its docs send you to for an API key
	NeedsKey     bool
	Description  string
	DefaultModel string
}

var providerCatalog = []providerSpec{
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com", EnvKey: "DEEPSEEK_API_KEY", KeyURL: "https://platform.deepseek.com/api_keys", NeedsKey: true, DefaultModel: "deepseek-flash", Description: "Default low-cost coding model (DeepSeek V4.1 Flash; V4 Pro for harder work). Bring a DeepSeek key or set DEEPSEEK_API_KEY."},
	{ID: "gemini", Name: "Google Gemini", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", EnvKey: "GEMINI_API_KEY", KeyURL: "https://aistudio.google.com/api-keys", NeedsKey: true, DefaultModel: "gemini-4-hydrogen", Description: "Google Gemini 4 and Helium via the OpenAI-compatible API. Set GEMINI_API_KEY."},
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", EnvKey: "OPENAI_API_KEY", KeyURL: "https://platform.openai.com/api-keys", NeedsKey: true, DefaultModel: "gpt-6-sol", Description: "OpenAI GPT-6 models from Luna to 6.3 Astra, thinking between tool calls. Set OPENAI_API_KEY."},
	{ID: "anthropic", Name: "Anthropic Claude", BaseURL: "https://api.anthropic.com/v1", EnvKey: "ANTHROPIC_API_KEY", KeyURL: "https://platform.claude.com/keys/api-keys", NeedsKey: true, DefaultModel: "claude-opus-5-5", Description: "Claude Opus and Sonnet 5.6 and 5.5, Haiku 5.5 and Fable 5.2 via Anthropic's native Messages API. Set ANTHROPIC_API_KEY."},
	{ID: "moonshot", Name: "Kimi (Moonshot AI)", BaseURL: "https://api.moonshot.ai/v1", EnvKey: "MOONSHOT_API_KEY", KeyURL: "https://platform.kimi.ai/console/api-keys", NeedsKey: true, DefaultModel: "kimi-k3.1-pro", Description: "Kimi K3.1 Pro (always thinks, vision, 1M context) via Moonshot. Set MOONSHOT_API_KEY."},
	{ID: "groq", Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", EnvKey: "GROQ_API_KEY", KeyURL: "https://console.groq.com/keys", NeedsKey: true, DefaultModel: "openai/gpt-oss-120b", Description: "Bring your own Groq key for fast open models (gpt-oss)."},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", EnvKey: "OPENROUTER_API_KEY", KeyURL: "https://openrouter.ai/keys", NeedsKey: true, DefaultModel: "deepseek/deepseek-v4.1-flash", Description: "Bring your own OpenRouter key to access many models."},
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

// retiredModels maps model IDs a provider has shut down, or has announced it
// will, to the catalog model that replaces them, so a saved setting or an old
// .env keeps working instead of failing at the provider.
var retiredModels = map[string]map[string]string{
	"deepseek": {
		"deepseek-chat":     "deepseek-flash", // discontinued 2026-07-24
		"deepseek-reasoner": "deepseek-v4-pro",
		"deepseek-v4-flash": "deepseek-flash", // legacy name for V4.1 Flash
	},
	"openai": {
		"gpt-5":        "gpt-6-sol", // shut down 2026-12-11
		"gpt-5-mini":   "gpt-6-luna",
		"gpt-4o":       "gpt-6-sol", // shut down 2027-01-14
		"gpt-4o-mini":  "gpt-6-luna",
		"gpt-4.1":      "gpt-6-sol",
		"gpt-4.1-mini": "gpt-6-luna",
		"gpt-4.1-nano": "gpt-6-luna",
		"o3-mini":      "gpt-6-luna",
		// SpinUI offered these two, but OpenAI's docs list no model by either
		// name, only gpt-6.1-sol, gpt-6.1-terra, gpt-6.2-sol and gpt-6.2-astra.
		"gpt-6.1": "gpt-6.2-sol",
		"gpt-6.2": "gpt-6.2-sol",
	},
	"moonshot": {
		"kimi-k2.7-code-highspeed": "kimi-k3.1-pro", // closed to new accounts; K2 retires end of 2026
		"kimi-k2.7-code":           "kimi-k3.1-pro",
	},
	"groq": {
		"llama-3.3-70b-versatile": "openai/gpt-oss-120b", // shut down 2026-08-16 outside Enterprise
		"llama-3.1-8b-instant":    "openai/gpt-oss-20b",
		"qwen/qwen3-32b":          "openai/gpt-oss-120b",
	},
	"openrouter": {
		"anthropic/claude-sonnet-4": "anthropic/claude-sonnet-5.5", // no longer served
		"deepseek/deepseek-chat":    "deepseek/deepseek-v4.1-flash",
		"google/gemini-3.5-flash":   "google/gemini-4-hydrogen",
		"openai/gpt-4o-mini":        "openai/gpt-6-luna",
	},
}

// replaceRetiredModel returns the current model for a retired ID, or model
// unchanged.
func replaceRetiredModel(provider, model string) string {
	if next, ok := retiredModels[provider][strings.TrimSpace(model)]; ok {
		return next
	}
	return model
}
