// Package llm talks to the supported model-provider APIs.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"spinui/internal/util"
)

// Message is one turn in a conversation.
// Content is always serialized (even when empty) because several providers reject
// assistant/tool messages that omit the content field.
// For user messages, Content can be a string OR a JSON array of content parts
// (text + images) to support vision models.
//
// ReasoningContent holds Kimi / Moonshot (and similar) "preserved thinking".
// It must be round-tripped unchanged on later turns and tool loops for Kimi K3.
type Message struct {
	Role             string     `json:"role"`
	Content          any        `json:"content"` // string or []ContentPart for vision
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	Name             string     `json:"name,omitempty"`
	FinishReason     string     `json:"-"` // Not serialized to API, used internally
	Usage            *Usage     `json:"-"` // Token usage for the request that produced this message

	// claudeBlocks is a Claude reply's content exactly as returned, kept so
	// its thinking blocks can be sent back unchanged in the tool loop.
	claudeBlocks []anthropicContentBlock

	// openaiItems is an OpenAI Responses reply's output exactly as returned,
	// its reasoning items with their encrypted content included, kept so the
	// model's reasoning goes back with the tool results in the tool loop.
	// openaiModel is the model that wrote them: no other model reads them.
	openaiItems []json.RawMessage
	openaiModel string
}

