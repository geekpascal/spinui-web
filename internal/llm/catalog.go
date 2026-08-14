package llm

import "sort"

// modelSpec is a single catalog entry describing a routable sub-model.
//
// This replaces the hardcoded string lists previously embedded in buildPool
// with a single structured source of truth. Routing and cost/latency budgeting
// are capability-aware instead of guessing from model names.
type modelSpec struct {
	Provider string
	Model    string
	Roles    []string          // routing roles this model can serve
	Priority map[string]int    // role -> preference order (lower is preferred)
	Vision   bool              // supports image inputs
	ToolCall bool              // supports tool/function calling
	CostTier int               // 1 = cheap, 2 = mid, 3 = premium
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
	1: {0.30, 0.90},   // cheap tier
	2: {1.00, 4.00},   // mid tier
	3: {3.00, 15.00},  // premium tier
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

// modelCatalog is the full set of models SuiCode can route to. Each entry is
// listed once even when it serves multiple roles; per-role preference is
// encoded in Priority.
var modelCatalog = []modelSpec{
	{Provider: "moonshot", Model: "kimi-k3", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 0, "strong": 2}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "moonshot", Model: "kimi-k2.7-code-highspeed", Roles: []string{"fast"}, Priority: map[string]int{"fast": 2}, Vision: false, ToolCall: true, CostTier: 1},

	{Provider: "gemini", Model: "gemini-3.5-flash", Roles: []string{"vision", "strong", "fast"}, Priority: map[string]int{"vision": 1, "strong": 4, "fast": 5}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "gemini", Model: "gemini-3.1-flash-lite", Roles: []string{"vision", "fast"}, Priority: map[string]int{"vision": 2, "fast": 3}, Vision: true, ToolCall: true, CostTier: 1},
	{Provider: "gemini", Model: "gemini-3.1-pro-preview", Roles: []string{"strong"}, Priority: map[string]int{"strong": 3}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "gemini", Model: "gemini-3-flash-preview", Roles: []string{"fast"}, Priority: map[string]int{"fast": 4}, Vision: true, ToolCall: true, CostTier: 1},

	{Provider: "openai", Model: "gpt-5.6-terra", Roles: []string{"vision"}, Priority: map[string]int{"vision": 3}, Vision: true, ToolCall: true, CostTier: 3},
	{Provider: "openai", Model: "gpt-5.6-sol", Roles: []string{"strong"}, Priority: map[string]int{"strong": 5}, Vision: true, ToolCall: true, CostTier: 3},
	{Provider: "openai", Model: "gpt-5.6-luna", Roles: []string{"fast"}, Priority: map[string]int{"fast": 6}, Vision: false, ToolCall: true, CostTier: 2},

	{Provider: "anthropic", Model: "claude-sonnet-5", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 4, "strong": 6}, Vision: true, ToolCall: true, CostTier: 3},
	{Provider: "anthropic", Model: "claude-haiku-4-5", Roles: []string{"fast"}, Priority: map[string]int{"fast": 7}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 1.00, OutputPriceUSD: 5.00},

	{Provider: "deepseek", Model: "deepseek-v4-pro", Roles: []string{"strong"}, Priority: map[string]int{"strong": 0}, Vision: false, ToolCall: true, CostTier: 2},
	{Provider: "deepseek", Model: "deepseek-reasoner", Roles: []string{"strong"}, Priority: map[string]int{"strong": 1}, Vision: false, ToolCall: true, CostTier: 2, InputPriceUSD: 0.55, OutputPriceUSD: 2.19},
	{Provider: "deepseek", Model: "deepseek-v4-flash", Roles: []string{"fast"}, Priority: map[string]int{"fast": 0}, Vision: false, ToolCall: true, CostTier: 1},
	{Provider: "deepseek", Model: "deepseek-chat", Roles: []string{"fast"}, Priority: map[string]int{"fast": 1}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.27, OutputPriceUSD: 1.10},

	{Provider: "groq", Model: "llama-3.3-70b-versatile", Roles: []string{"fast"}, Priority: map[string]int{"fast": 8}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.59, OutputPriceUSD: 0.79},
	{Provider: "groq", Model: "qwen/qwen3-32b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 9}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.39, OutputPriceUSD: 0.39},

	{Provider: "openrouter", Model: "moonshotai/kimi-k3", Roles: []string{"vision", "strong"}, Priority: map[string]int{"vision": 5, "strong": 7}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "openrouter", Model: "google/gemini-3.5-flash", Roles: []string{"vision"}, Priority: map[string]int{"vision": 6}, Vision: true, ToolCall: true, CostTier: 2},
	{Provider: "openrouter", Model: "anthropic/claude-sonnet-4", Roles: []string{"strong"}, Priority: map[string]int{"strong": 8}, Vision: true, ToolCall: true, CostTier: 3, InputPriceUSD: 3.00, OutputPriceUSD: 15.00},
	{Provider: "openrouter", Model: "deepseek/deepseek-chat", Roles: []string{"fast"}, Priority: map[string]int{"fast": 10}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.27, OutputPriceUSD: 1.10},
	{Provider: "openrouter", Model: "qwen/qwen3-32b", Roles: []string{"fast"}, Priority: map[string]int{"fast": 11}, Vision: false, ToolCall: true, CostTier: 1, InputPriceUSD: 0.39, OutputPriceUSD: 0.39},
	{Provider: "openrouter", Model: "google/gemini-3.1-flash-lite", Roles: []string{"fast"}, Priority: map[string]int{"fast": 12}, Vision: true, ToolCall: true, CostTier: 1},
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
