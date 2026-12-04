package llm

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// costMeter is the process-global cost/latency ledger. Like health.go it is a
// singleton so usage accumulates across turns (the server builds one *Client per
// turn) and the spend budget can actually constrain an entire session.
type costMeter struct {
	mu    sync.Mutex
	state map[string]*meterState
}

type meterState struct {
	PromptTokens     int
	CachedTokens     int // the part of PromptTokens served from the provider's prompt cache
	CompletionTokens int
	TotalTokens      int
	CostUSD          float64
	LatencyMsTotal   int64
	LastLatencyMs    int64
	Requests         int64
}

var globalMeter = newCostMeter()

func newCostMeter() *costMeter {
	return &costMeter{state: make(map[string]*meterState)}
}

// resetMeterForTest clears the global meter (test helper only).
func resetMeterForTest() {
	globalMeter = newCostMeter()
}

// meterKey identifies a model in the meter.
func meterKey(provider, model string) string {
	return provider + "|" + model
}

func (m *costMeter) stateFor(key string) *meterState {
	st, ok := m.state[key]
	if !ok {
		st = &meterState{}
		m.state[key] = st
	}
	return st
}

// record accumulates one request's token/cost/latency for a model. cached is
// the part of prompt the provider served from its prompt cache.
func (m *costMeter) record(key string, prompt, cached, completion int, costUSD float64, latencyMs int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateFor(key)
	st.PromptTokens += prompt
	st.CachedTokens += cached
	st.CompletionTokens += completion
	st.TotalTokens += prompt + completion
	st.CostUSD += costUSD
	st.LatencyMsTotal += latencyMs
	st.LastLatencyMs = latencyMs
	st.Requests++
}

// totalCostUSD returns the process-wide spend recorded so far.
func (m *costMeter) totalCostUSD() float64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var total float64
	for _, st := range m.state {
		total += st.CostUSD
	}
	return total
}

// ModelUsage is one provider/model's accumulated usage, as reported to the UI.
type ModelUsage struct {
	Provider         string  `json:"provider"`
	Model            string  `json:"model"`
	PromptTokens     int     `json:"promptTokens"`
	CachedTokens     int     `json:"cachedTokens"` // the part of PromptTokens read from the provider's prompt cache
	CompletionTokens int     `json:"completionTokens"`
	TotalTokens      int     `json:"totalTokens"`
	CostUSD          float64 `json:"costUSD"`
	Requests         int64   `json:"requests"`
	AvgLatencyMs     float64 `json:"avgLatencyMs"`
}

// UsageSnapshot is the whole cost ledger plus the configured budget.
type UsageSnapshot struct {
	Models       []ModelUsage `json:"models"`
	TotalTokens  int          `json:"totalTokens"`
	TotalCostUSD float64      `json:"totalCostUSD"`
	BudgetUSD    float64      `json:"budgetUSD"` // 0 = no budget configured
	Exceeded     bool         `json:"exceeded"`
}

// MeterSnapshot returns a snapshot of the process-wide cost ledger. The meter
// has been recording since startup but nothing read it back — this is what the
// UI's usage panel is built on. (Named for the meter, not "Usage", because
// Usage is already the per-request token count type.)
func MeterSnapshot() UsageSnapshot {
	globalMeter.mu.Lock()
	snap := UsageSnapshot{Models: make([]ModelUsage, 0, len(globalMeter.state))}
	for key, st := range globalMeter.state {
		provider, model, _ := strings.Cut(key, "|")
		avg := 0.0
		if st.Requests > 0 {
			avg = float64(st.LatencyMsTotal) / float64(st.Requests)
		}
		snap.Models = append(snap.Models, ModelUsage{
			Provider:         provider,
			Model:            model,
			PromptTokens:     st.PromptTokens,
			CachedTokens:     st.CachedTokens,
			CompletionTokens: st.CompletionTokens,
			TotalTokens:      st.TotalTokens,
			CostUSD:          st.CostUSD,
			Requests:         st.Requests,
			AvgLatencyMs:     avg,
		})
		snap.TotalTokens += st.TotalTokens
		snap.TotalCostUSD += st.CostUSD
	}
	globalMeter.mu.Unlock()

	// Stable order so the panel doesn't reshuffle rows between polls — Go
	// randomizes map iteration.
	sort.Slice(snap.Models, func(i, j int) bool {
		if snap.Models[i].CostUSD != snap.Models[j].CostUSD {
			return snap.Models[i].CostUSD > snap.Models[j].CostUSD
		}
		return snap.Models[i].Provider+snap.Models[i].Model < snap.Models[j].Provider+snap.Models[j].Model
	})

	snap.BudgetUSD = budgetUSD()
	snap.Exceeded = snap.BudgetUSD > 0 && snap.TotalCostUSD > snap.BudgetUSD
	return snap
}

// costFor returns the accumulated cost for one provider/model.
func (m *costMeter) costFor(key string) float64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.state[key]
	if !ok {
		return 0
	}
	return st.CostUSD
}

// avgLatencyMs returns the rolling average latency for one provider/model.
func (m *costMeter) avgLatencyMs(key string) float64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.state[key]
	if !ok || st.Requests == 0 {
		return 0
	}
	return float64(st.LatencyMsTotal) / float64(st.Requests)
}

// budgetUSD reads SPINUI_BUDGET_USD, or 0 when unset/unparseable.
func budgetUSD() float64 {
	v := strings.TrimSpace(os.Getenv("SPINUI_BUDGET_USD"))
	if v == "" {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return f
}

// budgetExceeded reports whether a spend budget is configured and already
// exceeded by the process-wide total.
func (m *costMeter) budgetExceeded() bool {
	budget := budgetUSD()
	if budget <= 0 {
		return false
	}
	return m.totalCostUSD() > budget
}

// priceForModel returns (input, output) USD-per-1M-token prices for a
// provider/model, defaulting to the cheap tier when the model is unknown.
func priceForModel(provider, model string) (float64, float64) {
	if provider == LocalProviderID {
		return 0, 0 // runs on this computer
	}
	for _, spec := range modelCatalog {
		if spec.Provider == provider && spec.Model == model {
			return spec.priceUSD()
		}
	}
	fallback := tierPriceUSD[1]
	return fallback[0], fallback[1]
}

// costUSDFor estimates the dollar cost of a usage report on a provider/model,
// accounting for prompt-cache creation (1.25x input) and cache read (0.10x
// input) discounts when reported by the provider.
func costUSDFor(provider, model string, u *Usage) float64 {
	if u == nil {
		return 0
	}
	in, out := priceForModel(provider, model)
	uncachedPrompt := u.PromptTokens - u.CacheCreationInputTokens - u.CacheReadInputTokens
	if uncachedPrompt < 0 {
		uncachedPrompt = 0
	}
	inputUSD := (float64(uncachedPrompt) +
		float64(u.CacheCreationInputTokens)*1.25 +
		float64(u.CacheReadInputTokens)*0.10) / perMillionTokens * in
	outputUSD := float64(u.CompletionTokens) / perMillionTokens * out
	return inputUSD + outputUSD
}

// catalogCostTier returns the catalog CostTier for a provider/model, or 1
// (cheap) when unknown. Used by the router to rerank toward cheaper models.
func catalogCostTier(provider, model string) int {
	for _, spec := range modelCatalog {
		if spec.Provider == provider && spec.Model == model {
			return spec.CostTier
		}
	}
	return 1
}