// Usage is the token accounting reported by provider APIs.
type Usage struct {
	PromptTokens             int  `json:"prompt_tokens"`
	CompletionTokens         int  `json:"completion_tokens"`
	TotalTokens              int  `json:"total_tokens"`
	CacheCreationInputTokens int  `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int  `json:"cache_read_input_tokens,omitempty"`
	Estimated                bool `json:"-"` // true when derived from character counts, not the API
}

// EstimateUsage approximates token counts (~4 chars/token) for providers that
// don't report usage. Good enough for efficiency scoring and cost awareness.
func EstimateUsage(messages []Message, reply Message) *Usage {
	promptChars := 0
	for _, m := range messages {
		promptChars += len(MessageString(m)) + len(m.ReasoningContent)
		for _, tc := range m.ToolCalls {
			promptChars += len(tc.Function.Name) + len(tc.Function.Arguments)
		}
	}
	completionChars := len(MessageString(reply)) + len(reply.ReasoningContent)
	for _, tc := range reply.ToolCalls {
		completionChars += len(tc.Function.Name) + len(tc.Function.Arguments)
	}
	u := &Usage{
		PromptTokens:     promptChars / 4,
		CompletionTokens: completionChars / 4,
		Estimated:        true,
	}
	u.TotalTokens = u.PromptTokens + u.CompletionTokens
	return u
}

// ContentPart is a multimodal content block (text or image).
type ContentPart struct {
	Type     string    `json:"type"`                // "text" or "image_url"
	Text     string    `json:"text,omitempty"`      // for "text" type
	ImageURL *ImageURL `json:"image_url,omitempty"` // for "image_url" type
}

// ImageURL holds a vision model image reference.
type ImageURL struct {
	URL    string `json:"url"`              // base64 data URL or https URL
	Detail string `json:"detail,omitempty"` // "low", "high", or "auto"
}

// ToolCall is when the model asks to run a tool.
type ToolCall struct {
	Index        int            `json:"index,omitempty"`
	ID           string         `json:"id,omitempty"`
	Type         string         `json:"type,omitempty"`
	Function     FunctionCall   `json:"function"`
	ExtraContent *ToolCallExtra `json:"extra_content,omitempty"`
}

// ToolCallExtra holds provider-specific tool call metadata.
type ToolCallExtra struct {
	Google *GoogleToolCallExtra `json:"google,omitempty"`
}

// GoogleToolCallExtra preserves Gemini thought signatures across tool turns.
type GoogleToolCallExtra struct {
	ThoughtSignature string `json:"thought_signature,omitempty"`
}

// FunctionCall holds the tool name and JSON arguments.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDefinition describes a tool the model can call.
type ToolDefinition struct {
	Type     string             `json:"type"`
	Function FunctionDefinition `json:"function"`
}

// FunctionDefinition is the schema for one tool.
type FunctionDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Provider describes a model provider users can choose in the UI.
type Provider struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BaseURL      string   `json:"baseUrl"`
	DefaultModel string   `json:"defaultModel"`
	Models       []string `json:"models"`
	EnvKey       string   `json:"envKey"`
	KeyURL       string   `json:"-"` // where to get a key, for `spinui setup`
	NeedsKey     bool     `json:"needsKey"`
	Description  string   `json:"description"`
	Configured   bool     `json:"configured,omitempty"`
	// Retired maps model IDs this provider has shut down to their
	// replacements, so the IDE can move a saved choice forward.
	Retired map[string]string `json:"retired,omitempty"`
	// NoTools lists models that can't call tools (local servers report
	// this), which SpinUI's agent needs.
	NoTools []string `json:"noTools,omitempty"`
}

// Config holds runtime LLM connection settings.
type Config struct {
	Provider    string `json:"provider"`
	APIKey      string `json:"apiKey,omitempty"`
	BaseURL     string `json:"baseUrl"`
	Model       string `json:"model"`
	AutoApprove bool   `json:"autoApprove,omitempty"`
	// ReasoningEffort controls Kimi K3 thinking depth: low | high | max.
	// Omitted for other providers. Prefer low for fast agent tool loops.
	ReasoningEffort string `json:"reasoningEffort,omitempty"`

	// keyEnv names the environment variable APIKey was read from, when the
	// caller did not bring its own key. Each request reads it again (see
	// Client.apiKey), so a key saved while SpinUI runs is the one sent.
	keyEnv string
}

// CleanAPIKey strips what a paste or a hand-edited settings file can wrap
// around an API key: surrounding spaces and line breaks, a byte-order mark
// or zero-width characters, and one pair of matching quotes. Any of them
// left in the header makes the provider reject the key.
func CleanAPIKey(key string) string {
	trim := func(s string) string {
		return strings.TrimFunc(s, func(r rune) bool {
			switch r {
			case '\uFEFF', '\u200B', '\u200C', '\u200D', '\u2060':
				return true
			}
			return unicode.IsSpace(r)
		})
	}
	key = trim(key)
	if n := len(key); n >= 2 && (key[0] == '"' || key[0] == '\'') && key[n-1] == key[0] {
		key = trim(key[1 : n-1])
	}
	return key
}

// Providers returns the providers available in Studio.
func Providers() []Provider {
	out := []Provider{{
		ID:           "suicode",
		Name:         "SuiCode",
		BaseURL:      "",
		DefaultModel: "auto",
		Models:       []string{"auto"},
		EnvKey:       "",
		NeedsKey:     false,
		Description:  "Agentic orchestrator - picks the best configured model per task (Kimi for vision, DeepSeek for complex, fast models for quick).",
	}}
	for _, p := range providerCatalog {
		models := catalogModelsForProvider(p.ID)
		if len(models) == 0 {
			models = []string{p.DefaultModel}
		}
		hasDefault := false
		for _, m := range models {
			if m == p.DefaultModel {
				hasDefault = true
				break
			}
		}
		if !hasDefault {
			models = append([]string{p.DefaultModel}, models...)
		}
		out = append(out, Provider{
			ID:           p.ID,
			Name:         p.Name,
			BaseURL:      p.BaseURL,
			DefaultModel: p.DefaultModel,
			Models:       models,
			EnvKey:       p.EnvKey,
			KeyURL:       p.KeyURL,
			NeedsKey:     p.NeedsKey,
			Description:  p.Description,
			Retired:      retiredModels[p.ID],
		})
	}
	// Local models come from whichever local servers the last probe found
	// (LocalProvider probes again).
	out = append(out, localProvider(cachedLocalModels()))
	return out
}

// DefaultConfig returns the DeepSeek-first configuration.
func DefaultConfig() Config {
	p := providerByID("deepseek")
	return Config{
		Provider: p.ID,
		APIKey:   os.Getenv(p.EnvKey),
		BaseURL:  util.FirstNonEmpty(os.Getenv("DEEPSEEK_BASE_URL"), p.BaseURL),
		Model:    normalizeModel(util.FirstNonEmpty(os.Getenv("DEEPSEEK_MODEL"), p.DefaultModel)),
		// Shell commands wait for the user unless they turn this on themselves.
		AutoApprove: false,
	}
}

// providerBaseURL is where requests for p go when the caller did not bring its
// own key: <PROVIDER>_BASE_URL from the environment, else the provider default.
func providerBaseURL(p Provider) string {
	if p.ID == "deepseek" {
		if v := strings.TrimSpace(os.Getenv("DEEPSEEK_BASE_URL")); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(os.Getenv(strings.ToUpper(p.ID) + "_BASE_URL")); v != "" {
		return v
	}
	return p.BaseURL
}

// ResolveConfig fills defaults and environment keys for a user-selected provider.
//
// A request may name its own base URL only when it also brings its own API
// key. Otherwise the key comes from this machine's environment, and honouring
// a caller-chosen host would post that key to wherever the request pointed.
func ResolveConfig(in Config) (Config, error) {
	providerID := util.FirstNonEmpty(in.Provider, "deepseek")
	p := providerByID(providerID)
	if p.ID != providerID {
		return Config{}, fmt.Errorf("unsupported model provider %q", providerID)
	}

	ownKey := CleanAPIKey(in.APIKey)
	baseURL := providerBaseURL(p)
	if ownKey != "" && strings.TrimSpace(in.BaseURL) != "" {
		baseURL = in.BaseURL
	}

	cfg := Config{
		Provider:        p.ID,
		APIKey:          ownKey,
		BaseURL:         baseURL,
		Model:           normalizeModel(util.FirstNonEmpty(in.Model, p.DefaultModel)),
		AutoApprove:     in.AutoApprove,
		ReasoningEffort: normalizeReasoningEffort(in.ReasoningEffort),
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.Provider == "anthropic" {
		cfg.BaseURL = anthropicBaseURL(cfg.BaseURL)
	}
	if cfg.Provider == "gemini" {
		cfg.Model = migrateGeminiModel(cfg.Model)
	}
	cfg.Model = replaceRetiredModel(cfg.Provider, cfg.Model)
	if cfg.Provider == LocalProviderID {
		if err := resolveLocal(in, &cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}

	if cfg.APIKey == "" && p.EnvKey != "" {
		cfg.APIKey = CleanAPIKey(os.Getenv(p.EnvKey))
		if cfg.APIKey != "" {
			cfg.keyEnv = p.EnvKey
		}
	}
	if cfg.APIKey == "" && p.NeedsKey {
		return Config{}, fmt.Errorf("%s requires an API key. Add it in Settings or set %s", p.Name, p.EnvKey)
	}
	if cfg.APIKey == "" {
		cfg.APIKey = "local"
	}

	return cfg, nil
}

func providerByID(id string) Provider {
	for _, p := range Providers() {
		if p.ID == id {
			return p
		}
	}
	return Providers()[0]
}

// Client calls the selected provider and normalizes its response for the agent.
type Client struct {
	cfg       Config
	http      *http.Client
	router    *suiCodeRouter // non-nil when Provider == "suicode"
	routed    *Client        // sticky sub-client chosen for this turn
	routeInfo RouteDecision  // sticky routing decision for this turn
	failover  []*Client      // ordered fallback candidates (orchestrator only)
	health    *healthScoreboard
	failFast  bool // pool member: give up fast on provider-down so the router can hop
	// learnedBudget is a lower conversation budget, in characters, set once
	// the provider has called a request too long (0 = none; see budget.go).
	learnedBudget atomic.Int64
	// OnFailover is invoked before hopping from one sub-model to another,
	// with the error that made the first one fail.
	OnFailover func(from, to RouteDecision, reason error)
}

// NewClient reads provider config from environment variables.
func NewClient() (*Client, error) {
	cfg, err := ResolveConfig(DefaultConfig())
	if err != nil {
		return nil, err
	}
	return NewClientFromConfig(cfg), nil
}

// NewClientFromConfig builds a client from explicit settings.
func NewClientFromConfig(cfg Config) *Client {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	transport := &http.Transport{
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout(),
	}
	c := &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout:   clientTimeout(),
			Transport: transport,
		},
	}
	c.health = globalHealth
	if cfg.Provider == "suicode" {
		c.router = newSuiCodeRouter()
	}
	return c
}

// apiKey is the key to send now. A key ResolveConfig took from the
// environment is read from it again, so a key the user saves while SpinUI
// runs (spinui setup, Settings) reaches a client that was built earlier.
func (c *Client) apiKey() string {
	if c.cfg.keyEnv != "" {
		if v := CleanAPIKey(os.Getenv(c.cfg.keyEnv)); v != "" {
			return v
		}
	}
	return CleanAPIKey(c.cfg.APIKey)
}

// Config returns the resolved client configuration without exposing the API key.
func (c *Client) Config() Config {
	cfg := c.cfg
	cfg.APIKey = ""
	return cfg
}

// Model returns the configured model name.
func (c *Client) Model() string {
	return c.cfg.Model
}

// RoutedKey returns "provider|model" for the model actually serving this turn:
// the routed sub-model when this client is a SuiCode orchestrator, otherwise
// its own provider/model.
func (c *Client) RoutedKey() string {
	target := c
	if c.routed != nil {
		target = c.routed
	}
	return meterKey(target.cfg.Provider, target.cfg.Model)
}

// RecordUsage accumulates one request's token usage, estimated dollar cost, and
// latency onto the process-global meter. It returns the estimated cost in USD.
func (c *Client) RecordUsage(u *Usage, latencyMs int64) float64 {
	if u == nil {
		return 0
	}
	target := c
	if c.routed != nil {
		target = c.routed
	}
	cost := costUSDFor(target.cfg.Provider, target.cfg.Model, u)
	globalMeter.record(meterKey(target.cfg.Provider, target.cfg.Model),
		u.PromptTokens, u.CacheReadInputTokens, u.CompletionTokens, cost, latencyMs)
	return cost
}

// MeterTotalCostUSD returns the process-wide spend recorded so far.
func (c *Client) MeterTotalCostUSD() float64 { return globalMeter.totalCostUSD() }

// BudgetExceeded reports whether a configured spend budget has been exceeded.
func (c *Client) BudgetExceeded() bool { return globalMeter.budgetExceeded() }

type chatRequest struct {
	Model               string           `json:"model"`
	Messages            []Message        `json:"messages"`
	Tools               []ToolDefinition `json:"tools,omitempty"`
	Stream              bool             `json:"stream,omitempty"`
	MaxTokens           int              `json:"max_tokens,omitempty"`
	MaxCompletionTokens int              `json:"max_completion_tokens,omitempty"`
	ReasoningEffort     string           `json:"reasoning_effort,omitempty"`
	// Thinking enables Preserved Thinking for Kimi K2.7 Code (not used by
	// K3), and switches DeepSeek's thinking off for quick tasks.
	Thinking *thinkingConfig `json:"thinking,omitempty"`
	// Temperature is set for local models only (see localTemperature).
	Temperature *float64 `json:"temperature,omitempty"`
}

// thinkingConfig is the top-level "thinking" field: Moonshot's K2.x block
// (type + keep) and DeepSeek's switch ({"type": "enabled" | "disabled"}).
type thinkingConfig struct {
	Type string `json:"type,omitempty"`
	Keep string `json:"keep,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		Delta        Message `json:"delta"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// chatUsage is a chat-completions usage report. Providers put the prompt
// tokens they served from their cache in different places: DeepSeek in
// prompt_cache_hit_tokens, OpenAI and Kimi in prompt_tokens_details.cached_tokens,
// and some Kimi replies in a top-level cached_tokens. Each is part of
// prompt_tokens.
type chatUsage struct {
	Usage
	PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"`
	PromptTokensDetails  *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CachedTokens int `json:"cached_tokens"`
}

// usage returns the report as a Usage, with cache hits as cache reads.
func (u *chatUsage) usage() *Usage {
	out := u.Usage
	if out.CacheReadInputTokens == 0 {
		switch {
		case u.PromptCacheHitTokens > 0:
			out.CacheReadInputTokens = u.PromptCacheHitTokens
		case u.PromptTokensDetails != nil && u.PromptTokensDetails.CachedTokens > 0:
			out.CacheReadInputTokens = u.PromptTokensDetails.CachedTokens
		case u.CachedTokens > 0:
			out.CacheReadInputTokens = u.CachedTokens
		}
	}
	return &out
}

func (c *Client) maxOutputTokens() int {
	if c.usesKimiCompletions() {
		if v := os.Getenv("KIMI_MAX_OUTPUT_TOKENS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				return n
			}
		}
		// Honor MAX_OUTPUT_TOKENS only when it is large enough for thinking + tools.
		// A generic 8K default would truncate Kimi K3 mid-reasoning.
		if v := os.Getenv("MAX_OUTPUT_TOKENS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 32768 {
				return n
			}
		}
		return 131072
	}
	if v := os.Getenv("MAX_OUTPUT_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 8192
}

