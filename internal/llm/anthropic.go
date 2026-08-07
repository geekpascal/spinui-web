package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const anthropicAPIVersion = "2023-06-01"

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
	Stream    bool               `json:"stream,omitempty"`
}

type anthropicMessage struct {
	Role    string                  `json:"role"`
	Content []anthropicContentBlock `json:"content"`
}

type anthropicContentBlock struct {
	Type      string                `json:"type"`
	Text      string                `json:"text,omitempty"`
	Source    *anthropicImageSource `json:"source,omitempty"`
	ID        string                `json:"id,omitempty"`
	Name      string                `json:"name,omitempty"`
	Input     json.RawMessage       `json:"input,omitempty"`
	ToolUseID string                `json:"tool_use_id,omitempty"`
	Content   string                `json:"content,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"input_schema"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type anthropicError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type anthropicResponse struct {
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"`
	Usage      anthropicUsage          `json:"usage"`
	Error      *anthropicError         `json:"error,omitempty"`
}

type anthropicStreamEvent struct {
	Type         string                `json:"type"`
	Index        int                   `json:"index"`
	Message      *anthropicResponse    `json:"message,omitempty"`
	ContentBlock anthropicContentBlock `json:"content_block"`
	Delta        struct {
		Type        string `json:"type"`
		Text        string `json:"text,omitempty"`
		PartialJSON string `json:"partial_json,omitempty"`
		StopReason  string `json:"stop_reason,omitempty"`
	} `json:"delta"`
	Usage anthropicUsage  `json:"usage"`
	Error *anthropicError `json:"error,omitempty"`
}

func (c *Client) buildAnthropicRequest(messages []Message, tools []ToolDefinition, stream bool, maxTokens int) ([]byte, error) {
	if maxTokens <= 0 {
		maxTokens = c.maxOutputTokens()
	}
	req := anthropicRequest{
		Model:     c.cfg.Model,
		MaxTokens: maxTokens,
		Stream:    stream,
	}

	var system []string
	for _, message := range TrimMessages(messages) {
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
	req.System = strings.Join(system, "\n\n")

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

	return json.Marshal(req)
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

func (c *Client) newAnthropicRequest(ctx context.Context, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.cfg.APIKey)
	req.Header.Set("anthropic-version", anthropicAPIVersion)
	return req, nil
}

func (c *Client) anthropicChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	return c.anthropicChatOnceWithMax(ctx, messages, tools, c.maxOutputTokens())
}

func (c *Client) anthropicChatOnceWithMax(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int) (Message, error) {
	body, err := c.buildAnthropicRequest(messages, tools, false, maxTokens)
	if err != nil {
		return Message{}, err
	}
	req, err := c.newAnthropicRequest(ctx, body)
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
	for _, block := range response.Content {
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
	if response.Usage.InputTokens > 0 || response.Usage.OutputTokens > 0 {
		message.Usage = usageFromAnthropic(response.Usage)
	} else {
		message.Usage = EstimateUsage(prompt, message)
	}
	return message
}

func (c *Client) anthropicQuickCompleteOnce(ctx context.Context, system, user string, maxTokens int) (string, error) {
	message, err := c.anthropicChatOnceWithMax(ctx, []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, nil, maxTokens)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(MessageString(message)), nil
}

func (c *Client) anthropicStreamChatOnce(ctx context.Context, messages []Message, tools []ToolDefinition, onChunk func(Message)) (Message, error) {
	body, err := c.buildAnthropicRequest(messages, tools, true, c.maxOutputTokens())
	if err != nil {
		return Message{}, err
	}
	req, err := c.newAnthropicRequest(ctx, body)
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
	toolIndexes := make(map[int]int)
	usage := anthropicUsage{}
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
			}
		case "content_block_start":
			if event.ContentBlock.Type == "tool_use" {
				toolIndex := len(full.ToolCalls)
				toolIndexes[event.Index] = toolIndex
				full.ToolCalls = append(full.ToolCalls, ToolCall{
					Index:    toolIndex,
					ID:       event.ContentBlock.ID,
					Type:     "function",
					Function: FunctionCall{Name: event.ContentBlock.Name},
				})
			}
		case "content_block_delta":
			switch event.Delta.Type {
			case "text_delta":
				full.Content = msgContentString(full.Content) + event.Delta.Text
				if onChunk != nil && event.Delta.Text != "" {
					onChunk(Message{Role: "assistant", Content: event.Delta.Text})
				}
			case "input_json_delta":
				if toolIndex, ok := toolIndexes[event.Index]; ok {
					full.ToolCalls[toolIndex].Function.Arguments += event.Delta.PartialJSON
				}
			}
		case "message_delta":
			full.FinishReason = normalizeAnthropicStopReason(event.Delta.StopReason)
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
	for i := range full.ToolCalls {
		if full.ToolCalls[i].Function.Arguments == "" {
			full.ToolCalls[i].Function.Arguments = `{}`
		}
	}
	if usage.InputTokens > 0 || usage.OutputTokens > 0 {
		full.Usage = usageFromAnthropic(usage)
	} else {
		full.Usage = EstimateUsage(messages, full)
	}
	return full, nil
}

func usageFromAnthropic(usage anthropicUsage) *Usage {
	return &Usage{
		PromptTokens:     usage.InputTokens,
		CompletionTokens: usage.OutputTokens,
		TotalTokens:      usage.InputTokens + usage.OutputTokens,
	}
}

func normalizeAnthropicStopReason(reason string) string {
	switch reason {
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "end_turn", "stop_sequence", "refusal":
		return "stop"
	default:
		return reason
	}
}
