package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const anthropicAPIVersion = "2023-06-01"

// anthropicBaseURL adds /v1 to an Anthropic base URL that has no path.
// Anthropic's SDKs and Claude Code take ANTHROPIC_BASE_URL without it (such
// as https://api.anthropic.com, which Claude Code exports to the commands it
// runs) and add /v1 themselves. SpinUI posts to BaseURL+"/messages", so such
// a URL would reach /messages and get a 404. A URL with a path (".../v1", or
// a proxy's own path) is left as it is.
func anthropicBaseURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return raw
	}
	if u.Path != "" && u.Path != "/" {
		return raw
	}
	u.Path, u.RawPath = "/v1", ""
	return u.String()
}

type anthropicCacheControl struct {
	Type string `json:"type"`
}

var ephemeralCacheControl = &anthropicCacheControl{Type: "ephemeral"}

type anthropicSystemBlock struct {
	Type         string                 `json:"type"`
	Text         string                 `json:"text"`
	CacheControl *anthropicCacheControl `json:"cache_control,omitempty"`
}

type anthropicRequest struct {
	Model        string                 `json:"model"`
	MaxTokens    int                    `json:"max_tokens"`
	System       []anthropicSystemBlock `json:"system,omitempty"`
	Messages     []anthropicMessage     `json:"messages"`
	Tools        []anthropicTool        `json:"tools,omitempty"`
	Stream       bool                   `json:"stream,omitempty"`
	Thinking     *anthropicThinking     `json:"thinking,omitempty"`
	OutputConfig *anthropicOutputConfig `json:"output_config,omitempty"`
	// Fallbacks "default" lets Anthropic re-run a request its safety
	// classifiers decline on a model it picks for that refusal category.
	Fallbacks string `json:"fallbacks,omitempty"`
}

type anthropicThinking struct {
	Type         string                 `json:"type"`
	Display      string                 `json:"display,omitempty"`
	BlockBinding *anthropicBlockBinding `json:"block_binding,omitempty"`
}

type anthropicBlockBinding struct {
	PrefixMismatchBehavior string `json:"prefix_mismatch_behavior"`
}

type anthropicOutputConfig struct {
	Effort string `json:"effort,omitempty"`
}

type anthropicMessage struct {
	Role    string                  `json:"role"`
	Content []anthropicContentBlock `json:"content"`
}

type anthropicContentBlock struct {
	Type         string                 `json:"type"`
	Text         string                 `json:"text,omitempty"`
	Source       *anthropicImageSource  `json:"source,omitempty"`
	ID           string                 `json:"id,omitempty"`
	Name         string                 `json:"name,omitempty"`
	Input        json.RawMessage        `json:"input,omitempty"`
	ToolUseID    string                 `json:"tool_use_id,omitempty"`
	Content      string                 `json:"content,omitempty"`
	CacheControl *anthropicCacheControl `json:"cache_control,omitempty"`

	// raw is the block exactly as the API sent it. Blocks SpinUI does not
	// build itself (thinking, redacted_thinking, fallback) are sent back
	// from raw, unchanged, as the API requires.
	raw json.RawMessage
}

func (b anthropicContentBlock) MarshalJSON() ([]byte, error) {
	if len(b.raw) > 0 {
		return b.raw, nil
	}
	type plain anthropicContentBlock
	return json.Marshal(plain(b))
}

func (b *anthropicContentBlock) UnmarshalJSON(data []byte) error {
	type plain anthropicContentBlock
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*b = anthropicContentBlock(p)
	b.raw = append(json.RawMessage(nil), data...)
	return nil
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

type anthropicTool struct {
	Name         string                 `json:"name"`
	Description  string                 `json:"description,omitempty"`
	InputSchema  map[string]any         `json:"input_schema"`
	CacheControl *anthropicCacheControl `json:"cache_control,omitempty"`
}

type anthropicUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens,omitempty"`
}