func (c *Client) buildChatRequest(messages []Message, tools []ToolDefinition, stream bool) ([]byte, error) {
	return c.buildChatRequestWithMax(messages, tools, stream, c.maxOutputTokens())
}

func (c *Client) buildChatRequestWithMax(messages []Message, tools []ToolDefinition, stream bool, maxTokens int) ([]byte, error) {
	return c.buildChatRequestFor(messages, tools, stream, maxTokens, false)
}

// buildChatRequestFor builds a Chat Completions body. quick marks short side
// tasks (commit messages, titles) that need an answer, not deliberation.
func (c *Client) buildChatRequestFor(messages []Message, tools []ToolDefinition, stream bool, maxTokens int, quick bool) ([]byte, error) {
	if c.cfg.Provider == "gemini" {
		maxTokens = geminiOutputTokens(c.cfg.Model, maxTokens, stream)
	}
	budget := c.historyBudget(messages, tools, maxTokens)
	req := chatRequest{
		Model:    c.cfg.Model,
		Messages: c.normalizeMessagesForAPI(TrimMessagesForBudget(messages, budget)),
		Tools:    tools,
		Stream:   stream,
	}
	if c.cfg.Provider == "openai" && isOpenAIReasoningModel(c.cfg.Model) {
		req.MaxCompletionTokens = maxTokens
		// From GPT-5.4 on, Chat Completions accepts function tools only with
		// reasoning_effort "none" (any other value is rejected when tools are
		// sent), and max_tokens is deprecated in favour of
		// max_completion_tokens.
		req.ReasoningEffort = "none"
	} else if c.usesKimiCompletions() {
		c.applyKimiRequestOptions(&req, maxTokens)
	} else {
		req.MaxTokens = maxTokens
	}
	if c.cfg.Provider == LocalProviderID {
		if t, ok := localTemperature(); ok {
			req.Temperature = &t
		}
	}
	if quick && c.cfg.Provider == "deepseek" {
		// DeepSeek's V4 models think by default. On a commit message that
		// reasoning can outlast the caller's deadline or use up the small
		// token budget before any answer, so switch it off for quick tasks.
		req.Thinking = &thinkingConfig{Type: "disabled"}
	}
	return json.Marshal(req)
}

