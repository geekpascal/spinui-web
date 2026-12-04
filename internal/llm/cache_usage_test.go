package llm

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Each provider reports the prompt tokens it served from its cache in its own
// field; all of them end up as cache reads.
func TestChatReadsPromptCacheHits(t *testing.T) {
	cases := []struct {
		name  string
		usage string
		want  int
	}{
		{"DeepSeek", `{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010,"prompt_cache_hit_tokens":768,"prompt_cache_miss_tokens":232}`, 768},
		{"OpenAI and Kimi", `{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010,"prompt_tokens_details":{"cached_tokens":512}}`, 512},
		{"Kimi, top level", `{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010,"cached_tokens":256}`, 256},
		{"no cache", `{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":%s}`, tc.usage)
			}))
			defer srv.Close()
			c := NewClientFromConfig(Config{Provider: "deepseek", BaseURL: srv.URL, Model: "deepseek-flash", APIKey: "x"})
			c.health = newHealthScoreboard()

			msg, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if msg.Usage == nil || msg.Usage.Estimated {
				t.Fatalf("want the reported usage, got %+v", msg.Usage)
			}
			if msg.Usage.PromptTokens != 1000 || msg.Usage.CacheReadInputTokens != tc.want {
				t.Fatalf("want 1000 prompt tokens with %d from the cache, got %+v", tc.want, msg.Usage)
			}
		})
	}
}

// DeepSeek streams its usage, cache hits included, in the last chunk, which
// has no choices.
func TestStreamChatReadsPromptCacheHits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":10,\"total_tokens\":1010,\"prompt_cache_hit_tokens\":768,\"prompt_cache_miss_tokens\":232}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	c := NewClientFromConfig(Config{Provider: "deepseek", BaseURL: srv.URL, Model: "deepseek-flash", APIKey: "x"})
	c.health = newHealthScoreboard()

	msg, err := c.StreamChat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil, func(Message) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Usage == nil || msg.Usage.PromptTokens != 1000 || msg.Usage.CacheReadInputTokens != 768 {
		t.Fatalf("want 1000 prompt tokens with 768 from the cache, got %+v", msg.Usage)
	}
}

// The meter counts cache hits per model for the Usage panel, and prices them
// as cache reads.
func TestRecordUsageCountsCachedTokens(t *testing.T) {
	resetMeterForTest()
	defer resetMeterForTest()
	c := NewClientFromConfig(Config{Provider: "deepseek", Model: "deepseek-flash", APIKey: "x"})

	cost := c.RecordUsage(&Usage{PromptTokens: 1000, CompletionTokens: 10, TotalTokens: 1010, CacheReadInputTokens: 800}, 5)
	in, out := priceForModel("deepseek", "deepseek-flash")
	want := (200+800*0.10)/perMillionTokens*in + 10/perMillionTokens*out
	if math.Abs(cost-want) > 1e-12 {
		t.Fatalf("cost = %g, want %g (800 tokens at the cache-read price)", cost, want)
	}
	snap := MeterSnapshot()
	if len(snap.Models) != 1 || snap.Models[0].PromptTokens != 1000 || snap.Models[0].CachedTokens != 800 {
		t.Fatalf("want one model with 1000 prompt tokens, 800 cached; got %+v", snap.Models)
	}
}
