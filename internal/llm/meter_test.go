package llm

import "testing"

func TestPriceUSDExplicitAndFallback(t *testing.T) {
	// deepseek-flash has explicit prices and must NOT use the tier fallback.
	for _, spec := range modelCatalog {
		if spec.Provider == "deepseek" && spec.Model == "deepseek-flash" {
			in, out := spec.priceUSD()
			if in != 0.30 || out != 1.20 {
				t.Fatalf("deepseek-flash explicit price wrong: got (%v,%v)", in, out)
			}
		}
	}

	// A fictional premium model with no explicit price falls back to tier 3.
	spec := modelSpec{Provider: "x", Model: "y", CostTier: 3}
	in, out := spec.priceUSD()
	if in != 3.00 || out != 15.00 {
		t.Fatalf("tier 3 fallback wrong: got (%v,%v)", in, out)
	}
}

func TestCostUSDFor(t *testing.T) {
	u := &Usage{PromptTokens: 1_000_000, CompletionTokens: 1_000_000}
	cost := costUSDFor("deepseek", "deepseek-flash", u)
	// 0.30 + 1.20 = 1.50
	if cost < 1.49 || cost > 1.51 {
		t.Fatalf("deepseek-flash cost wrong: got %v", cost)
	}

	// Unknown model defaults to cheap tier: 0.30 + 0.90 = 1.20
	unknown := costUSDFor("nope", "nope", u)
	if unknown < 1.19 || unknown > 1.21 {
		t.Fatalf("unknown model cost wrong: got %v", unknown)
	}

	// Prompt cache discounts: claude-sonnet-5-5 input=$2.00/1M, output=$10.00/1M.
	// 100k uncached ($0.20) + 100k cache_write @1.25x ($0.25) + 800k cache_read @0.10x ($0.16) = $0.61.
	cached := costUSDFor("anthropic", "claude-sonnet-5-5", &Usage{
		PromptTokens:             1_000_000,
		CacheCreationInputTokens: 100_000,
		CacheReadInputTokens:     800_000,
		CompletionTokens:         0,
	})
	if cached < 0.60 || cached > 0.62 {
		t.Fatalf("cached input cost = %v, want ~0.61", cached)
	}
}

func TestMeterRecordAndTotal(t *testing.T) {
	resetMeterForTest()
	globalMeter.record(meterKey("a", "b"), 100, 0, 50, 0.5, 120)
	globalMeter.record(meterKey("a", "b"), 200, 0, 100, 1.5, 80)

	if got := globalMeter.totalCostUSD(); got != 2.0 {
		t.Fatalf("total cost = %v, want 2.0", got)
	}
	if got := globalMeter.costFor(meterKey("a", "b")); got != 2.0 {
		t.Fatalf("costFor = %v, want 2.0", got)
	}
	if got := globalMeter.avgLatencyMs(meterKey("a", "b")); got != 100 {
		t.Fatalf("avg latency = %v, want 100", got)
	}
}

func TestBudgetExceeded(t *testing.T) {
	resetMeterForTest()
	t.Setenv("SPINUI_BUDGET_USD", "1.00")
	if globalMeter.budgetExceeded() {
		t.Fatal("fresh meter should not exceed budget")
	}
	globalMeter.record(meterKey("a", "b"), 0, 0, 0, 1.01, 0)
	if !globalMeter.budgetExceeded() {
		t.Fatal("meter exceeding budget should report true")
	}

	// Unset budget → never exceeded.
	t.Setenv("SPINUI_BUDGET_USD", "")
	resetMeterForTest()
	globalMeter.record(meterKey("a", "b"), 0, 0, 0, 999, 0)
	if globalMeter.budgetExceeded() {
		t.Fatal("no budget configured should never be exceeded")
	}
}

func TestRerankCheaper(t *testing.T) {
	premium := &Client{cfg: Config{Provider: "anthropic", Model: "claude-opus-5-5"}} // tier 3
	mid := &Client{cfg: Config{Provider: "gemini", Model: "gemini-4-hydrogen"}}      // tier 2
	cheap := &Client{cfg: Config{Provider: "deepseek", Model: "deepseek-flash"}}     // tier 1

	pool := []*Client{premium, mid, cheap}
	got := rerankCheaper(pool)
	if got[0] != cheap || got[1] != mid || got[2] != premium {
		t.Fatalf("rerankCheaper did not sort by ascending tier: %v, %v, %v",
			got[0].cfg.Model, got[1].cfg.Model, got[2].cfg.Model)
	}
	// The original pool must be untouched.
	if pool[0] != premium || pool[2] != cheap {
		t.Fatal("rerankCheaper mutated the caller's slice")
	}
}