// roomForReasoning raises a reply limit sized for the answer alone, for a model
// whose reasoning counts toward it: that limit can be used up before any of the
// answer is written.
func roomForReasoning(requested int, stream bool) int {
	floor := 16000 // non-streaming requests stay short enough to avoid HTTP timeouts
	if stream {
		floor = 32000
	}
	return max(requested, floor)
}

// geminiOutputTokens leaves room for reasoning in Gemini 4 and Helium, which
// think at high effort unless told otherwise.
func geminiOutputTokens(model string, requested int, stream bool) int {
	m := strings.ToLower(strings.TrimSpace(model))
	if !strings.HasPrefix(m, "gemini-4") && !strings.HasPrefix(m, "gemini-helium") {
		return requested
	}
	return roomForReasoning(requested, stream)
}

// isOpenAIReasoningModel reports whether an OpenAI model is from the GPT-5 or
// GPT-6 families, which take max_completion_tokens and reasoning_effort.
func isOpenAIReasoningModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(m, "gpt-5") || strings.HasPrefix(m, "gpt-6")
}

// normalizeMessagesForAPI ensures every message has a content field providers accept.
// Assistant messages with tool calls get Content: "" to satisfy providers that require
// the field to exist (e.g. DeepSeek, Gemini). Tool messages with empty content get
// "(no output)" for the same reason. Non-vision models receive flattened text content.
func (c *Client) normalizeMessagesForAPI(messages []Message) []Message {
	out := make([]Message, len(messages))
	for i, m := range messages {
		out[i] = m
		if !SupportsVision(c.cfg) {
			out[i].Content = flattenVisionContent(out[i].Content)
		}
		// Tool messages must always have string content
		if out[i].Role == "tool" {
			switch c := m.Content.(type) {
			case string:
				if c == "" {
					out[i].Content = "(no output)"
				}
			case nil:
				out[i].Content = "(no output)"
			}
		}
		// Assistant messages with tool calls must have the content field present.
		// Many providers (DeepSeek, Gemini) reject requests where an assistant
		// message with tool_calls omits content entirely.
		if out[i].Role == "assistant" && len(out[i].ToolCalls) > 0 {
			if out[i].Content == nil {
				out[i].Content = ""
			}
			// Also ensure string content (not []ContentPart) for assistant tool-call messages
			if _, ok := out[i].Content.(string); !ok {
				out[i].Content = ""
			}
		}
	}
	return out
}