type anthropicError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type anthropicResponse struct {
	Content     []anthropicContentBlock `json:"content"`
	StopReason  string                  `json:"stop_reason"`
	StopDetails *anthropicStopDetails   `json:"stop_details,omitempty"`
	Usage       anthropicUsage          `json:"usage"`
	Error       *anthropicError         `json:"error,omitempty"`
}

type anthropicStopDetails struct {
	Category string `json:"category"`
}

type anthropicStreamEvent struct {
	Type         string                `json:"type"`
	Index        int                   `json:"index"`
	Message      *anthropicResponse    `json:"message,omitempty"`
	ContentBlock anthropicContentBlock `json:"content_block"`
	Delta        struct {
		Type        string                `json:"type"`
		Text        string                `json:"text,omitempty"`
		Thinking    string                `json:"thinking,omitempty"`
		Signature   string                `json:"signature,omitempty"`
		PartialJSON string                `json:"partial_json,omitempty"`
		StopReason  string                `json:"stop_reason,omitempty"`
		StopDetails *anthropicStopDetails `json:"stop_details,omitempty"`
	} `json:"delta"`
	Usage anthropicUsage  `json:"usage"`
	Error *anthropicError `json:"error,omitempty"`
}

func (c *Client) buildAnthropicRequest(messages []Message, tools []ToolDefinition, stream bool, maxTokens int) ([]byte, error) {
	body, _, err := c.buildAnthropicRequestWith(messages, tools, stream, maxTokens, false)
	return body, err
}

// buildAnthropicRequestWith returns the request body and the beta values the
// request relies on (sent as the anthropic-beta header). quick marks short
// side tasks (titles, commit messages), which run at low effort.
func (c *Client) buildAnthropicRequestWith(messages []Message, tools []ToolDefinition, stream bool, maxTokens int, quick bool) ([]byte, []string, error) {
	if maxTokens <= 0 {
		maxTokens = c.maxOutputTokens()
	}
	profile := claudeProfileFor(c.cfg.Model)
	req := anthropicRequest{
		Model:     c.cfg.Model,
		MaxTokens: profile.maxTokens(maxTokens, stream),
		Stream:    stream,
	}
	betas := c.applyClaudeProfile(&req, profile, quick)

	var system []string
	budget := c.historyBudget(messages, tools, req.MaxTokens)
	for _, message := range TrimMessagesForBudget(messages, budget) {
		if message.Role == "system" {
			if text := strings.TrimSpace(MessageString(message)); text != "" {
				system = append(system, text)
			}
			continue
		}

		role, blocks := anthropicBlocksForMessage(message)
		if role == "" || len(blocks) == 0 {
			continue
		}
		appendAnthropicMessage(&req.Messages, role, blocks)
	}
	if sysText := strings.Join(system, "\n\n"); sysText != "" {
		block := anthropicSystemBlock{Type: "text", Text: sysText}
		if !quick {
			block.CacheControl = ephemeralCacheControl
		}
		req.System = []anthropicSystemBlock{block}
	}

	for _, tool := range tools {
		schema := tool.Function.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		req.Tools = append(req.Tools, anthropicTool{
			Name:        tool.Function.Name,
			Description: tool.Function.Description,
			InputSchema: schema,
		})
	}
	if !quick {
		// Cache breakpoints: system prompt (above), end of tool schemas, and
		// the latest user/tool-result turn so multi-step agent loops reuse the
		// cached prefix across consecutive steps.
		if len(req.Tools) > 0 {
			req.Tools[len(req.Tools)-1].CacheControl = ephemeralCacheControl
		}
		markLastUserMessageCacheable(req.Messages)
	}

	body, err := json.Marshal(req)
	return body, betas, err
}

// markLastUserMessageCacheable adds an ephemeral prompt-cache breakpoint to
// the final cacheable block of the most recent user message (which also holds
// tool_result blocks in Anthropic's Messages API).
func markLastUserMessageCacheable(messages []anthropicMessage) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		for j := len(messages[i].Content) - 1; j >= 0; j-- {
			b := &messages[i].Content[j]
			if len(b.raw) > 0 {
				continue
			}
			switch b.Type {
			case "text", "tool_result", "image":
				b.CacheControl = ephemeralCacheControl
				return
			}
		}
	}
}