// Chat sends messages and returns the full response (non-streaming).
func (c *Client) Chat(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	return c.ChatWithRetry(ctx, messages, tools, nil)
}

// ChatWithRetry is Chat with automatic retries and optional retry notifications.
func (c *Client) ChatWithRetry(ctx context.Context, messages []Message, tools []ToolDefinition, onRetry RetryCallback) (Message, error) {
	if c.router != nil {
		if _, err := c.orchestratorTarget(messages); err != nil {
			return Message{}, err
		}
		return failover(ctx, c, func(sub *Client) (Message, error) {
			return sub.ChatWithRetry(ctx, messages, tools, onRetry)
		})
	}
	maxAttempts := maxRetryAttempts()
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if onRetry != nil {
				onRetry(attempt, maxAttempts, lastErr)
			}
			select {
			case <-ctx.Done():
				return Message{}, ctx.Err()
			case <-time.After(retryBackoff(attempt, lastErr)):
			}
			// Circuit breaker: stop hammering a rate-limited / 5xx provider.
			if !c.healthAvailable() && (isRateLimitError(lastErr) || isServerError(lastErr)) {
				return Message{}, c.wrapError(fmt.Errorf("%v (provider in cooldown, gave up after %d attempts)", lastErr, attempt))
			}
		}

		msg, err := c.trimToFit(messages, tools, func() (Message, error) {
			return c.withLocalToolCalls(ctx, tools, nil, func(ctx context.Context, _ func(Message)) (Message, error) {
				return c.chatOnce(ctx, messages, tools)
			})
		})
		if err == nil {
			c.recordHealthSuccess()
			return msg, nil
		}
		lastErr = err
		// A failure caused by the caller's own deadline or cancel is not the
		// provider's fault, so it doesn't count against its health.
		if failoverEligible(err) && ctx.Err() == nil {
			c.recordHealthFailure(err)
		}
		if c.failFast && providerDownError(err) {
			return msg, c.wrapError(err)
		}
		if !isRetryableError(err) {
			return msg, c.wrapError(err)
		}
	}
	return Message{}, c.wrapError(fmt.Errorf("%v (failed after %d attempts)", lastErr, maxAttempts))
}

func (c *Client) chatOnce(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	if c.cfg.Provider == "anthropic" {
		return c.anthropicChatOnce(ctx, messages, tools)
	}
	if c.usesOllamaNative() {
		return c.ollamaChatOnce(ctx, messages, tools, c.maxOutputTokens(), nil)
	}
	if c.usesOpenAIResponses() {
		return c.openaiResponsesChatOnce(ctx, messages, tools)
	}
	body, err := c.buildChatRequest(messages, tools, false)
	if err != nil {
		return Message{}, err
	}

	req, err := c.newRequest(ctx, body)
	if err != nil {
		return Message{}, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Message{}, err
	}
	if resp.StatusCode >= 400 {
		return Message{}, withRetryAfter(resp, fmt.Errorf("%s API error %d: %s", c.cfg.Provider, resp.StatusCode, string(raw)))
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Message{}, err
	}
	if parsed.Error != nil {
		return Message{}, fmt.Errorf("%s API error: %s", c.cfg.Provider, parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return Message{}, fmt.Errorf("%s returned no choices", c.cfg.Provider)
	}

	msg := parsed.Choices[0].Message
	if parsed.Usage != nil && parsed.Usage.TotalTokens > 0 {
		msg.Usage = parsed.Usage.usage()
	} else {
		msg.Usage = EstimateUsage(messages, msg)
	}
	return msg, nil
}

// QuickComplete sends a short system+user prompt and returns plain text (no tools).
func (c *Client) QuickComplete(ctx context.Context, system, user string, maxTokens int) (string, error) {
	if c.router != nil {
		if _, err := c.orchestratorTarget([]Message{{Role: "user", Content: user}}); err != nil {
			return "", err
		}
		return failover(ctx, c, func(sub *Client) (string, error) {
			return sub.QuickComplete(ctx, system, user, maxTokens)
		})
	}
	if maxTokens <= 0 {
		maxTokens = 64
	}
	maxAttempts := maxRetryAttempts()
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(retryBackoff(attempt, lastErr)):
			}
			// Circuit breaker: stop hammering a rate-limited / 5xx provider.
			if !c.healthAvailable() && (isRateLimitError(lastErr) || isServerError(lastErr)) {
				return "", fmt.Errorf("%v (provider in cooldown, gave up after %d attempts)", lastErr, attempt)
			}
		}

		text, err := c.quickCompleteOnce(ctx, system, user, maxTokens)
		if err == nil {
			c.recordHealthSuccess()
			return text, nil
		}
		lastErr = err
		// A failure caused by the caller's own deadline or cancel is not the
		// provider's fault, so it doesn't count against its health.
		if failoverEligible(err) && ctx.Err() == nil {
			c.recordHealthFailure(err)
		}
		if c.failFast && providerDownError(err) {
			return "", err
		}
		if !isRetryableError(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("%v (failed after %d attempts)", lastErr, maxAttempts)
}