func anthropicBlocksForMessage(message Message) (string, []anthropicContentBlock) {
	switch message.Role {
	case "tool":
		content := MessageString(message)
		if content == "" {
			content = "(no output)"
		}
		return "user", []anthropicContentBlock{{
			Type:      "tool_result",
			ToolUseID: message.ToolCallID,
			Content:   content,
		}}
	case "assistant":
		if saved := savedAnthropicBlocks(message); saved != nil {
			return "assistant", saved
		}
		blocks := anthropicContentBlocks(message.Content)
		for _, call := range message.ToolCalls {
			input := json.RawMessage(call.Function.Arguments)
			if len(input) == 0 || !json.Valid(input) {
				input = json.RawMessage(`{}`)
			}
			blocks = append(blocks, anthropicContentBlock{
				Type:  "tool_use",
				ID:    call.ID,
				Name:  call.Function.Name,
				Input: input,
			})
		}
		return "assistant", blocks
	case "user":
		return "user", anthropicContentBlocks(message.Content)
	default:
		return "", nil
	}
}

func anthropicContentBlocks(content any) []anthropicContentBlock {
	switch value := content.(type) {
	case string:
		if value == "" {
			return nil
		}
		return []anthropicContentBlock{{Type: "text", Text: value}}
	case []ContentPart:
		blocks := make([]anthropicContentBlock, 0, len(value))
		for _, part := range value {
			switch part.Type {
			case "text":
				if part.Text != "" {
					blocks = append(blocks, anthropicContentBlock{Type: "text", Text: part.Text})
				}
			case "image_url":
				if part.ImageURL == nil {
					continue
				}
				if source := anthropicImageSourceFromURL(part.ImageURL.URL); source != nil {
					blocks = append(blocks, anthropicContentBlock{Type: "image", Source: source})
				}
			}
		}
		return blocks
	default:
		return nil
	}
}

func anthropicImageSourceFromURL(raw string) *anthropicImageSource {
	if strings.HasPrefix(raw, "data:") {
		header, data, ok := strings.Cut(strings.TrimPrefix(raw, "data:"), ",")
		if !ok || !strings.HasSuffix(header, ";base64") || data == "" {
			return nil
		}
		return &anthropicImageSource{
			Type:      "base64",
			MediaType: strings.TrimSuffix(header, ";base64"),
			Data:      data,
		}
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return &anthropicImageSource{Type: "url", URL: raw}
	}
	return nil
}

func appendAnthropicMessage(messages *[]anthropicMessage, role string, blocks []anthropicContentBlock) {
	if len(*messages) > 0 && (*messages)[len(*messages)-1].Role == role {
		last := &(*messages)[len(*messages)-1]
		last.Content = append(last.Content, blocks...)
		return
	}
	*messages = append(*messages, anthropicMessage{Role: role, Content: blocks})
}

func (c *Client) newAnthropicRequest(ctx context.Context, body []byte, betas []string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey())
	req.Header.Set("anthropic-version", anthropicAPIVersion)
	if len(betas) > 0 {
		req.Header.Set("anthropic-beta", strings.Join(betas, ","))
	}
	return req, nil
}

func (c *Client) anthropicChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	return c.anthropicChatOnceWithMax(ctx, messages, tools, c.maxOutputTokens())
}

func (c *Client) anthropicChatOnceWithMax(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int) (Message, error) {
	return c.anthropicChatOnceWith(ctx, messages, tools, maxTokens, false)
}

func (c *Client) anthropicChatOnceWith(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int, quick bool) (Message, error) {
	body, betas, err := c.buildAnthropicRequestWith(messages, tools, false, maxTokens, quick)
	if err != nil {
		return Message{}, err
	}
	req, err := c.newAnthropicRequest(ctx, body, betas)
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
		return Message{}, fmt.Errorf("anthropic API error %d: %s", resp.StatusCode, string(raw))
	}
	var parsed anthropicResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Message{}, err
	}
	if parsed.Error != nil {
		return Message{}, fmt.Errorf("anthropic API error: %s", parsed.Error.Message)
	}
	return messageFromAnthropicResponse(parsed, messages), nil
}

func messageFromAnthropicResponse(response anthropicResponse, prompt []Message) Message {
	message := Message{Role: "assistant", FinishReason: normalizeAnthropicStopReason(response.StopReason)}
	var text strings.Builder
	lastFallback := lastFallbackIndex(response.Content)
	for i, block := range response.Content {
		if i < lastFallback && block.Type != "text" {
			continue // superseded by the fallback model's reply
		}
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "tool_use":
			arguments := string(block.Input)
			if arguments == "" {
				arguments = `{}`
			}
			message.ToolCalls = append(message.ToolCalls, ToolCall{
				Index: len(message.ToolCalls),
				ID:    block.ID,
				Type:  "function",
				Function: FunctionCall{
					Name:      block.Name,
					Arguments: arguments,
				},
			})
		}
	}
	message.Content = text.String()
	message.claudeBlocks = echoableAnthropicBlocks(response.Content)
	if response.StopReason == "refusal" {
		applyAnthropicRefusal(&message, response.StopDetails)
	}
	if response.Usage.InputTokens > 0 || response.Usage.OutputTokens > 0 ||
		response.Usage.CacheCreationInputTokens > 0 || response.Usage.CacheReadInputTokens > 0 {
		message.Usage = usageFromAnthropic(response.Usage)
	} else {
		message.Usage = EstimateUsage(prompt, message)
	}
	return message
}

func (c *Client) anthropicQuickCompleteOnce(ctx context.Context, system, user string, maxTokens int) (string, error) {
	message, err := c.anthropicChatOnceWith(ctx, []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, nil, maxTokens, true)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(MessageString(message)), nil
}

func (c *Client) anthropicStreamChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(Message)) (Message, error) {
	body, betas, err := c.buildAnthropicRequestWith(messages, tools, true, c.maxOutputTokens(), false)
	if err != nil {
		return Message{}, err
	}
	req, err := c.newAnthropicRequest(ctx, body, betas)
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
		return Message{}, fmt.Errorf("anthropic API error %d: %s", resp.StatusCode, string(raw))
	}

	full := Message{Role: "assistant"}
	var text strings.Builder
	var blocks []*streamedBlock
	byIndex := make(map[int]*streamedBlock)
	usage := anthropicUsage{}
	stopReason := ""
	var stopDetails *anthropicStopDetails
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event anthropicStreamEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			continue
		}
		switch event.Type {
		case "message_start":
			if event.Message != nil {
				usage.InputTokens = event.Message.Usage.InputTokens
				usage.CacheCreationInputTokens = event.Message.Usage.CacheCreationInputTokens
				usage.CacheReadInputTokens = event.Message.Usage.CacheReadInputTokens
			}
		case "content_block_start":
			block := &streamedBlock{kind: event.ContentBlock.Type, start: event.ContentBlock}
			blocks = append(blocks, block)
			byIndex[event.Index] = block
			if block.kind == "fallback" {
				// Anthropic switched models mid-reply. The new model continues
				// from the text so far; tool calls before this point were never
				// made and must not run.
				for _, earlier := range blocks {
					earlier.superseded = earlier.kind != "text" && earlier.kind != "fallback"
				}
			}
		case "content_block_delta":
			block := byIndex[event.Index]
			if block == nil {
				continue
			}
			switch event.Delta.Type {
			case "text_delta":
				block.text.WriteString(event.Delta.Text)
				text.WriteString(event.Delta.Text)
				if onChunk != nil && event.Delta.Text != "" {
					onChunk(Message{Role: "assistant", Content: event.Delta.Text})
				}
			case "thinking_delta":
				block.text.WriteString(event.Delta.Thinking)
				// With display "updates", non-empty thinking text is a short
				// progress note between tool calls: show it as reasoning.
				if onChunk != nil && event.Delta.Thinking != "" {
					onChunk(Message{Role: "assistant", ReasoningContent: event.Delta.Thinking})
				}
			case "signature_delta":
				block.signature += event.Delta.Signature
			case "input_json_delta":
				block.text.WriteString(event.Delta.PartialJSON)
			}
		case "message_delta":
			if event.Delta.StopReason != "" {
				stopReason = event.Delta.StopReason
			}
			if event.Delta.StopDetails != nil {
				stopDetails = event.Delta.StopDetails
			}
			usage.OutputTokens = event.Usage.OutputTokens
		case "error":
			if event.Error != nil {
				return full, fmt.Errorf("anthropic stream error: %s", event.Error.Message)
			}
			return full, fmt.Errorf("anthropic stream error")
		}
	}
	if err := scanner.Err(); err != nil {
		return full, err
	}

	full.Content = text.String()
	full.FinishReason = normalizeAnthropicStopReason(stopReason)
	finished := make([]anthropicContentBlock, 0, len(blocks))
	for _, block := range blocks {
		done := block.finish()
		if block.kind == "tool_use" && !block.superseded {
			full.ToolCalls = append(full.ToolCalls, ToolCall{
				Index:    len(full.ToolCalls),
				ID:       done.ID,
				Type:     "function",
				Function: FunctionCall{Name: done.Name, Arguments: string(done.Input)},
			})
		}
		finished = append(finished, done)
	}
	full.claudeBlocks = echoableAnthropicBlocks(finished)
	if stopReason == "refusal" {
		applyAnthropicRefusal(&full, stopDetails)
	}
	if usage.InputTokens > 0 || usage.OutputTokens > 0 ||
		usage.CacheCreationInputTokens > 0 || usage.CacheReadInputTokens > 0 {
		full.Usage = usageFromAnthropic(usage)
	} else {
		full.Usage = EstimateUsage(messages, full)
	}
	return full, nil
}