func (c *Client) quickCompleteOnce(ctx context.Context, system, user string, maxTokens int) (string, error) {
	if c.cfg.Provider == "anthropic" {
		return c.anthropicQuickCompleteOnce(ctx, system, user, maxTokens)
	}
	if c.usesOllamaNative() {
		msg, err := c.ollamaChatOnce(ctx, []Message{{Role: "system", Content: system}, {Role: "user", Content: user}}, nil, maxTokens, nil)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(MessageString(msg)), nil
	}
	if c.usesOpenAIResponses() {
		return c.openaiResponsesQuickCompleteOnce(ctx, system, user, maxTokens)
	}
	msgs := []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
	body, err := c.buildChatRequestFor(msgs, nil, false, maxTokens, true)
	if err != nil {
		return "", err
	}

	req, err := c.newRequest(ctx, body)
	if err != nil {
		return "", err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", withRetryAfter(resp, fmt.Errorf("%s API error %d: %s", c.cfg.Provider, resp.StatusCode, string(raw)))
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("%s API error: %s", c.cfg.Provider, parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("%s returned no choices", c.cfg.Provider)
	}

	return strings.TrimSpace(MessageString(parsed.Choices[0].Message)), nil
}

// StreamChat sends messages and calls onChunk for each incoming token or tool call.
func (c *Client) StreamChat(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(Message), onRetry RetryCallback) (Message, error) {
	if c.router != nil {
		if _, err := c.orchestratorTarget(messages); err != nil {
			return Message{}, err
		}
		return failover(ctx, c, func(sub *Client) (Message, error) {
			return sub.StreamChat(ctx, messages, tools, onChunk, onRetry)
		})
	}
	maxAttempts := maxRetryAttempts()
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if onRetry != nil {
				onRetry(attempt, maxAttempts, lastErr)
			}
			select {
			case <-ctx.Done():
				return Message{}, ctx.Err()
			case <-time.After(retryBackoff(attempt, lastErr)):
			}
			// Circuit breaker: stop hammering a rate-limited / 5xx provider.
			if !c.healthAvailable() && (isRateLimitError(lastErr) || isServerError(lastErr)) {
				return Message{}, c.wrapError(fmt.Errorf("%v (provider in cooldown, gave up after %d attempts)", lastErr, attempt))
			}
		}

		streamed := 0
		wrapped := func(delta Message) {
			streamed += len(MessageString(delta)) + len(delta.ReasoningContent)
			for _, tc := range delta.ToolCalls {
				streamed += len(tc.Function.Name) + len(tc.Function.Arguments)
			}
			if onChunk != nil {
				onChunk(delta)
			}
		}
		msg, err := c.trimToFit(messages, tools, func() (Message, error) {
			return c.withLocalToolCalls(ctx, tools, wrapped, func(ctx context.Context, onChunk func(Message)) (Message, error) {
				return c.streamChatOnce(ctx, messages, tools, onChunk)
			})
		})
		if err == nil {
			c.recordHealthSuccess()
			return msg, nil
		}
		lastErr = err
		// A failure caused by the caller's own deadline or cancel is not the
		// provider's fault, so it doesn't count against its health.
		if failoverEligible(err) && ctx.Err() == nil {
			c.recordHealthFailure(err)
		}
		// Skip re-stream: if we already delivered significant output, keep
		// the partial message instead of starting over and double-charging.
		if streamed >= streamKeepThreshold && isRetryableError(err) {
			if msg.FinishReason == "" {
				msg.FinishReason = "length"
			}
			return msg, nil
		}
		if c.failFast && providerDownError(err) {
			return msg, c.wrapError(err)
		}
		if !isRetryableError(err) {
			return msg, c.wrapError(err)
		}
	}
	return Message{}, c.wrapError(fmt.Errorf("%v (failed after %d attempts)", lastErr, maxAttempts))
}

func (c *Client) streamChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(Message)) (Message, error) {
	if c.cfg.Provider == "anthropic" {
		return c.anthropicStreamChatOnce(ctx, messages, tools, onChunk)
	}
	if c.usesOllamaNative() {
		return c.ollamaChatOnce(ctx, messages, tools, c.maxOutputTokens(), onChunk)
	}
	if c.usesOpenAIResponses() {
		return c.openaiResponsesStreamChatOnce(ctx, messages, tools, onChunk)
	}
	body, err := c.buildChatRequest(messages, tools, true)
	if err != nil {
		return Message{}, err
	}

	req, err := c.newRequest(ctx, body)
	if err != nil {
		return Message{}, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return Message{}, withRetryAfter(resp, fmt.Errorf("%s API error %d: %s", c.cfg.Provider, resp.StatusCode, string(raw)))
	}

	fullMsg := Message{Role: "assistant"}
	finishReason := ""
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk chatResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		// Some providers (DeepSeek, OpenAI with stream_options) report token
		// usage in the final stream chunk, which may have no choices.
		if chunk.Usage != nil && chunk.Usage.TotalTokens > 0 {
			fullMsg.Usage = chunk.Usage.usage()
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}

		delta := choice.Delta
		if delta.ReasoningContent != "" {
			fullMsg.ReasoningContent += delta.ReasoningContent
		}
		if delta.Content != nil {
			// Content can be string or []ContentPart for vision responses
			if s, ok := delta.Content.(string); ok {
				fullMsg.Content = msgContentString(fullMsg.Content) + s
			}
		}
		if len(delta.ToolCalls) > 0 {
			mergeToolCalls(&fullMsg, delta.ToolCalls)
		}
		if onChunk != nil {
			// Normalize delta content to string for the callback.
			// Reasoning deltas are forwarded so the UI can show thinking
			// without mixing them into the final answer stream.
			normalized := delta
			if s, ok := delta.Content.(string); ok {
				normalized.Content = s
			}
			onChunk(normalized)
		}
	}

	if err := scanner.Err(); err != nil {
		fullMsg.FinishReason = finishReason
		return fullMsg, err
	}
	// We intentionally do NOT fall back to a blocking c.Chat() here.
	// If the JSON is invalid due to truncation, returning the partial message
	// allows the agent loop's trySalvageFileWrite to instantly rescue the
	// written content instead of stalling the user for 60 seconds on a blind retry.
	fullMsg.FinishReason = finishReason
	if fullMsg.Usage == nil {
		fullMsg.Usage = EstimateUsage(messages, fullMsg)
	}
	return fullMsg, nil
}

// msgContentString extracts a string from the Message.Content field.
func msgContentString(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []ContentPart:
		for _, p := range v {
			if p.Type == "text" {
				return p.Text
			}
		}
		return ""
	default:
		return ""
	}
}

func (c *Client) wrapError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "unexpected eof") || strings.Contains(lower, "eof") {
		return fmt.Errorf("%s: connection closed unexpectedly — try again", c.cfg.Provider)
	}
	if strings.HasPrefix(msg, "Post \"") {
		if idx := strings.LastIndex(msg, ": "); idx > 0 {
			return fmt.Errorf("%s: %s", c.cfg.Provider, strings.TrimSpace(msg[idx+2:]))
		}
	}
	return err
}

func (c *Client) newRequest(ctx context.Context, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey())
	req.Header.Set("HTTP-Referer", "http://localhost")
	req.Header.Set("X-Title", "Go Coding Agent")
	return req, nil
}

func mergeToolCalls(msg *Message, deltas []ToolCall) {
	for i, delta := range deltas {
		idx := delta.Index
		if i > 0 && idx == 0 {
			idx = i
		}
		for len(msg.ToolCalls) <= idx {
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{Type: "function"})
		}
		cur := &msg.ToolCalls[idx]
		if delta.ID != "" {
			cur.ID += delta.ID
		}
		if delta.Type != "" && cur.Type == "" {
			cur.Type = delta.Type
		}
		if cur.Type == "" {
			cur.Type = "function"
		}
		if delta.Function.Name != "" {
			cur.Function.Name += delta.Function.Name
		}
		if delta.Function.Arguments != "" {
			cur.Function.Arguments += delta.Function.Arguments
		}
		mergeToolCallExtra(cur, delta.ExtraContent)
	}
}

func mergeToolCallExtra(cur *ToolCall, delta *ToolCallExtra) {
	if delta == nil {
		return
	}
	if cur.ExtraContent == nil {
		cur.ExtraContent = delta
		return
	}
	if delta.Google != nil && delta.Google.ThoughtSignature != "" {
		if cur.ExtraContent.Google == nil {
			cur.ExtraContent.Google = &GoogleToolCallExtra{}
		}
		cur.ExtraContent.Google.ThoughtSignature = delta.Google.ThoughtSignature
	}
}

// normalizeModel fixes accidental exact duplication (e.g. "deepseek-v4-prodeepseek-v4-pro").
func normalizeModel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	n := len(model)
	if n%2 == 0 {
		half := n / 2
		if model[:half] == model[half:] {
			return model[:half]
		}
	}
	return model
}

// migrateGeminiModel remaps Gemini 1.x/2.x IDs, which Google blocks for new API
// keys, to Gemini 4. Any other Gemini ID passes through: newer names, such as
// gemini-helium, carry no version number.
func migrateGeminiModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	old := strings.HasPrefix(m, "gemini-1.") || strings.HasPrefix(m, "gemini-2.") ||
		strings.HasPrefix(m, "gemini-pro") || strings.HasPrefix(m, "gemini-flash")
	switch {
	case m == "", strings.HasPrefix(m, "gemini-") && !old:
		return model
	case strings.Contains(m, "pro"):
		return "gemini-4-neon"
	default:
		return "gemini-4-hydrogen"
	}
}

// BuildVisionMessage creates a user message with optional images for vision models.
// If no images are provided, it returns a plain string-content message.
func BuildVisionMessage(text string, images []StoredImage) Message {
	if len(images) == 0 {
		return Message{Role: "user", Content: text}
	}

	parts := make([]ContentPart, 0, len(images)+1)
	if text != "" {
		parts = append(parts, ContentPart{Type: "text", Text: text})
	}
	for _, img := range images {
		detail := "auto"
		if img.Detail != "" {
			detail = img.Detail
		}
		parts = append(parts, ContentPart{
			Type: "image_url",
			ImageURL: &ImageURL{
				URL:    img.DataURL,
				Detail: detail,
			},
		})
	}
	return Message{Role: "user", Content: parts}
}

// StoredImage is metadata about an uploaded image for vision models.
type StoredImage struct {
	Path     string `json:"path"`
	DataURL  string `json:"dataUrl"` // base64 data URL for the API
	MimeType string `json:"mimeType"`
	Detail   string `json:"detail,omitempty"` // "low", "high", or "auto"
}

// MessageString extracts a string from a Message's Content field.
// For plain text messages, returns the content as a string.
// For multimodal (vision) messages, returns the first text part.
func MessageString(msg Message) string {
	switch v := msg.Content.(type) {
	case string:
		return v
	case []ContentPart:
		for _, p := range v {
			if p.Type == "text" {
				return p.Text
			}
		}
		return ""
	case nil:
		return ""
	default:
		return ""
	}
}