// streamedBlock collects one content block from the stream.
type streamedBlock struct {
	kind       string
	start      anthropicContentBlock // the content_block_start payload
	text       strings.Builder       // text, thinking text, or tool input JSON
	signature  string
	superseded bool // before a fallback boundary: not part of the reply
}

// finish rebuilds the complete block as the non-streaming API would return it.
func (b *streamedBlock) finish() anthropicContentBlock {
	var raw []byte
	switch b.kind {
	case "text":
		raw, _ = json.Marshal(map[string]any{"type": "text", "text": b.text.String()})
	case "thinking":
		raw, _ = json.Marshal(map[string]any{"type": "thinking", "thinking": b.text.String(), "signature": b.signature})
	case "tool_use":
		input := json.RawMessage(b.text.String())
		if len(input) == 0 || !json.Valid(input) {
			input = json.RawMessage(`{}`)
		}
		raw, _ = json.Marshal(map[string]any{"type": "tool_use", "id": b.start.ID, "name": b.start.Name, "input": input})
	default:
		// redacted_thinking, fallback and other blocks arrive whole in
		// content_block_start.
		return b.start
	}
	var block anthropicContentBlock
	_ = json.Unmarshal(raw, &block)
	return block
}

func usageFromAnthropic(usage anthropicUsage) *Usage {
	promptTokens := usage.InputTokens + usage.CacheCreationInputTokens + usage.CacheReadInputTokens
	return &Usage{
		PromptTokens:             promptTokens,
		CompletionTokens:         usage.OutputTokens,
		TotalTokens:              promptTokens + usage.OutputTokens,
		CacheCreationInputTokens: usage.CacheCreationInputTokens,
		CacheReadInputTokens:     usage.CacheReadInputTokens,
	}
}

func normalizeAnthropicStopReason(reason string) string {
	switch reason {
	case "max_tokens", "model_context_window_exceeded":
		return "length" // cut off by the reply's limit, or by a full window
	case "tool_use":
		return "tool_calls"
	case "end_turn", "stop_sequence", "refusal":
		return "stop"
	default:
		return reason
	}
}
